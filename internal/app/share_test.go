package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestParseShareLink covers the three link shapes the server and web client
// produce, plus the two refusals that would otherwise fetch the wrong host.
func TestParseShareLink(t *testing.T) {
	cases := []struct {
		in        string
		base      string
		token     string
		wantError bool
	}{
		{in: "https://doc.example.com/api/share/abc123", base: "https://doc.example.com", token: "abc123"},
		{in: "https://doc.example.com/#/share/abc123", base: "https://doc.example.com", token: "abc123"},
		{in: "http://127.0.0.1:8080/share/abc123/", base: "http://127.0.0.1:8080", token: "abc123"},
		{in: "https://doc.example.com/share?token=abc123", base: "https://doc.example.com", token: "abc123"},
		{in: "abc123", wantError: true},
		{in: "https://doc.example.com/no-token", wantError: true},
		{in: "ftp://doc.example.com/share/abc", wantError: true},
	}
	for _, c := range cases {
		got, err := parseShareLink(c.in)
		if c.wantError {
			if err == nil {
				t.Errorf("parseShareLink(%q) = %+v, want an error", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseShareLink(%q): %v", c.in, err)
			continue
		}
		if got.Base != c.base || got.Token != c.token {
			t.Errorf("parseShareLink(%q) = %s / %s, want %s / %s", c.in, got.Base, got.Token, c.base, c.token)
		}
	}
}

// sharePayload is a small project: one group with a child, one API in the child
// and one at the root, plus one document.
func sharePayload() map[string]any {
	return map[string]any{
		"project": map[string]any{"id": 7, "title": "支付中心", "description": "只读示例", "version": "v2"},
		"groups": []map[string]any{
			{"id": 11, "p_id": 0, "title": "订单", "priority": 1},
			{"id": 12, "p_id": 11, "title": "退款", "priority": 2},
		},
		"apis": []map[string]any{
			{
				"id": 21, "group_id": 12, "api_name": "创建退款", "http_method_type": "post",
				"url": "https://pay.example.com/refunds", "description": "发起退款",
				"http_request_params":    `[{"name":"order_id","value":"1","enabled":true,"description":"订单号"}]`,
				"http_request_header":    `[{"name":"X-Trace","value":"t1","enabled":true}]`,
				"http_request_body_type": "json", "http_request_body": `{"amount":10}`,
				"http_return_sample": `{"ok":true}`, "http_return_content_type": "application/json",
			},
			{"id": 22, "group_id": 0, "api_name": "", "http_method_type": "GET", "url": "https://pay.example.com/health"},
		},
		"docs": []map[string]any{
			{"id": 31, "group_id": 11, "title": "接入说明", "content": "# 接入\n\n先拿 token。", "priority": 1},
		},
		"remark": "给外部团队",
	}
}

func shareTestServer(t *testing.T, payload map[string]any, code int, msg string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/share/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "msg": msg, "data": payload})
	}))
}

// TestFetchShareAndMapTree checks the whole read path: fetch, parse, and the
// tree mapping (nested folder, root request, document path).
func TestFetchShareAndMapTree(t *testing.T) {
	srv := shareTestServer(t, sharePayload(), 0, "")
	defer srv.Close()
	link, err := parseShareLink(srv.URL + "/api/share/tok")
	if err != nil {
		t.Fatal(err)
	}
	view, err := fetchShare(context.Background(), srv.Client(), link)
	if err != nil {
		t.Fatal(err)
	}
	col := shareToCollection(view, link)
	if !col.ReadOnly || col.ShareURL != link.Raw {
		t.Fatalf("collection is not read-only: %+v", col)
	}
	if col.Name != "支付中心" {
		t.Errorf("name = %q", col.Name)
	}
	if len(col.Folders) != 1 || col.Folders[0].Name != "订单" {
		t.Fatalf("root folders = %+v", col.Folders)
	}
	child := col.Folders[0].Children
	// The path carries the group id: two sibling groups can share a title, and
	// the bare title put both at one path (shareGroupPaths said so in a comment
	// it never implemented).
	if len(child) != 1 || child[0].Path != "订单-11/退款-12" {
		t.Fatalf("child folder = %+v", child)
	}
	if len(child[0].Requests) != 1 {
		t.Fatalf("child requests = %+v", child[0].Requests)
	}
	r := child[0].Requests[0]
	if r.Method != "POST" || r.URL != "https://pay.example.com/refunds" || !r.ReadOnly {
		t.Errorf("request = %+v", r)
	}
	if len(r.Params) != 1 || r.Params[0].Name != "order_id" || r.Params[0].Description != "订单号" {
		t.Errorf("params = %+v", r.Params)
	}
	if len(r.Headers) != 1 || r.Headers[0].Name != "X-Trace" {
		t.Errorf("headers = %+v", r.Headers)
	}
	if r.BodyType != "json" || r.BodyRaw != `{"amount":10}` {
		t.Errorf("body = %s %q", r.BodyType, r.BodyRaw)
	}
	// An API with no name falls back to method + URL, and a root-level API stays
	// at the collection root.
	if len(col.Requests) != 1 || !strings.Contains(col.Requests[0].Name, "health") {
		t.Errorf("root requests = %+v", col.Requests)
	}
	if len(col.Folders[0].Docs) != 1 || col.Folders[0].Docs[0].Path != "订单-11/接入说明.md" {
		t.Errorf("docs = %+v", col.Folders[0].Docs)
	}
	if !col.Folders[0].Docs[0].ReadOnly {
		t.Error("shared document is not marked read-only")
	}
}

// TestFetchShareReportsServerError keeps "expired" readable: the server's own
// message wins over a generic failure.
func TestFetchShareReportsServerError(t *testing.T) {
	srv := shareTestServer(t, nil, 4001, "分享链接已过期")
	defer srv.Close()
	link, _ := parseShareLink(srv.URL + "/share/tok")
	_, err := fetchShare(context.Background(), srv.Client(), link)
	if err == nil || !strings.Contains(err.Error(), "已过期") {
		t.Fatalf("err = %v, want the server message", err)
	}
}

// TestShareRootIsReadOnly pins the promise that a share never turns into an
// editable tab or a history entry.
func TestShareRootIsReadOnly(t *testing.T) {
	srv := shareTestServer(t, sharePayload(), 0, "")
	defer srv.Close()
	link, _ := parseShareLink(srv.URL + "/share/tok")
	view, err := fetchShare(context.Background(), srv.Client(), link)
	if err != nil {
		t.Fatal(err)
	}
	col := shareToCollection(view, link)
	a := newApp([]*collection{col})
	a.share = &shareSession{Link: link, View: view, Col: col}

	req := col.Folders[0].Children[0].Requests[0]
	a.openRequest(req)
	if len(a.tabs) != 0 {
		t.Fatalf("opening a shared request created %d tab(s)", len(a.tabs))
	}
	if a.share.Sel != req {
		t.Fatal("the shared request was not selected in the pane")
	}
	// A document opens the read-only pane too.
	a.openDoc(col.Folders[0].Docs[0])
	if len(a.tabs) != 0 || a.share.SelD == nil {
		t.Fatalf("shared document opened a tab: tabs=%d selD=%v", len(a.tabs), a.share.SelD)
	}
}

// TestSendSharedSkipsHistory checks the live send path: the response lands on
// the session and nothing is recorded in history.
func TestSendSharedSkipsHistory(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer api.Close()

	payload := sharePayload()
	payload["apis"] = []map[string]any{
		{"id": 21, "group_id": 0, "api_name": "健康检查", "http_method_type": "GET", "url": api.URL + "/health"},
	}
	srv := shareTestServer(t, payload, 0, "")
	defer srv.Close()
	link, _ := parseShareLink(srv.URL + "/share/tok")
	view, err := fetchShare(context.Background(), srv.Client(), link)
	if err != nil {
		t.Fatal(err)
	}
	col := shareToCollection(view, link)
	a := newApp([]*collection{col})
	a.share = &shareSession{Link: link, View: view, Col: col, Sel: col.Requests[0]}
	a.client = api.Client()

	a.sendShared(col.Requests[0])
	deadline := len(a.history)
	for i := 0; i < 100 && a.share.Busy; i++ {
		// sendShared runs on a goroutine when a window exists; without one the
		// apply runs inline, so Busy is already false here.
		_ = deadline
	}
	if a.share.Sent == nil {
		t.Fatal("no result stored on the session")
	}
	if a.share.Sent.Status != 200 {
		t.Errorf("status = %d", a.share.Sent.Status)
	}
	if len(a.history) != 0 {
		t.Errorf("history gained %d entries from a shared send", len(a.history))
	}
}

// TestCloseShareDropsRoot removes the in-memory root and clears the session.
func TestCloseShareDropsRoot(t *testing.T) {
	payload := sharePayload()
	srv := shareTestServer(t, payload, 0, "")
	defer srv.Close()
	link, _ := parseShareLink(srv.URL + "/share/tok")
	view, _ := fetchShare(context.Background(), srv.Client(), link)
	col := shareToCollection(view, link)
	local := &collection{Name: "本地", Dir: t.TempDir()}
	a := newApp([]*collection{local, col})
	a.share = &shareSession{Link: link, View: view, Col: col, Sel: firstShareRequest(col)}
	a.activeCol = 1
	a.closeShare()
	if a.share != nil {
		t.Error("session was not cleared")
	}
	if len(a.collections) != 1 || a.collections[0] != local {
		t.Errorf("collections = %+v", a.collections)
	}
}

// TestShareDialogLoadsLinkThroughUI drives the dialog the way a user does: open
// it, paste the link, press Open, and check that a read-only root appeared with
// its badge and its request selected in the pane.
func TestShareDialogLoadsLinkThroughUI(t *testing.T) {
	srv := shareTestServer(t, sharePayload(), 0, "")
	defer srv.Close()
	a := testApp()
	a.shareOpen.Set(true)
	a.shareInput = srv.URL + "/#/share/tok"
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("只读分享") {
		t.Fatalf("share dialog is missing its title: %q", tt.Texts())
	}
	if err := tt.Click("打开分享"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.share == nil {
		t.Fatalf("no share session after opening the link; err=%q", a.shareErr)
	}
	last := a.collections[len(a.collections)-1]
	if !last.ReadOnly || last.ShareURL == "" {
		t.Fatalf("the last root is not the share: %+v", a.collections)
	}
	if a.activeCol != len(a.collections)-1 {
		t.Errorf("activeCol = %d, want the share root", a.activeCol)
	}
	if a.share.Sel == nil {
		t.Fatal("no request selected after loading")
	}
	if !tt.HasText("只读分享") || !tt.HasText("创建退款") {
		t.Fatalf("share pane did not draw the project: %q", tt.Texts())
	}
}
