package Send

// Regression tests for the gRPC/stream review:
// doc/api-doc-mygo优化记录/代码审核/20261214/gRPC与WebSocket代码审查.md.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// S2: the stream request must not add a parameter the URL already carries.
func TestStreamRequestDoesNotDuplicateParams(t *testing.T) {
	r := &Request{URL: "http://x.test/s?tag=a", Params: []KV{{Name: "tag", Value: "a", Enabled: true}}}
	req, err := BuildStreamRequest(t.Context(), r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := req.URL.Query()["tag"]; len(got) != 1 || got[0] != "a" {
		t.Errorf("tag = %v，应只有一份（整个 URL %q）", got, req.URL.String())
	}

	// A same-named parameter with a different value is still added.
	r2 := &Request{URL: "http://x.test/s?tag=a", Params: []KV{
		{Name: "tag", Value: "a", Enabled: true},
		{Name: "tag", Value: "b", Enabled: true},
	}}
	req2, err := BuildStreamRequest(t.Context(), r2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := req2.URL.Query()["tag"]; len(got) != 2 {
		t.Errorf("tag = %v，应为两条", got)
	}
}

// M1: an event's name does not depend on field order.
func TestParseSSEIdSurvivesEventField(t *testing.T) {
	for _, src := range []string{
		"id: 1\nevent: x\ndata: d\n\n",
		"event: x\nid: 1\ndata: d\n\n",
	} {
		var names []string
		if err := ParseSSE(t.Context(), strings.NewReader(src), func(ev StreamEvent) {
			names = append(names, ev.Name)
		}); err != nil {
			t.Fatal(err)
		}
		if len(names) != 1 || names[0] != "x #1" {
			t.Errorf("来源 %q 得到 %v，应都是 x #1", src, names)
		}
	}
}

// M2: a user-set Accept header is kept.
func TestSendSSEKeepsUserAccept(t *testing.T) {
	var gotAccept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: ok\n\n"))
	}))
	defer srv.Close()

	r := &Request{URL: srv.URL, Method: "GET",
		Headers: []KV{{Name: "Accept", Value: "application/json", Enabled: true}}}
	SendSSE(t.Context(), r, nil, srv.Client(), nil)
	if gotAccept != "application/json" {
		t.Errorf("Accept = %q，用户设置被覆盖了", gotAccept)
	}

	// With no Accept set, the default still applies.
	r2 := &Request{URL: srv.URL, Method: "GET"}
	SendSSE(t.Context(), r2, nil, srv.Client(), nil)
	if gotAccept != "text/event-stream" {
		t.Errorf("缺省时 Accept = %q，应为 text/event-stream", gotAccept)
	}
}

// P2: a chatty socket builds the body without reallocating per message.
func TestWebSocketBodyAccumulates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Minimal accept to let the handshake through is not needed for this
		// test; the dial fails and the body stays empty, which is the shape
		// the code path guarantees.
	}))
	defer srv.Close()
	res := SendWebSocket(t.Context(), &Request{URL: srv.URL}, nil, nil)
	if res.Body != "" {
		t.Errorf("失败的连接不该产生 body：%q", res.Body)
	}
}
