package app

import (
	"net/url"
	"sort"
	"strings"
)

// queryPairs parses a raw query string literally: '&' separates pairs, '='
// splits the name from the first value, and %XX escapes are decoded. A '+' is
// kept as '+' rather than form-decoded to a space: the address bar is plain
// text a user typed, so a value like "2026-12-05T10:00:00+08:00" must stay
// valid after the round trip, and the editor writes the table back without
// escaping it.
func queryPairs(rawQuery string) [][2]string {
	if rawQuery == "" {
		return nil
	}
	out := make([][2]string, 0, strings.Count(rawQuery, "&")+1)
	for _, part := range strings.Split(rawQuery, "&") {
		if part == "" {
			continue
		}
		name, value, _ := strings.Cut(part, "=")
		out = append(out, [2]string{unescapeQuery(name), unescapeQuery(value)})
	}
	return out
}

// unescapeQuery decodes %XX escapes. A malformed escape is kept as written
// instead of rejecting the whole URL: the editor shows what the user typed.
func unescapeQuery(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	if v, err := url.PathUnescape(s); err == nil {
		return v
	}
	return s
}

func syncURLToParams(r *Request) error {
	if r == nil {
		return nil
	}
	// No url.Parse check on the part before '?': a URL like
	// "https://{{host}}/api/users?page=2" is a legitimate request URL, but
	// url.Parse rejects the braces in the host, which aborted the whole import
	// and left the parameter table empty. Only the query text is read here.
	pairs := queryPairs(rawQueryOf(r.URL))
	// An API key added to the URL for sending is a credential, not a parameter
	// the user typed. Skipping that exact pair keeps the secret out of the
	// table, which is what gets saved into the collection file. Only the pair
	// the auth would inject is skipped: a parameter the user wrote with the
	// same name but a different value stays, because removing it would delete
	// something they typed.
	authKey, authValue, hasAuth := authQueryPair(r)
	// A row's description is not in the URL, so it is carried over by name
	// here: every caller (the editor's URL branch and MCP's url write) would
	// otherwise wipe the notes when it rebuilds the table from the query.
	descs := make(map[string]string, len(r.Params))
	for _, row := range r.Params {
		if row.Description != "" {
			descs[row.Name] = row.Description
		}
	}
	rows := make([]KV, 0, len(pairs))
	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i][0] != pairs[j][0] {
			return pairs[i][0] < pairs[j][0]
		}
		return pairs[i][1] < pairs[j][1]
	})
	for _, p := range pairs {
		name, value := p[0], p[1]
		if name == "" {
			continue
		}
		if hasAuth && name == authKey && value == authValue {
			continue
		}
		rows = append(rows, KV{Name: name, Value: value, Description: descs[name], Enabled: true})
	}
	r.Params = rows
	return nil
}

// authQueryPair is the key/value this request's authentication adds to the
// query. Only apikey-in-query adds one; every other auth type works on a header.
func authQueryPair(r *Request) (key, value string, ok bool) {
	if r == nil {
		return "", "", false
	}
	authType, k, v, in := r.AuthType, r.AuthKey, r.AuthValue, r.AuthIn
	if authType == "" || authType == "inherit" {
		if r.DefaultAuth == nil {
			return "", "", false
		}
		authType, k, v, in = r.DefaultAuth.Type, r.DefaultAuth.Key, r.DefaultAuth.Value, r.DefaultAuth.In
	}
	if authType != "apikey" || !strings.EqualFold(in, "query") {
		return "", "", false
	}
	k = strings.TrimSpace(k)
	if k == "" {
		return "", "", false
	}
	return k, v, true
}

func syncParamsToURL(r *Request) error {
	if r == nil {
		return nil
	}
	base, fragment := splitURLQuery(r.URL)
	parts := make([]string, 0, len(r.Params))
	for _, row := range r.Params {
		if row.Enabled && row.Name != "" {
			parts = append(parts, row.Name+"="+row.Value)
		}
	}
	url := base
	if len(parts) > 0 {
		url += "?" + strings.Join(parts, "&")
	}
	if fragment != "" {
		url += "#" + fragment
	}
	r.URL = url
	return nil
}

// splitURLQuery splits a URL into the part before the query (and fragment) and
// the fragment without '#'. The pieces are returned as written, without
// re-encoding, so writing the parameter table back never escapes the path or
// the values the user typed.
func splitURLQuery(raw string) (base, fragment string) {
	base = raw
	if i := strings.IndexByte(base, '#'); i >= 0 {
		base, fragment = base[:i], base[i+1:]
	}
	if i := strings.IndexByte(base, '?'); i >= 0 {
		base = base[:i]
	}
	return base, fragment
}

// rawQueryOf returns the query string of raw, as written (no '?', no '#').
func rawQueryOf(raw string) string {
	if i := strings.IndexByte(raw, '#'); i >= 0 {
		raw = raw[:i]
	}
	i := strings.IndexByte(raw, '?')
	if i < 0 {
		return ""
	}
	return raw[i+1:]
}

// querySignature normalizes a raw query for change detection: pairs are
// decoded, sorted by name then value, and joined back, so order never matters
// but the values are compared exactly as the user typed them.
func querySignature(rawQuery string) string {
	pairs := queryPairs(rawQuery)
	if len(pairs) == 0 {
		return ""
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i][0] != pairs[j][0] {
			return pairs[i][0] < pairs[j][0]
		}
		return pairs[i][1] < pairs[j][1]
	})
	var b strings.Builder
	for _, p := range pairs {
		b.WriteString(p[0])
		b.WriteByte('=')
		b.WriteString(p[1])
		b.WriteByte('&')
	}
	return b.String()
}
