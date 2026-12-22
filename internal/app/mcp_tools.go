package app

import (
	"sort"
	"strings"
	"time"

	"api-doc-mygo/internal/mcp"
)

// mcpToolCount is the number of registered tools, used in the panel's text. A
// test compares it with len(mcpTools(...)), so adding a tool without bumping
// this fails the build instead of showing a stale count.
const mcpToolCount = 43

func (a *app) mcpTools(srv *mcp.Server) []mcp.Tool {
	collection := mcpProp("string", T("集合名称或目录；留空为当前集合"))
	id := mcpProp("string", T("请求/文档 id、路径或名称"))
	read := func(name, desc, group string, schema map[string]any, fn func(map[string]any) (string, error)) mcp.Tool {
		return mcp.Tool{Name: name, Description: desc, Group: group, InputSchema: schema, Handler: fn}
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
		"id":         id,
		"name":       mcpProp("string", "名称"),
		"method":     mcpProp("string", "HTTP 方法"),
		"url":        mcpProp("string", "URL"),
		"summary":    mcpProp("string", "概述"),
		"folder":     mcpProp("string", "分组"),
		"bodyType":   mcpProp("string", "none/json/text/form/raw/multipart"),
		"bodyRaw":    mcpProp("string", "原始请求体"),
		"docs":       mcpProp("string", "请求文档"),
		"authType":   mcpProp("string", "鉴权：none/bearer/basic/apikey/inherit"),
		"authToken":  mcpProp("string", "Bearer Token"),
		"headers":    kvList("请求头；传数组即整体替换"),
		"params":     kvList("查询参数；传数组即整体替换"),
		"bodyForm":   kvList("表单字段；传数组即整体替换"),
		"vars":       kvList("请求变量；传数组即整体替换"),
		"fields":     fieldList,
		"assertions": map[string]any{"type": "array", "description": "断言表；传数组即整体替换", "items": mcpSchema(map[string]any{
			"name": mcpProp("string", "断言名；留空用表达式"),
			"expr": mcpProp("string", "断言表达式，如 res.status == 200"),
		}, "expr")},
		"response":   map[string]any{"type": "object", "description": "响应文档（UI「响应字段」）", "properties": respProps},
		"timeoutSec": mcpProp("number", "超时秒数"),
	}

	reqSchema := mcpSchema(reqProps, "name")
	// 更新用的 schema 必须把可改字段全列出来：只暴露 id/collection 时，
	// 客户端静态校验会拒掉 headers，而服务端其实接受（声明与实现不一致）。
	reqUpdateSchema := mcpSchema(reqProps, "id")
	// upsert 与批量导入用同一组字段，只是把 id 换成 url + dryRun：
	// 「目录 + 方法 + URL」才是接口的身份，id 是文件路径的副产品。
	upsertProps := make(map[string]any, len(reqProps)+1)
	for k, v := range reqProps {
		upsertProps[k] = v
	}
	upsertProps["dryRun"] = mcpProp("boolean", "只校验不写入，返回将要执行的动作")

	tools := []mcp.Tool{
		read("list_collections", "列出当前工作区中已授权的集合；writable 表示此刻能否写入", "read", mcpSchema(map[string]any{}), func(map[string]any) (string, error) {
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
		read("get_collection", "读取集合概况", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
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
		read("get_folder", "读取分组概况（uid 或集合内路径）", "read", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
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
		read("get_request", "读取请求（compact=true 只回结构与元数据，省略正文）", "read", mcpSchema(map[string]any{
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
		read("search_requests", "按名称/URL 搜索请求", "read", mcpSchema(map[string]any{"collection": collection, "query": mcpProp("string", "搜索词")}, "query"), func(args map[string]any) (string, error) {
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
		read("list_docs", "列出 Markdown 文档", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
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
		read("get_doc", "读取文档内容（支持分段与标题大纲）", "read", mcpSchema(map[string]any{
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
		read("list_environments", "列出环境", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return mcpJSON(c.EnvOrder)
		}),
		read("get_environment", "读取环境变量", "read", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "环境名")}, "name"), func(args map[string]any) (string, error) {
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
		read("get_globals", "读取集合全局变量", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return mcpJSON(c.Globals)
		}),
		read("list_history", "列出最近请求历史", "read", mcpSchema(map[string]any{"limit": mcpProp("number", "条数")}), func(args map[string]any) (string, error) {
			n := mcpArgInt(args, "limit")
			if n <= 0 || n > len(a.history) {
				n = len(a.history)
			}
			out := make([]map[string]any, 0, n)
			for _, h := range a.history[len(a.history)-n:] {
				out = append(out, map[string]any{
					"method": h.Method, "url": h.URL, "status": h.Status, "at": h.At,
					"actor": h.Actor, "channel": h.Channel, "action": h.Action,
					"digest": h.Digest, "passed": h.Passed, "failed": h.Failed,
					"batch": h.Batch(),
				})
			}
			return mcpJSON(out)
		}),
		read("get_history", "读取一条历史详情", "read", mcpSchema(map[string]any{"index": mcpProp("number", "从 0 开始")}, "index"), func(args map[string]any) (string, error) {
			i := mcpArgInt(args, "index")
			if i < 0 || i >= len(a.history) {
				return "", errNotFound(T("历史条目不存在"))
			}
			h := a.history[i]
			return mcpJSON(map[string]any{
				"method": h.Method, "url": h.URL, "status": h.Status, "body": h.Body, "at": h.At,
				"actor": h.Actor, "channel": h.Channel, "action": h.Action, "digest": h.Digest,
				"passed": h.Passed, "failed": h.Failed, "batch": h.Batch(),
				"error": errorText(h.Err),
			})
		}),
		read("list_cookies", "列出 Cookie Jar", "read", mcpSchema(map[string]any{}), func(map[string]any) (string, error) {
			if a.cookies == nil {
				return "[]", nil
			}
			return mcpJSON(a.cookies.All())
		}),
		read("list_mock_routes", "列出请求上的 Mock 规则", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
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
		read("collection_summary", "集合统计与最近请求", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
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
		write("create_request", "创建请求", "write", reqSchema, func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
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
			applyRequestArgs(r, args)
			if err := writeImportedRequest(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": r.ID, "name": r.Name})
		}),
		write("upsert_request", "按「目录 + 方法 + URL」创建或更新请求；dryRun 只校验", "write",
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
		write("import_requests", "批量 upsert 请求（同 upsert_request，逐条返回动作与错误）", "write",
			mcpSchema(map[string]any{
				"collection": collection,
				"requests": map[string]any{"type": "array", "description": "请求对象数组，字段同 upsert_request",
					"items": upsertProps},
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
		write("update_request", "修改请求字段（只覆盖传入的字段；数组整体替换）", "write", reqUpdateSchema, func(args map[string]any) (string, error) {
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
			applyRequestArgs(r, args)
			if err := saveRequest(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": r.ID, "updated": true})
		}),
		write("delete_request", "把请求移入回收站", "write", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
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
		write("move_request", "移动请求到分组（folder 接受分组 uid、路径或名称）", "write", mcpSchema(map[string]any{"collection": collection, "id": id, "folder": mcpProp("string", "目标分组 uid / 路径 / 名称；留空为集合根")}, "id"), func(args map[string]any) (string, error) {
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
		write("create_folder", "创建分组（parent 接受分组 uid、路径或名称）", "write", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "分组名"), "parent": mcpProp("string", "父分组 uid / 路径 / 名称；留空为集合根")}, "name"), func(args map[string]any) (string, error) {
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
		write("rename_folder", "重命名分组（path 接受分组 uid、路径或名称）", "write", mcpSchema(map[string]any{"collection": collection, "path": mcpProp("string", "分组 uid / 路径 / 名称"), "name": mcpProp("string", "新名称")}, "path", "name"), func(args map[string]any) (string, error) {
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
		write("delete_folder", "把分组移入回收站（path 接受分组 uid、路径或名称；非空分组默认只删本地，delete_remote=true 时连服务器上的子树一起加入待删）", "write", mcpSchema(map[string]any{"collection": collection, "path": mcpProp("string", "分组 uid / 路径 / 名称"), "delete_remote": mcpProp("boolean", "同时删除服务器上的接口/文档/子分组，默认 false 仅删本地")}, "path"), func(args map[string]any) (string, error) {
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
		write("create_doc", "创建 Markdown 文档（name 不带 .md 扩展名，会自动补）", "write", mcpSchema(map[string]any{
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
		write("update_doc", "更新文档正文", "write", mcpSchema(map[string]any{"collection": collection, "id": id, "content": mcpProp("string", "正文")}, "id", "content"), func(args map[string]any) (string, error) {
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
		write("save_doc_image", "把 base64 图片写入 assets/ 并插入 Markdown 引用", "write", mcpSchema(map[string]any{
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
		write("delete_doc", "把文档移入回收站", "write", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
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
		write("set_request_vars", "替换请求变量", "write", mcpSchema(map[string]any{"collection": collection, "id": id, "vars": kvList("变量行；传数组即整体替换")}, "id", "vars"), func(args map[string]any) (string, error) {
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
		write("create_environment", "创建环境", "write", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "环境名"), "vars": kvList("变量行；传数组即整体替换")}, "name"), func(args map[string]any) (string, error) {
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
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"name": env.Name})
		}),
		write("update_environment", "更新环境变量", "write", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "环境名"), "vars": kvList("变量行；传数组即整体替换")}, "name", "vars"), func(args map[string]any) (string, error) {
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
			env.Vars = mcpKVs(args["vars"])
			if err := saveEnvironment(c, env); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"name": env.Name, "count": len(env.Vars)})
		}),
		write("delete_environment", "删除环境", "write", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "环境名")}, "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			if err := a.deleteEnvironmentForSync(c, mcpArgString(args, "name")); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"deleted": true})
		}),
		write("set_globals", "写入集合全局变量", "write", mcpSchema(map[string]any{"collection": collection, "vars": kvList("变量行；传数组即整体替换")}, "vars"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			// Through the store, not a hand-built EnvFile: SaveGlobals keeps each
			// row's secret flag and uid, and the collection cache is invalidated
			// on the same path every other writer uses. Building the file here
			// dropped the secret flag (values came back in plain text) and left
			// a stale snapshot in memory.
			vars := mcpKVs(args["vars"])
			if err := saveGlobals(c, vars); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"count": len(vars)})
		}),
		write("set_mock_route", "设置请求的 Mock 响应", "write", mcpSchema(map[string]any{"collection": collection, "id": id, "status": mcpProp("number", "状态码"), "body": mcpProp("string", "响应体"), "delayMs": mcpProp("number", "延迟毫秒")}, "id"), func(args map[string]any) (string, error) {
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
			r.Mock = &mockRule{Status: status, Body: mcpArgString(args, "body"), DelayMs: mcpArgInt(args, "delayMs")}
			if err := saveRequest(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": r.ID, "status": status})
		}),
		write("delete_mock_route", "移除请求的 Mock 响应", "write", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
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
			r.Mock = nil
			if err := saveRequest(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": r.ID, "deleted": true})
		}),
		read("list_trash", "列出回收站", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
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
		write("restore_trash", "恢复回收站条目", "write", mcpSchema(map[string]any{"collection": collection, "entry": mcpProp("string", "回收站条目")}, "entry"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			if err := restoreTrashEntry(c, mcpArgString(args, "entry")); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"restored": true})
		}),
		write("empty_trash", "清空回收站", "write", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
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
		write("send_request", "发送单个请求并返回响应摘要", "send", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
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
		write("run_collection", "顺序执行集合请求", "send", mcpSchema(map[string]any{"collection": collection, "folder": mcpProp("string", "只跑分组")}), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			folder := strings.Trim(mcpArgString(args, "folder"), "/")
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
		read("export_markdown", "导出集合 Markdown", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return exportMarkdownCollection(c), nil
		}),
		read("get_audit", "读取 MCP 审计记录", "read", mcpSchema(map[string]any{"limit": mcpProp("number", "条数")}), func(args map[string]any) (string, error) {
			return mcpJSON(srv.Audit.Recent(mcpArgInt(args, "limit")))
		}),
	}
	sort.SliceStable(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	return tools
}
