package app

// MCP 的发送类工具实现：单发、批量流式，以及两个只在这里用的小工具函数。
// 单独成文件是因为 mcp_tools.go 已经到了 900 行的约定上限（scripts/static.sh）。

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"api-doc-mygo/internal/redact"
)

// mcpDefaultBodyChars is how much of a response body MCP returns by default.
// 1 MB of JSON is 250k-800k tokens, which alone overflows a model's context;
// callers that really need more pass maxBodyChars explicitly.
const mcpDefaultBodyChars = 16384

func (a *app) mcpSend(c *collection, r *Request) (map[string]any, *result) {
	return a.mcpSendLimit(c, r, mcpDefaultBodyChars)
}

func (a *app) mcpSendLimit(c *collection, r *Request, maxBody int) (map[string]any, *result) {
	if maxBody <= 0 {
		maxBody = mcpDefaultBodyChars
	}
	if maxBody > 1<<20 {
		maxBody = 1 << 20
	}
	if r.Kind == "sse" || r.Kind == "websocket" {
		return a.mcpStream(c, r), nil
	}
	if r.Kind == "grpc" {
		res := a.sendGRPC(context.Background(), r.Clone(), a.envForCollection(c), nil, false)
		target := ""
		if r.GRPC != nil {
			target = r.GRPC.Target
		}
		out := map[string]any{
			"id": r.ID, "name": r.Name, "kind": "grpc", "url": target,
			"code": res.Code, "status": res.StatusText, "durationMs": res.Duration.Milliseconds(),
			"body": res.Body, "messages": res.Messages,
		}
		if res.Err != nil {
			out["error"] = redact.Error(res.Err)
		}
		return out, res
	}
	env := a.envForCollection(c)
	clone := r.Clone()
	if clone.TimeoutSec <= 0 {
		clone.TimeoutSec = a.prefs.TimeoutSec
	}
	res := send(context.Background(), clone, env, a.client)
	out := map[string]any{
		"id": r.ID, "name": r.Name, "method": r.Method, "url": res.URL,
		"status": res.Status, "durationMs": res.Duration.Milliseconds(),
		"passed": res.Passed, "failed": res.Failed, "failures": res.Failures,
	}
	if res.Err != nil {
		out["error"] = redact.Error(res.Err)
	}
	if len(res.Body) > maxBody {
		out["body"] = truncateUTF8(res.Body, maxBody)
		out["truncated"] = true
		out["bodyTotalBytes"] = len(res.Body)
	} else {
		out["body"] = res.Body
	}
	return out, res
}

// mcpStream mirrors the UI stream path but caps MCP output at 50 events or
// 10 seconds so a long-lived SSE/WS connection cannot block the tool call.
func (a *app) mcpStream(c *collection, r *Request) map[string]any {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	env := a.envForCollection(c)
	var events []StreamEvent
	truncated := false
	onEvent := func(ev StreamEvent) {
		if len(events) >= 50 {
			truncated = true
			cancel()
			return
		}
		events = append(events, ev)
	}
	var res *result
	if r.Kind == "sse" {
		res = sendSSE(ctx, r.Clone(), env, a.client, onEvent)
	} else {
		res = sendWebSocket(ctx, r.Clone(), env, onEvent)
	}
	if len(events) >= 50 {
		truncated = true
	}
	out := map[string]any{
		"id": r.ID, "name": r.Name, "kind": r.Kind, "url": r.URL,
		"status": res.Status, "code": res.Code, "durationMs": res.Duration.Milliseconds(),
		"events": events, "truncated": truncated,
	}
	if res.Err != nil && ctx.Err() == nil {
		out["error"] = redact.Error(res.Err)
	}
	return out
}

// decodeImageArg accepts a bare base64 payload or a data: URL, and rejects an
// empty or malformed one before anything is written to the collection.
func decodeImageArg(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errMissingArg(T("缺少图片数据"))
	}
	if i := strings.Index(raw, ","); strings.HasPrefix(raw, "data:") && i > 0 {
		raw = raw[i+1:]
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, errInvalidArg("%s", fmt.Sprintf(T("图片 base64 解析失败：%w"), err))
	}
	if len(data) == 0 {
		return nil, errInvalidArg("%s", T("图片数据为空"))
	}
	return data, nil
}

// errorText renders an error for JSON output without a nil interface surprise.
func errorText(err error) string {
	if err == nil {
		return ""
	}
	// History entries can be read over MCP: an os error there names the file
	// it failed on, so the text is reduced before it is handed out.
	return redact.Error(err)
}

// truncateUTF8 cuts s to at most n bytes without splitting a character. A byte
// slice through a multi-byte rune produces invalid UTF-8, and the JSON encoder
// would then emit U+FFFD for the broken tail.
func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
