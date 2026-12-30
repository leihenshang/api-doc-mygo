package Send

// 真实发送：HTTP 与流式请求、响应体读取与上限、认证注入、TLS 版本。

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/model"
	"api-doc-mygo/internal/scripts"
)

// Send performs one real HTTP request. It never touches UI state, so it can
// be called from a goroutine; the caller delivers the result with Update.
func Send(ctx context.Context, r *Request, env *environment, client *http.Client) *result {
	return SendWithStream(ctx, r, env, client, nil)
}

// SendWithStream is Send with an optional chunk callback for streams. The
// callback runs on the caller's goroutine; UI callers must marshal it back
// onto the main thread themselves.
func SendWithStream(ctx context.Context, r *Request, env *environment, client *http.Client, onChunk func([]byte)) *result {
	res := &result{URL: r.URL, Method: r.Method, At: time.Now()}
	reqVars := r.Vars
	preScript := strings.TrimSpace(r.DefaultScriptPre)
	if extra := strings.TrimSpace(r.ScriptPre); extra != "" {
		if preScript != "" {
			preScript += "\n"
		}
		preScript += extra
	}
	if preScript != "" {
		seed := map[string]string{}
		if env != nil {
			for _, v := range env.Vars {
				if v.Enabled {
					seed[v.Name] = v.Value
				}
			}
		}
		for _, v := range reqVars {
			if v.Enabled {
				seed[v.Name] = v.Value
			}
		}
		updated, err := scripts.Run(preScript, seed, nil, 5*time.Second)
		if err != nil {
			res.Err = err
			return res
		}
		reqVars = KvsFromMap(updated)
	}
	rawURL, missing := ResolveForRequest(r.URL, r, env, reqVars)
	missing = append(missing, missingFromRequestTexts(r, env, reqVars)...)
	if len(missing) > 0 {
		res.Err = fmt.Errorf(i18n.T("缺少变量：%s"), strings.Join(dedupeNames(missing), ", "))
		return res
	}
	if strings.TrimSpace(rawURL) == "" {
		res.Err = errors.New(i18n.T("地址不能为空"))
		return res
	}
	// Query parameters are appended from the enabled rows, leaving any
	// query already in the URL untouched. A row whose name and value are
	// already in the URL is skipped: the editor keeps the two in sync, so
	// appending blindly used to send ?page=2&page=2.
	// Inherited params merge by name with request params; the request wins.
	allParams := mergeParams(r.DefaultParams, r.Params)
	// A row without a name is a draft line in the editor table, not a parameter:
	// sending it puts a bare "=value" on the wire. The editor sync, the stream
	// send and the multipart branch all skip these rows; the HTTP send must too.
	ps := ResolveKVsForRequest(allParams, r, env, reqVars)
	ps = filterNamedKVs(ps)
	if len(ps) > 0 {
		res.Params, res.ParamsTotal, res.ParamsTrunc = CapParams(ps)
		u, err := url.Parse(rawURL)
		if err != nil {
			res.Err = fmt.Errorf(i18n.T("地址格式错误：%w"), err)
			return res
		}
		existing := queryPairsOf(u.RawQuery)
		missing := make([]KV, 0, len(ps))
		for _, p := range ps {
			if hasQueryPair(existing, p.Name, p.Value) {
				continue
			}
			missing = append(missing, p)
		}
		if r.EncodeURL != nil && !*r.EncodeURL {
			parts := make([]string, 0, len(missing))
			for _, p := range missing {
				parts = append(parts, p.Name+"="+p.Value)
			}
			if len(parts) > 0 {
				if u.RawQuery != "" {
					u.RawQuery += "&"
				}
				u.RawQuery += strings.Join(parts, "&")
			}
		} else if len(missing) > 0 {
			q := u.Query()
			for _, p := range missing {
				q.Add(p.Name, p.Value)
			}
			u.RawQuery = q.Encode()
		}
		rawURL = u.String()
	}
	res.URL = rawURL

	var body io.Reader
	var contentType string
	switch r.BodyType {
	case "json", "text", "raw":
		b, _ := ResolveForRequest(r.BodyRaw, r, env, reqVars)
		body = strings.NewReader(b)
	case "form":
		values := url.Values{}
		formRows := ResolveKVsForRequest(r.BodyForm, r, env, reqVars)
		for _, k := range formRows {
			values.Add(k.Name, k.Value)
		}
		// An empty form no longer borrows the query parameters. That fallback
		// silently sent `page=2` as a form field when the user had picked
		// "form" and written nothing, which is a different request than the one
		// on screen. An empty form body is what was asked for.
		body = strings.NewReader(values.Encode())
		contentType = "application/x-www-form-urlencoded"
	case "multipart":
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for _, k := range ResolveKVsForRequest(r.BodyForm, r, env, reqVars) {
			if k.Name == "" {
				continue
			}
			if k.Type == "file" && strings.TrimSpace(k.Value) != "" {
				path := filepath.Clean(k.Value)
				info, statErr := os.Stat(path)
				if statErr != nil {
					res.Err = fmt.Errorf(i18n.T("读取文件 %s：%w"), k.Value, statErr)
					return res
				}
				if info.IsDir() {
					res.Err = fmt.Errorf(i18n.T("文件字段 %s 指向目录：%s"), k.Name, k.Value)
					return res
				}
				if info.Size() > MaxUploadBytes {
					res.Err = fmt.Errorf(i18n.T("文件 %s 为 %s，超过单文件 %s 上限"),
						filepath.Base(path), model.FormatBytes(int(info.Size())), model.FormatBytes(int(MaxUploadBytes)))
					return res
				}
				f, err := os.Open(path)
				if err != nil {
					res.Err = fmt.Errorf(i18n.T("读取文件 %s：%w"), k.Value, err)
					return res
				}
				part, err := mw.CreateFormFile(k.Name, filepath.Base(k.Value))
				if err == nil {
					_, err = io.Copy(part, f)
				}
				_ = f.Close()
				if err != nil {
					res.Err = fmt.Errorf(i18n.T("写入 multipart：%w"), err)
					return res
				}
				continue
			}
			if err := mw.WriteField(k.Name, k.Value); err != nil {
				res.Err = fmt.Errorf(i18n.T("写入 multipart：%w"), err)
				return res
			}
		}
		if err := mw.Close(); err != nil {
			res.Err = fmt.Errorf(i18n.T("写入 multipart：%w"), err)
			return res
		}
		body = &buf
		contentType = mw.FormDataContentType()
	}
	if r.BodyType == "json" && !json.Valid([]byte(func() string {
		b, _ := ResolveForRequest(r.BodyRaw, r, env, reqVars)
		return b
	}())) {
		res.Err = errors.New(i18n.T("请求体不是合法 JSON"))
		return res
	}

	method := strings.ToUpper(r.Method)
	if method == "" {
		method = "GET"
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		res.Err = fmt.Errorf(i18n.T("构造请求失败：%w"), err)
		return res
	}
	for _, h := range ResolveKVsForRequest(r.DefaultHeaders, r, env, reqVars) {
		if h.Name != "" {
			httpReq.Header.Set(h.Name, h.Value)
		}
	}
	for _, h := range ResolveKVsForRequest(r.Headers, r, env, reqVars) {
		if h.Name != "" {
			httpReq.Header.Set(h.Name, h.Value)
		}
	}
	if httpReq.Header.Get("Content-Type") == "" {
		switch r.BodyType {
		case "json":
			httpReq.Header.Set("Content-Type", "application/json")
		case "form", "multipart":
			httpReq.Header.Set("Content-Type", contentType)
		}
	}
	// The injected key names are for callers that mirror the URL back into a
	// parameter table; the send path writes no URL back, so it ignores them.
	if _, err := ApplyAuth(httpReq, r, env, reqVars); err != nil {
		res.Err = err
		return res
	}

	timeout := r.TimeoutSec
	if timeout <= 0 {
		timeout = 20
	}
	requestCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()
	cli := client
	if cli == nil {
		cli = &http.Client{Timeout: time.Duration(timeout) * time.Second}
	}
	if r.InsecureSSL != nil && *r.InsecureSSL {
		// A copy keeps the caller's client unchanged; insecure is opt-in per
		// request, exactly like the checklist's request-level setting.
		cp := *cli
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} // #nosec G402 -- explicit user opt-in
		cp.Transport = tr
		cli = &cp
	}

	if r.FollowRedirects != nil && !*r.FollowRedirects {
		cp := *cli
		cp.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		cli = &cp
	} else {
		cp := *cli
		cp.CheckRedirect = redirectPolicy(r.MaxRedirects)
		cli = &cp
	}

	start := time.Now()
	resp, err := cli.Do(httpReq.WithContext(requestCtx))
	res.Duration = time.Since(start)
	if err != nil {
		res.Err = fmt.Errorf(i18n.T("请求失败：%w"), err)
		return res
	}
	defer resp.Body.Close()
	b, truncated, err := ReadResponseBody(resp.Body, MaxResponseBytes, onChunk)
	if err != nil {
		res.Err = fmt.Errorf(i18n.T("读响应失败：%w"), err)
		return res
	}
	res.Status = resp.StatusCode
	res.StatusText = http.StatusText(resp.StatusCode)
	res.Raw = append([]byte(nil), b...)
	res.Size = len(b)
	res.Truncated = truncated
	res.ContentType = resp.Header.Get("Content-Type")
	if LooksBinaryBody(b, res.ContentType) {
		// Binary responses are kept as base64 for display/copy; Raw holds the
		// original bytes so 保存 writes a usable file.
		res.Binary = true
		res.Body = base64.StdEncoding.EncodeToString(b)
	} else {
		res.Body = string(b)
	}
	res.Proto = resp.Proto
	res.Host = resp.Request.URL.Host
	if resp.TLS != nil {
		res.TLS = TlsVersionName(resp.TLS.Version)
	}
	names := make([]string, 0, len(resp.Header))
	for n := range resp.Header {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		res.Headers = append(res.Headers, KV{Name: n, Value: strings.Join(resp.Header[n], ", "), Enabled: true})
	}
	postScript := strings.TrimSpace(r.DefaultScriptPost)
	if extra := strings.TrimSpace(r.ScriptPost); extra != "" {
		if postScript != "" {
			postScript += "\n"
		}
		postScript += extra
	}
	if postScript != "" {
		headers := map[string]string{}
		for _, h := range res.Headers {
			headers[h.Name] = h.Value
		}
		if _, err := scripts.Run(postScript, map[string]string{}, &scripts.Response{
			Status: res.Status, Body: res.Body, JSON: scripts.DecodeJSON(res.Body), Headers: headers,
		}, 5*time.Second); err != nil {
			res.ScriptErr = err.Error()
		}
	}
	EvaluateAssertions(res, r.Assertions)
	return res
}

// MaxResponseBytes caps how much of a response body is read. It is a variable
// so settings.json (maxResponseMiB) and tests can change it; the floor is
// 1 MiB, the same minimum the checklist requires.
var MaxResponseBytes int64 = 10 << 20

// MaxUploadBytes is the per-file multipart limit (W15). A variable so tests
// can lower it instead of writing a 100 MiB file.
var MaxUploadBytes int64 = 100 << 20

func SetMaxResponseMiB(mib int) {
	if mib < 1 {
		mib = 1
	}
	if mib > 200 {
		mib = 200
	}
	MaxResponseBytes = int64(mib) << 20
}

// LooksBinaryBody decides whether a body needs base64 display. The content
// type wins when it is explicit; otherwise a NUL byte or invalid UTF-8 in the
// first 512 bytes is treated as binary, which is what the checklist's
// "二进制响应" case means in practice.
func LooksBinaryBody(b []byte, contentType string) bool {
	media := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch {
	case media == "":
		// sniff below
	case strings.HasPrefix(media, "text/"):
		return false
	case strings.Contains(media, "json"), strings.Contains(media, "xml"),
		strings.Contains(media, "javascript"), strings.Contains(media, "x-www-form-urlencoded"),
		strings.Contains(media, "yaml"), strings.Contains(media, "csv"):
		return false
	default:
		return true
	}
	head := b
	if len(head) > 512 {
		head = head[:512]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return true
	}
	return !utf8.Valid(head)
}

// ReadResponseBody reads at most limit bytes. With a callback it forwards each
// chunk as it arrives, which is what long-lived text/SSE responses need.
func ReadResponseBody(body io.Reader, limit int64, onChunk func([]byte)) ([]byte, bool, error) {
	if onChunk == nil {
		b, err := io.ReadAll(io.LimitReader(body, limit+1))
		if int64(len(b)) > limit {
			// Back off to a rune boundary: a byte cut through a multi-byte
			// character leaves invalid UTF-8, which the UI paints as a
			// replacement glyph and copying carries out as broken bytes.
			return trimToRuneBoundary(b[:limit]), true, err
		}
		return b, false, err
	}
	var out bytes.Buffer
	buf := make([]byte, 32*1024)
	for int64(out.Len()) < limit {
		n, err := body.Read(buf)
		if n > 0 {
			remain := limit - int64(out.Len())
			chunk := buf[:n]
			if int64(len(chunk)) > remain {
				chunk = chunk[:remain]
			}
			out.Write(chunk)
			if len(chunk) > 0 {
				cp := append([]byte(nil), chunk...)
				onChunk(cp)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return out.Bytes(), false, err
		}
	}
	truncated := false
	if int64(out.Len()) >= limit {
		var one [1]byte
		if n, _ := body.Read(one[:]); n > 0 {
			truncated = true
		}
	}
	return trimToRuneBoundary(out.Bytes()), truncated, nil
}

// trimToRuneBoundary drops trailing bytes until the slice is valid UTF-8. Called
// only on a body that was just cut at a byte limit.
func trimToRuneBoundary(b []byte) []byte {
	for len(b) > 0 && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return b
}

func TlsVersionName(v uint16) string {
	switch v {
	case tls.VersionTLS13:
		return "TLS 1.3"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS11:
		return "TLS 1.1"
	case tls.VersionTLS10:
		return "TLS 1.0"
	}
	return "TLS"
}

// ApplyAuth adds the request's credentials. The returned names are the query
// keys it injected, so a caller that mirrors a URL back into a parameter table
// can skip them: an API key belongs in the request being sent, not in the
// collection file the table is saved to.
func ApplyAuth(req *http.Request, r *Request, env *environment, vars []KV) ([]string, error) {
	val := func(s string) string {
		// Auth values use the same resolver as headers, params and body.
		v, _ := ResolveForRequest(s, r, env, vars)
		return v
	}
	authType, user, pass, token, keyName, keyValue, in := r.AuthType, r.AuthUser, r.AuthPass, r.AuthToken, r.AuthKey, r.AuthValue, r.AuthIn
	if authType == "" || authType == "inherit" {
		if r.DefaultAuth == nil {
			return nil, nil
		}
		authType = r.DefaultAuth.Type
		user, pass, token = r.DefaultAuth.User, r.DefaultAuth.Pass, r.DefaultAuth.Token
		keyName, keyValue, in = r.DefaultAuth.Key, r.DefaultAuth.Value, r.DefaultAuth.In
	}
	switch authType {
	case "basic":
		req.SetBasicAuth(val(user), val(pass))
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+val(token))
	case "apikey":
		key, value := val(keyName), val(keyValue)
		if key == "" {
			return nil, errors.New(i18n.T("API Key 的名称不能为空"))
		}
		if strings.EqualFold(in, "query") {
			q := req.URL.Query()
			q.Set(key, value)
			req.URL.RawQuery = q.Encode()
			return []string{key}, nil
		}
		req.Header.Set(key, value)
	}
	return nil, nil
}

// CapParams keeps the recorded parameter list small enough for the history
// file: at most maxParams rows and maxParamBytes of names plus values. The
// real count is returned separately so the detail pane can say "showing M of N"
// instead of silently dropping the rest.
const (
	maxParams     = 200
	maxParamBytes = 64 << 10
)

func CapParams(ps []KV) ([]KV, int, bool) {
	total := len(ps)
	if total == 0 {
		return nil, 0, false
	}
	out := make([]KV, 0, min(total, maxParams))
	size := 0
	for _, p := range ps {
		if len(out) >= maxParams {
			return out, total, true
		}
		cost := len(p.Name) + len(p.Value)
		if size+cost > maxParamBytes {
			return out, total, true
		}
		size += cost
		out = append(out, p)
	}
	return out, total, total > len(out)
}

// filterNamedKVs drops rows that have no name (the editor's empty draft line).
func filterNamedKVs(in []KV) []KV {
	out := make([]KV, 0, len(in))
	for _, k := range in {
		if k.Name != "" {
			out = append(out, k)
		}
	}
	return out
}

// mergeParams layers request params over inherited ones. A request row with
// the same name replaces the inherited row; disabled request rows still
// suppress the inherited one, matching how disabled headers stop being sent.
func mergeParams(inherited, own []KV) []KV {
	out := make([]KV, 0, len(inherited)+len(own))
	ownNames := make(map[string]bool, len(own))
	for _, k := range own {
		ownNames[k.Name] = true
	}
	for _, k := range inherited {
		if !ownNames[k.Name] {
			out = append(out, k)
		}
	}
	return append(out, own...)
}

// queryPairsOf parses a raw query string literally: '&' separates pairs, '='
// splits the name from the first value, and %XX escapes are decoded. A '+' is
// kept as '+': the address bar is plain text (a timezone offset like +08:00 or
// a base64 value), so it must compare equal to the parameter table row that
// produced it instead of looking like a different value.
func queryPairsOf(rawQuery string) [][2]string {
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

// unescapeQuery decodes %XX escapes, keeping a malformed escape as written.
func unescapeQuery(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	if v, err := url.PathUnescape(s); err == nil {
		return v
	}
	return s
}

// hasQueryPair reports whether the query already carries exactly this
// name/value pair. Values are compared decoded, so "%E5%B0%8F" and "小" match.
func hasQueryPair(pairs [][2]string, name, value string) bool {
	for _, p := range pairs {
		if p[0] == name && p[1] == value {
			return true
		}
	}
	return false
}
