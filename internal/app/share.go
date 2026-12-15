// 只读分享：把服务端的免登录分享链接（GET /api/share/:token）变成一棵内存
// 集合树，供浏览、复制 cURL 和真实发送。它不落盘、不入同步、不写历史 ——
// 分享是别人的项目的只读快照，任何本地写入都会在下次刷新时消失。
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// shareBodyLimit caps the share payload; a large project is still a few MB of
// JSON, so 32 MB is generous and keeps a hostile server from exhausting memory.
const shareBodyLimit = 32 << 20

// shareLink is a parsed share URL: the server origin and the token.
type shareLink struct {
	Raw   string
	Base  string
	Token string
}

// parseShareLink accepts the three shapes the server and web client hand out:
// https://host/api/share/<token>, https://host/#/share/<token> and
// https://host/share/<token>. A bare token is refused because it does not say
// which server to ask.
func parseShareLink(input string) (shareLink, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return shareLink{}, errors.New(T("请填写分享链接"))
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return shareLink{}, errors.New(T("分享链接需要以 http:// 或 https:// 开头"))
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return shareLink{}, errors.New(T("分享链接只支持 http 或 https"))
	}
	// The token sits after /share/ in the path or in the hash route; a query
	// parameter covers links copied from tools that move it there.
	token := ""
	for _, seg := range []string{u.Path, u.Fragment} {
		if i := strings.Index(seg, "/share/"); i >= 0 {
			rest := seg[i+len("/share/"):]
			// Stop at ? or # — a query or fragment ends the path. A "/" inside
			// the token is not a separator here: truncating at the first one cut
			// a token that contains it to a prefix, and the server then answered
			// 404 "share not found" instead of "bad token".
			if j := strings.IndexAny(rest, "?#"); j >= 0 {
				rest = rest[:j]
			}
			token = strings.Trim(rest, "/ ")
		}
	}
	if token == "" {
		token = u.Query().Get("token")
	}
	if token == "" {
		return shareLink{}, errors.New(T("链接里没有分享令牌（应形如 /share/<token>）"))
	}
	return shareLink{Raw: raw, Base: u.Scheme + "://" + u.Host, Token: token}, nil
}

// shareProject is the project header of a share payload.
type shareProject struct {
	ID          uint64 `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Version     string `json:"version"`
}

// shareGroup mirrors the server's group row: p_id is the parent group.
type shareGroup struct {
	ID       uint64 `json:"id"`
	PID      uint64 `json:"p_id"`
	Title    string `json:"title"`
	Priority int    `json:"priority"`
}

// shareAPI mirrors the columns the server exposes. Only the fields the reader
// shows are decoded; unknown ones are ignored, so a newer server still works.
type shareAPI struct {
	ID           uint64 `json:"id"`
	GroupID      uint64 `json:"group_id"`
	Name         string `json:"api_name"`
	Method       string `json:"http_method_type"`
	URL          string `json:"url"`
	Description  string `json:"description"`
	Summary      string `json:"http_request_summary"`
	Status       int8   `json:"status"`
	Version      string `json:"version"`
	Headers      string `json:"http_request_header"`
	Params       string `json:"http_request_params"`
	BodyType     string `json:"http_request_body_type"`
	Body         string `json:"http_request_body"`
	BodyForm     string `json:"http_request_body_form"`
	ReturnType   string `json:"http_return_type"`
	ReturnSample string `json:"http_return_sample"`
	ReturnCT     string `json:"http_return_content_type"`
	Auth         string `json:"http_auth"`
}

// shareDoc mirrors the server's doc row.
type shareDoc struct {
	ID       uint64 `json:"id"`
	GroupID  uint64 `json:"group_id"`
	Title    string `json:"title"`
	Content  string `json:"content"`
	Priority int    `json:"priority"`
}

// shareView is the data section of GET /api/share/:token.
type shareView struct {
	Project    shareProject `json:"project"`
	Groups     []shareGroup `json:"groups"`
	Apis       []shareAPI   `json:"apis"`
	Docs       []shareDoc   `json:"docs"`
	Remark     string       `json:"remark"`
	ExpireTime *time.Time   `json:"expire_time"`
}

// shareSession is the browsing state of one opened link. Its collection is
// marked ReadOnly so every write path refuses it.
type shareSession struct {
	Link shareLink
	View *shareView
	Col  *collection
	Sel  *Request
	SelD *mdDoc
	Msg  string
	Sent *result
	At   time.Time
	Busy bool
}

// fetchShare loads the read-only payload. Errors carry the server's message so
// "expired" and "deleted" read differently instead of as a bare status code.
func fetchShare(ctx context.Context, client *http.Client, link shareLink) (*shareView, error) {
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link.Base+"/api/share/"+url.PathEscape(link.Token), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf(T("请求分享失败：%w"), err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, shareBodyLimit))
	if err != nil {
		return nil, fmt.Errorf(T("读取分享失败：%w"), err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(T("分享服务返回 %d"), resp.StatusCode)
	}
	var env struct {
		Code int             `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf(T("分享数据不是 JSON：%w"), err)
	}
	if env.Code != 0 {
		msg := strings.TrimSpace(env.Msg)
		if msg == "" {
			msg = fmt.Sprintf(T("分享服务返回错误码 %d"), env.Code)
		}
		return nil, errors.New(msg)
	}
	var v shareView
	if err := json.Unmarshal(env.Data, &v); err != nil {
		return nil, fmt.Errorf(T("分享数据结构不正确：%w"), err)
	}
	return &v, nil
}

// shareToCollection turns the payload into the in-memory tree the sidebar
// already knows how to draw. Folder paths come from the group titles because
// the share payload carries ids, not paths; a duplicate title gets the id
// appended so two groups never collapse into one folder.
func shareToCollection(v *shareView, link shareLink) *collection {
	name := strings.TrimSpace(v.Project.Title)
	if name == "" {
		name = T("未命名接口")
	}
	col := &collection{
		Name:     name,
		ReadOnly: true,
		ShareURL: link.Raw,
		Envs:     map[string]*environment{},
	}
	paths := shareGroupPaths(v.Groups)
	folders := map[uint64]*folder{}
	// Two passes: create every folder first, then attach children, so a child
	// listed before its parent still lands in the right place.
	for _, g := range v.Groups {
		path := paths[g.ID]
		f := &folder{UID: fmt.Sprintf("share-group-%d", g.ID), Name: g.Title, Path: path, Seq: g.Priority}
		folders[g.ID] = f
	}
	for _, g := range v.Groups {
		f := folders[g.ID]
		if parent, ok := folders[g.PID]; ok && g.PID != 0 && parent != f {
			parent.Children = append(parent.Children, f)
			continue
		}
		col.Folders = append(col.Folders, f)
	}
	apis := append([]shareAPI(nil), v.Apis...)
	sort.SliceStable(apis, func(i, j int) bool { return apis[i].ID < apis[j].ID })
	for _, a := range apis {
		r := shareRequest(a)
		if f, ok := folders[a.GroupID]; ok {
			r.Folder = f.Path
			f.Requests = append(f.Requests, r)
			continue
		}
		col.Requests = append(col.Requests, r)
	}
	docs := append([]shareDoc(nil), v.Docs...)
	sort.SliceStable(docs, func(i, j int) bool { return docs[i].Priority < docs[j].Priority })
	for _, d := range docs {
		doc := &mdDoc{
			ID:       fmt.Sprintf("share-doc-%d", d.ID),
			Name:     strings.TrimSpace(d.Title),
			Content:  d.Content,
			Seq:      d.Priority,
			ReadOnly: true,
		}
		if doc.Name == "" {
			doc.Name = T("未命名文档")
		}
		if f, ok := folders[d.GroupID]; ok {
			doc.Folder = f.Path
			doc.Path = f.Path + "/" + doc.Name + ".md"
			f.Docs = append(f.Docs, doc)
			continue
		}
		doc.Path = doc.Name + ".md"
		col.Docs = append(col.Docs, doc)
	}
	return col
}

// shareGroupPaths walks the parent links once and returns a path per group id.
// A cycle (bad data from an older server) stops at the repeat instead of
// recursing forever.
func shareGroupPaths(groups []shareGroup) map[uint64]string {
	byID := map[uint64]shareGroup{}
	for _, g := range groups {
		byID[g.ID] = g
	}
	paths := map[uint64]string{}
	var walk func(id uint64, seen map[uint64]bool) string
	walk = func(id uint64, seen map[uint64]bool) string {
		if p, ok := paths[id]; ok {
			return p
		}
		g, ok := byID[id]
		if !ok || seen[id] {
			return ""
		}
		seen[id] = true
		title := strings.TrimSpace(g.Title)
		if title == "" {
			title = fmt.Sprintf(T("分组 %d"), g.ID)
		}
		// Titles are not unique, so the id keeps sibling paths apart; the tree
		// shows the title, the path only addresses the row. The comment
		// promised this but the code used the bare title, so two groups named
		// alike shared one path and their requests merged under it.
		seg := fmt.Sprintf("%s-%d", title, g.ID)
		parent := ""
		if g.PID != 0 {
			parent = walk(g.PID, seen)
		}
		p := seg
		if parent != "" {
			p = parent + "/" + seg
		}
		paths[id] = p
		return p
	}
	for _, g := range groups {
		walk(g.ID, map[uint64]bool{})
	}
	return paths
}

// shareRequest maps one API row onto the reader's request model. Fields the
// payload does not model are left empty rather than guessed.
func shareRequest(a shareAPI) *Request {
	name := strings.TrimSpace(a.Name)
	if name == "" {
		name = strings.TrimSpace(a.Method + " " + a.URL)
	}
	if name == "" {
		name = T("未命名接口")
	}
	r := &Request{
		ID:       fmt.Sprintf("share-api-%d", a.ID),
		UID:      fmt.Sprintf("share-api-%d", a.ID),
		Name:     name,
		Kind:     "http",
		Method:   strings.ToUpper(strings.TrimSpace(a.Method)),
		URL:      strings.TrimSpace(a.URL),
		Summary:  a.Summary,
		Docs:     a.Description,
		ReadOnly: true,
		Params:   shareKVList(a.Params),
		Headers:  shareKVList(a.Headers),
		BodyType: shareBodyType(a.BodyType),
		BodyRaw:  a.Body,
		BodyForm: shareKVList(a.BodyForm),
		AuthType: shareAuthType(a.Auth),
	}
	if r.Method == "" {
		r.Method = http.MethodGet
	}
	return r
}

// shareKVList decodes the key/value JSON the client uploads. The payload comes
// from another build, so a shape this build does not know is skipped instead of
// failing the whole share.
func shareKVList(raw string) []KV {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil
	}
	out := make([]KV, 0, len(rows))
	for _, row := range rows {
		name := firstString(row, "name", "key", "field")
		if name == "" {
			continue
		}
		out = append(out, KV{
			Name:        name,
			Value:       firstString(row, "value", "val"),
			Enabled:     !boolAt(row, "enabled", "disabled"),
			Description: firstString(row, "description", "desc", "remark"),
		})
	}
	return out
}

func firstString(row map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := row[k]; ok {
			switch t := v.(type) {
			case string:
				if t != "" {
					return t
				}
			case float64:
				return strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%f", t), "0"), ".")
			}
		}
	}
	return ""
}

// boolAt reads an "enabled" style flag; a "disabled" key inverts it.
func boolAt(row map[string]any, on, off string) bool {
	if v, ok := row[on]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	if v, ok := row[off]; ok {
		if b, ok := v.(bool); ok {
			return !b
		}
	}
	return true
}

func shareBodyType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "json", "application/json":
		return "json"
	case "form", "x-www-form-urlencoded", "multipart/form-data":
		return "form"
	case "", "none":
		return "none"
	default:
		return "text"
	}
}

func shareAuthType(auth string) string {
	a := strings.ToLower(strings.TrimSpace(auth))
	switch {
	case a == "", a == "none":
		return "none"
	case strings.Contains(a, "basic"):
		return "basic"
	case strings.Contains(a, "bearer"), strings.Contains(a, "token"):
		return "bearer"
	case strings.Contains(a, "api"):
		return "apikey"
	default:
		return "none"
	}
}
