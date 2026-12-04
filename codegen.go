package main

import (
	"errors"
	"fmt"
	"strings"
)

// cURLCommand renders the current draft as a portable curl command. It does
// not resolve environment variables: what the user sees in the draft is what
// gets copied.
func cURLCommand(r *Request) string {
	if r == nil {
		return ""
	}
	method := strings.ToUpper(strings.TrimSpace(r.Method))
	if method == "" {
		method = "GET"
	}
	parts := []string{"curl", "-X", method}
	parts = append(parts, shellQuote(r.URL))
	for _, h := range enabledKVs(r.Headers) {
		parts = append(parts, "-H", shellQuote(h.Name+": "+h.Value))
	}
	if r.BodyType != "none" && strings.TrimSpace(r.BodyRaw) != "" {
		parts = append(parts, "--data-raw", shellQuote(r.BodyRaw))
	}
	return strings.Join(parts, " ")
}

func codeSnippet(r *Request, lang string) string {
	if r == nil {
		return ""
	}
	method := strings.ToUpper(strings.TrimSpace(r.Method))
	if method == "" {
		method = "GET"
	}
	headers := enabledKVs(r.Headers)
	switch lang {
	case "fetch":
		var b strings.Builder
		fmt.Fprintf(&b, "fetch(%q, {\n  method: %q,\n", r.URL, method)
		b.WriteString("  headers: {")
		for i, h := range headers {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "%q: %q", h.Name, h.Value)
		}
		b.WriteString("},\n")
		if r.BodyType != "none" && r.BodyRaw != "" {
			fmt.Fprintf(&b, "  body: %q,\n", r.BodyRaw)
		}
		b.WriteString("}).then(r => r.text())")
		return b.String()
	case "axios":
		var b strings.Builder
		fmt.Fprintf(&b, "axios.request({\n  method: %q,\n  url: %q,\n", method, r.URL)
		b.WriteString("  headers: {")
		for i, h := range headers {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "%q: %q", h.Name, h.Value)
		}
		b.WriteString("},\n")
		if r.BodyType != "none" && r.BodyRaw != "" {
			fmt.Fprintf(&b, "  data: %q,\n", r.BodyRaw)
		}
		b.WriteString("})")
		return b.String()
	case "go":
		var b strings.Builder
		fmt.Fprintf(&b, "req, _ := http.NewRequest(%q, %q, strings.NewReader(%q))\n", method, r.URL, r.BodyRaw)
		for _, h := range headers {
			fmt.Fprintf(&b, "req.Header.Set(%q, %q)\n", h.Name, h.Value)
		}
		b.WriteString("resp, err := http.DefaultClient.Do(req)")
		return b.String()
	case "python":
		var b strings.Builder
		fmt.Fprintf(&b, "import requests\n\nresp = requests.request(%q, %q, headers={", method, r.URL)
		for i, h := range headers {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "%q: %q", h.Name, h.Value)
		}
		b.WriteString("}")
		if r.BodyType != "none" && r.BodyRaw != "" {
			fmt.Fprintf(&b, ", data=%q", r.BodyRaw)
		}
		b.WriteString(")")
		return b.String()
	default:
		return cURLCommand(r)
	}
}

func enabledKVs(rows []KV) []KV {
	out := make([]KV, 0, len(rows))
	for _, row := range rows {
		if row.Enabled && row.Name != "" {
			out = append(out, row)
		}
	}
	return out
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// parseCurlImport handles the common Chrome/Postman shape: -X, -H, -d/--data,
// --data-raw, -u, and a quoted or bare URL. Unknown flags are ignored.
func parseCurlImport(src string) (*Request, error) {
	toks := curlTokens(src)
	if len(toks) == 0 || toks[0] != "curl" {
		return nil, errors.New(T("不是 curl 命令"))
	}
	r := &Request{Method: "GET", BodyType: "none"}
	for i := 1; i < len(toks); i++ {
		switch toks[i] {
		case "-X", "--request":
			if i+1 < len(toks) {
				i++
				r.Method = strings.ToUpper(toks[i])
			}
		case "-H", "--header":
			if i+1 < len(toks) {
				i++
				k, v, ok := strings.Cut(toks[i], ":")
				if ok {
					r.Headers = append(r.Headers, KV{Name: strings.TrimSpace(k), Value: strings.TrimSpace(v), Enabled: true})
				}
			}
		case "-d", "--data", "--data-raw", "--data-binary":
			if i+1 < len(toks) {
				i++
				r.BodyRaw = toks[i]
				r.BodyType = "raw"
				if strings.HasPrefix(strings.TrimSpace(r.BodyRaw), "{") {
					r.BodyType = "json"
				}
			}
		case "-u", "--user":
			if i+1 < len(toks) {
				i++
				user, pass, _ := strings.Cut(toks[i], ":")
				r.AuthType, r.AuthUser, r.AuthPass = "basic", user, pass
			}
		default:
			if r.URL == "" && !strings.HasPrefix(toks[i], "-") {
				r.URL = toks[i]
			}
		}
	}
	if r.URL == "" {
		return nil, errors.New(T("curl 中没有 URL"))
	}
	if r.Method == "POST" && r.BodyType == "none" {
		r.BodyType = "raw"
	}
	return r, nil
}

func curlTokens(src string) []string {
	var out []string
	var b strings.Builder
	quote := rune(0)
	escaped := false
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	for _, r := range src {
		if escaped {
			b.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				b.WriteRune(r)
			}
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
		case ' ', '\n', '\t':
			flush()
		default:
			b.WriteRune(r)
		}
	}
	flush()
	return out
}
