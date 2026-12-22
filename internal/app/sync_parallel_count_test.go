package app

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"api-doc-mygo/internal/syncing"
)

// The server's pending row count is authoritative; a cursor gap would count
// other projects' change_log IDs. The poll must report the row count instead.
func TestCheckSyncStateUsesServerPendingCount(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 500}
	srv.items = []syncing.Item{{
		Type: "api", UID: "api-500", Op: "upsert", ItemRev: 500,
		Payload: payloadJSON(t, syncing.Payload{Name: "远端接口", Method: "GET", URL: "https://example.test/api"}),
	}}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	c.Binding.Cursor = 1
	if err := a.setSyncBinding(c, c.Binding); err != nil {
		t.Fatal(err)
	}

	changed, count, err := a.checkSyncState(c)
	if err != nil {
		t.Fatalf("checkSyncState: %v", err)
	}
	if !changed {
		t.Fatal("newer server cursor should be reported as an update")
	}
	if count != 1 {
		t.Errorf("update count = %d, want 1 from server pending_count (cursor gap is 499)", count)
	}

	a.pollManualUpdates()
	if n := a.syncRemoteUpdateCount(c); n != 1 {
		t.Errorf("polled count = %d, want 1", n)
	}
	if n := a.syncPendingRemoteCount(); n != 1 {
		t.Errorf("activity bar total = %d, want 1", n)
	}
}

// Different collections may sync at the same time; only a second run on the
// same collection is refused. The per-collection marker survives the other
// collection finishing.
func TestStartSyncAllowsDifferentCollectionsConcurrently(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srvA := &syncServer{t: t}
	tsA := httptest.NewServer(srvA.handler())
	defer tsA.Close()
	srvB := &syncServer{t: t}
	tsB := httptest.NewServer(srvB.handler())
	defer tsB.Close()

	colA := syncTestCollection(t)
	colB := syncTestCollection(t)
	a := newAppForTest(t, colA, colB)
	bindTestRoot(t, a, colA, tsA.URL)
	bindTestRoot(t, a, colB, tsB.URL)

	// Simulate collection A having a run in flight.
	a.setSyncRunning(colA, true)
	if !a.syncIsRunning(colA) || !a.syncBusy {
		t.Fatal("setup: A should be marked running")
	}
	if a.syncIsRunning(colB) {
		t.Fatal("B must not be considered running just because A is")
	}

	// B must start and finish even while A is still running.
	a.startSync(colB, true, false)
	if _, ok := a.lastSyncReports[mockRootKey(colB)]; !ok {
		t.Fatal("B did not run while A was marked running")
	}
	if a.syncIsRunning(colB) {
		t.Error("B should no longer be marked running after finishing")
	}
	if !a.syncIsRunning(colA) || !a.syncBusy {
		t.Error("B finishing must not clear A's running state")
	}

	// A second start on A itself is still refused.
	a.startSync(colA, true, false)
	if _, ok := a.lastSyncReports[mockRootKey(colA)]; ok {
		t.Error("A ran again while already running")
	}
	if toasts := a.errToastSnapshot(); len(toasts) == 0 || toasts[len(toasts)-1].Text != T("这个集合已有同步在进行") {
		t.Errorf("toasts = %+v, want same-collection busy notice", toasts)
	}
}

// Two collections really run in parallel: both reach the server's state
// endpoint before either is allowed to return.
func TestConcurrentCollectionSyncsRunInParallel(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	mkSrv := func() *httptest.Server {
		mux := http.NewServeMux()
		mux.HandleFunc("/api/meta", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"msg":"ok","data":{"server_version":"t","sync_proto":1,"features":["sync"]}}`))
		})
		mux.HandleFunc("/api/sync/state", func(w http.ResponseWriter, r *http.Request) {
			entered <- struct{}{}
			<-release
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"msg":"ok","data":{"cursor":0,"pending_count":0,"pending_global_count":0}}`))
		})
		return httptest.NewServer(mux)
	}
	ts1, ts2 := mkSrv(), mkSrv()
	defer ts1.Close()
	defer ts2.Close()

	c1, c2 := syncTestCollection(t), syncTestCollection(t)
	a := newAppForTest(t, c1, c2)
	bindTestRoot(t, a, c1, ts1.URL)
	bindTestRoot(t, a, c2, ts2.URL)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); a.runSync(c1, true, false) }()
	go func() { defer wg.Done(); a.runSync(c2, true, false) }()
	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("collections did not sync in parallel")
		}
	}
	close(release)
	wg.Wait()
	if _, ok := a.collectionSyncReport(c1); !ok {
		t.Error("collection 1 missing report")
	}
	if _, ok := a.collectionSyncReport(c2); !ok {
		t.Error("collection 2 missing report")
	}
}
