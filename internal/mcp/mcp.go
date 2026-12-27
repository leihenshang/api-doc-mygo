// Package mcp implements the transport-neutral JSON-RPC surface used by the
// MCP client. It deliberately owns no app state: the desktop layer registers
// tools whose handlers operate on collections.
package mcp

import (
	"bufio"
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"api-doc-mygo/internal/redact"
)

// Tool is one callable MCP tool.
type Tool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description"`
	Group       string         `json:"-"`
	Write       bool           `json:"-"`
	InputSchema map[string]any `json:"inputSchema"`
	Handler     func(args map[string]any) (string, error)
	// Annotations are the MCP standard hints a client reads before offering a
	// call to a model: readOnlyHint, destructiveHint, idempotentHint. They are
	// optional in the protocol; when the group and write flag say nothing more
	// than "this tool is a write", the hints still distinguish a delete from a
	// create.
	ReadOnly    bool `json:"-"`
	Destructive bool `json:"-"`
	Idempotent  bool `json:"-"`
}

// ToolError is a tool failure with a stable machine-readable code.
//
// The message stays human text (and is still translated), but a client must not
// have to match on it: "分组不存在：x" and "文档不存在：x" differ by one character
// in Chinese, and every wording change would break a caller. The code names the
// condition, the message explains it.
type ToolError struct {
	Code    string
	Message string
}

func (e *ToolError) Error() string { return e.Message }

// Error codes. They are part of the tool contract: adding one is a new value,
// changing or removing one breaks clients that branch on it.
const (
	CodeNotFound   = "NOT_FOUND"   // the named object does not exist
	CodeAmbiguous  = "AMBIGUOUS"   // the name matches more than one object
	CodeMissingArg = "MISSING_ARG" // a required argument was empty
	CodeInvalidArg = "INVALID_ARG" // an argument had the wrong value or shape
	CodeReadOnly   = "READ_ONLY"   // the write switch or the collection forbids it
	CodeConflict   = "CONFLICT"    // the write collided with existing state
	CodeFailed     = "FAILED"      // anything else; the message says what
)

// toolErr builds a ToolError.
func toolErr(code, msg string) *ToolError { return &ToolError{Code: code, Message: msg} }

// AuditEntry is one JSONL audit row. Arguments are redacted before storage.
type AuditEntry struct {
	Time       time.Time      `json:"time"`
	Tool       string         `json:"tool"`
	Args       map[string]any `json:"args,omitempty"`
	OK         bool           `json:"ok"`
	Error      string         `json:"error,omitempty"`
	DurationMs int64          `json:"durationMs"`
}

// auditRotateBytes is the size at which the JSONL audit file is rotated.
const auditRotateBytes = 2 << 20

// AuditLog stores recent calls in memory and appends JSONL to path.
type AuditLog struct {
	mu      sync.Mutex
	path    string
	entries []AuditEntry
	limit   int
	// file is held open across writes. Every call used to open, write and close
	// the same file; an agent loop can call tools many times a minute, and the
	// open/close pair is the expensive part. It is reopened after rotation,
	// Clear and Close.
	file *os.File
}

func NewAuditLog(path string) *AuditLog {
	return &AuditLog{path: path, limit: 500}
}

func (l *AuditLog) Record(e AuditEntry) {
	if l == nil {
		return
	}
	e.Args = redactMap(e.Args)
	// Redact here rather than trusting every caller: the entry is written to a
	// file the user can export, and one forgotten redact.Error upstream would
	// put a filesystem path in it.
	e.Error = redact.Message(e.Error)
	l.mu.Lock()
	l.entries = append(l.entries, e)
	if len(l.entries) > l.limit {
		l.entries = l.entries[len(l.entries)-l.limit:]
	}
	path := l.path
	l.mu.Unlock()
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	// Rotate at 2 MB: a long-running MCP session can log thousands of calls,
	// and an audit file nobody can open is not an audit. One previous file is
	// kept (path.1) — enough to cover "what happened just before".
	rotated := false
	if fi, err := os.Stat(path); err == nil && fi.Size() > auditRotateBytes {
		// The handle must be closed before the rename, or the next write goes
		// to the renamed file.
		l.mu.Lock()
		l.closeFileLocked()
		l.mu.Unlock()
		_ = os.Remove(path + ".1")
		_ = os.Rename(path, path+".1")
		rotated = true
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if rotated {
		l.closeFileLocked()
	}
	f, err := l.fileLocked()
	if err != nil {
		return
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		return
	}
	// Flush per row: an audit that loses the last calls on a crash is not an
	// audit. Sync on an open handle is still far cheaper than open+write+close,
	// and it keeps a reader (the tests, a tail) seeing what was just written.
	_ = f.Sync()
}

// fileLocked returns the open audit file, opening it on first use. The caller
// holds the lock.
func (l *AuditLog) fileLocked() (*os.File, error) {
	if l.file != nil {
		return l.file, nil
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	l.file = f
	return f, nil
}

func (l *AuditLog) closeFileLocked() {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}

// Close releases the audit file. Tests and shutdown call it; a running server
// keeps the handle for its lifetime.
func (l *AuditLog) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	err := error(nil)
	if l.file != nil {
		err = l.file.Close()
		l.file = nil
	}
	return err
}

func (l *AuditLog) Recent(n int) []AuditEntry {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if n <= 0 || n > len(l.entries) {
		n = len(l.entries)
	}
	out := append([]AuditEntry(nil), l.entries[len(l.entries)-n:]...)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	// Never nil: get_audit serializes this, and null where the schema promises
	// an array makes stricter clients fail on an empty log.
	if out == nil {
		out = []AuditEntry{}
	}
	return out
}

func (l *AuditLog) Clear() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.entries = nil
	l.closeFileLocked()
	path := l.path
	l.mu.Unlock()
	if path != "" {
		_ = os.Remove(path)
	}
}

func (l *AuditLog) Export() string {
	if l == nil {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var b strings.Builder
	for _, e := range l.entries {
		data, _ := json.Marshal(e)
		b.Write(data)
		b.WriteByte('\n')
	}
	return b.String()
}

// sensitiveHeaderNames are the header names whose value is a credential. A
// header row is {name, value}, so the key-based check above never fires on it;
// the row's own name decides.
var sensitiveHeaderNames = map[string]bool{
	"authorization":       true,
	"proxy-authorization": true,
	"x-api-key":           true,
	"api-key":             true,
	"apikey":              true,
	"x-auth-token":        true,
	"x-access-token":      true,
	"cookie":              true,
	"set-cookie":          true,
}

// sensitiveWords are the fragments that make a key name a credential. A key or
// a header/var row whose name holds one of them is redacted: a custom header
// like X-Custom-Auth or a var row like dbPassword carries a secret without
// being named exactly after one.
var sensitiveWords = []string{
	"token", "password", "passwd", "pwd", "secret", "authorization",
	"apikey", "api_key", "credential", "cookie", "session", "auth",
}

// SensitiveName reports whether a key or row name names a credential. The sync
// diagnostics scrubber shares this list with the audit log so the two cannot
// drift apart.
func SensitiveName(name string) bool { return sensitiveName(name) }

func sensitiveName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	if sensitiveHeaderNames[lower] {
		return true
	}
	for _, w := range sensitiveWords {
		if strings.Contains(lower, w) {
			return true
		}
	}
	// A bare "key" suffix (accessKey, privateKey, x-key) is a credential too;
	// the word "key" alone would redact keys such as keyboard.
	return strings.HasSuffix(lower, "key") || strings.HasSuffix(lower, "_key") || strings.HasSuffix(lower, "-key")
}

// redactJSONString redacts a string that embeds a JSON object or array, such as
// bodyRaw: {"password":"…"}. It returns ok=false when the string is not JSON
// or when nothing inside it was redacted, so the original text and its
// formatting survive otherwise.
func redactJSONString(s string) (string, bool) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') {
		return "", false
	}
	var v any
	if err := json.Unmarshal([]byte(trimmed), &v); err != nil {
		return "", false
	}
	red := redactValue(v)
	if reflect.DeepEqual(red, v) {
		return "", false
	}
	b, err := json.Marshal(red)
	if err != nil {
		return "", false
	}
	return string(b), true
}

func redactMap(in map[string]any) map[string]any {
	return redactMapCtx(in, false)
}

// redactMapCtx redacts a map. rowRedacts is carried in from an enclosing
// credential row, so a nested `value` under {name: "dbPassword"} is covered by
// the row's name instead of the inner map having to name it again.
func redactMapCtx(in map[string]any, rowRedacts bool) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	// A {name: "Authorization", value: "Bearer …"} or {name: "dbPassword",
	// value: "…"} row carries its credential in `value`, which is not a
	// sensitive key name on its own.
	if raw, ok := in["name"]; ok {
		if h, ok := raw.(string); ok && sensitiveName(h) {
			rowRedacts = true
		}
	}
	if raw, ok := in["secret"]; ok {
		if b, ok := raw.(bool); ok && b {
			rowRedacts = true
		}
	}
	for k, v := range in {
		lower := strings.ToLower(k)
		if sensitiveName(lower) {
			out[k] = "[REDACTED]"
			continue
		}
		if rowRedacts && lower == "value" {
			out[k] = "[REDACTED]"
			continue
		}
		// A caller may pass an absolute directory as an argument; the audit
		// file is exported and read outside the app, so keep only the name.
		if s, ok := v.(string); ok && looksLikeAbsPath(s) {
			out[k] = redact.Path(s)
			continue
		}
		out[k] = redactValueCtx(v, rowRedacts)
	}
	return out
}

// looksLikeAbsPath reports whether a string argument is an absolute path, which
// the audit record reduces to its last element rather than storing whole.
func looksLikeAbsPath(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, `\\`) {
		return true
	}
	return len(s) > 2 && s[1] == ':' && (s[2] == '\\' || s[2] == '/')
}

func redactValue(v any) any {
	return redactValueCtx(v, false)
}

func redactValueCtx(v any, rowRedacts bool) any {
	switch x := v.(type) {
	case string:
		// A string that embeds JSON (bodyRaw) can carry a credential named by
		// its own keys; parse and redact it so the audit file keeps the shape
		// without the secret. Otherwise only paths are rewritten.
		if s, ok := redactJSONString(x); ok {
			return s
		}
		return redact.Message(x)
	case map[string]any:
		return redactMapCtx(x, rowRedacts)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = redactValueCtx(item, rowRedacts)
		}
		return out
	default:
		return v
	}
}

// mcpInstructions is the one-time note initialize returns: results are JSON and
// errors carry a machine-readable code. Kept out of the 41 tool descriptions.
const mcpInstructions = "api-doc-mygo：集合/请求/文档/环境/Mock 的读写工具。工具返回 JSON（export_markdown 除外）；失败时 isError=true 且 structuredContent.code 为 NOT_FOUND/AMBIGUOUS/MISSING_ARG/INVALID_ARG/READ_ONLY/CONFLICT/FAILED。写工具需在桌面端开启写开关并确认。"

// Server serves MCP over HTTP. A client POSTs JSON-RPC 2.0 requests to Path.
type Server struct {
	Token      string
	ReadOnly   bool
	Groups     []string
	AllowTools []string
	Origins    []string
	Audit      *AuditLog
	Confirm    func(tool string, args map[string]any) bool
	// Guard runs before Confirm on a write, so a call the switches already
	// refuse is answered with its real error instead of asking the user to
	// approve a write that cannot happen.
	Guard       func(tool string, args map[string]any) error
	ServerName  string
	ServerVer   string
	mu          sync.Mutex
	tools       []Tool
	toolByName  map[string]Tool
	initialized bool
}

func NewServer() *Server {
	s := &Server{
		ServerName: "api-doc-mygo",
		ServerVer:  "0.1.2",
		Audit:      NewAuditLog(""),
	}
	s.rebuild()
	return s
}

func (s *Server) SetTools(tools []Tool) {
	s.mu.Lock()
	s.tools = append([]Tool(nil), tools...)
	s.mu.Unlock()
	s.rebuild()
}

func (s *Server) rebuild() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.toolByName = make(map[string]Tool, len(s.tools))
	for _, t := range s.tools {
		s.toolByName[t.Name] = t
	}
}

func (s *Server) Tools() []Tool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Tool, 0, len(s.tools))
	for _, t := range s.tools {
		if s.visibleLocked(t) {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *Server) visibleLocked(t Tool) bool {
	if s.ReadOnly && t.Write {
		return false
	}
	if len(s.Groups) > 0 && !contains(s.Groups, t.Group) {
		return false
	}
	if len(s.AllowTools) > 0 && !contains(s.AllowTools, t.Name) {
		return false
	}
	return true
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", s.handleMCP)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	return mux
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.Header().Set("Allow", "POST")
		http.Error(w, "use POST for MCP JSON-RPC", http.StatusMethodNotAllowed)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.originAllowed(r.Header.Get("Origin")) {
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return
	}
	if !s.authorized(r.Header.Get("Authorization")) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="api-doc-mygo"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var body []byte
	body, _ = io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
	// A batch arrives as a JSON array. Decoding it into one request failed with
	// "parse error", which reads as a broken service; say what actually
	// happened. MCP itself never sends batches, so refusing is enough.
	if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 && trimmed[0] == '[' {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32600, Message: "batch requests are not supported"}})
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
		return
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32600, Message: "invalid request"}})
		return
	}
	if strings.HasPrefix(req.Method, "notifications/") {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	result, rerr := s.call(req)
	if rerr != nil {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: rerr})
		return
	}
	writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result})
}

func (s *Server) call(req rpcRequest) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		s.mu.Lock()
		s.initialized = true
		s.mu.Unlock()
		// Answer with the client's version when it is one we speak, otherwise
		// with our own; the spec has the client decide to continue or leave
		// based on that, and replying with a constant gave it nothing to
		// negotiate.
		version := "2024-11-05"
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 && json.Unmarshal(req.Params, &p) == nil && supportedProtocol(p.ProtocolVersion) {
			version = p.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": s.ServerName, "version": s.ServerVer},
			"instructions":    mcpInstructions,
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": toolListing(s.Tools())}, nil
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
			return nil, &rpcError{Code: -32602, Message: "tools/call needs name and arguments"}
		}
		return s.callTool(p.Name, p.Arguments)
	default:
		return nil, &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
}

func (s *Server) callTool(name string, args map[string]any) (any, *rpcError) {
	s.mu.Lock()
	tool, ok := s.toolByName[name]
	visible := ok && s.visibleLocked(tool)
	s.mu.Unlock()
	if !ok || !visible {
		return nil, &rpcError{Code: -32602, Message: "tool not available: " + name}
	}
	if tool.Write && s.Guard != nil {
		if err := s.Guard(name, args); err != nil {
			// Refused before the dialog: asking the user to approve a write the
			// switches forbid makes them approve, then learn it failed.
			start := time.Now()
			s.Audit.Record(AuditEntry{
				Time: start, Tool: name, Args: args, OK: false,
				Error: redact.Error(err), DurationMs: time.Since(start).Milliseconds(),
			})
			return toolError(redact.Error(err), err), nil
		}
	}
	if tool.Write && s.Confirm != nil && !s.Confirm(name, args) {
		// A refused write is exactly what an audit log is for, and it used to
		// leave no trace at all.
		s.Audit.Record(AuditEntry{
			Time: time.Now(), Tool: name, Args: args, OK: false,
			Error: "已拒绝写操作：" + name,
		})
		return toolText("已拒绝写操作：" + name), nil
	}
	start := time.Now()
	text, err := tool.Handler(args)
	entry := AuditEntry{Time: start, Tool: name, Args: args, OK: err == nil, DurationMs: time.Since(start).Milliseconds()}
	if err != nil {
		// The handler's error is the OS's own text most of the time, and an
		// os error names the file it failed on. The audit log and the client
		// both read this field, so the path is reduced to its last element
		// before it leaves the process.
		entry.Error = redact.Error(err)
	}
	s.Audit.Record(entry)
	if err != nil {
		return toolError(entry.Error, err), nil
	}
	return toolText(text), nil
}

func toolText(text string) map[string]any {
	out := map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}
	// Every tool but export_markdown answers with JSON. When it parses, the same
	// value goes out as structuredContent: a client can then read fields instead
	// of parsing content[].text, while a plain-text tool keeps working unchanged.
	if v, ok := structuredPayload(text); ok {
		out["structuredContent"] = v
	}
	return out
}

// structuredPayload returns the decoded JSON value, or ok=false when the text is
// not a single JSON document (export_markdown returns Markdown).
func structuredPayload(text string) (any, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') {
		return nil, false
	}
	var v any
	if err := json.Unmarshal([]byte(trimmed), &v); err != nil {
		return nil, false
	}
	return v, true
}

// toolError renders a tool failure. The text keeps the human message, and
// structuredContent carries {code, message} so a client can branch on the code
// instead of matching Chinese text. Both are filled: a client that only reads
// content[].text still sees what went wrong.
func toolError(message string, err error) map[string]any {
	code := CodeFailed
	var te *ToolError
	if errors.As(err, &te) && te.Code != "" {
		code = te.Code
	}
	return map[string]any{
		"content":           []any{map[string]any{"type": "text", "text": message}},
		"structuredContent": map[string]any{"code": code, "message": message},
		"isError":           true,
	}
}

func (s *Server) authorized(header string) bool {
	if s.Token == "" { // 空令牌一律拒绝，漏设 Token 的路径不能变成无鉴权服务
		return false
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	got := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.Token)) == 1
}

// originAllowed decides whether a request's Origin may call the server. A
// request without Origin is not from a browser and is always allowed; a request
// with one is refused unless the list names it, and an empty list refuses all
// of them — the panel says "leave empty to refuse every browser origin".
func (s *Server) originAllowed(origin string) bool {
	if origin == "" {
		return true
	}
	for _, allowed := range s.Origins {
		if allowed == "*" || strings.EqualFold(strings.TrimSpace(allowed), strings.TrimSpace(origin)) {
			return true
		}
	}
	return false
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), v) {
			return true
		}
	}
	return false
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func writeRPC(w http.ResponseWriter, resp rpcResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

// Listen starts an HTTP server and returns its address. Callers own Close.
func Listen(addr string, handler http.Handler) (net.Listener, *http.Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	return ln, srv, nil
}

// ReadAuditFile reads the JSONL audit file, newest first.
func ReadAuditFile(path string, limit int) ([]AuditEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []AuditEntry
	sc := bufio.NewScanner(f)
	// A row carrying a bodyRaw can exceed the scanner's default 64 KB line cap;
	// the line was dropped whole and the audit lost the call. Same 4 MB as the
	// HTTP request cap, which is the largest row a call can produce.
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	for sc.Scan() {
		var e AuditEntry
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			out = append(out, e)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, sc.Err()
}

// Config is the JSON file the MCP panel edits. It intentionally excludes the
// token, which lives in settings.json.
type Config struct {
	Roots    []string `json:"roots"`
	Writable bool     `json:"writable"`
	// ReadOnly lists collections that stay read-only even when Writable is on.
	// Empty means every accessible collection may be written.
	ReadOnly []string `json:"readOnly,omitempty"`
}

func LoadConfig(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	return c, json.Unmarshal(b, &c)
}

func SaveConfig(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	// Write a temporary file next to the target and rename it over: a crash
	// mid-write left an empty mcp.json, and an empty whitelist means "every
	// collection is visible" — the failure opened access instead of closing it.
	tmp, err := os.CreateTemp(filepath.Dir(path), "mcp-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(name)
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

func (s *Server) String() string {
	return fmt.Sprintf("mcp tools=%d readonly=%v", len(s.Tools()), s.ReadOnly)
}

// ServeStdio runs the JSON-RPC loop over a reader/writer pair, one message per
// line. It is what a standalone `mcpserver` process uses: same server, same
// tool handlers, no HTTP listener and no browser-origin concerns.
func (s *Server) ServeStdio(r io.Reader, w io.Writer) error {
	sc := bufio.NewScanner(r)
	// Tool arguments can carry a document body or a base64 image; the default
	// 64 KB scanner limit is far too small for either.
	sc.Buffer(make([]byte, 0, 64*1024), 16<<20)
	enc := json.NewEncoder(w)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		if len(line) > 0 && line[0] == '[' {
			// See handleMCP: a batch is an array and would otherwise be
			// reported as a parse error.
			_ = enc.Encode(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32600, Message: "batch requests are not supported"}})
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			_ = enc.Encode(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		// Notifications carry no id and get no reply.
		if req.ID == nil {
			if req.Method != "" {
				_, _ = s.call(req)
			}
			continue
		}
		result, rerr := s.call(req)
		resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
		if rerr != nil {
			resp.Error = rerr
		} else {
			resp.Result = result
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return sc.Err()
}

// supportedProtocols are the MCP revisions whose request shapes this server
// implements. A client asking for anything else gets the most recent one here.
var supportedProtocols = map[string]bool{
	"2024-11-05": true,
	"2025-03-26": true,
	"2025-06-18": true,
}

func supportedProtocol(v string) bool { return supportedProtocols[v] }
