package app

// 周期任务的统一调度辅助：同步更新轮询（sync_poll.go）与自动保存（undo.go）
// 都是「在窗口主线程上反复唤醒的检查」，共用这一个定时循环。

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// periodicLoop is one check an app runs on the window's main thread again and
// again: a heartbeat or a due time armed through the window context's After.
// It keeps the context it was started on and the cancel of the one armed
// wakeup, which gives the three properties every periodic job needs:
//
//   - arming again cancels the timer in flight first, so starting the loop
//     twice (a rebuilt view, a test turning it on) never stacks two timers;
//   - every wakeup arms the next one, so the loop repeats for as long as the
//     window lives; nothing runs while the window is at rest;
//   - the timers belong to the window's context: closing the window stops
//     them, so a closed window runs no more checks.
//
// The app supplies the callbacks when it starts the loop: enabled says whether
// it should keep running, wait is how long to sleep before the next wakeup,
// and wake does one pass (batched and untracked, as an event handler runs).
type periodicLoop struct {
	ctx     *ui.Context
	cancel  func()
	enabled func() bool
	wait    func() time.Duration
	wake    func()
}

// start records the window context and arms the loop when it is enabled. The
// view calls it once; a second call re-arms the one loop rather than adding a
// second.
func (l *periodicLoop) start(c *ui.Context) {
	l.disarm()
	l.ctx = c
	l.arm()
}

// rearm reschedules the armed wakeup: after the loop's due time changed (a
// poll interval edited) or a test turned the loop on after the view was built.
func (l *periodicLoop) rearm() {
	l.arm()
}

// arm cancels the timer in flight, if any, and arms the next wakeup when the
// loop has a window and is enabled.
func (l *periodicLoop) arm() {
	l.disarm()
	if l.ctx == nil || l.enabled == nil || !l.enabled() {
		return
	}
	var d time.Duration
	if l.wait != nil {
		d = l.wait()
	}
	c := l.ctx
	l.cancel = c.After(d, func() {
		// This wakeup has fired: nothing is armed until the loop arms again.
		l.cancel = nil
		if l.enabled == nil || !l.enabled() {
			return
		}
		if l.wake != nil {
			l.wake()
		}
		l.arm()
	})
}

// disarm cancels the armed wakeup, if any.
func (l *periodicLoop) disarm() {
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
}

// window returns the context the loop runs on (nil before start): a check it
// fires posts its results back to the main thread through it.
func (l *periodicLoop) window() *ui.Context { return l.ctx }
