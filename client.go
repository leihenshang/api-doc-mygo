package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var varPattern = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// resolve replaces {{var}} with values from the environment first, then
// request-level variables, mirroring the checklist's §1.4 substitution.
// Missing names are returned so the UI can point at exactly what is absent.
func resolve(s string, env *environment, reqVars []KV) (string, []string) {
	var missing []string
	out := varPattern.ReplaceAllStringFunc(s, func(match string) string {
		name, fallback, hasFallback := parseVarExpression(match[2 : len(match)-2])
		if name == "" {
			return match
		}
		if v, ok := requestVar(reqVars, name); ok {
			return v
		}
		if env != nil {
			if v, ok := env.value(name); ok {
				return v
			}
		}
		if hasFallback {
			return fallback
		}
		missing = append(missing, name)
		return match
	})
	return out, missing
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
		out = append(out, KV{Name: n, Value: v, Description: k.Description, Enabled: true})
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
	rawURL, missing := resolve(r.URL, env, reqVars)
	if len(missing) > 0 {
		res.Err = fmt.Errorf("缺少变量：%s", strings.Join(missing, ", "))
		return res
	}
	if strings.TrimSpace(rawURL) == "" {
		res.Err = fmt.Errorf("地址不能为空")
		return res
	}
	// Query parameters are appended from the enabled rows, leaving any
	// query already in the URL untouched.
	if ps := resolveKVs(r.Params, env, reqVars); len(ps) > 0 {
		u, err := url.Parse(rawURL)
		if err != nil {
			res.Err = fmt.Errorf("地址格式错误：%w", err)
			return res
		}
		q := u.Query()
		for _, p := range ps {
			q.Add(p.Name, p.Value)
		}
		u.RawQuery = q.Encode()
		rawURL = u.String()
	}
	res.URL = rawURL

	var body io.Reader
	switch r.BodyType {
	case "json", "text":
		b, _ := resolve(r.BodyRaw, env, reqVars)
		body = strings.NewReader(b)
	case "form":
		values := url.Values{}
		for _, k := range resolveKVs(r.Params, env, reqVars) {
			values.Add(k.Name, k.Value)
		}
		if len(values) == 0 {
			for _, f := range r.Fields {
				values.Add(f.Name, f.Example)
			}
		}
		body = strings.NewReader(values.Encode())
	}
	if r.BodyType == "json" && !json.Valid([]byte(func() string {
		b, _ := resolve(r.BodyRaw, env, reqVars)
		return b
	}())) {
		res.Err = fmt.Errorf("请求体不是合法 JSON")
		return res
	}

	method := strings.ToUpper(r.Method)
	if method == "" {
		method = "GET"
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		res.Err = fmt.Errorf("构造请求失败：%w", err)
		return res
	}
	for _, h := range resolveKVs(r.Headers, env, reqVars) {
		if h.Name != "" {
			httpReq.Header.Add(h.Name, h.Value)
		}
	}
	if r.BodyType == "json" && httpReq.Header.Get("Content-Type") == "" {
		httpReq.Header.Set("Content-Type", "application/json")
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

	start := time.Now()
	resp, err := cli.Do(httpReq.WithContext(requestCtx))
	res.Duration = time.Since(start)
	if err != nil {
		res.Err = fmt.Errorf("请求失败：%w", err)
		return res
	}
	defer resp.Body.Close()
	b, err := readResponseBody(resp.Body, 1<<20, onChunk)
	if err != nil {
		res.Err = fmt.Errorf("读响应失败：%w", err)
		return res
	}
	res.Status = resp.StatusCode
	res.StatusText = http.StatusText(resp.StatusCode)
	res.Body = string(b)
	res.Size = len(b)
	res.ContentType = resp.Header.Get("Content-Type")
	names := make([]string, 0, len(resp.Header))
	for n := range resp.Header {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		res.Headers = append(res.Headers, KV{Name: n, Value: strings.Join(resp.Header[n], ", "), Enabled: true})
	}
	evaluateAssertions(res, r.Assertions)
	return res
}

// readResponseBody reads at most limit bytes. With a callback it forwards each
// chunk as it arrives, which is what long-lived text/SSE responses need.
func readResponseBody(body io.Reader, limit int64, onChunk func([]byte)) ([]byte, error) {
	if onChunk == nil {
		return io.ReadAll(io.LimitReader(body, limit))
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
			return out.Bytes(), err
		}
	}
	return out.Bytes(), nil
}

func applyAuth(req *http.Request, r *Request, env *environment, vars []KV) error {
	val := func(s string) string {
		v, _ := resolve(s, env, vars)
		return v
	}
	switch r.AuthType {
	case "basic":
		req.SetBasicAuth(val(r.AuthUser), val(r.AuthPass))
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+val(r.AuthToken))
	case "apikey":
		key, value := val(r.AuthKey), val(r.AuthValue)
		if key == "" {
			return fmt.Errorf("API Key 的名称不能为空")
		}
		if strings.EqualFold(r.AuthIn, "query") {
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
		return false, "表达式为空"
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
		return false, "不支持的表达式"
	}
}

func containsAssertion(body, expr string) (bool, string) {
	_, raw, ok := strings.Cut(expr, "contains")
	if !ok {
		return false, "缺少 contains"
	}
	want := strings.Trim(strings.TrimSpace(raw), `"'`)
	if want == "" {
		return false, "缺少比较值"
	}
	if strings.Contains(body, want) {
		return true, ""
	}
	return false, fmt.Sprintf("正文不含 %q", want)
}

func jsonAssertion(body, expr string) (bool, string) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		return false, "响应不是 JSON 对象"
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
		return false, "缺少比较运算符"
	}
	parts := strings.Split(strings.TrimSpace(path), ".")
	var cur any = doc
	for _, p := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return false, fmt.Sprintf("字段 %s 不存在", path)
		}
		cur, ok = m[p]
		if !ok {
			return false, fmt.Sprintf("字段 %s 不存在", path)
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
		return equal, fmt.Sprintf("%s = %q，期望 %q", path, got, rhs)
	case "!==", "!=":
		return !equal, fmt.Sprintf("%s = %q，不应等于 %q", path, got, rhs)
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
				return false, "比较值不是数字"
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
			return pass, fmt.Sprintf("实际 %v，期望 %s %v", left, op, right)
		}
	}
	return false, "不支持的比较运算符"
}
