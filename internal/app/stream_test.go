package app

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestParseSSEEvents(t *testing.T) {
	var events []StreamEvent
	err := parseSSE(context.Background(), strings.NewReader("event: tick\nid: 7\ndata: one\ndata: two\n\ndata: three\n\n"), func(ev StreamEvent) {
		events = append(events, ev)
	})
	if err != nil || len(events) != 2 {
		t.Fatalf("events = %+v err=%v", events, err)
	}
	if events[0].Name != "tick #7" || events[0].Data != "one\ntwo" || !strings.HasPrefix(events[1].Name, "message") {
		t.Fatalf("events = %+v", events)
	}
}

func TestSSEAndWebSocketAgainstMock(t *testing.T) {
	mock := newMockServer("127.0.0.1:0")
	srv := httptest.NewServer(mock.mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	var sseEvents []StreamEvent
	res := sendSSE(ctx, &Request{Kind: "sse", URL: srv.URL + "/__mock/sse?ms=20"}, nil, srv.Client(), func(ev StreamEvent) {
		sseEvents = append(sseEvents, ev)
	})
	if len(sseEvents) < 2 || !strings.Contains(res.Body, "seq") {
		t.Fatalf("sse events=%d body=%s err=%v", len(sseEvents), res.Body, res.Err)
	}

	wsCtx, wsCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer wsCancel()
	var wsEvents []StreamEvent
	wsRes := sendWebSocket(wsCtx, &Request{Kind: "websocket", URL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/__mock/ws", BodyRaw: "hi"}, nil, func(ev StreamEvent) {
		wsEvents = append(wsEvents, ev)
		if ev.Name == "message" {
			wsCancel()
		}
	})
	if wsRes.Err != nil || len(wsEvents) < 2 {
		t.Fatalf("ws events=%+v err=%v", wsEvents, wsRes.Err)
	}
	found := false
	for _, ev := range wsEvents {
		if ev.Data == "echo: hi" {
			found = true
		}
	}
	if !found {
		t.Fatalf("echo missing: %+v", wsEvents)
	}
}

func TestStreamRequestPaneAndEvents(t *testing.T) {
	a := testApp()
	r := &Request{Kind: "sse", Name: "stream", Method: "GET", URL: "http://example.test/events"}
	a.openRequest(r)
	a.activeTab().StreamEvents = []StreamEvent{{At: time.Now(), Name: "tick", Data: `{"seq":1}`}}
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("事件 1 条") || !tt.HasText("流事件 · 1 条") {
		t.Fatalf("stream view missing: %q", tt.Texts())
	}
}

// 事件列表只保留前 streamEventLimit 条：更大的流不能把 tab 撑爆。
func TestStreamEventsAreCapped(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for i := 0; i < streamEventLimit+40; i++ {
			if _, err := fmt.Fprintf(w, "data: %d\n\n", i); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	a := testApp()
	r := &Request{Kind: "sse", Name: "many", Method: "GET", URL: srv.URL}
	a.openRequest(r)
	a.send()
	tab := a.activeTab()
	if len(tab.StreamEvents) != streamEventLimit {
		t.Fatalf("events = %d, want %d", len(tab.StreamEvents), streamEventLimit)
	}
	if !tab.StreamEventsTruncated {
		t.Fatal("事件列表应标记已截断")
	}
	if tab.Res == nil || tab.Res.Truncated {
		t.Fatalf("正文未超字节上限，结果 = %+v", tab.Res)
	}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if got := fmt.Sprintf("仅保留前 %d 条事件，后续事件不再记录", streamEventLimit); !tt.HasText(got) {
		t.Errorf("界面缺少截断提示 %q", got)
	}
}

func TestMCPStreamLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for i := 0; i < 80; i++ {
			fmt.Fprintf(w, "data: %d\n\n", i)
		}
	}))
	defer srv.Close()
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	r := &Request{Kind: "sse", Name: "many", Method: "GET", URL: srv.URL, ID: "many.yml"}
	out := a.mcpStream(c, r)
	events, _ := out["events"].([]StreamEvent)
	if len(events) > 50 || out["truncated"] != true {
		t.Fatalf("events=%d truncated=%v", len(events), out["truncated"])
	}
}

// WSS uses the same explicit opt-in as HTTPS for a self-signed endpoint: with
// InsecureSSL off the handshake fails; with it on, frames flow.
func TestWebSocketSecureInsecureOptIn(t *testing.T) {
	mock := newMockServer("127.0.0.1:0")
	tlsSrv := httptest.NewTLSServer(mock.mux)
	tlsSrv.Config.ErrorLog = log.New(io.Discard, "", 0) // the rejected handshake is expected
	defer tlsSrv.Close()
	httpsURL := tlsSrv.URL + "/__mock/ws" // the sender turns https into wss

	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	bad := sendWebSocket(ctx, &Request{Kind: "websocket", URL: httpsURL, BodyRaw: "hi"}, nil, nil)
	if bad.Err == nil {
		t.Fatalf("self-signed WSS was accepted without InsecureSSL: %+v", bad)
	}

	wssCtx, wssCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer wssCancel()
	var events []StreamEvent
	insecure := true
	res := sendWebSocket(wssCtx, &Request{Kind: "websocket", URL: httpsURL, BodyRaw: "hi", InsecureSSL: &insecure}, nil, func(ev StreamEvent) {
		events = append(events, ev)
		if ev.Name == "message" {
			wssCancel()
		}
	})
	if res.Err != nil {
		t.Fatalf("WSS with InsecureSSL: %v", res.Err)
	}
	found := false
	for _, ev := range events {
		if ev.Data == "echo: hi" {
			found = true
		}
	}
	if !found {
		t.Fatalf("WSS echo missing: %+v", events)
	}
}
