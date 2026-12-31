package app

// MCP 的发送类工具：单发与整集合批量执行，两者都经 a.addHistory 留痕。

import (
	"strings"
	"time"

	"api-doc-mygo/internal/mcp"
)

func (a *app) mcpSendTools(deps mcpToolDeps) []mcp.Tool {
	return []mcp.Tool{
		deps.write("send_request", "真实发送请求并记入历史。返回 {id, name, method, url, status, durationMs, passed, failed, failures, body}；body 默认最多返回 16384 字符（可用 maxBodyChars 调大，上限 1 MB），超出截断并置 truncated=true 与 bodyTotalBytes；SSE/WS 最多收 50 个事件或等 10 秒；需写开关开启", "send", mcpSchema(map[string]any{"collection": deps.collection, "id": deps.id, "maxBodyChars": mcpProp("number", "响应体最多返回的字符数，默认 16384，上限 1 MB")}, "id"), func(args map[string]any) (string, error) {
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
			if err := requireWritableRequest(r); err != nil {
				return "", err
			}
			summary, res := a.mcpSendLimit(c, r, mcpArgInt(args, "maxBodyChars"))
			// 单发也进历史：Agent 做的事要和手动发送一样留痕。
			if res != nil {
				res.Root, res.RootName = c.Dir, c.Name
				res.ReqID, res.ReqName = r.ID, r.Name
				a.stampHistory(res, T("MCP 客户端"), "MCP", T("发送请求"))
				a.addHistory(res)
			}
			return mcpJSON(summary)
		}),
		deps.write("run_collection", "按集合内顺序依次发送全部请求（可用 folder 只跑某个分组，含子分组）；批量只记一条历史汇总。默认只回摘要（不含响应体），includeBody=true 时才带响应体（每条最多 2048 字符）。返回每个请求的摘要数组", "send", mcpSchema(map[string]any{"collection": deps.collection, "folder": mcpProp("string", "只跑分组"), "includeBody": mcpProp("boolean", "是否在每项里带上响应体，默认 false 只回摘要")}), func(args map[string]any) (string, error) {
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
			includeBody := mcpArgBool(args, "includeBody")
			bodyLimit := 2048
			if includeBody {
				bodyLimit = 2048
			} else {
				bodyLimit = 0
			}
			for _, r := range allRequests(c) {
				if folder != "" && strings.Trim(r.Folder, "/") != folder {
					continue
				}
				summary, res := a.mcpSendLimit(c, r, bodyLimit)
				if !includeBody {
					delete(summary, "body")
				}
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
	}
}
