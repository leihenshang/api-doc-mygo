package app

// 同步绑定表单的项目列表改用 ui.NewAsync 拉取后的用例：成功下拉、失败重试后成功、
// 草案变化触发重新拉取、以及刷新按钮在请求进行中合并（RefreshCoalesced）。

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// pumpFrames runs frames until cond holds. Async work is posted to the
// window's main thread, so a frame drains it; the test pumps frames (yielding
// to the fetch goroutine between them) instead of sleeping for a fixed time.
func pumpFrames(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		tt.Frame()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; texts=%q", what, tt.Texts())
		}
		time.Sleep(time.Millisecond)
		runtime.Gosched()
	}
}

// A failed project list can be retried into a working dropdown: the error
// boundary's reset asks again, the second answer lands, and picking an option
// sets the project draft.
func TestSyncBindFormRetryAfterFailure(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/project" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 1 {
			_, _ = w.Write([]byte(`{"code":34,"msg":"登录超时"}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":200,"msg":"ok","data":{"items":[{"id":9,"title":"订单系统"}],"total":1}}`))
	}))
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	a.setSyncServerDraft(ts.URL)
	a.setSyncTokenDraft("tok")
	a.syncOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)

	pumpFrames(t, tt, "the project list's error", func() bool {
		return tt.HasText("读取项目列表失败：")
	})
	if err := tt.Click("加载项目列表"); err != nil {
		t.Fatalf("retry button: %v", err)
	}
	pumpFrames(t, tt, "the retried project list", func() bool {
		return tt.HasText("订单系统（#9）")
	})
	if tt.HasText("读取项目列表失败：") {
		t.Errorf("the error stayed after a successful retry: %q", tt.Texts())
	}
	if got := calls.Load(); got != 2 {
		t.Errorf("project list asked %d times, want 2", got)
	}

	clickSelect(t, tt, "同步项目")
	tt.Frame()
	if err := tt.Click("订单系统（#9）"); err != nil {
		t.Fatalf("pick project: %v", err)
	}
	tt.Frame()
	if a.syncProjectDraft != "9" || a.syncProjectSignal().Peek() != "9" {
		t.Errorf("draft = %q / signal = %q, want 9", a.syncProjectDraft, a.syncProjectSignal().Peek())
	}
}

// Changing the token draft (or the server) is a new key for the async list:
// the fetch runs again and the dropdown shows what the new token sees.
func TestSyncProjectsRefetchOnDraftChange(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/project" {
			http.NotFound(w, r)
			return
		}
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") == "Bearer token-a" {
			_, _ = w.Write([]byte(`{"code":200,"msg":"ok","data":{"items":[{"id":7,"title":"用户中心"}],"total":1}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":200,"msg":"ok","data":{"items":[{"id":9,"title":"订单系统"}],"total":1}}`))
	}))
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	a.setSyncServerDraft(ts.URL)
	a.setSyncTokenDraft("token-a")
	a.syncOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)

	pumpFrames(t, tt, "the first project list", func() bool {
		return tt.HasText("用户中心（#7）")
	})

	a.setSyncTokenDraft("token-b")
	pumpFrames(t, tt, "the list for the new token", func() bool {
		return tt.HasText("订单系统（#9）")
	})
	if got := calls.Load(); got != 2 {
		t.Errorf("project list asked %d times, want 2", got)
	}
}

// Clicking the project list's refresh once starts a fetch; clicking it again
// while that fetch is in flight coalesces (ui.RefreshCoalesced): the answer in
// flight lands, then one more fetch runs, not one per click.
func TestSyncProjectsRefreshCoalesces(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var calls atomic.Int32
	secondStarted := make(chan struct{}, 1)
	release := make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/project" {
			http.NotFound(w, r)
			return
		}
		n := calls.Add(1)
		if n == 2 {
			// Hold the second answer until the test releases it, so the clicks
			// below land while this fetch is in flight.
			secondStarted <- struct{}{}
			<-release
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"ok","data":{"items":[{"id":7,"title":"用户中心"}],"total":1}}`))
	}))
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	a.setSyncServerDraft(ts.URL)
	a.setSyncTokenDraft("tok")
	a.syncOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)

	pumpFrames(t, tt, "the first project list", func() bool {
		return tt.HasText("用户中心（#7）")
	})

	if err := tt.Click("刷新项目列表"); err != nil {
		t.Fatalf("refresh button: %v", err)
	}
	select {
	case <-secondStarted:
	case <-time.After(10 * time.Second):
		t.Fatal("the refresh never asked the server")
	}
	// Two more clicks while the second fetch is in flight: coalesced into one
	// more fetch after it lands.
	if err := tt.Click("刷新项目列表"); err != nil {
		t.Fatalf("second refresh click: %v", err)
	}
	if err := tt.Click("刷新项目列表"); err != nil {
		t.Fatalf("third refresh click: %v", err)
	}
	close(release)

	pumpFrames(t, tt, "the coalesced refetch", func() bool {
		return calls.Load() >= 3
	})
	// The coalesced fetch answered the burst: no further requests follow.
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	if got := calls.Load(); got != 3 {
		t.Errorf("project list asked %d times, want 3 (first + blocked + one coalesced)", got)
	}
	if !tt.HasText("用户中心（#7）") {
		t.Errorf("the dropdown lost its projects: %q", tt.Texts())
	}
}
