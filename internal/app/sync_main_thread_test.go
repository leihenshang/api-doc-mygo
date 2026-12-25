package app

import (
	"net/http/httptest"
	"testing"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo"
)

// A background sync run must never write a mygo signal off the window's
// thread: that races the event loop and panics later inside the framework
// (the sidebar rebuild popping the engine's context stack). With a window
// present, every UI-touching entry point has to be marshalled to the main
// thread. This test stands in for the window with a zero *mygo.Window (only
// its non-nil check is used) and observes marshalling through runOnMain.
func TestSyncBackgroundRunMarshalsUIToMainThread(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 1}
	srv.items = []syncing.Item{{
		Type: "api", UID: "api-1", Op: "upsert", ItemRev: 1,
		Payload: payloadJSON(t, syncing.Payload{
			Name: "远端接口", Method: "GET", URL: "https://example.test/api",
		}),
	}}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	a.win = &mygo.Window{}

	old := runOnMain
	marshalled := 0
	runOnMain = func(fn func()) {
		marshalled++
		fn()
	}
	t.Cleanup(func() { runOnMain = old })

	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	if marshalled == 0 {
		t.Fatal("a background sync run touched the UI without marshalling it to the main thread")
	}
	if a.syncRevSignal().Peek() == 0 {
		t.Error("sync surfaced nothing after a pull with a window present")
	}
}
