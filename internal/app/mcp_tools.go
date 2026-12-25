package app

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"api-doc-mygo/internal/mcp"
)

// mcpToolCount is the number of registered tools, used in the panel's text. A
// test compares it with len(mcpTools(...)), so adding a tool without bumping
// this fails the build instead of showing a stale count.
//
// Keep this in step with 01-任务清单 / MCP 文档 when a tool is added: the
// panel's header quotes this number while the server is stopped.
const mcpToolCount = 41

// mcpMaxImageBytes caps a pasted image. The HTTP and stdio layers cap a whole
// request (4 MB / 16 MB), which a large base64 payload can still fill on its
// own; the tool says so before writing anything.
const mcpMaxImageBytes = 4 << 20

// mcpToolRegistrar is the shape of the read/write helper closures inside
// mcpTools: a tool without side effects, and one behind the write wrapper.
type mcpToolRegistrar func(name, desc, group string, schema map[string]any, fn func(map[string]any) (string, error)) mcp.Tool

func (a *app) mcpTools(srv *mcp.Server) []mcp.Tool {
	collection := mcpProp("string", T("集合名称、目录名或 uid；留空为当前集合"))
	id := mcpProp("string", T("请求或文档的 id、uid、集合内路径或名称"))
	folderID := mcpProp("string", T("分组 uid、集合内路径或名称"))
	reqID := mcpProp("string", T("请求的 id、uid、集合内路径或名称；同名多请求时须用 id"))
	read := func(name, desc, group string, schema map[string]any, fn func(map[string]any) (string, error)) mcp.Tool {
		return mcp.Tool{Name: name, Description: desc, Group: group, InputSchema: schema, Handler: fn, ReadOnly: true}
	}
	write := func(name, desc, group string, schema map[string]any, fn func(map[string]any) (string, error)) mcp.Tool {
		return mcp.Tool{Name: name, Description: desc, Group: group, Write: true, InputSchema: schema,
			// 两层写校验都放在这里：漏写一处在工具里就会变成安全洞（send_request
			// 曾经就没有全局校验），放进包装器则新工具自动带上。
			Handler: func(args map[string]any) (string, error) {
				if err := a.requireWritable(); err != nil {
					return "", err
				}
				if err := a.requireWritableCollection(args); err != nil {
					return "", err
				}
				return fn(args)
			}}
	}
	// 数组参数必须把键写进 schema：只声明 items 是 object 时，客户端只能靠猜，
	// 猜错就是「无提示写出空请求头」。KV 行统一用 name/value/description/
	// enabled/type，且解析时大小写都接受（get_request 返回的是 Go 字段名）。
	kvItem := mcpSchema(map[string]any{
		"name":        mcpProp("string", "键名，不能为空"),
		"value":       mcpProp("string", "值"),
		"description": mcpProp("string", "说明"),
		"enabled":     mcpProp("boolean", "是否启用，默认 true"),
		"type":        mcpProp("string", "值类型"),
	}, "name")
	kvList := func(desc string) map[string]any {
		return map[string]any{"type": "array", "description": desc, "items": kvItem}
	}
	fieldItem := mcpSchema(map[string]any{
		"name":        mcpProp("string", "字段名，不能为空"),
		"type":        mcpProp("string", "类型"),
		"required":    mcpProp("boolean", "是否必填"),
		"example":     mcpProp("string", "示例值"),
		"description": mcpProp("string", "说明"),
	}, "name")
	fieldList := map[string]any{"type": "array", "description": "请求体字段表（请求体 JSON 的结构）；传数组即整体替换", "items": fieldItem}
	// 响应文档：UI 的「响应字段」页读的是 respdoc 块，不是请求体字段表。
	respProps := map[string]any{
		"status":      mcpProp("number", "示例状态码"),
		"contentType": mcpProp("string", "响应类型，如 application/json"),
		"type":        mcpProp("string", "JSON 根类型：object / array"),
		"sample":      mcpProp("string", "响应示例原文"),
		"headers":     kvList("响应头；传数组即整体替换"),
		"fields":      map[string]any{"type": "array", "description": "响应字段表；传数组即整体替换", "items": fieldItem},
	}
	reqProps := map[string]any{
		"collection": collection,
		"name":       mcpProp("string", "请求名称"),
		"method":     mcpEnumProp("HTTP 方法，默认 GET", "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"),
		"url":        mcpProp("string", "请求 URL；查询串可直接写在 URL 里，也可放 params"),
		"summary":    mcpProp("string", "一句话概述"),
		"folder":     mcpProp("string", "目标分组 uid、路径或名称；不存在时按路径创建；留空为集合根"),
		"bodyType":   mcpEnumProp("请求体类型，默认 none", "none", "json", "text", "raw", "form", "multipart"),
		"bodyRaw":    mcpProp("string", "原始请求体（json/text/raw 类型用）"),
		"docs":       mcpProp("string", "请求文档正文，Markdown"),
		"authType":   mcpEnumProp("鉴权方式，默认 none；basic/apikey 请在界面配置（MCP 只写入 bearer token）", "none", "bearer", "inherit"),
		"authToken":  mcpProp("string", "Bearer Token；authType=bearer 时使用"),
		"headers":    kvList("请求头；传数组即整体替换"),
		"params":     kvList("查询参数；传数组即整体替换，并同步进 url"),
		"bodyForm":   kvList("表单字段；传数组即整体替换"),
		"vars":       kvList("请求级变量；传数组即整体替换"),
		"fields":     fieldList,
		"assertions": map[string]any{"type": "array", "description": "断言表；传数组即整体替换", "items": mcpSchema(map[string]any{
			"name": mcpProp("string", "断言名；留空用表达式"),
			"expr": mcpProp("string", "断言表达式，如 res.status == 200"),
		}, "expr")},
		"response":   map[string]any{"type": "object", "description": "响应文档（UI「响应字段」）：status/contentType/type/sample/headers/fields", "properties": respProps},
		"timeoutSec": mcpProp("number", "单请求超时秒数；留空用全局默认"),
	}

	// create 与 update 的 id 用途不同：update 用 id 指定目标，create/upsert 没有可寻址的 id。
	updateProps := make(map[string]any, len(reqProps)+1)
	for k, v := range reqProps {
		updateProps[k] = v
	}
	updateProps["id"] = reqID
	reqCreateSchema := mcpSchema(reqProps, "name")
	reqUpdateSchema := mcpSchema(updateProps, "id")
	// upsert 与批量导入用同一组字段，去掉 collection/id，加 dryRun：
	// 「目录 + 方法 + URL」才是接口的身份，id 是文件路径的副产品。
	upsertProps := make(map[string]any, len(reqProps)+1)
	for k, v := range reqProps {
		if k == "collection" {
			continue
		}
		upsertProps[k] = v
	}
	upsertProps["dryRun"] = mcpProp("boolean", "只校验不写入，返回将要执行的动作（created/updated/unchanged）")
	importItemProps := make(map[string]any, len(upsertProps))
	for k, v := range upsertProps {
		if k == "dryRun" {
			continue
		}
		importItemProps[k] = v
	}
	importItemSchema := mcpSchema(importItemProps, "url")

	tools := []mcp.Tool{
		read("list_collections", "列出当前工作区中已授权的集合。返回 name/uid/requests/docs/writable；writable=false 时 reason 为 global-write-off（写开关关闭）或 collection-read-only（该集合只读）", "read", mcpSchema(map[string]any{}), func(map[string]any) (string, error) {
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
		read("get_collection", "读取单个集合概况。返回 {uid, name, dir, requests, docs, environments（环境名数组）}；不传 collection 取当前集合", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return mcpJSON(map[string]any{"uid": c.UID, "name": c.Name, "dir": "", "requests": len(allRequests(c)), "docs": len(allDocs(c)), "environments": c.EnvOrder})
		}),
		read("list_requests", "列出请求（folder 接受分组 uid、路径或名称；分组不存在时报错，空分组返回空数组）", "read", mcpSchema(map[string]any{"collection": collection, "folder": mcpProp("string", "按分组过滤：uid / 路径 / 名称")}), func(args map[string]any) (string, error) {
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
		read("get_folder", "读取分组概况（id 传分组 uid、集合内路径或名称）。返回 {uid, name, path, requests, folders}", "read", mcpSchema(map[string]any{"collection": collection, "id": folderID}, "id"), func(args map[string]any) (string, error) {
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
		read("get_request", "读取请求完整定义。compact=true 只回结构与元数据，省略 bodyRaw/bodyForm/vars/docs 并在 omitted 列出；返回含 id/uid/name/method/url/headers/params/body/fields/assertions/response", "read", mcpSchema(map[string]any{
			"collection": collection, "id": id,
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
		read("search_requests", "按名称、URL、HTTP 方法做不区分大小写的包含匹配；query 传空串返回全部。返回 [{id, name, method, url}]", "read", mcpSchema(map[string]any{"collection": collection, "query": mcpProp("string", "搜索词；传空串返回全部")}), func(args map[string]any) (string, error) {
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
		read("list_docs", "列出集合内 Markdown 文档。返回 [{id, uid, name, folder, path}]", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			out := make([]map[string]any, 0)
			for _, d := range allDocs(c) {
				out = append(out, map[string]any{"id": d.ID, "uid": d.UID, "name": d.Name, "folder": d.Folder, "path": d.Path})
			}
			return mcpJSON(out)
		}),
		read("get_doc", "读取文档内容。startLine 从 1 开始、maxLines 限制行数、outline=true 只返标题大纲；返回 {id, uid, name, path, totalLines, startLine, endLine, content, truncated}", "read", mcpSchema(map[string]any{
			"collection": collection, "id": id,
			"startLine": mcpProp("number", "起始行，从 1 开始；留空从头读"),
			"maxLines":  mcpProp("number", "最多读取行数；留空读全文"),
			"outline":   mcpProp("boolean", "只返回标题大纲"),
		}, "id"), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			d, err := a.mcpDoc(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			return mcpJSON(docSlice(d, mcpArgInt(args, "startLine"), mcpArgInt(args, "maxLines"), mcpArgBool(args, "outline")))
		}),
		read("list_environments", "列出集合的环境名数组（顺序同 EnvOrder）", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return mcpJSON(c.EnvOrder)
		}),
		read("get_environment", "读取某个环境的变量。secret:true 的变量同样返回明文（Agent 发送请求需要取值）；返回 {name, vars:[{name, value, description, enabled, type, secret}]}", "read", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "环境名")}, "name"), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			env := c.Envs[mcpArgString(args, "name")]
			if env == nil {
				return "", errNotFound(T("环境不存在"))
			}
			return mcpJSON(map[string]any{"name": env.Name, "vars": env.Vars})
		}),
		read("list_history", "列出最近的请求历史（只含已授权集合，旧→新）。limit 省略或 ≤0 返回全部；返回 [{method, url, status, at, actor, channel, action, digest, passed, failed, batch}]", "read", mcpSchema(map[string]any{"limit": mcpProp("number", "条数；省略或 ≤0 返回全部")}), func(args map[string]any) (string, error) {
			rows := a.mcpHistoryRows()
			n := mcpArgInt(args, "limit")
			if n <= 0 || n > len(rows) {
				n = len(rows)
			}
			out := make([]map[string]any, 0, n)
			for _, h := range rows[len(rows)-n:] {
				out = append(out, map[string]any{
					"method": h.Method, "url": h.URL, "status": h.Status, "at": h.At,
					"actor": h.Actor, "channel": h.Channel, "action": h.Action,
					"digest": h.Digest, "passed": h.Passed, "failed": h.Failed,
					"batch": h.Batch(),
				})
			}
			return mcpJSON(out)
		}),
		read("get_history", "读取一条历史详情（只含已授权集合，body 为明文响应）。index 是完整历史（旧→新）的下标，不是 list_history 结果里的下标", "read", mcpSchema(map[string]any{"index": mcpProp("number", "从 0 开始")}, "index"), func(args map[string]any) (string, error) {
			rows := a.mcpHistoryRows()
			i := mcpArgInt(args, "index")
			if i < 0 || i >= len(rows) {
				return "", errNotFound(T("历史条目不存在"))
			}
			h := rows[i]
			return mcpJSON(map[string]any{
				"method": h.Method, "url": h.URL, "status": h.Status, "body": h.Body, "at": h.At,
				"actor": h.Actor, "channel": h.Channel, "action": h.Action, "digest": h.Digest,
				"passed": h.Passed, "failed": h.Failed, "batch": h.Batch(),
				"error": errorText(h.Err),
			})
		}),
		read("list_cookies", "列出 Cookie Jar（只含已授权集合域名下的 Cookie；value 为明文）。返回 http.Cookie 数组（字段名首字母大写：Name/Value/Domain/Path/…）", "read", mcpSchema(map[string]any{}), func(map[string]any) (string, error) {
			if a.cookies == nil {
				return "[]", nil
			}
			hosts := a.mcpAllowedHosts()
			out := make([]*http.Cookie, 0)
			for _, c := range a.cookies.All() {
				if hostAllowed(c.Domain, hosts) {
					out = append(out, c)
				}
			}
			return mcpJSON(out)
		}),
		read("list_mock_routes", "列出集合内已配置 Mock 的请求。返回 [{id, name, status, delayMs, body}]", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			out := make([]map[string]any, 0)
			for _, r := range allRequests(c) {
				if r.Mock != nil {
					out = append(out, map[string]any{"id": r.ID, "name": r.Name, "status": r.Mock.Status, "delayMs": r.Mock.DelayMs, "body": r.Mock.Body})
				}
			}
			return mcpJSON(out)
		}),
		read("collection_summary", "集合统计：请求数、文档数、按大写 HTTP 方法计数。返回 {name, requests, docs, methods}（不含最近请求）", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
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
		write("create_request", "新建请求并写入集合。name 必填；同名不覆盖，自动加 -2、-3 后缀；按目录+方法+URL 的幂等导入请用 upsert_request。返回 {id, name}", "write", reqCreateSchema, func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			// The schema names name as required; an empty argument used to create
			// a request called "MCP Request" with an empty URL.
			if mcpArgString(args, "name") == "" {
				return "", errMissingArg(T("缺少 name"))
			}
			// newRequest 预置的空行是编辑器的草稿行；直接落盘就是垃圾数据，
			// 回读时还会变成一条「没有名字的请求头」。MCP 只写调用方给的字段。
			r := newRequest()
			r.Params, r.Headers, r.Vars = nil, nil, nil
			// 与 CreateRequest 一致：没有 uid 的请求在同步里是二等公民。
			r.UID = newPackageUID("request")
			r.Name = "MCP Request"
			// A uid or name in folder becomes a real path, or the request lands
			// in a directory named after the uid.
			if args, err = a.resolveArgsFolder(c, args); err != nil {
				return "", err
			}
			if err := applyRequestArgs(r, args); err != nil {
				return "", err
			}
			if err := writeImportedRequest(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": r.ID, "name": r.Name})
		}),
		write("upsert_request", "按「目录 + 大写方法(默认 GET) + URL(含查询串，params 会合入 URL 比较)」定位同一个请求：0 个匹配新建、1 个更新、多个返回 CONFLICT；dryRun=true 只校验不写入。返回 {action, id, dryRun}", "write",
			mcpSchema(upsertProps, "url"), func(args map[string]any) (string, error) {
				c, err := a.mcpCollection(mcpArgString(args, "collection"))
				if err != nil {
					return "", err
				}
				dry := mcpArgBool(args, "dryRun")
				res, err := a.mcpUpsertOne(c, args, dry)
				if err != nil {
					return "", err
				}
				if !dry && res.Action != "unchanged" {
					a.mcpReload(c)
				}
				return mcpJSON(map[string]any{"action": res.Action, "id": res.ID, "dryRun": dry})
			}),
		write("import_requests", "批量 upsert 请求（规则同 upsert_request）。requests 必填、每次最多 200 条；单条失败不中断整批，逐条返回 {index, action, id, error}；返回 {dryRun, created, updated, unchanged, failed, items}", "write",
			mcpSchema(map[string]any{
				"collection": collection,
				"requests": map[string]any{"type": "array", "description": "请求对象数组；每项字段同 upsert_request，url 必填，最多 200 条",
					"items": importItemSchema},
				"dryRun": mcpProp("boolean", "只校验不写入"),
			}, "requests"), func(args map[string]any) (string, error) {
				c, err := a.mcpCollection(mcpArgString(args, "collection"))
				if err != nil {
					return "", err
				}
				rows := mcpRows(args["requests"])
				if len(rows) == 0 {
					return "", errMissingArg(T("缺少 requests：至少要有一条"))
				}
				if len(rows) > mcpImportLimit {
					return "", errInvalidArg(T("一次最多导入 %d 条，本次 %d 条"), mcpImportLimit, len(rows))
				}
				dry := mcpArgBool(args, "dryRun")
				items := make([]map[string]any, 0, len(rows))
				created, updated, unchanged, failed := 0, 0, 0, 0
				for i, row := range rows {
					res, uerr := a.mcpUpsertOne(c, row, dry)
					item := map[string]any{"index": i, "action": res.Action, "id": res.ID}
					switch {
					case uerr != nil:
						// 一条失败不该中断整批：把错误带回给调用方，其余继续。
						item["error"] = uerr.Error()
						failed++
					case res.Action == "created":
						created++
					case res.Action == "updated":
						updated++
					default:
						unchanged++
					}
					items = append(items, item)
				}
				if !dry && created+updated > 0 {
					a.mcpReload(c)
				}
				return mcpJSON(map[string]any{
					"dryRun": dry, "created": created, "updated": updated,
					"unchanged": unchanged, "failed": failed, "items": items,
				})
			}),
		write("update_request", "按 id 修改已有请求：只覆盖传入的字段，数组字段传了就整体替换；传 folder 会移动文件；id/uid 不可改。返回 {id, updated}", "write", reqUpdateSchema, func(args map[string]any) (string, error) {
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
			if err := applyRequestArgs(r, args); err != nil {
				return "", err
			}
			if err := saveRequest(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": r.ID, "updated": true})
		}),
		write("delete_request", "把请求移入回收站并加入待删清单，下次同步会从服务器删除该接口（可先用 list_trash 查看，restore_trash 恢复）。返回 {trashed: 原路径}", "write", mcpSchema(map[string]any{"collection": collection, "id": reqID}, "id"), func(args map[string]any) (string, error) {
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
			if err := a.recordPendingDelete(c, "api", r.UID, r.Name); err != nil {
				return "", err
			}
			a.removeRequestExamplesForDelete(c, r)
			if err := deleteRequestFile(c, r); err != nil {
				_ = a.dropPendingDelete(c, r.UID)
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"trashed": r.ID})
		}),
		write("move_request", "移动请求到分组（folder 接受分组 uid、路径或名称，留空为集合根）。返回 {id, uid, folder}", "write", mcpSchema(map[string]any{"collection": collection, "id": id, "folder": mcpProp("string", "目标分组 uid / 路径 / 名称；留空为集合根")}, "id"), func(args map[string]any) (string, error) {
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
			folder, err := a.mcpFolderPath(c, mcpArgString(args, "folder"), false)
			if err != nil {
				return "", err
			}
			id, err := moveRequestFile(c, r, folder)
			if err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": id, "uid": r.UID, "folder": folder})
		}),
		write("create_folder", "创建分组（parent 接受分组 uid、路径或名称，留空为集合根）。返回 {path, uid, name, parent}", "write", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "分组名"), "parent": mcpProp("string", "父分组 uid / 路径 / 名称；留空为集合根")}, "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			parent, err := a.mcpFolderPath(c, mcpArgString(args, "parent"), false)
			if err != nil {
				return "", err
			}
			rel, err := createFolder(c, parent, mcpArgString(args, "name"))
			if err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(folderResult(c, rel))
		}),
		write("rename_folder", "重命名分组（path 接受分组 uid、路径或名称）。返回 {path, uid, name, parent}", "write", mcpSchema(map[string]any{"collection": collection, "path": mcpProp("string", "分组 uid / 路径 / 名称"), "name": mcpProp("string", "新名称")}, "path", "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			f, err := a.mcpFolder(c, mcpArgString(args, "path"))
			if err != nil {
				return "", err
			}
			rel, err := renameFolder(c, f, mcpArgString(args, "name"))
			if err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(folderResult(c, rel))
		}),
		write("delete_folder", "把分组移入回收站（path 接受分组 uid、路径或名称）。非空分组默认只删本地（不传播到服务器）；delete_remote=true 时把子树里接口/文档/子分组一起加入待删。返回 {trashed, path, propagated}", "write", mcpSchema(map[string]any{"collection": collection, "path": mcpProp("string", "分组 uid / 路径 / 名称"), "delete_remote": mcpProp("boolean", "同时删除服务器上的接口/文档/子分组，默认 false 仅删本地")}, "path"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			f, err := a.mcpFolder(c, mcpArgString(args, "path"))
			if err != nil {
				return "", err
			}
			rel, propagated, err := a.deleteFolderForSync(c, f, mcpArgBool(args, "delete_remote"))
			if err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"trashed": rel, "path": rel, "propagated": propagated})
		}),
		write("create_doc", "创建 Markdown 文档。name 必填且不带 .md 扩展名（自动补）；folder 接受分组 uid/路径/名称，不存在时按路径创建；content 为正文。返回 {id, path}", "write", mcpSchema(map[string]any{
			"collection": collection,
			"name":       mcpProp("string", "文档名，不需要扩展名"),
			"folder":     mcpProp("string", "分组路径；留空为集合根"),
			"content":    mcpProp("string", "正文"),
		}, "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			// The store's "文档名不能为空" is a plain error, so the code came out
			// FAILED where the schema declared name as required; say it here.
			if mcpArgString(args, "name") == "" {
				return "", errMissingArg(T("缺少 name"))
			}
			// The folder argument accepts a uid, a path or a name, like every
			// other tool that takes one. Passing it straight to createDoc made
			// a folder named after the uid. A folder that does not exist yet is
			// created, so an unresolvable argument is kept as the path.
			docFolder, err := a.mcpFolderPath(c, mcpArgString(args, "folder"), false)
			if err != nil || docFolder == "" {
				docFolder = strings.Trim(mcpArgString(args, "folder"), "/")
			}
			d, err := createDoc(c, docFolder, mcpArgString(args, "name"))
			if err != nil {
				return "", err
			}
			d.Content = mcpArgString(args, "content")
			if err := saveDoc(c, d); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": d.ID, "path": d.Path})
		}),
		write("update_doc", "用 content 整篇替换文档正文（不是追加）；请先 get_doc 读全文再改。返回 {id, updated}", "write", mcpSchema(map[string]any{"collection": collection, "id": id, "content": mcpProp("string", "正文")}, "id", "content"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			d, err := a.mcpDoc(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			d.Content = mcpArgString(args, "content")
			if err := saveDoc(c, d); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": d.ID, "updated": true})
		}),
		write("save_doc_image", "把 base64 图片写入集合 assets/ 并按内容哈希去重；data 可带 data:image/...;base64, 前缀，仅接受 PNG/JPEG/GIF/WebP，解码后最大 4 MB；append=true 才会在文末追加 Markdown 引用（默认 false 只保存文件）。返回 {id, link, appended}", "write", mcpSchema(map[string]any{
			"collection": collection, "id": id,
			"data":   mcpProp("string", "图片 base64（可带 data:image/png;base64, 前缀）"),
			"alt":    mcpProp("string", "替代文字"),
			"append": mcpProp("boolean", "追加到文末；false 只保存文件"),
		}, "id", "data"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			d, err := a.mcpDoc(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			data, err := decodeImageArg(mcpArgString(args, "data"))
			if err != nil {
				return "", err
			}
			if len(data) > mcpMaxImageBytes {
				return "", errInvalidArg(T("图片过大：最多 %d MB，本次 %d 字节"), mcpMaxImageBytes>>20, len(data))
			}
			link, err := saveDocImage(c, d, data, mcpArgString(args, "alt"))
			if err != nil {
				return "", err
			}
			if mcpArgBool(args, "append") {
				if !strings.HasSuffix(d.Content, "\n") {
					d.Content += "\n"
				}
				d.Content += "\n" + link + "\n"
				if err := saveDoc(c, d); err != nil {
					return "", err
				}
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": d.ID, "link": link, "appended": mcpArgBool(args, "append")})
		}),
		write("delete_doc", "把文档移入回收站并加入待删清单，下次同步会从服务器删除该文档（可先用 list_trash 查看，restore_trash 恢复）。返回 {trashed: 原路径}", "write", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			d, err := a.mcpDoc(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			if err := a.recordPendingDelete(c, "doc", d.ID, d.Name); err != nil {
				return "", err
			}
			if err := deleteDocFile(c, d); err != nil {
				_ = a.dropPendingDelete(c, d.ID)
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"trashed": d.Path})
		}),
		write("set_request_vars", "用 vars 整体替换请求级变量。返回 {count}", "write", mcpSchema(map[string]any{"collection": collection, "id": id, "vars": kvList("变量行；传数组即整体替换")}, "id", "vars"), func(args map[string]any) (string, error) {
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
			r.Vars = mcpKVs(args["vars"])
			if err := saveRequest(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"count": len(r.Vars)})
		}),
		write("send_request", "真实发送请求并记入历史。返回 {id, name, method, url, status, durationMs, passed, failed, failures, body}；body 超过 1 MB 会截断并置 truncated=true；SSE/WS 最多收 50 个事件或等 10 秒；需写开关开启", "send", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
			// 发请求会打到外部、还会写历史：写入关闭时必须同样被挡住，
			// 否则关掉「集合写入」的 MCP 依旧能 POST 到任意地址。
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
			summary, res := a.mcpSend(c, r)
			// 单发也进历史：Agent 做的事要和手动发送一样留痕。
			if res != nil {
				res.Root, res.RootName = c.Dir, c.Name
				res.ReqID, res.ReqName = r.ID, r.Name
				a.stampHistory(res, T("MCP 客户端"), "MCP", T("发送请求"))
				a.addHistory(res)
			}
			return mcpJSON(summary)
		}),
		write("run_collection", "按集合内顺序依次发送全部请求（可用 folder 只跑某个分组）；批量只记一条历史汇总。返回每个请求的摘要数组（同 send_request）", "send", mcpSchema(map[string]any{"collection": collection, "folder": mcpProp("string", "只跑分组")}), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			folder, err := a.mcpFolderPath(c, mcpArgString(args, "folder"), false)
			if err != nil {
				return "", err
			}
			started := time.Now()
			out := make([]map[string]any, 0)
			var ran []*result
			for _, r := range allRequests(c) {
				if folder != "" && strings.Trim(r.Folder, "/") != folder {
					continue
				}
				summary, res := a.mcpSend(c, r)
				out = append(out, summary)
				if res != nil {
					res.ReqName = r.Name
					ran = append(ran, res)
				}
			}
			// 批量只记一条汇总：50 个请求不该把历史冲成 50 行。
			if len(ran) > 0 {
				agg := batchResult(ran, T("MCP 客户端"), "MCP", started, time.Since(started))
				agg.Root, agg.RootName = c.Dir, c.Name
				a.addHistory(agg)
			}
			return mcpJSON(out)
		}),
		read("export_markdown", "导出整个集合的 Markdown（纯文本，非 JSON）", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return exportMarkdownCollection(c), nil
		}),
		read("get_audit", "读取 MCP 审计记录（新→旧）。limit 省略或 ≤0 返回全部；MCP 服务未启动时返回 CONFLICT", "read", mcpSchema(map[string]any{"limit": mcpProp("number", "条数；省略或 ≤0 返回全部")}), func(args map[string]any) (string, error) {
			if srv == nil {
				return "", errConflict("%s", T("MCP 服务未启动"))
			}
			return mcpJSON(srv.Audit.Recent(mcpArgInt(args, "limit")))
		}),
	}
	// The environment, mock-route and trash tools live in mcp_tools_extra.go so
	// this file stays under the 900-line cap.
	tools = append(tools, a.mcpExtraTools(collection, id, kvList, read, write)...)
	tools = mcpApplyMeta(tools)
	sort.SliceStable(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	return tools
}
