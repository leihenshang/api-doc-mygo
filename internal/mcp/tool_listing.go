package mcp

// tools/list 的条目构造：名字、描述、参数 schema，加上可选的 title 与
// MCP 标准注解。单独成文件，mcp.go 才不越过 900 行上限。

// mcpResultContract is the sentence prepended to every tool description: it
// tells an agent that results are JSON and where the machine-readable error
// code lives, without repeating that on all 41 tools.
const mcpResultContract = "JSON 输出；失败见 structuredContent.code。"

// toolListing turns the registry into the JSON objects tools/list returns.
func toolListing(tools []Tool) []map[string]any {
	list := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		desc := t.Description
		if t.Name != "export_markdown" {
			desc = mcpResultContract + " " + desc
		}
		m := map[string]any{"name": t.Name, "description": desc, "inputSchema": t.InputSchema}
		if t.Title != "" {
			m["title"] = t.Title
		}
		// Only tools that state a hint carry annotations; an empty object
		// would claim all hints are false, which is not the same as "not
		// stated".
		ann := map[string]any{}
		if t.ReadOnly {
			ann["readOnlyHint"] = true
		}
		if t.Destructive {
			ann["destructiveHint"] = true
		}
		if t.Idempotent {
			ann["idempotentHint"] = true
		}
		if len(ann) > 0 {
			if _, ok := ann["readOnlyHint"]; !ok {
				ann["readOnlyHint"] = false
			}
			m["annotations"] = ann
		}
		list = append(list, m)
	}
	return list
}
