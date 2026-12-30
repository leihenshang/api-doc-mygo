package app

import (
	"errors"
	"fmt"
	"net/url"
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
	// The query parameters live in their own table, so the URL alone is not the
	// whole request: without this a copied command silently lost ?page=2.
	// Pairs already present in the URL are skipped, because the editor keeps
	// the URL and the parameter table in sync and appending blindly produced
	// ?address=1&address=1.
	fullURL := r.URL
	existing := queryPairs(rawQueryOf(fullURL))
	var added []string
	// apikey-in-query 的凭据不在参数表里（编辑器把它挡在表外，避免写进集合文件），
	// 导出时补回 URL，否则复制出的命令少了认证。
	if key, value, ok := authQueryPair(r); ok && !queryContainsPair(existing, key, value) {
		added = append(added, url.QueryEscape(key)+"="+url.QueryEscape(value))
	}
	for _, k := range enabledKVs(r.Params) {
		if k.Name == "" || queryContainsPair(existing, k.Name, k.Value) {
			continue
		}
		added = append(added, url.QueryEscape(k.Name)+"="+url.QueryEscape(k.Value))
	}
	if len(added) > 0 {
		base, fragment := splitURLQuery(fullURL)
		if q := rawQueryOf(fullURL); q != "" {
			base += "?" + q + "&" + strings.Join(added, "&")
		} else {
			base += "?" + strings.Join(added, "&")
		}
		if fragment != "" {
			base += "#" + fragment
		}
		fullURL = base
	}
	parts := []string{"curl", "-X", method}
	parts = append(parts, shellQuote(fullURL))
	for _, h := range enabledKVs(r.Headers) {
		parts = append(parts, "-H", shellQuote(h.Name+": "+h.Value))
	}
	// Authentication is part of the request too, and was missing entirely.
	parts = append(parts, curlAuthArgs(r)...)
	switch {
	case r.BodyType == "form":
		for _, f := range enabledKVs(r.BodyForm) {
			parts = append(parts, "--data-urlencode", shellQuote(f.Name+"="+f.Value))
		}
	case r.BodyType == "multipart":
		for _, f := range enabledKVs(r.BodyForm) {
			parts = append(parts, "-F", shellQuote(f.Name+"="+f.Value))
		}
	case r.BodyType != "none" && strings.TrimSpace(r.BodyRaw) != "":
		parts = append(parts, "--data-raw", shellQuote(r.BodyRaw))
	}
	return strings.Join(parts, " ")
}

// queryContainsPair reports whether the URL query already carries this exact
// name/value pair, comparing decoded values like the send path does.
func queryContainsPair(pairs [][2]string, name, value string) bool {
	for _, p := range pairs {
		if p[0] == name && p[1] == value {
			return true
		}
	}
	return false
}

// curlAuthArgs turns the request's authentication into curl flags. The token is
// written out because that is what the user asked to copy; the snippet is not
// stored or logged anywhere by the app.
func curlAuthArgs(r *Request) []string {
	authType, user, pass, token, key, value, in := r.AuthType, r.AuthUser, r.AuthPass, r.AuthToken, r.AuthKey, r.AuthValue, r.AuthIn
	if authType == "" || authType == "inherit" {
		if r.DefaultAuth == nil {
			return nil
		}
		authType, user, pass, token = r.DefaultAuth.Type, r.DefaultAuth.User, r.DefaultAuth.Pass, r.DefaultAuth.Token
		key, value, in = r.DefaultAuth.Key, r.DefaultAuth.Value, r.DefaultAuth.In
	}
	switch authType {
	case "basic":
		return []string{"-u", shellQuote(user + ":" + pass)}
	case "bearer":
		return []string{"-H", shellQuote("Authorization: Bearer " + token)}
	case "apikey":
		if strings.EqualFold(in, "query") {
			return nil // it is in the URL already; the caller appends params
		}
		return []string{"-H", shellQuote(key + ": " + value)}
	}
	return nil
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
		case "-b", "--cookie":
			// A cookie is just a header; dropping the flag lost the session.
			if i+1 < len(toks) {
				i++
				r.Headers = append(r.Headers, KV{Name: "Cookie", Value: toks[i], Enabled: true})
			}
		case "--data-urlencode":
			// A form field, not a raw body: two of these are two parameters.
			if i+1 < len(toks) {
				i++
				k, v, ok := strings.Cut(toks[i], "=")
				if ok {
					r.BodyType = "form"
					r.BodyForm = append(r.BodyForm, KV{Name: k, Value: v, Enabled: true})
				}
			}
		case "-F", "--form":
			if i+1 < len(toks) {
				i++
				k, v, ok := strings.Cut(toks[i], "=")
				if ok {
					r.BodyType = "multipart"
					r.BodyForm = append(r.BodyForm, KV{Name: k, Value: v, Enabled: true})
				}
			}
		case "-k", "--insecure":
			// Flag with no value: map it to the request's own field rather than
			// leaving the toggle off, which made an internal HTTPS host fail.
			v := true
			r.InsecureSSL = &v
		case "--compressed":
			// curl only advertises the encoding; nothing to carry over. Accepted
			// so it does not fall through to the default and get treated as a URL.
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
