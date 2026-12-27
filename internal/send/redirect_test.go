package Send

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// redirectPair builds a TLS server that 302s to a plaintext server and counts
// how many requests reached it: a blocked downgrade must leave that count at 0.
func redirectPair(t *testing.T) (tlsSrv *httptest.Server, plainHits *int) {
	t.Helper()
	hits := 0
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte("plain"))
	}))
	t.Cleanup(plain.Close)
	tlsSrv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/next", http.StatusFound)
	}))
	t.Cleanup(tlsSrv.Close)
	return tlsSrv, &hits
}

// 同主机 https→http 降级会把 Authorization 明文再发一次，必须拒绝跟随。
func TestRedirectRefusesHTTPSDowngrade(t *testing.T) {
	tlsSrv, plainHits := redirectPair(t)
	res := Send(context.Background(), &Request{Method: "GET", URL: tlsSrv.URL, TimeoutSec: 5}, nil, tlsSrv.Client())
	if res.Err == nil {
		t.Fatalf("https→http 降级应被拒绝，实际 status=%d body=%q", res.Status, res.Body)
	}
	if !strings.Contains(res.Err.Error(), "已阻止降级到明文 HTTP 的重定向") {
		t.Errorf("错误文案 = %v", res.Err)
	}
	if *plainHits != 0 {
		t.Errorf("明文服务收到 %d 次请求，应为 0", *plainHits)
	}
}

// 共享客户端（SSE 等直接用的 a.client）也不能跟随降级。
func TestSharedClientRefusesHTTPSDowngrade(t *testing.T) {
	tlsSrv, plainHits := redirectPair(t)
	client, err := NewHTTPClient(ClientOptions{InsecureSSL: true, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Get(tlsSrv.URL)
	if err == nil {
		resp.Body.Close()
		t.Fatalf("共享客户端跟随了降级重定向，status=%d", resp.StatusCode)
	}
	if *plainHits != 0 {
		t.Errorf("明文服务收到 %d 次请求，应为 0", *plainHits)
	}
}

// 默认跟随仍保留 net/http 的 10 次上限，不会变成无限跟随。
func TestDefaultRedirectsStopAfterTen(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srv.URL+"/loop", http.StatusFound)
	}))
	defer srv.Close()

	res := Send(context.Background(), &Request{Method: "GET", URL: srv.URL, TimeoutSec: 5}, nil, srv.Client())
	if res.Err == nil {
		t.Fatalf("无限重定向应在上限处报错，实际 status=%d", res.Status)
	}
	if !strings.Contains(res.Err.Error(), "stopped after 10 redirects") {
		t.Errorf("错误 = %v", res.Err)
	}
}
