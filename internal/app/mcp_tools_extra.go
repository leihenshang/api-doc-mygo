package app

// MCP 的环境、Mock 与回收站工具。单独成文件，mcp_tools.go 才不至于撞上
// 900 行的约定上限；三个工具组各自独立，放一起是因为它们都不碰请求正文。

import "api-doc-mygo/internal/mcp"

// mcpExtraTools are the environment, mock-route and trash tools. They are
// appended to the registry after the main list.
func (a *app) mcpExtraTools(collection, id map[string]any, kvList func(string) map[string]any, read, write mcpToolRegistrar) []mcp.Tool {
	return []mcp.Tool{
		write("create_environment", "新建环境及变量。name 必填；vars 传入即整体写入。返回 {name}", "write", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "环境名"), "vars": kvList("环境变量行；传数组即整体替换")}, "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			env, err := createEnvironment(c, mcpArgString(args, "name"))
			if err != nil {
				return "", err
			}
			env.Vars = mcpKVs(args["vars"])
			if err := saveEnvironment(c, env); err != nil {
				// A rejected save (invalid variable name, write failure) must not
				// leave the empty environment it just created behind: delete its
				// file and drop the in-memory entry before reporting the error.
				_ = deleteEnvironment(c, env.Name)
				a.mcpReload(c)
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"name": env.Name})
		}),
		write("update_environment", "用 vars 整体替换该环境的变量；未显式给 secret 的同名变量沿用旧 secret 标记。返回 {name, count}", "write", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "环境名"), "vars": kvList("环境变量行；传数组即整体替换")}, "name", "vars"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			env := c.Envs[mcpArgString(args, "name")]
			if env == nil {
				return "", errNotFound(T("环境不存在"))
			}
			// Build the new var list first, then swap it in only after the
			// save succeeds: a rejected write (bad var name, disk error) must
			// not leave the shared environment object holding unsaved rows.
			vars := mcpKVsInherit(args["vars"], env.Vars)
			oldVars := env.Vars
			env.Vars = vars
			if err := saveEnvironment(c, env); err != nil {
				env.Vars = oldVars
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"name": env.Name, "count": len(env.Vars)})
		}),
		write("delete_environment", "删除环境（至少保留一个环境，删最后一个返回 CONFLICT）。返回 {deleted: true}", "write", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "环境名")}, "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			// Keep one environment: an empty EnvOrder leaves the collection with
			// nothing to send under, and the UI refuses the same delete.
			if len(c.EnvOrder) <= 1 {
				return "", errConflict("%s", T("至少保留一个环境"))
			}
			if err := a.deleteEnvironmentForSync(c, mcpArgString(args, "name")); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"deleted": true})
		}),
		write("set_mock_route", "为请求设置 Mock 规则：传 headers 时替换响应头，不传则保留原有响应头；status 100–599 省略为 200；delayMs 0–60000。返回 {id, status, headers}", "write", mcpSchema(map[string]any{"collection": collection, "id": id, "status": mcpProp("number", "HTTP 状态码 100–599，省略为 200"), "body": mcpProp("string", "响应体"), "delayMs": mcpProp("number", "延迟毫秒，0–60000"), "headers": kvList("Mock 响应头；传数组即整体替换，不传则保留原响应头")}, "id"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			if err := requireWritableRequest(r); err != nil {
				return "", err
			}
			status := mcpArgInt(args, "status")
			if status == 0 {
				status = 200
			}
			// A status outside the HTTP range cannot be sent by any server; it
			// was written to the file and then failed at mock time instead of
			// here, where the caller can still fix the argument.
			if status < 100 || status > 599 {
				return "", errInvalidArg(T("状态码必须在 100–599 之间：%d"), status)
			}
			delay := mcpArgInt(args, "delayMs")
			// The mock server caps a delay at mockMaxDelayMs anyway; accepting a
			// negative or a month-long value wrote a rule that did not do what
			// it said.
			if delay < 0 || delay > mockMaxDelayMs {
				return "", errInvalidArg(T("延迟必须在 0–%d 毫秒之间：%d"), mockMaxDelayMs, delay)
			}
			// Keep the existing response headers unless the caller passed new
			// ones: overwriting the whole rule silently dropped Content-Type and
			// Set-Cookie that the user configured in the UI.
			oldMock := r.Mock
			var headers []KV
			if r.Mock != nil {
				headers = r.Mock.Headers
			}
			if v, ok := mcpLookup(args, "headers"); ok {
				headers = mcpKVs(v)
			}
			body, _ := mcpRawString(args, "body")
			r.Mock = &mockRule{Status: status, Body: body, DelayMs: delay, Headers: headers}
			if err := saveRequest(c, r); err != nil {
				r.Mock = oldMock
				return "", mapSaveErr(err)
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": r.ID, "status": status, "headers": headers})
		}),
		write("delete_mock_route", "移除请求上的 Mock 规则。返回 {id, deleted: true}", "write", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			if err := requireWritableRequest(r); err != nil {
				return "", err
			}
			oldMock := r.Mock
			r.Mock = nil
			if err := saveRequest(c, r); err != nil {
				r.Mock = oldMock
				return "", mapSaveErr(err)
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": r.ID, "deleted": true})
		}),
		read("list_trash", "列出集合回收站条目。返回 [{entry（.trash/ 下的相对路径）, origin（原路径）}]", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			out := make([]map[string]any, 0)
			for _, rel := range trashEntries(c) {
				out = append(out, map[string]any{"entry": rel, "origin": trashOrigin(c, rel)})
			}
			return mcpJSON(out)
		}),
		write("restore_trash", "把回收站条目恢复到原路径；entry 必须是 list_trash 返回的 .trash/… 路径。返回 {restored: true}", "write", mcpSchema(map[string]any{"collection": collection, "entry": mcpProp("string", "回收站条目")}, "entry"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			entry := mcpArgString(args, "entry")
			if !mcpTrashEntrySafe(entry) {
				return "", errInvalidArg(T("回收站条目无效：%s"), entry)
			}
			if err := restoreTrashEntry(c, entry); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"restored": true})
		}),
		write("empty_trash", "清空集合回收站（不可恢复）。返回 {emptied: true}", "write", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			if err := emptyTrash(c); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"emptied": true})
		}),
	}
}
