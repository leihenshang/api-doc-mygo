package app

import (
	"api-doc-mygo/internal/settings"
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestMockSSE(t *testing.T) {
	m := newMockServer("127.0.0.1:0")
	srv := httptest.NewServer(m.server.Handler)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/__mock/sse?ms=10", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") || resp.Header.Get("X-Mock") != "mygo" {
		t.Fatalf("headers = %v", resp.Header)
	}
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil || !strings.Contains(line, "event: tick") {
		t.Fatalf("first event = %q,%v", line, err)
	}
}

func TestMockWebSocket(t *testing.T) {
	m := newMockServer("127.0.0.1:0")
	srv := httptest.NewServer(m.server.Handler)
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/__mock/ws"
	ws, err := websocket.Dial(wsURL, "", "http://localhost/")
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if err := websocket.Message.Send(ws, "hello"); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := websocket.Message.Receive(ws, &got); err != nil {
		t.Fatal(err)
	}
	if got != "echo: hello" {
		t.Errorf("got %q", got)
	}
}

func TestAutoStartMockDefaultsOff(t *testing.T) {
	if autoStartMock(false, settings.Default()) {
		t.Error("fresh install should not auto-start Mock")
	}
	on := settings.Default()
	on.MockEnabled = true
	if !autoStartMock(false, on) {
		t.Error("enabled Mock should start on launch")
	}
	if autoStartMock(true, on) {
		t.Error("-no-mock must win")
	}
}
