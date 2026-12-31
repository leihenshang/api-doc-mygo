package app

import (
	"sort"

	"api-doc-mygo/internal/mcp"
	"api-doc-mygo/internal/model"
)

// mcpToolCount is the number of registered tools, used in the panel's text. A
// test compares it with len(mcpTools(...)), so adding a tool without bumping
// this fails the build instead of showing a stale count.
//
// Keep this in step with 01-任务清单 / MCP 文档 when a tool is added: the
// panel's header quotes this number while the server is stopped.
const mcpToolCount = 49

// mcpMaxImageBytes caps a pasted image. The HTTP and stdio layers cap a whole
// request (4 MB / 16 MB), which a large base64 payload can still fill on its
// own; the tool says so before writing anything.
const mcpMaxImageBytes = 4 << 20

// mcpToolRegistrar is the shape of the read/write helper closures inside
// mcpTools: a tool without side effects, and one behind the write wrapper.
type mcpToolRegistrar func(name, desc, group string, schema map[string]any, fn func(map[string]any) (string, error)) mcp.Tool

// mcpToolDeps 是各工具组共用的参数片段与注册闭包。工具按域放在
// mcp_tools_*.go 里，每组收这一份，schema 片段因此仍只在 mcpTools 定义一次。
type mcpToolDeps struct {
	srv *mcp.Server // 只有 get_audit 用，可能为 nil

	collection map[string]any
	id         map[string]any
	folderID   map[string]any
	reqID      map[string]any
	kvList     func(string) map[string]any

	reqCreateSchema  map[string]any
	reqUpdateSchema  map[string]any
	upsertProps      map[string]any
	importItemSchema map[string]any

	read  mcpToolRegistrar
	write mcpToolRegistrar
}

func (a *app) mcpTools(srv *mcp.Server) []mcp.Tool {
	collection := mcpProp("string", T("集合名称、目录名或 uid；留空为当前集合"))
	id := mcpProp("string", T("请求或文档的 id、uid、集合内路径或名称"))
	folderID := mcpProp("string", T("分组 uid、集合内路径或名称"))
	reqID := mcpProp("string", T("请求的 id、uid、集合内路径或名称；同名多请求时须用 id"))
	read := func(name, desc, group string, schema map[string]any, fn func(map[string]any) (string, error)) mcp.Tool {
		return mcp.Tool{Name: name, Description: desc, Group: group, InputSchema: strictSchema(schema), Handler: fn, ReadOnly: true}
	}
	write := func(name, desc, group string, schema map[string]any, fn func(map[string]any) (string, error)) mcp.Tool {
		return mcp.Tool{Name: name, Description: desc, Group: group, Write: true, InputSchema: strictSchema(schema),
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
		"method":     mcpEnumProp("HTTP 方法，默认 GET", model.Methods...),
		"url":        mcpProp("string", "请求 URL；查询串可直接写在 URL 里，也可放 params"),
		"summary":    mcpProp("string", "一句话概述"),
		"folder":     mcpProp("string", "目标分组 uid、路径或名称；不存在时按路径创建；留空为集合根"),
		"bodyType":   mcpEnumProp("请求体类型，默认 none", model.BodyTypes...),
		"bodyRaw":    mcpProp("string", "原始请求体（json/text/raw 类型用）"),
		"docs":       mcpProp("string", "请求文档正文，Markdown"),
		"authType":   mcpEnumProp("鉴权方式，默认 none；basic/apikey 请在界面配置（MCP 只写入 bearer token）", model.MCPAuthTypes...),
		"authToken":  mcpProp("string", "Bearer Token；authType=bearer 时使用"),
		"headers":    kvList("请求头；传数组即整体替换"),
		"params":     kvList("查询参数；传数组即整体替换，并同步进 url"),
		"bodyForm":   kvList("表单字段；传数组即整体替换"),
		"vars":       kvList("请求级变量；传数组即整体替换"),
		"fields":     fieldList,
		"assertions": map[string]any{"type": "array", "description": "断言表；传数组即整体替换", "items": mcpSchema(map[string]any{
			"name": mcpProp("string", "断言名；留空用表达式"),
			"expr": mcpProp("string", "断言表达式，如 response.status === 200；也支持 response.json.data.id == 1、response.body contains \"ok\" 和基于 response 的 JS 表达式"),
		}, "expr")},
		"response":   map[string]any{"type": "object", "description": "响应文档（UI「响应字段」）：status/contentType/type/sample/headers/fields", "properties": respProps},
		"timeoutSec": mcpProp("number", "单请求超时秒数；留空用全局默认"),
		"scriptPre":  mcpProp("string", "请求前脚本（JavaScript，可用 bru.setVar/getVar）"),
		"scriptPost": mcpProp("string", "响应后脚本（JavaScript，可用 response 与 bru.setVar）"),
		"extract": map[string]any{"type": "array", "description": "响应提取规则表；传数组即整体替换", "items": mcpSchema(map[string]any{
			"name":   mcpProp("string", "变量名，不能为空"),
			"json":   mcpProp("string", "JSON 路径，如 data.token"),
			"header": mcpProp("string", "响应头名"),
			"status": mcpProp("boolean", "是否提取状态码"),
		}, "name")},
	}

	// create 与 update 的 id 用途不同：update 用 id 指定目标，create/upsert 没有可寻址的 id。
	updateProps := make(map[string]any, len(reqProps)+1)
	for k, v := range reqProps {
		updateProps[k] = v
	}
	updateProps["id"] = reqID
	reqCreateSchema := mcpSchema(reqProps, "name")
	reqUpdateSchema := mcpSchema(updateProps, "id")
	// upsert 与批量导入用同一组字段，去掉 id，加 dryRun：
	// 「目录 + 方法 + URL」才是接口的身份，id 是文件路径的副产品。
	// collection 保留：upsert_request 的 handler 会读取它，多集合打开时模型
	// 需要能指定目标集合（批量条目里不声明 collection，由顶层参数指定）。
	upsertProps := make(map[string]any, len(reqProps)+1)
	for k, v := range reqProps {
		upsertProps[k] = v
	}
	upsertProps["dryRun"] = mcpProp("boolean", "只校验不写入，返回将要执行的动作（created/updated/unchanged）")
	importItemProps := make(map[string]any, len(upsertProps))
	for k, v := range upsertProps {
		if k == "dryRun" || k == "collection" {
			continue
		}
		importItemProps[k] = v
	}
	importItemSchema := mcpSchema(importItemProps, "url")

	deps := mcpToolDeps{
		srv:              srv,
		collection:       collection,
		id:               id,
		folderID:         folderID,
		reqID:            reqID,
		kvList:           kvList,
		reqCreateSchema:  reqCreateSchema,
		reqUpdateSchema:  reqUpdateSchema,
		upsertProps:      upsertProps,
		importItemSchema: importItemSchema,
		read:             read,
		write:            write,
	}
	// 每个工具域一个文件；输出顺序由末尾按 Name 排序决定，与分组顺序无关。
	tools := a.mcpReadTools(deps)
	tools = append(tools, a.mcpRequestTools(deps)...)
	tools = append(tools, a.mcpFolderTools(deps)...)
	tools = append(tools, a.mcpSendTools(deps)...)
	tools = append(tools, a.mcpDocTools(deps)...)
	tools = append(tools, a.mcpDocToolsBatch(deps)...)
	tools = append(tools, a.mcpHistoryTools(deps)...)
	// The environment, mock-route and trash tools live in mcp_tools_extra.go so
	// this file stays under the 900-line cap.
	tools = append(tools, a.mcpExtraTools(collection, id, kvList, read, write)...)
	tools = mcpApplyMeta(tools)
	sort.SliceStable(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	return tools
}
