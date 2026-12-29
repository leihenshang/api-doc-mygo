package app

// MCP 工具的元数据：MCP 标准注解（readOnlyHint/destructiveHint/idempotentHint）
// 与中文/英文标题。集中在一张表里，工具注册处不再每行挂一个 mcp.Tool 字面量；
// 没登记的工具默认按分组推断（read 只读、write 非破坏且幂等、send 不幂等）。

import "api-doc-mygo/internal/mcp"

// mcpToolMeta is one tool's MCP annotations and display title.
type mcpToolMeta struct {
	title       string
	destructive bool
	idempotent  bool
}

// mcpToolMetaTable is keyed by tool name. A write tool is idempotent when
// repeating the call produces the same state (create/upsert/update/set), and
// destructive when it deletes or replaces data that cannot be reconstructed
// from the arguments alone.
var mcpToolMetaTable = map[string]mcpToolMeta{
	"create_request":     {title: "创建请求", idempotent: false},
	"upsert_request":     {title: "按 URL 创建或更新请求", idempotent: true},
	"import_requests":    {title: "批量创建或更新请求", idempotent: true},
	"update_request":     {title: "修改请求", idempotent: true},
	"delete_request":     {title: "删除请求", destructive: true},
	"move_request":       {title: "移动请求", idempotent: true},
	"create_folder":      {title: "创建分组"},
	"rename_folder":      {title: "重命名分组", idempotent: true},
	"delete_folder":      {title: "删除分组", destructive: true},
	"create_doc":         {title: "创建文档"},
	"update_doc":         {title: "更新文档正文", idempotent: true},
	"save_doc_image":     {title: "保存文档图片", idempotent: true},
	"delete_doc":         {title: "删除文档", destructive: true},
	"move_doc":           {title: "移动文档", idempotent: true},
	"upsert_doc":         {title: "按目录和名称创建或更新文档", idempotent: true},
	"import_docs":        {title: "批量导入文档", idempotent: true},
	"preview_doc_import": {title: "预览文档导入"},
	"check_doc_links":    {title: "检查文档链接"},
	"list_doc_batches":   {title: "列出文档导入批次"},
	"restore_doc_batch":  {title: "按批次恢复文档", destructive: true},
	"set_request_vars":   {title: "替换请求变量", idempotent: true},
	"send_request":       {title: "发送请求"},
	"run_collection":     {title: "执行集合"},
	"create_environment": {title: "创建环境"},
	"update_environment": {title: "更新环境变量", idempotent: true},
	"delete_environment": {title: "删除环境", destructive: true},
	"set_mock_route":     {title: "设置 Mock 规则", idempotent: true},
	"delete_mock_route":  {title: "移除 Mock 规则", destructive: true},
	"restore_trash":      {title: "恢复回收站条目", idempotent: true},
	"empty_trash":        {title: "清空回收站", destructive: true},
}

// mcpApplyMeta fills annotations and titles on every registered tool. Read
// tools are readOnlyHint=true by the registrar; write/send tools get their hint
// from the table, and a tool with no entry is non-destructive but not claimed
// idempotent.
func mcpApplyMeta(tools []mcp.Tool) []mcp.Tool {
	for i := range tools {
		t := &tools[i]
		meta, ok := mcpToolMetaTable[t.Name]
		if t.ReadOnly {
			// 只读工具不需要破坏/幂等提示：readOnlyHint 已经说明了性质。
			if ok && meta.title != "" {
				t.Title = meta.title
			}
			continue
		}
		t.Destructive = meta.destructive
		t.Idempotent = meta.idempotent
		if ok && meta.title != "" {
			t.Title = meta.title
		}
	}
	return tools
}
