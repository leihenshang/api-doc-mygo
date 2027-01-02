package mcp

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"

	"api-doc-mygo/internal/redact"
)

// sensitiveHeaderNames are the header names whose value is a credential. A
// header row is {name, value}, so the key-based check above never fires on it;
// the row's own name decides.
var sensitiveHeaderNames = map[string]bool{
	"authorization":       true,
	"proxy-authorization": true,
	"x-api-key":           true,
	"api-key":             true,
	"apikey":              true,
	"x-auth-token":        true,
	"x-access-token":      true,
	"cookie":              true,
	"set-cookie":          true,
}

// sensitiveWords are the fragments that make a key name a credential. A key or
// a header/var row whose name holds one of them is redacted: a custom header
// like X-Custom-Auth or a var row like dbPassword carries a secret without
// being named exactly after one.
var sensitiveWords = []string{
	"token", "password", "passwd", "pwd", "secret", "authorization",
	"apikey", "api_key", "credential", "cookie", "session", "auth",
}

// SensitiveName reports whether a key or row name names a credential. The sync
// diagnostics scrubber shares this list with the audit log so the two cannot
// drift apart.
func SensitiveName(name string) bool { return sensitiveName(name) }

func sensitiveName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	if sensitiveHeaderNames[lower] {
		return true
	}
	for _, w := range sensitiveWords {
		if strings.Contains(lower, w) {
			return true
		}
	}
	// A bare "key" suffix (accessKey, privateKey, x-key) is a credential too;
	// the word "key" alone would redact keys such as keyboard.
	return strings.HasSuffix(lower, "key") || strings.HasSuffix(lower, "_key") || strings.HasSuffix(lower, "-key")
}

// redactJSONString redacts a string that embeds a JSON object or array, such as
// bodyRaw: {"password":"…"}. It returns ok=false when the string is not JSON
// or when nothing inside it was redacted, so the original text and its
// formatting survive otherwise.
func redactJSONString(s string) (string, bool) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') {
		return "", false
	}
	var v any
	if err := json.Unmarshal([]byte(trimmed), &v); err != nil {
		return "", false
	}
	red := redactValue(v)
	if reflect.DeepEqual(red, v) {
		return "", false
	}
	b, err := json.Marshal(red)
	if err != nil {
		return "", false
	}
	return string(b), true
}

func redactMap(in map[string]any) map[string]any {
	return redactMapCtx(in, false)
}

// redactMapCtx redacts a map. rowRedacts is carried in from an enclosing
// credential row, so a nested `value` under {name: "dbPassword"} is covered by
// the row's name instead of the inner map having to name it again.
func redactMapCtx(in map[string]any, rowRedacts bool) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	// A {name: "Authorization", value: "Bearer …"} or {name: "dbPassword",
	// value: "…"} row carries its credential in `value`, which is not a
	// sensitive key name on its own.
	if raw, ok := in["name"]; ok {
		if h, ok := raw.(string); ok && sensitiveName(h) {
			rowRedacts = true
		}
	}
	if raw, ok := in["secret"]; ok {
		if b, ok := raw.(bool); ok && b {
			rowRedacts = true
		}
	}
	for k, v := range in {
		lower := strings.ToLower(k)
		if sensitiveName(lower) {
			out[k] = "[REDACTED]"
			continue
		}
		if rowRedacts && lower == "value" {
			out[k] = "[REDACTED]"
			continue
		}
		// A caller may pass an absolute directory as an argument; the audit
		// file is exported and read outside the app, so keep only the name.
		if s, ok := v.(string); ok && looksLikeAbsPath(s) {
			out[k] = redact.Path(s)
			continue
		}
		// Large payloads (document content, bodyRaw, base64 image data) bloat
		// the audit file and flood get_audit: keep a short preview and the
		// original byte count instead of the whole value.
		if s, ok := v.(string); ok && len(s) > auditArgPreviewBytes {
			if lower == "data" {
				out[k] = fmt.Sprintf("[base64, %d bytes]", len(s))
			} else {
				out[k] = truncateBytesUTF8(s, auditArgPreviewBytes) + fmt.Sprintf("… [%d bytes]", len(s))
			}
			continue
		}
		out[k] = redactValueCtx(v, rowRedacts)
	}
	return out
}

// looksLikeAbsPath reports whether a string argument is an absolute path, which
// the audit record reduces to its last element rather than storing whole.
// truncateBytesUTF8 cuts s to at most n bytes without splitting a rune.
func truncateBytesUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

func looksLikeAbsPath(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, `\\`) {
		return true
	}
	return len(s) > 2 && s[1] == ':' && (s[2] == '\\' || s[2] == '/')
}

func redactValue(v any) any {
	return redactValueCtx(v, false)
}

func redactValueCtx(v any, rowRedacts bool) any {
	switch x := v.(type) {
	case string:
		// A string that embeds JSON (bodyRaw) can carry a credential named by
		// its own keys; parse and redact it so the audit file keeps the shape
		// without the secret. Otherwise only paths are rewritten.
		if s, ok := redactJSONString(x); ok {
			return s
		}
		return redact.Message(x)
	case map[string]any:
		return redactMapCtx(x, rowRedacts)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = redactValueCtx(item, rowRedacts)
		}
		return out
	default:
		return v
	}
}
