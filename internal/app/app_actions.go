package app

// 顶层动作：发送请求与 Mock 开关。

import (
	"api-doc-mygo/internal/channel"
	"api-doc-mygo/internal/jobs"
	"context"
	"strings"
)

// streamEventLimit caps one tab's live event list: a chatty stream would
// otherwise grow it without bound. The response body has its own byte cap.
const streamEventLimit = 2000

// send runs the active request. With a window it runs in a goroutine so the
// main thread keeps drawing; ui.Tester has no window, so tests run inline.
func (a *app) send() {
	t := a.activeRequestTab()
	if t == nil {
		a.setStatus(T("请先打开一个请求"), true)
		return
	}
	if t.Sending {
		return
	}
	t.Sending = true
	t.Res = nil
	t.StreamEvents = nil
	t.StreamEventsTruncated = false
	t.touchResp()
	// A new send produces a live response, so the example/history selection is
	// no longer what the pane shows. Clear both marks; otherwise the dropdown
	// keeps the old example name or checked item after the response arrives.
	t.resetResponseExampleMark()

	ctx, cancel := context.WithCancel(context.Background())
	t.sendCancel = cancel
	seq := t.Seq
	r := t.Req.Clone()
	// The request only stores an ignore-certificates opt-in; nil follows the
	// global setting. HTTP and SSE already use the shared client built from
	// that setting, so do not turn the global switch into a per-request
	// transport override (which would lose proxy/mTLS). WSS builds its own TLS
	// config and gets the resolved value below.
	if r.InsecureSSL != nil && !*r.InsecureSSL {
		r.InsecureSSL = nil
	}
	// The root is fixed now: the environment and collection defaults used by
	// this send come from it, even if the user switches roots while it runs.
	root, rootName := r.Root, ""
	if col := a.currentCollection(); col != nil {
		if root == "" {
			root = col.Dir
		}
		if col.Dir == root || root == "" {
			rootName = col.Name
		}
	}
	if rootName == "" {
		rootName = a.collectionNameByDir(root)
	}
	if r.TimeoutSec <= 0 {
		r.TimeoutSec = a.prefs.TimeoutSec
	}
	env := a.currentEnv()
	// Read the settings this send needs before it leaves the main thread. The
	// job runs in a goroutine while the settings dialog keeps writing a.prefs,
	// so reading the struct from inside it is a data race even though the two
	// paths look harmless on their own. A snapshot of the two values used below
	// is all that is required.
	insecureFromSettings := a.prefs.InsecureSSL
	emit := func(ev StreamEvent) {
		apply := func() {
			if target := a.tabBySeq(seq); target != nil {
				if len(target.StreamEvents) >= streamEventLimit {
					if !target.StreamEventsTruncated {
						target.StreamEventsTruncated = true
						target.touchResp()
					}
					return
				}
				target.StreamEvents = append(target.StreamEvents, ev)
				target.touchResp()
			}
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}
	do := func() {
		defer cancel()
		var res *result
		switch r.Kind {
		case "grpc":
			res = a.sendGRPC(ctx, r, env, emit, insecureFromSettings)
		case "sse":
			res = sendSSE(ctx, r, env, a.client, emit)
		case "websocket":
			wr := r
			if insecureFromSettings && (wr.InsecureSSL == nil || !*wr.InsecureSSL) {
				v := true
				wr.InsecureSSL = &v
			}
			res = sendWebSocket(ctx, wr, env, emit)
		default:
			res = send(ctx, r, env, a.client)
		}
		apply := func() {
			// The user may have closed or reordered tabs while the request
			// was in flight; Seq is the stable identity, not the slice index.
			target := a.tabBySeq(seq)
			if target == nil {
				return
			}
			if res != nil {
				res.Root, res.RootName = root, rootName
				res.ReqID, res.ReqName = r.ID, r.Name
				a.stampHistory(res, T("用户"), T("界面"), T("发送请求"))
			}
			target.Sending = false
			target.sendCancel = nil
			target.Res = res
			target.touchResp()
			// Request failures are reported in the response pane; repeating
			// them in the bottom status bar made the same error appear twice.
			if res.Err == nil {
				a.setStatus(res.Summary(), false)
				a.addHistory(res)
			}
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}
	if a.win != nil {
		a.sendQueueFor(r).Go(do)
	} else {
		do()
	}
}

// cancelSend stops a send that is still running. A closed tab leaves no tab to
// show the result in, and a stream would otherwise keep its connection and its
// streamJobs slot for the rest of the session: the stream pane promises that
// closing the tab ends the connection.
func (t *tab) cancelSend() {
	if t != nil && t.sendCancel != nil {
		t.sendCancel()
	}
}

// sendQueueFor picks the queue a send runs on. Streams block until the
// connection closes, so they must not hold the shared queue's slots: two
// open stream tabs would otherwise starve ordinary sends, file reloads and
// sync probes. A missing stream queue falls back to the shared one.
func (a *app) sendQueueFor(r *Request) *jobs.Queue {
	if r != nil && a.streamJobs != nil {
		switch r.Kind {
		case "sse", "websocket":
			return a.streamJobs
		case "grpc":
			// Same test as sendGRPC's own stream check; GRPC is optional on
			// a request, so an unset config sends unary and stays shared.
			if r.GRPC != nil && strings.EqualFold(r.GRPC.Stream, "server") {
				return a.streamJobs
			}
		}
	}
	return a.jobs
}

func (a *app) toggleMock() {
	// The service panel only rebuilds on mockRevision, so every exit (started,
	// stopped, failed) must bump it — otherwise the button and badge stay stale
	// after a click and a second click silently does the opposite.
	defer a.mockTouch()
	defer a.bumpSettingsAction()
	if a.mockOn {
		if a.mock != nil {
			_ = a.mock.Close()
		}
		a.mockOn = false
		a.prefs.MockEnabled = false
		// The settings dialog's switch holds the form's signal: keep it in step
		// when the service is toggled from here.
		a.form.mockEnabled.Set(false)
		a.saveSettings()
		a.setStatus(T("本地 Mock 服务已停止"), false)
		return
	}
	// One source: the settings field. There used to be a second copy (a.mockAddr)
	// that only the startup path filled, so editing the address in Settings
	// changed nothing until the whole app restarted.
	addr := strings.TrimSpace(a.prefs.MockAddr)
	if addr == "" {
		addr = channel.DefaultMockAddr()
	}
	a.mock = newMockServer(addr)
	a.mock.setRoutes(mockRoutesFromCollections(a.mockEnabledCollections()))
	if err := a.mock.Start(); err != nil {
		a.mockErr = err.Error()
		a.setStatus(T("Mock 启动失败：")+err.Error(), true)
		return
	}
	a.mockErr = ""
	a.mockOn = true
	a.prefs.MockAddr = addr
	a.prefs.MockEnabled = true
	a.form.mockEnabled.Set(true)
	a.form.mockAddr.Set(addr)
	a.saveSettings()
	a.setStatus(T("本地 Mock 服务已启动：")+addr, false)
}
