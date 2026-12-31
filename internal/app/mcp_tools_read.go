package app

// MCP 的只读工具：集合与请求的读取、搜索、概览和 Markdown 导出。

import (
	"strings"

	"api-doc-mygo/internal/mcp"
)

func (a *app) mcpReadTools(deps mcpToolDeps) []mcp.Tool {
	return []mcp.Tool{
		deps.read("list_collections", "列出当前工作区中已授权的集合。返回 name/uid/requests/docs/writable；writable=false 时 reason 为 global-write-off（写开关关闭）或 collection-read-only（该集合只读）", "read", mcpSchema(map[string]any{}), func(map[string]any) (string, error) {
			cols := a.mcpCollections()
			out := make([]map[string]any, 0, len(cols))
			for _, c := range cols {
				writable := a.mcpWritable && !a.mcpCollectionReadOnly(c)
				// dir 留空：集合目录是用户的机器布局，MCP 客户端不需要它
				// 来定位集合（用 name），交出去只会进入第三方日志与模型上下文。
				entry := map[string]any{
					"name": c.Name, "uid": c.UID, "dir": "",
					"requests": len(allRequests(c)), "docs": len(allDocs(c)),
					"writable": writable,
				}
				// 只给结论不给原因是这种不一致最容易被误读的地方：客户端看到
				// writable:false 会以为「不能写」，却可能只是某个开关没开。
				// 原因用固定的机器可读值，避免同一语义出现两种文案。
				if !writable {
					if !a.mcpWritable {
						entry["reason"] = "global-write-off"
					} else {
						entry["reason"] = "collection-read-only"
					}
				}
				out = append(out, entry)
			}
			return mcpJSON(out)
		}),
		deps.read("get_collection", "读取单个集合概况。返回 {uid, name, dir, requests, docs, environments（环境名数组）}；不传 collection 取当前集合", "read", mcpSchema(map[string]any{"collection": deps.collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return mcpJSON(map[string]any{"uid": c.UID, "name": c.Name, "dir": "", "requests": len(allRequests(c)), "docs": len(allDocs(c)), "environments": c.EnvOrder})
		}),
		deps.read("list_requests", "列出请求（folder 接受分组 uid、路径或名称；分组不存在时报错，空分组返回空数组）", "read", mcpSchema(map[string]any{"collection": deps.collection, "folder": mcpProp("string", "按分组过滤：uid / 路径 / 名称")}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			// 先把分组解析出来：解析失败就报错，而不是让「分组不存在」和
			// 「分组是空的」都返回 []。后者会让调用方以为目标存在但没有内容。
			folder, err := a.mcpFolderPath(c, mcpArgString(args, "folder"), false)
			if err != nil {
				return "", err
			}
			out := make([]map[string]any, 0)
			for _, r := range allRequests(c) {
				if folder != "" && strings.Trim(r.Folder, "/") != folder {
					continue
				}
				out = append(out, map[string]any{"id": r.ID, "uid": r.UID, "name": r.Name, "method": r.Method, "url": r.URL, "folder": r.Folder, "kind": r.Kind})
			}
			return mcpJSON(out)
		}),
		deps.read("get_folder", "读取分组概况（id 传分组 uid、集合内路径或名称）。返回 {uid, name, path, requests, folders}", "read", mcpSchema(map[string]any{"collection": deps.collection, "id": deps.folderID}, "id"), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			f, err := a.mcpFolder(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			sub := make([]string, 0, len(f.Children))
			for _, ch := range f.Children {
				sub = append(sub, ch.Path)
			}
			out := map[string]any{
				"uid": f.UID, "name": f.Name, "path": f.Path,
				"requests": len(f.Requests), "folders": sub,
			}
			return mcpJSON(out)
		}),
		deps.read("get_request", "读取请求完整定义。compact=true 只回结构与元数据，省略 bodyRaw/bodyForm/vars/docs 并在 omitted 列出；返回含 id/uid/name/method/url/headers/params/body/fields/assertions/response", "read", mcpSchema(map[string]any{
			"collection": deps.collection, "id": deps.id,
			"compact": mcpProp("boolean", "精简模式：省略 bodyRaw/bodyForm/vars/docs"),
		}, "id"), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			out := requestMap(r)
			if mcpArgBool(args, "compact") {
				out = compactRequestMap(out)
			}
			return mcpJSON(out)
		}),
		deps.read("search_requests", "按名称、URL、HTTP 方法做不区分大小写的包含匹配；query 传空串返回全部。返回 [{id, name, method, url}]", "read", mcpSchema(map[string]any{"collection": deps.collection, "query": mcpProp("string", "搜索词；传空串返回全部")}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			q := strings.ToLower(mcpArgString(args, "query"))
			out := make([]map[string]any, 0)
			for _, r := range allRequests(c) {
				// Field by field: joining the three into one string allocated a
				// new string per request per call, and the search runs on every
				// keystroke of an agent's loop.
				if strings.Contains(strings.ToLower(r.Name), q) ||
					strings.Contains(strings.ToLower(r.URL), q) ||
					strings.Contains(strings.ToLower(r.Method), q) {
					out = append(out, map[string]any{"id": r.ID, "name": r.Name, "method": r.Method, "url": r.URL})
				}
			}
			return mcpJSON(out)
		}),
		deps.read("list_environments", "列出集合的环境名数组（顺序同 EnvOrder）", "read", mcpSchema(map[string]any{"collection": deps.collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return mcpJSON(c.EnvOrder)
		}),
		deps.read("get_environment", "读取某个环境的变量；secret:true 的变量默认只返回掩码，传 revealSecrets=true 才返回明文（发送请求时服务端自动替换变量，不需要先读明文）。返回 {name, vars:[{name, value, description, enabled, type, secret}]}", "read", mcpSchema(map[string]any{"collection": deps.collection, "name": mcpProp("string", "环境名"), "revealSecrets": mcpProp("boolean", "是否返回 secret 变量的明文，默认 false（只回掩码）")}, "name"), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			env := c.Envs[mcpArgString(args, "name")]
			if env == nil {
				return "", errNotFound(T("环境不存在"))
			}
			// Secret rows default to a mask: send_request substitutes variables
			// server-side, so the model never needs the plaintext, and returning
			// it would put passwords and tokens into third-party model context.
			// revealSecrets=true keeps the old read-back for callers that ask.
			reveal := mcpArgBool(args, "revealSecrets")
			vars := make([]KV, len(env.Vars))
			copy(vars, env.Vars)
			for i := range vars {
				if vars[i].Secret && !reveal {
					vars[i].Value = envMaskedValue(env.DisplayValue(i))
					continue
				}
				// A secret row loaded from disk keeps its plaintext in env.Secrets
				// (its inline Value is empty), so read through DisplayValue.
				vars[i].Value = env.DisplayValue(i)
			}
			return mcpJSON(map[string]any{"name": env.Name, "vars": vars})
		}),
		deps.read("list_mock_routes", "列出集合内已配置 Mock 的请求。返回 [{id, name, status, delayMs, body, headers}]", "read", mcpSchema(map[string]any{"collection": deps.collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			out := make([]map[string]any, 0)
			for _, r := range allRequests(c) {
				if r.Mock != nil {
					out = append(out, map[string]any{
						"id": r.ID, "name": r.Name, "status": r.Mock.Status, "delayMs": r.Mock.DelayMs,
						"body": r.Mock.Body, "headers": nonBlankKVs(r.Mock.Headers),
					})
				}
			}
			return mcpJSON(out)
		}),
		deps.read("collection_summary", "集合统计：请求数、文档数、按大写 HTTP 方法计数。返回 {name, requests, docs, methods}（不含最近请求）", "read", mcpSchema(map[string]any{"collection": deps.collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			reqs := allRequests(c)
			methods := map[string]int{}
			for _, r := range reqs {
				methods[strings.ToUpper(r.Method)]++
			}
			return mcpJSON(map[string]any{"name": c.Name, "requests": len(reqs), "docs": len(allDocs(c)), "methods": methods})
		}),
		deps.read("export_markdown", "导出整个集合的 Markdown（纯文本，非 JSON）", "read", mcpSchema(map[string]any{"collection": deps.collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return exportMarkdownCollection(c), nil
		}),
	}
}
