package model

import (
	"fmt"
	"strings"
	"time"

	"api-doc-mygo/internal/i18n"
)

// AssertionOutcome is one evaluated assertion: what it was called, the
// expression that ran, and the reason when it did not pass.
type AssertionOutcome struct {
	Name   string
	Expr   string
	Detail string
	Pass   bool
}

// Result is the outcome of one send, kept for the response pane and history.
type Result struct {
	Status      int
	StatusText  string
	Duration    time.Duration
	Size        int
	Body        string
	Raw         []byte
	Binary      bool
	Headers     []KV
	ContentType string
	Proto       string
	TLS         string
	Host        string
	Truncated   bool
	Err         error
	URL         string
	Method      string
	At          time.Time
	Passed      int
	Failed      int
	Failures    []string
	// Assertions keeps one row per assertion, pass or fail, so the response
	// pane can show the whole list instead of only what failed. Failures stays
	// for the runner and history, which only summarize.
	Assertions  []AssertionOutcome
	ScriptErr   string
	Code        string
	Messages    []string
	Stream      bool
	Trailers    []KV
	RespHeaders []KV

	Root     string
	RootName string
	ReqID    string
	ReqName  string
}

// Summary is the one-line response summary.
func (r *Result) Summary() string {
	if r.Err != nil {
		return i18n.T("请求失败")
	}
	return fmt.Sprintf("%d %s · %d ms · %s", r.Status, r.StatusText, r.Duration.Milliseconds(), FormatBytes(r.Size))
}

// Timing is the summary without the status code.
func (r *Result) Timing() string {
	return fmt.Sprintf("%d ms · %s", r.Duration.Milliseconds(), FormatBytes(r.Size))
}

// Connection is the protocol/TLS/host line shown in the response header.
func (r *Result) Connection() string {
	parts := []string{}
	if r.Proto != "" {
		parts = append(parts, r.Proto)
	}
	if r.TLS != "" {
		parts = append(parts, r.TLS)
	}
	if r.Host != "" {
		parts = append(parts, r.Host)
	}
	if len(parts) == 0 {
		return i18n.T("未连接")
	}
	return strings.Join(parts, " · ")
}

// FormatBytes renders a byte count for the response pane.
func FormatBytes(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1<<20 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

// NewRequest returns the default blank request.
func NewRequest() *Request {
	return &Request{
		Method: "GET", URL: "http://127.0.0.1:2027/echo",
		Params: []KV{{Enabled: true}}, Headers: []KV{{Enabled: true}},
		Vars: []KV{{Enabled: true}}, BodyType: "none", AuthType: "none",
		TimeoutSec: 0,
	}
}
