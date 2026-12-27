package app

// MCP 的历史类工具：请求历史、Cookie Jar 与审计记录。

import (
	"net/http"

	"api-doc-mygo/internal/mcp"
)

func (a *app) mcpHistoryTools(deps mcpToolDeps) []mcp.Tool {
	return []mcp.Tool{
		deps.read("list_history", "列出最近的请求历史（只含已授权集合，旧→新）。limit 省略或 ≤0 返回全部；返回 [{method, url, status, at, actor, channel, action, digest, passed, failed, batch}]", "read", mcpSchema(map[string]any{"limit": mcpProp("number", "条数；省略或 ≤0 返回全部")}), func(args map[string]any) (string, error) {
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
		deps.read("get_history", "读取一条历史详情（只含已授权集合，body 为明文响应）。index 是完整历史（旧→新）的下标，不是 list_history 结果里的下标", "read", mcpSchema(map[string]any{"index": mcpProp("number", "从 0 开始")}, "index"), func(args map[string]any) (string, error) {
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
		deps.read("list_cookies", "列出 Cookie Jar（只含已授权集合域名下的 Cookie；value 为明文）。返回 http.Cookie 数组（字段名首字母大写：Name/Value/Domain/Path/…）", "read", mcpSchema(map[string]any{}), func(map[string]any) (string, error) {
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
		deps.read("get_audit", "读取 MCP 审计记录（新→旧）。limit 省略或 ≤0 返回全部；MCP 服务未启动时返回 CONFLICT", "read", mcpSchema(map[string]any{"limit": mcpProp("number", "条数；省略或 ≤0 返回全部")}), func(args map[string]any) (string, error) {
			if deps.srv == nil {
				return "", errConflict("%s", T("MCP 服务未启动"))
			}
			return mcpJSON(deps.srv.Audit.Recent(mcpArgInt(args, "limit")))
		}),
	}
}
