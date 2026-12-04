package main

import (
	"bytes"
	"context"
	"crypto/rand"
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
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"api-doc-mygo/internal/scripts"
)

var varPattern = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// resolve replaces {{var}} with values from the environment first, then
// request-level variables, mirroring the checklist's §1.4 substitution.
// Missing names are returned so the UI can point at exactly what is absent.
func resolve(s string, env *environment, reqVars []KV) (string, []string) {
	var missing []string
	out := resolveValue(s, env, reqVars, map[string]bool{}, &missing)
	seen := map[string]bool{}
	uniq := missing[:0]
	for _, name := range missing {
		if !seen[name] {
			seen[name] = true
			uniq = append(uniq, name)
		}
	}
	return out, uniq
}

// resolveValue resolves variables recursively so an environment value may
// reference another one. seen breaks cycles; a cyclic reference is reported as
// missing instead of recursing forever.
func resolveValue(s string, env *environment, reqVars []KV, seen map[string]bool, missing *[]string) string {
	return varPattern.ReplaceAllStringFunc(s, func(match string) string {
		name, fallback, hasFallback := parseVarExpression(match[2 : len(match)-2])
		if name == "" {
			return match
		}
		if seen[name] {
			*missing = append(*missing, name+"（循环）")
			return match
		}
		raw, ok := "", false
		if v, found := requestVar(reqVars, name); found {
			raw, ok = v, true
		} else if env != nil {
			if v, found := env.value(name); found {
				raw, ok = v, true
			}
		}
		if !ok {
			if v, found := builtinVar(name); found {
				raw, ok = v, true
			}
		}
		if !ok {
			if hasFallback {
				raw, ok = fallback, true
			}
		}
		if !ok {
			*missing = append(*missing, name)
			return match
		}
		next := make(map[string]bool, len(seen)+1)
		for k := range seen {
			next[k] = true
		}
		next[name] = true
		return resolveValue(raw, env, reqVars, next, missing)
	})
}

// parseVarExpression parses the inside of {{name}} or {{name:default}}.
// The fallback is only used when the name is not defined; an explicitly empty
// default still counts as provided and is not reported as missing.
func parseVarExpression(expr string) (name, fallback string, hasFallback bool) {
	expr = strings.TrimSpace(expr)
	if i := strings.IndexByte(expr, ':'); i >= 0 {
		return strings.TrimSpace(expr[:i]), strings.TrimSpace(expr[i+1:]), true
	}
	return expr, "", false
}

func requestVar(vars []KV, name string) (string, bool) {
	for _, v := range vars {
		if v.Enabled && v.Name == name {
			return v.Value, true
		}
	}
	return "", false
}

func resolveKVs(in []KV, env *environment, reqVars []KV) []KV {
	out := make([]KV, 0, len(in))
	for _, k := range in {
		if !k.Enabled {
			continue
		}
		n, _ := resolve(k.Name, env, reqVars)
		v, _ := resolve(k.Value, env, reqVars)
		out = append(out, KV{Name: n, Value: v, Description: k.Description, Enabled: true, Type: k.Type})
	}
	return out
}

// send performs one real HTTP request. It never touches UI state, so it can
// be called from a goroutine; the caller delivers the result with Update.
func send(ctx context.Context, r *Request, env *environment, client *http.Client) *result {
	return sendWithStream(ctx, r, env, client, nil)
}

// sendWithStream is send with an optional chunk callback for streams. The
// callback runs on the caller's goroutine; UI callers must marshal it back
// onto the main thread themselves.
func sendWithStream(ctx context.Context, r *Request, env *environment, client *http.Client, onChunk func([]byte)) *result {
	res := &result{URL: r.URL, Method: r.Method, At: time.Now()}
	reqVars := r.Vars
	if strings.TrimSpace(r.ScriptPre) != "" {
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
		updated, err := scripts.Run(r.ScriptPre, seed, nil, 5*time.Second)
		if err != nil {
			res.Err = err
			return res
		}
		reqVars = kvsFromMap(updated)
	}
	rawURL, missing := resolve(r.URL, env, reqVars)
	if len(missing) > 0 {
		res.Err = fmt.Errorf(T("缺少变量：%s"), strings.Join(missing, ", "))
		return res
	}
	if strings.TrimSpace(rawURL) == "" {
		res.Err = errors.New(T("地址不能为空"))
		return res
	}
	// Query parameters are appended from the enabled rows, leaving any
	// query already in the URL untouched.
	if ps := resolveKVs(r.Params, env, reqVars); len(ps) > 0 {
		u, err := url.Parse(rawURL)
		if err != nil {
			res.Err = fmt.Errorf(T("地址格式错误：%w"), err)
			return res
		}
		if r.EncodeURL != nil && !*r.EncodeURL {
			parts := make([]string, 0, len(ps))
			for _, p := range ps {
				parts = append(parts, p.Name+"="+p.Value)
			}
			if u.RawQuery != "" {
				u.RawQuery += "&"
			}
			u.RawQuery += strings.Join(parts, "&")
		} else {
			q := u.Query()
			for _, p := range ps {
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
		b, _ := resolve(r.BodyRaw, env, reqVars)
		body = strings.NewReader(b)
	case "form":
		values := url.Values{}
		for _, k := range resolveKVs(r.BodyForm, env, reqVars) {
			values.Add(k.Name, k.Value)
		}
		if len(values) == 0 {
			for _, k := range resolveKVs(r.Params, env, reqVars) {
				values.Add(k.Name, k.Value)
			}
		}
		body = strings.NewReader(values.Encode())
		contentType = "application/x-www-form-urlencoded"
	case "multipart":
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for _, k := range resolveKVs(r.BodyForm, env, reqVars) {
			if k.Name == "" {
				continue
			}
			if k.Type == "file" && strings.TrimSpace(k.Value) != "" {
				path := filepath.Clean(k.Value)
				info, statErr := os.Stat(path)
				if statErr != nil {
					res.Err = fmt.Errorf(T("读取文件 %s：%w"), k.Value, statErr)
					return res
				}
				if info.IsDir() {
					res.Err = fmt.Errorf(T("文件字段 %s 指向目录：%s"), k.Name, k.Value)
					return res
				}
				if info.Size() > maxUploadBytes {
					res.Err = fmt.Errorf(T("文件 %s 为 %s，超过单文件 %s 上限"),
						filepath.Base(path), formatBytes(int(info.Size())), formatBytes(int(maxUploadBytes)))
					return res
				}
				f, err := os.Open(path)
				if err != nil {
					res.Err = fmt.Errorf(T("读取文件 %s：%w"), k.Value, err)
					return res
				}
				part, err := mw.CreateFormFile(k.Name, filepath.Base(k.Value))
				if err == nil {
					_, err = io.Copy(part, f)
				}
				_ = f.Close()
				if err != nil {
					res.Err = fmt.Errorf(T("写入 multipart：%w"), err)
					return res
				}
				continue
			}
			if err := mw.WriteField(k.Name, k.Value); err != nil {
				res.Err = fmt.Errorf(T("写入 multipart：%w"), err)
				return res
			}
		}
		if err := mw.Close(); err != nil {
			res.Err = fmt.Errorf(T("写入 multipart：%w"), err)
			return res
		}
		body = &buf
		contentType = mw.FormDataContentType()
	}
	if r.BodyType == "json" && !json.Valid([]byte(func() string {
		b, _ := resolve(r.BodyRaw, env, reqVars)
		return b
	}())) {
		res.Err = errors.New(T("请求体不是合法 JSON"))
		return res
	}

	method := strings.ToUpper(r.Method)
	if method == "" {
		method = "GET"
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		res.Err = fmt.Errorf(T("构造请求失败：%w"), err)
		return res
	}
	for _, h := range resolveKVs(r.DefaultHeaders, env, reqVars) {
		if h.Name != "" {
			httpReq.Header.Set(h.Name, h.Value)
		}
	}
	for _, h := range resolveKVs(r.Headers, env, reqVars) {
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
	if err := applyAuth(httpReq, r, env, reqVars); err != nil {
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
	if r.InsecureSSL {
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
	} else if r.MaxRedirects > 0 {
		cp := *cli
		max := r.MaxRedirects
		cp.CheckRedirect = func(_ *http.Request, via []*http.Request) error {
			if len(via) >= max {
				return http.ErrUseLastResponse
			}
			return nil
		}
		cli = &cp
	}

	start := time.Now()
	resp, err := cli.Do(httpReq.WithContext(requestCtx))
	res.Duration = time.Since(start)
	if err != nil {
		res.Err = fmt.Errorf(T("请求失败：%w"), err)
		return res
	}
	defer resp.Body.Close()
	b, truncated, err := readResponseBody(resp.Body, maxResponseBytes, onChunk)
	if err != nil {
		res.Err = fmt.Errorf(T("读响应失败：%w"), err)
		return res
	}
	res.Status = resp.StatusCode
	res.StatusText = http.StatusText(resp.StatusCode)
	res.Raw = append([]byte(nil), b...)
	res.Size = len(b)
	res.Truncated = truncated
	res.ContentType = resp.Header.Get("Content-Type")
	if looksBinaryBody(b, res.ContentType) {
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
		res.TLS = tlsVersionName(resp.TLS.Version)
	}
	names := make([]string, 0, len(resp.Header))
	for n := range resp.Header {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		res.Headers = append(res.Headers, KV{Name: n, Value: strings.Join(resp.Header[n], ", "), Enabled: true})
	}
	if strings.TrimSpace(r.ScriptPost) != "" {
		headers := map[string]string{}
		for _, h := range res.Headers {
			headers[h.Name] = h.Value
		}
		if _, err := scripts.Run(r.ScriptPost, map[string]string{}, &scripts.Response{
			Status: res.Status, Body: res.Body, JSON: scripts.DecodeJSON(res.Body), Headers: headers,
		}, 5*time.Second); err != nil {
			res.ScriptErr = err.Error()
		}
	}
	evaluateAssertions(res, r.Assertions)
	return res
}

// maxResponseBytes caps how much of a response body is read. It is a variable
// so settings.json (maxResponseMiB) and tests can change it; the floor is
// 1 MiB, the same minimum the checklist requires.
var maxResponseBytes int64 = 10 << 20

// maxUploadBytes is the per-file multipart limit (W15). A variable so tests
// can lower it instead of writing a 100 MiB file.
var maxUploadBytes int64 = 100 << 20

func setMaxResponseMiB(mib int) {
	if mib < 1 {
		mib = 1
	}
	if mib > 200 {
		mib = 200
	}
	maxResponseBytes = int64(mib) << 20
}

// looksBinaryBody decides whether a body needs base64 display. The content
// type wins when it is explicit; otherwise a NUL byte or invalid UTF-8 in the
// first 512 bytes is treated as binary, which is what the checklist's
// "二进制响应" case means in practice.
func looksBinaryBody(b []byte, contentType string) bool {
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

// readResponseBody reads at most limit bytes. With a callback it forwards each
// chunk as it arrives, which is what long-lived text/SSE responses need.
func readResponseBody(body io.Reader, limit int64, onChunk func([]byte)) ([]byte, bool, error) {
	if onChunk == nil {
		b, err := io.ReadAll(io.LimitReader(body, limit+1))
		if int64(len(b)) > limit {
			return b[:limit], true, err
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
	return out.Bytes(), truncated, nil
}

func tlsVersionName(v uint16) string {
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

func applyAuth(req *http.Request, r *Request, env *environment, vars []KV) error {
	val := func(s string) string {
		v, _ := resolve(s, env, vars)
		return v
	}
	authType, user, pass, token, keyName, keyValue, in := r.AuthType, r.AuthUser, r.AuthPass, r.AuthToken, r.AuthKey, r.AuthValue, r.AuthIn
	if authType == "" || authType == "inherit" {
		if r.DefaultAuth == nil {
			return nil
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
			return errors.New(T("API Key 的名称不能为空"))
		}
		if strings.EqualFold(in, "query") {
			q := req.URL.Query()
			q.Set(key, value)
			req.URL.RawQuery = q.Encode()
		} else {
			req.Header.Set(key, value)
		}
	}
	return nil
}

// evaluateAssertions understands the expressions used by the demo
// collection: `response.status === 200`, `response.json.token != ""`,
// `response.body contains "x"` and `response.text contains "x"`.
func evaluateAssertions(res *result, asserts []Assertion) {
	for _, a := range asserts {
		pass, detail := evalAssertion(res, a.Expr)
		if pass {
			res.Passed++
		} else {
			res.Failed++
			if len(res.Failures) < 5 {
				name := a.Name
				if name == "" {
					name = a.Expr
				}
				res.Failures = append(res.Failures, name+"："+detail)
			}
		}
	}
}

func evalAssertion(res *result, expr string) (bool, string) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return false, T("表达式为空")
	}
	if res.Err != nil {
		return false, res.Err.Error()
	}
	switch {
	case strings.HasPrefix(expr, "response.status"):
		return compareNumbers(float64(res.Status), strings.TrimSpace(strings.TrimPrefix(expr, "response.status")))
	case strings.HasPrefix(expr, "response.body contains"), strings.HasPrefix(expr, "response.text contains"):
		return containsAssertion(res.Body, expr)
	case strings.HasPrefix(expr, "response.json."):
		return jsonAssertion(res.Body, strings.TrimPrefix(expr, "response.json."))
	default:
		pass, err := scripts.EvalBool(expr, scripts.Response{Status: res.Status, Body: res.Body, JSON: scripts.DecodeJSON(res.Body)}, 5*time.Second)
		if err != nil {
			return false, err.Error()
		}
		if !pass {
			return false, T("表达式结果为 false")
		}
		return true, ""
	}
}

func containsAssertion(body, expr string) (bool, string) {
	_, raw, ok := strings.Cut(expr, "contains")
	if !ok {
		return false, T("缺少 contains")
	}
	want := strings.Trim(strings.TrimSpace(raw), `"'`)
	if want == "" {
		return false, T("缺少比较值")
	}
	if strings.Contains(body, want) {
		return true, ""
	}
	return false, fmt.Sprintf(T("正文不含 %q"), want)
}

func jsonAssertion(body, expr string) (bool, string) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		return false, T("响应不是 JSON 对象")
	}
	// Split on the first comparator, keeping the path intact.
	ops := []string{"===", "!==", "==", "!=", ">=", "<=", ">", "<"}
	var path, op, rhs string
	for _, candidate := range ops {
		if i := strings.Index(expr, candidate); i >= 0 {
			path, op, rhs = strings.TrimSpace(expr[:i]), candidate, strings.TrimSpace(expr[i+len(candidate):])
			break
		}
	}
	if op == "" {
		return false, T("缺少比较运算符")
	}
	parts := strings.Split(strings.TrimSpace(path), ".")
	var cur any = doc
	for _, p := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return false, fmt.Sprintf(T("字段 %s 不存在"), path)
		}
		cur, ok = m[p]
		if !ok {
			return false, fmt.Sprintf(T("字段 %s 不存在"), path)
		}
	}
	rhs = strings.Trim(strings.TrimSpace(rhs), `"'`)
	got := fmt.Sprint(cur)
	leftNum, leftErr := strconv.ParseFloat(got, 64)
	_, rightErr := strconv.ParseFloat(rhs, 64)
	if leftErr == nil && rightErr == nil {
		return compareNumbers(leftNum, op+" "+rhs)
	}
	equal := got == rhs
	switch op {
	case "===", "==":
		return equal, fmt.Sprintf(T("%s = %q，期望 %q"), path, got, rhs)
	case "!==", "!=":
		return !equal, fmt.Sprintf(T("%s = %q，不应等于 %q"), path, got, rhs)
	default:
		return false, "字符串仅支持 === / !=="
	}
}

func compareNumbers(left float64, expr string) (bool, string) {
	ops := []string{"===", "!==", "==", "!=", ">=", "<=", ">", "<"}
	for _, op := range ops {
		if strings.HasPrefix(expr, op) {
			right, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(expr, op)), 64)
			if err != nil {
				return false, T("比较值不是数字")
			}
			var pass bool
			switch op {
			case "===", "==":
				pass = left == right
			case "!==", "!=":
				pass = left != right
			case ">=":
				pass = left >= right
			case "<=":
				pass = left <= right
			case ">":
				pass = left > right
			case "<":
				pass = left < right
			}
			return pass, fmt.Sprintf(T("实际 %v，期望 %s %v"), left, op, right)
		}
	}
	return false, T("不支持的比较运算符")
}

func builtinVar(name string) (string, bool) {
	switch name {
	case "$uuid", "uuid":
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", false
		}
		b[6] = (b[6] & 0x0f) | 0x40
		b[8] = (b[8] & 0x3f) | 0x80
		return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), true
	case "$timestamp", "timestamp":
		return strconv.FormatInt(time.Now().Unix(), 10), true
	case "$isoTimestamp", "isoTimestamp":
		return time.Now().UTC().Format(time.RFC3339), true
	case "$randomInt", "randomInt":
		var b [4]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "0", true
		}
		n := int(b[0])<<24 | int(b[1])<<16 | int(b[2])<<8 | int(b[3])
		if n < 0 {
			n = -n
		}
		return strconv.Itoa(n % 1000000), true
	}
	return "", false
}

func kvsFromMap(vars map[string]string) []KV {
	names := make([]string, 0, len(vars))
	for name := range vars {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]KV, 0, len(names))
	for _, name := range names {
		out = append(out, KV{Name: name, Value: vars[name], Enabled: true})
	}
	return out
}
