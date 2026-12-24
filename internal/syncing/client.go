// Package syncing is the mygo verification build's minimal, protocol-faithful
// sync implementation: it speaks the same wire contract as the desktop client
// and the server (share/syncapi) and applies changes to the same collection
// layout, including conflict copies and the document-asset pipeline.
package syncing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	syncapi "github.com/leihenshang/api-doc-go-share/syncapi"
)

// Protocol types are aliases of the shared wire contract, so a field added on
// either end cannot drift: the compiler sees one definition.
type (
	Meta     = syncapi.Meta
	State    = syncapi.State
	Item     = syncapi.Item
	Changes  = syncapi.Changes
	Snapshot = syncapi.Snapshot
	Op       = syncapi.Op
	OpResult = syncapi.OpResult
	PushReq  = syncapi.PushReq
	PushResp = syncapi.PushResp
	Payload  = syncapi.Payload
)

// 线协议常量别名：字符串真源在 syncapi，调用方不再手写字面量。
const (
	TypeGroup        = syncapi.TypeGroup
	TypeAPI          = syncapi.TypeAPI
	TypeDoc          = syncapi.TypeDoc
	TypeExample      = syncapi.TypeExample
	TypeVariable     = syncapi.TypeVariable
	TypeVarEnv       = syncapi.TypeVarEnv
	TypeFieldMapping = syncapi.TypeFieldMapping
	TypeDefaults     = syncapi.TypeDefaults
	OpUpsert         = syncapi.OpUpsert
	OpDelete         = syncapi.OpDelete
	StatusOK         = syncapi.StatusOK
	StatusConflict   = syncapi.StatusConflict
	StatusRejected   = syncapi.StatusRejected
	// 变量作用域（Payload.Scope），与共享协议/服务端一致。
	VarScopeRequest = syncapi.VarScopeRequest
	VarScopeProject = syncapi.VarScopeProject
	VarScopeFolder  = syncapi.VarScopeFolder
)

// maxBody caps any sync response: a broken or hostile server must not be able
// to exhaust memory before the JSON decoder runs.
const maxBody = 32 << 20

// Client talks to /api/sync/* with a PAT.
type Client struct {
	BaseURL    string
	Token      string
	DeviceID   string
	DeviceName string
	HTTP       *http.Client
}

// NewClient validates and normalizes the server URL. Both http and https are
// accepted; plain http only gets a UI warning, because the PAT travels in an
// Authorization header on every call.
func NewClient(baseURL, token, deviceID, deviceName string) (*Client, error) {
	base, err := ValidateServerURL(baseURL)
	if err != nil {
		return nil, err
	}
	return &Client{
		BaseURL: base, Token: token,
		DeviceID: deviceID, DeviceName: deviceName,
		HTTP: &http.Client{Timeout: 60 * time.Second},
	}, nil
}

// ValidateServerURL accepts http and https addresses alike. Plain http is
// allowed on purpose; the UI shows a warning so the user can decide whether
// the token is safe on their network.
func ValidateServerURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("服务端地址为空")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("服务端地址无法解析: %w", err)
	}
	if u.Host == "" {
		return "", fmt.Errorf("服务端地址缺少主机名（需要形如 https://host:port）: %s", trimmed)
	}
	switch strings.ToLower(u.Scheme) {
	case "https", "http":
	default:
		return "", fmt.Errorf("服务端地址只支持 http/https: %s", trimmed)
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// UsesPlainHTTP reports whether raw is an http:// address. The UI uses it to
// show the "not encrypted" warning without re-parsing the draft everywhere.
func UsesPlainHTTP(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Scheme, "http")
}

// envelope is the server's uniform {code,msg,data} reply.
type envelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

// syncRetryDelays are the waits before the two retries of idempotent sync
// requests: 1 s after the first failure, 3 s after the second.
var syncRetryDelays = []time.Duration{time.Second, 3 * time.Second}

type retryableError struct{ err error }

func (e retryableError) Error() string { return e.err.Error() }
func (e retryableError) Unwrap() error { return e.err }

func (c *Client) do(method, path string, body any, out any) error {
	return c.doOnce(method, path, body, out)
}

func (c *Client) doRetry(method, path string, body any, out any) error {
	var err error
	for attempt := 0; ; attempt++ {
		err = c.doOnce(method, path, body, out)
		if err == nil {
			return nil
		}
		var retry retryableError
		if !errors.As(err, &retry) || attempt >= len(syncRetryDelays) {
			return err
		}
		time.Sleep(syncRetryDelays[attempt])
	}
}

func (c *Client) doOnce(method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.BaseURL+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return retryableError{fmt.Errorf("同步请求失败: %w", err)}
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		return retryableError{fmt.Errorf("同步请求失败: HTTP %d", resp.StatusCode)}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return retryableError{err}
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("响应解析失败: %s", truncate(string(raw), 200))
	}
	if env.Code != 200 {
		if env.Code >= 500 && env.Code < 600 {
			return retryableError{fmt.Errorf("服务端返回 %d: %s", env.Code, env.Msg)}
		}
		return fmt.Errorf("服务端返回 %d: %s", env.Code, env.Msg)
	}
	if out != nil && len(env.Data) > 0 {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}

// Meta negotiates capabilities. /api/meta is public but sending the token is
// harmless and keeps one code path.
func (c *Client) Meta() (*Meta, error) {
	var m Meta
	if err := c.do(http.MethodGet, "/api/meta", nil, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// CheckProtocol refuses a server whose sync protocol predates this build's
// minimum. A newer server is fine: unknown fields are ignored by design.
func CheckProtocol(m *Meta) error {
	if m == nil {
		return errors.New("能力协商没有返回数据")
	}
	if m.SyncProto < syncapi.Proto {
		return fmt.Errorf("服务端同步协议 %d 低于本客户端要求的 %d，请升级服务端", m.SyncProto, syncapi.Proto)
	}
	return nil
}

// State reads the project cursor.
func (c *Client) State(projectID uint64) (*State, error) {
	var s State
	err := c.doRetry(http.MethodGet, fmt.Sprintf("/api/sync/state?project_id=%d", projectID), nil, &s)
	return &s, err
}

// StateCounts is the /sync/state reply when the client sends its local
// cursors: the same cursor fields plus the server's count of pending change
// rows. Pointers distinguish an old server (field absent) from a real zero.
type StateCounts struct {
	Cursor             int64 `json:"cursor"`
	OldestAvailable    int64 `json:"oldest_available"`
	GlobalCursor       int64 `json:"global_cursor,omitempty"`
	PendingCount       *int  `json:"pending_count,omitempty"`
	PendingGlobalCount *int  `json:"pending_global_count,omitempty"`
}

// StateSince reads the project cursor and, when the server supports it, the
// exact number of newer change rows since the client's cursors. The count is
// advisory: callers fall back to the cursor gap when both fields are nil.
func (c *Client) StateSince(projectID uint64, since, globalSince int64) (*StateCounts, error) {
	var s StateCounts
	path := fmt.Sprintf("/api/sync/state?project_id=%d&since=%d&global_since=%d", projectID, since, globalSince)
	err := c.doRetry(http.MethodGet, path, nil, &s)
	return &s, err
}

// Changes fetches one incremental page.
func (c *Client) Changes(projectID uint64, since int64, limit int) (*Changes, error) {
	var ch Changes
	err := c.doRetry(http.MethodGet,
		fmt.Sprintf("/api/sync/changes?project_id=%d&since=%d&limit=%d", projectID, since, limit), nil, &ch)
	return &ch, err
}

// Snapshot fetches one full page.
func (c *Client) Snapshot(projectID uint64, offset, limit int) (*Snapshot, error) {
	var sn Snapshot
	err := c.doRetry(http.MethodGet,
		fmt.Sprintf("/api/sync/snapshot?project_id=%d&offset=%d&limit=%d", projectID, offset, limit), nil, &sn)
	return &sn, err
}

// Push submits ops and returns the per-op verdicts.
func (c *Client) Push(req *PushReq) (*PushResp, error) {
	if req.DeviceID == "" {
		req.DeviceID = c.DeviceID
	}
	if req.DeviceName == "" {
		req.DeviceName = c.DeviceName
	}
	var pr PushResp
	err := c.doRetry(http.MethodPost, "/api/sync/push", req, &pr)
	return &pr, err
}

// Project is a server project entry for the binding picker.
type Project struct {
	ID    uint64 `json:"id"`
	Title string `json:"title"`
}

// Projects lists what the token can see (the server caps page_size at 200).
func (c *Client) Projects() ([]Project, error) {
	var res struct {
		Items []Project `json:"items"`
	}
	err := c.do(http.MethodGet, "/api/project?page_num=1&page_size=200", nil, &res)
	return res.Items, err
}

// UploadAsset posts a file to /api/file/upload and returns its public URL and
// content hash. The server re-checks the extension, header and size.
func (c *Client) UploadAsset(data []byte, filename string) (string, string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return "", "", err
	}
	if _, err := fw.Write(data); err != nil {
		return "", "", err
	}
	if err := mw.Close(); err != nil {
		return "", "", err
	}
	req, err := http.NewRequest(http.MethodPost, c.BaseURL+"/api/file/upload", &buf)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("上传文件失败: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return "", "", err
	}
	var env struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			URL  string `json:"url"`
			Hash string `json:"hash"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", "", fmt.Errorf("上传响应解析失败: %s", truncate(string(raw), 200))
	}
	if env.Code != 200 || env.Data.URL == "" {
		return "", "", fmt.Errorf("服务端拒绝上传: %s", env.Msg)
	}
	return env.Data.URL, env.Data.Hash, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// DownloadAsset fetches a stored file by its content hash
// (GET /api/file/:hash) and returns the bytes plus the extension to store them
// under. The extension is inferred from the response content type, because the
// server answers the bytes without the original name.
func (c *Client) DownloadAsset(ctx context.Context, hash string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/file/"+url.PathEscape(hash), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("下载文件失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("下载文件失败: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, "", err
	}
	return data, assetExtForType(resp.Header.Get("Content-Type")), nil
}

// assetExtForType maps the stored content type back to an extension. An unknown
// type keeps no extension, which the loader also accepts.
func assetExtForType(ct string) string {
	ct = strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	switch ct {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/svg+xml":
		return ".svg"
	case "image/bmp":
		return ".bmp"
	}
	return ""
}
