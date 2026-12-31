package Send

// 发送计划：变量解析一次，把地址、请求头、请求体、认证和客户端规则固定下来。
// 普通发送与压测共用同一段组装代码，压测只重复执行这份计划。

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/model"
)

// Plan is one fully assembled request: variables resolved once, so executing
// it again sends exactly the same bytes. It holds no script or assertion, and
// executing it never touches the response of an execution before this one.
type Plan struct {
	Method  string
	URL     string
	Header  http.Header
	Body    []byte
	Timeout time.Duration

	client  *http.Client
	hasBody bool
}

// target is the resolved address plus the parameter rows that reached the wire.
type target struct {
	rawURL string
	params []KV
	total  int
	trunc  bool
}

// BuildPlan resolves the request's variables once and returns a read-only send
// plan. vars is the variable layer to use, normally r.Vars; pre-scripts do not
// run here, so a request that needs one must run it before calling.
func BuildPlan(r *Request, env *environment, vars []KV, client *http.Client) (*Plan, error) {
	tg, err := resolveTarget(r, env, vars)
	if err != nil {
		return nil, err
	}
	return newPlan(r, env, vars, tg, client)
}

// resolveTarget resolves the URL and appends the enabled parameter rows,
// skipping any row whose name and value are already in the URL: the editor
// keeps the two in sync, so appending blindly sent ?page=2&page=2.
func resolveTarget(r *Request, env *environment, vars []KV) (target, error) {
	tg := target{rawURL: r.URL}
	rawURL, missing := ResolveForRequest(r.URL, r, env, vars)
	missing = append(missing, missingFromRequestTexts(r, env, vars)...)
	if len(missing) > 0 {
		return tg, fmt.Errorf(i18n.T("缺少变量：%s"), strings.Join(dedupeNames(missing), ", "))
	}
	if strings.TrimSpace(rawURL) == "" {
		return tg, errors.New(i18n.T("地址不能为空"))
	}
	// Inherited params merge by name with request params; the request wins.
	// A row without a name is a draft line in the editor table, not a
	// parameter: sending it puts a bare "=value" on the wire.
	ps := filterNamedKVs(ResolveKVsForRequest(mergeParams(r.DefaultParams, r.Params), r, env, vars))
	if len(ps) > 0 {
		tg.params, tg.total, tg.trunc = CapParams(ps)
		u, err := url.Parse(rawURL)
		if err != nil {
			return tg, fmt.Errorf(i18n.T("地址格式错误：%w"), err)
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
	tg.rawURL = rawURL
	return tg, nil
}

// newPlan assembles the body, headers, auth and client rules once. The client
// passed in is never modified: per-request TLS and redirect rules work on a
// copy, so several plans can share one client.
func newPlan(r *Request, env *environment, vars []KV, tg target, client *http.Client) (*Plan, error) {
	var body []byte
	var hasBody bool
	var contentType string
	switch r.BodyType {
	case "json", "text", "raw":
		b, _ := ResolveForRequest(r.BodyRaw, r, env, vars)
		body, hasBody = []byte(b), true
	case "form":
		values := url.Values{}
		formRows := ResolveKVsForRequest(r.BodyForm, r, env, vars)
		for _, k := range formRows {
			values.Add(k.Name, k.Value)
		}
		// An empty form no longer borrows the query parameters. That fallback
		// silently sent `page=2` as a form field when the user had picked
		// "form" and written nothing, which is a different request than the one
		// on screen. An empty form body is what was asked for.
		body, hasBody = []byte(values.Encode()), true
		contentType = "application/x-www-form-urlencoded"
	case "multipart":
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for _, k := range ResolveKVsForRequest(r.BodyForm, r, env, vars) {
			if k.Name == "" {
				continue
			}
			if k.Type == "file" && strings.TrimSpace(k.Value) != "" {
				path := filepath.Clean(k.Value)
				info, statErr := os.Stat(path)
				if statErr != nil {
					return nil, fmt.Errorf(i18n.T("读取文件 %s：%w"), k.Value, statErr)
				}
				if info.IsDir() {
					return nil, fmt.Errorf(i18n.T("文件字段 %s 指向目录：%s"), k.Name, k.Value)
				}
				if info.Size() > MaxUploadBytes {
					return nil, fmt.Errorf(i18n.T("文件 %s 为 %s，超过单文件 %s 上限"),
						filepath.Base(path), model.FormatBytes(int(info.Size())), model.FormatBytes(int(MaxUploadBytes)))
				}
				f, err := os.Open(path)
				if err != nil {
					return nil, fmt.Errorf(i18n.T("读取文件 %s：%w"), k.Value, err)
				}
				part, err := mw.CreateFormFile(k.Name, filepath.Base(k.Value))
				if err == nil {
					_, err = io.Copy(part, f)
				}
				_ = f.Close()
				if err != nil {
					return nil, fmt.Errorf(i18n.T("写入 multipart：%w"), err)
				}
				continue
			}
			if err := mw.WriteField(k.Name, k.Value); err != nil {
				return nil, fmt.Errorf(i18n.T("写入 multipart：%w"), err)
			}
		}
		if err := mw.Close(); err != nil {
			return nil, fmt.Errorf(i18n.T("写入 multipart：%w"), err)
		}
		body, hasBody = buf.Bytes(), true
		contentType = mw.FormDataContentType()
	}
	if r.BodyType == "json" && !json.Valid(body) {
		return nil, errors.New(i18n.T("请求体不是合法 JSON"))
	}

	method := strings.ToUpper(r.Method)
	if method == "" {
		method = "GET"
	}
	// The template request only exists to give the header map, the URL after
	// auth injection and the request construction a single home; it is never
	// sent. Executions rebuild an identical request from the plan.
	var reader io.Reader
	if hasBody {
		reader = bytes.NewReader(body)
	}
	tmpl, err := http.NewRequestWithContext(context.Background(), method, tg.rawURL, reader)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("构造请求失败：%w"), err)
	}
	for _, h := range ResolveKVsForRequest(r.DefaultHeaders, r, env, vars) {
		if h.Name != "" {
			tmpl.Header.Set(h.Name, h.Value)
		}
	}
	for _, h := range ResolveKVsForRequest(r.Headers, r, env, vars) {
		if h.Name != "" {
			tmpl.Header.Set(h.Name, h.Value)
		}
	}
	if tmpl.Header.Get("Content-Type") == "" {
		switch r.BodyType {
		case "json":
			tmpl.Header.Set("Content-Type", "application/json")
		case "form", "multipart":
			tmpl.Header.Set("Content-Type", contentType)
		}
	}
	// The injected key names are for callers that mirror the URL back into a
	// parameter table; the send path writes no URL back, so it ignores them.
	if _, err := ApplyAuth(tmpl, r, env, vars); err != nil {
		return nil, err
	}

	timeout := r.TimeoutSec
	if timeout <= 0 {
		timeout = 20
	}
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
	cp := *cli
	if r.FollowRedirects != nil && !*r.FollowRedirects {
		cp.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	} else {
		cp.CheckRedirect = redirectPolicy(r.MaxRedirects)
	}
	return &Plan{
		Method:  method,
		URL:     tmpl.URL.String(),
		Header:  tmpl.Header,
		Body:    body,
		Timeout: time.Duration(timeout) * time.Second,
		client:  &cp,
		hasBody: hasBody,
	}, nil
}

// newRequest builds a fresh request for one execution. Header and body are
// copied per execution, which is what makes a plan reusable from many
// goroutines.
func (p *Plan) newRequest(ctx context.Context) (*http.Request, error) {
	var reader io.Reader
	if p.hasBody {
		reader = bytes.NewReader(p.Body)
	}
	req, err := http.NewRequestWithContext(ctx, p.Method, p.URL, reader)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("构造请求失败：%w"), err)
	}
	req.Header = p.Header.Clone()
	return req, nil
}

// CloseIdleConnections closes the idle connections of the client this plan
// executes with. A per-request insecure TLS option gives the plan a client of
// its own with a cloned transport, which the shared client never sees; the
// caller closes it when the run ends instead of leaving idle connections to
// time out on their own.
func (p *Plan) CloseIdleConnections() {
	if p == nil || p.client == nil {
		return
	}
	p.client.CloseIdleConnections()
}

// MaxPlanBodyBytes is how much of a response body one load-test execution
// reads before closing the connection. The bytes are discarded, never kept.
const MaxPlanBodyBytes int64 = 1 << 20

// FailKind says why one execution failed. FailNone means a response arrived;
// FailCancelled means the caller cancelled it, which a manual stop is.
type FailKind string

const (
	FailNone        FailKind = ""
	FailTimeout     FailKind = "timeout"
	FailConnect     FailKind = "connect"
	FailInterrupted FailKind = "interrupted"
	FailOther       FailKind = "other"
	FailCancelled   FailKind = "cancelled"
)

// PlanResult is everything one execution reports: no body, no headers, no
// script or assertion outcome.
type PlanResult struct {
	Status  int
	Elapsed time.Duration
	Bytes   int64
	Kind    FailKind
	Err     error
}

// SendPlan executes a plan once. The response body is read and thrown away up
// to MaxPlanBodyBytes; a longer body ends the read and closes the connection,
// which still counts as a finished request. The caller's ctx cancels the
// request immediately, so a manual stop is distinguishable from a timeout.
func SendPlan(ctx context.Context, p *Plan) PlanResult {
	var res PlanResult
	reqCtx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()
	req, err := p.newRequest(reqCtx)
	if err != nil {
		res.Kind = FailOther
		res.Err = err
		return res
	}
	start := time.Now()
	resp, err := p.client.Do(req)
	if err != nil {
		res.Elapsed = time.Since(start)
		res.Kind = classifyFail(err)
		res.Err = err
		return res
	}
	res.Status = resp.StatusCode
	n, readErr := io.Copy(io.Discard, io.LimitReader(resp.Body, MaxPlanBodyBytes+1))
	if n > MaxPlanBodyBytes {
		res.Bytes = MaxPlanBodyBytes
		// Closing before EOF drops the connection instead of draining a body
		// nobody reads; cancelling the request context makes that immediate.
		_ = resp.Body.Close()
		cancel()
	} else {
		res.Bytes = n
		_ = resp.Body.Close()
	}
	res.Elapsed = time.Since(start)
	if readErr != nil {
		res.Kind = classifyFail(readErr)
		res.Err = readErr
	}
	return res
}

// classifyFail sorts a send error into the load-test failure buckets. Context
// cancellation is checked first: a manual stop must not look like a timeout.
func classifyFail(err error) FailKind {
	switch {
	case errors.Is(err, context.Canceled):
		return FailCancelled
	case errors.Is(err, context.DeadlineExceeded):
		return FailTimeout
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return FailTimeout
	}
	if isConnectFail(err) {
		return FailConnect
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET) {
		return FailInterrupted
	}
	var op *net.OpError
	if errors.As(err, &op) && (op.Op == "read" || op.Op == "write") {
		return FailInterrupted
	}
	return FailOther
}

// isConnectFail covers the ways a connection never gets established: name
// resolution, refused or unreachable dial, TLS handshake and certificate checks.
func isConnectFail(err error) bool {
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return true
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return true
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}
	var record tls.RecordHeaderError
	if errors.As(err, &record) {
		return true
	}
	var verify *tls.CertificateVerificationError
	if errors.As(err, &verify) {
		return true
	}
	var unknown x509.UnknownAuthorityError
	if errors.As(err, &unknown) {
		return true
	}
	var hostname x509.HostnameError
	if errors.As(err, &hostname) {
		return true
	}
	var invalid x509.CertificateInvalidError
	if errors.As(err, &invalid) {
		return true
	}
	return false
}

// NewLoadtestClient builds the client for one load test: the same proxy,
// certificate and TLS options as the shared client, connection reuse sized to
// the concurrency, and an in-memory cookie jar (nil keeps only what servers
// set during the test). The client's own timeout stays off: every request
// carries its own timeout in the plan, and a 60-second client cap would cut a
// longer request short.
func NewLoadtestClient(o ClientOptions, concurrency int, jar http.CookieJar) (*http.Client, error) {
	o.PersistCookies = false
	o.CookiesPath = ""
	cli, err := NewHTTPClient(o)
	if err != nil {
		return nil, err
	}
	cli.Timeout = 0
	if tr, ok := cli.Transport.(*http.Transport); ok && concurrency > 0 {
		tr.MaxIdleConnsPerHost = concurrency
		tr.MaxIdleConns = concurrency
	}
	if jar == nil {
		jar = NewCookieJar(false, "")
	}
	cli.Jar = jar
	return cli, nil
}

// IsolatedJar copies the cookies that apply to target out of src into a new
// in-memory jar. The source jar is only read: cookies a server sets during a
// load test stay in the copy and are dropped with it, and nothing is written
// to disk.
func IsolatedJar(src http.CookieJar, target *url.URL) *CookieJar {
	jar := NewCookieJar(false, "")
	if src == nil || target == nil {
		return jar
	}
	jar.SetCookies(target, src.Cookies(target))
	return jar
}
