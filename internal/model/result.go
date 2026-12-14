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

	// Params are the query parameters as they were actually sent (variables
	// resolved). Long ones are capped by the sender so one oversized value
	// cannot bloat the history file; ParamsTotal keeps the real count.
	Params      []KV
	ParamsTotal int
	ParamsTrunc bool

	Root     string
	RootName string
	// RootKey is a digest of the collection directory (set when the row is
	// written to history). Root holds only the last path element, so two
	// collections named alike could not be told apart; the key can. Runtime
	// only — the history file stores it, the live result does not need it.
	RootKey string
	ReqID   string
	ReqName string

	// Where the record came from, so history can answer 谁 / 什么时候 / 通过什么方式 /
	// 做了什么. At already answers 什么时候; these四个 cover the rest.
	// Actor is who asked for it (用户 / MCP 客户端), Channel how it was sent
	// (界面 / MCP / 批量), Action what was done (发送请求 / 批量运行 5 个请求),
	// Digest a one-line outcome for rows that have no single status code.
	Actor   string
	Channel string
	Action  string
	Digest  string
}

// Batch reports whether this record is a folded batch run rather than one send.
func (r *Result) Batch() bool {
	return r != nil && r.Method == "RUN"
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
		Method: "GET", URL: "",
		Params: []KV{{Enabled: true}}, Headers: []KV{{Enabled: true}},
		Vars: []KV{{Enabled: true}}, BodyType: "none", AuthType: "none",
		TimeoutSec: 0,
	}
}
