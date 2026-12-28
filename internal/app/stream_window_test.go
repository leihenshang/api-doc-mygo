package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// A real window's app event loop is what makes the window send path different:
// sends run on the queue and their results come back on the main thread
// through Window.Update. Two SSE tabs hold their connections open for as long
// as the user leaves them, so an ordinary request must still start and finish
// right away; putting streams on the shared two-slot queue leaves it queued
// behind them until both connections close. Closing a streaming tab must end
// its connection, as the stream pane says it does.
func TestWindowStreamsDoNotBlockOrdinarySend(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ended := map[string]chan struct{}{
		"/sse-a": make(chan struct{}),
		"/sse-b": make(chan struct{}),
	}
	var active atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sse-a", "/sse-b":
			active.Add(1)
			defer active.Add(-1)
			done := ended[r.URL.Path]
			defer close(done)
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			flusher, _ := w.(http.Flusher)
			tick := time.NewTicker(25 * time.Millisecond)
			defer tick.Stop()
			for i := 0; ; i++ {
				if _, err := fmt.Fprintf(w, "data: %s %d\n\n", r.URL.Path, i); err != nil {
					return
				}
				if flusher != nil {
					flusher.Flush()
				}
				select {
				case <-r.Context().Done():
					return
				case <-tick.C:
				}
			}
		default:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		}
	}))
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	var a *app
	var seqs [3]int
	runOnMain(func() {
		a = testApp()
		for i, r := range []*Request{
			{ID: "sse-a", Kind: "sse", Name: "sse-a", Method: "GET", URL: srv.URL + "/sse-a"},
			{ID: "sse-b", Kind: "sse", Name: "sse-b", Method: "GET", URL: srv.URL + "/sse-b"},
			{ID: "api", Kind: "http", Name: "api", Method: "GET", URL: srv.URL + "/api"},
		} {
			a.openRequest(r)
			seqs[i] = a.tabs[len(a.tabs)-1].Seq
		}
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "qa-stream-window",
			Width:   1120,
			Height:  760,
			Content: ui.View(a.view),
		})
	})
	t.Cleanup(func() {
		runOnMain(func() {
			for _, seq := range seqs {
				a.tabBySeq(seq).cancelSend()
			}
		})
		// Let every send's result land on the main thread before waiting on the
		// queues: applying a result adds its history job there, and a WaitGroup
		// Add racing a Wait is a data race the race pass reports.
		settled := waitUntil(3*time.Second, func() bool {
			done := true
			runOnMain(func() {
				for _, seq := range seqs {
					if tb := a.tabBySeq(seq); tb != nil && tb.Sending {
						done = false
					}
				}
			})
			return done
		})
		waitUntil(3*time.Second, func() bool { return active.Load() == 0 })
		if settled {
			waitQueue(3*time.Second, a)
		}
		runOnMain(func() {
			if w := a.win; w != nil {
				// Keep a.win set: a send that escaped cancellation still reads
				// it on its own goroutine, and a destroyed window accepts an
				// Update without touching a live loop.
				w.Destroy()
			}
		})
	})

	seqIndex := func(seq int) int {
		idx := -1
		runOnMain(func() {
			for i, tb := range a.tabs {
				if tb.Seq == seq {
					idx = i
					return
				}
			}
		})
		return idx
	}
	sendTab := func(seq int) {
		runOnMain(func() {
			i := -1
			for j, tb := range a.tabs {
				if tb.Seq == seq {
					i = j
					break
				}
			}
			if i < 0 {
				t.Errorf("tab %d not found", seq)
				return
			}
			a.activateTab(i)
			a.send()
		})
	}

	sendTab(seqs[0])
	sendTab(seqs[1])
	waitFor(t, 5*time.Second, "both SSE tabs connected and delivering events", func() bool {
		s0, s1 := windowTabSnapshot(a, seqs[0]), windowTabSnapshot(a, seqs[1])
		return s0.sending && s0.events >= 1 && s1.sending && s1.events >= 1
	})
	before0 := windowTabSnapshot(a, seqs[0]).events
	before1 := windowTabSnapshot(a, seqs[1]).events

	start := time.Now()
	sendTab(seqs[2])
	waitFor(t, 3*time.Second, "ordinary request finishes while two streams are open", func() bool {
		s := windowTabSnapshot(a, seqs[2])
		return s.hasRes && !s.sending
	})
	if got := windowTabSnapshot(a, seqs[2]); got.resErr != nil || got.status != 200 {
		t.Fatalf("ordinary response = %d, err %v; want 200 without error", got.status, got.resErr)
	}
	t.Logf("ordinary request finished in %s with two streams open", time.Since(start))

	waitFor(t, 2*time.Second, "both SSE tabs still running and delivering events", func() bool {
		s0, s1 := windowTabSnapshot(a, seqs[0]), windowTabSnapshot(a, seqs[1])
		return s0.sending && s0.events > before0 && s1.sending && s1.events > before1
	})

	// Closing one stream tab ends its connection; the other keeps going.
	idx := seqIndex(seqs[0])
	if idx < 0 {
		t.Fatalf("stream tab %d is gone before the test closed it", seqs[0])
	}
	runOnMain(func() { a.closeTab(idx) })
	waitFor(t, 3*time.Second, "closing the stream tab ends its connection", func() bool {
		select {
		case <-ended["/sse-a"]:
		default:
			return false
		}
		return active.Load() == 1
	})
	beforeB := windowTabSnapshot(a, seqs[1]).events
	waitFor(t, 2*time.Second, "the remaining stream keeps delivering events", func() bool {
		s := windowTabSnapshot(a, seqs[1])
		return s.sending && s.events > beforeB
	})
}

type tabSnapshot struct {
	sending bool
	events  int
	hasRes  bool
	status  int
	resErr  error
}

// windowTabSnapshot reads a tab's send state on the main thread: the event loop
// writes those fields there through Window.Update, so reading them from the
// test goroutine would race it.
func windowTabSnapshot(a *app, seq int) tabSnapshot {
	var s tabSnapshot
	runOnMain(func() {
		tb := a.tabBySeq(seq)
		if tb == nil {
			return
		}
		s.sending, s.events = tb.Sending, len(tb.StreamEvents)
		if tb.Res != nil {
			s.hasRes = true
			s.status, s.resErr = tb.Res.Status, tb.Res.Err
		}
	})
	return s
}

// waitQueue waits for every send job to finish, up to timeout; a job that
// never finishes fails the cleanup wait instead of hanging the test binary.
func waitQueue(timeout time.Duration, a *app) bool {
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.jobs.Wait()
		a.streamJobs.Wait()
		a.historyJobs.Wait()
	}()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	if !waitUntil(timeout, cond) {
		t.Fatalf("timed out after %s waiting for %s", timeout, what)
	}
}

func waitUntil(timeout time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
}
