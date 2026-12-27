package app

// MCP 的发送类工具：单发与整集合批量执行，两者都经 a.addHistory 留痕。

import (
	"strings"
	"time"

	"api-doc-mygo/internal/mcp"
)

func (a *app) mcpSendTools(deps mcpToolDeps) []mcp.Tool {
	return []mcp.Tool{
		deps.write("send_request", "真实发送请求并记入历史。返回 {id, name, method, url, status, durationMs, passed, failed, failures, body}；body 超过 1 MB 会截断并置 truncated=true；SSE/WS 最多收 50 个事件或等 10 秒；需写开关开启", "send", mcpSchema(map[string]any{"collection": deps.collection, "id": deps.id}, "id"), func(args map[string]any) (string, error) {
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
		deps.write("run_collection", "按集合内顺序依次发送全部请求（可用 folder 只跑某个分组）；批量只记一条历史汇总。返回每个请求的摘要数组（同 send_request）", "send", mcpSchema(map[string]any{"collection": deps.collection, "folder": mcpProp("string", "只跑分组")}), func(args map[string]any) (string, error) {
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
	}
}
