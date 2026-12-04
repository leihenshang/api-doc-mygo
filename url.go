package main

import "strings"

// formatURL normalises a request URL: it trims the ends, collapses whitespace
// (and percent-encodes what is left inside the URL), and adds http:// when the
// text has no scheme at all. {{variables}} are carried through untouched: a
// variable may hold the scheme itself.
//
// changed reports whether anything was rewritten, so the caller can say so
// instead of pushing an identical snapshot onto the undo stack.
func formatURL(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return raw, false
	}
	var b strings.Builder
	pendingSpace := false
	for _, r := range trimmed {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			// A space inside a URL is never meaningful: it must be encoded in a
			// path, and one in the host is a typo. Runs of them become one %20.
			pendingSpace = true
			continue
		}
		if pendingSpace && b.Len() > 0 {
			b.WriteString("%20")
		}
		pendingSpace = false
		b.WriteRune(r)
	}
	out := b.String()
	if !hasURLScheme(out) {
		out = "http://" + out
	}
	return out, out != raw
}

// hasURLScheme reports whether u names its own scheme, as "https://" does, or
// begins with a {{variable}} that stands for one. "localhost:8080/x" has a
// colon but no scheme, and must get the default.
func hasURLScheme(u string) bool {
	if strings.HasPrefix(u, "{{") {
		return true
	}
	i := strings.Index(u, "://")
	if i <= 0 {
		return false
	}
	for _, r := range u[:i] {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '+', r == '-', r == '.':
		default:
			return false
		}
	}
	return true
}
