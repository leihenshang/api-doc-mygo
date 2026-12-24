package app

import (
	"reflect"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	undoMergeWindow = 400 * time.Millisecond
	undoLimit       = 50
)

// trackUndo records the previous draft when a request changed. Rapid edits
// within 400ms share one snapshot so undo walks logical edits, not keystrokes.
func (a *app) trackUndo(t *tab) {
	if t == nil || t.Req == nil {
		return
	}
	cur := t.Req.Clone()
	if t.undoBase == nil {
		t.undoBase = cur
		return
	}
	if reflect.DeepEqual(t.undoBase, cur) {
		return
	}
	now := time.Now()
	if now.Sub(t.undoAt) >= undoMergeWindow {
		t.undo = append(t.undo, t.undoBase.Clone())
		if len(t.undo) > undoLimit {
			t.undo = t.undo[1:]
		}
		t.redo = nil
	}
	t.undoBase = cur
	t.undoAt = now
	t.lastEdit = now
}

// pushUndoSnapshot records an explicit previous state. One-shot actions such
// as "格式化" bypass the 400ms merge window, because the whole change happens
// in a single frame and must still be undoable.
func (a *app) pushUndoSnapshot(t *tab, prev *Request) {
	if t == nil || prev == nil || t.Req == nil {
		return
	}
	t.undo = append(t.undo, prev)
	if len(t.undo) > undoLimit {
		t.undo = t.undo[1:]
	}
	t.redo = nil
	t.undoBase = t.Req.Clone()
	t.undoAt = time.Now()
	t.lastEdit = time.Now()
}

func (a *app) undoActive() {
	t := a.activeRequestTab()
	if t == nil || len(t.undo) == 0 {
		return
	}
	cur := t.Req.Clone()
	t.redo = append(t.redo, cur)
	prev := t.undo[len(t.undo)-1]
	t.undo = t.undo[:len(t.undo)-1]
	t.Req = prev
	t.undoBase = prev.Clone()
	t.undoAt = time.Now()
	t.setDirty(true)
	// The tables and the bound request fields resolve the request they draw
	// through the tab: the row revision tells them the model was swapped, so
	// they reconcile against what the tab holds now instead of waiting for the
	// next unrelated rebuild.
	t.touchRows()
	t.syncTabForms()
	t.syncRequestSettingsForm()
	a.setStatus(T("已撤销"), false)
}

func (a *app) redoActive() {
	t := a.activeRequestTab()
	if t == nil || len(t.redo) == 0 {
		return
	}
	cur := t.Req.Clone()
	t.undo = append(t.undo, cur)
	next := t.redo[len(t.redo)-1]
	t.redo = t.redo[:len(t.redo)-1]
	t.Req = next
	t.undoBase = next.Clone()
	t.undoAt = time.Now()
	t.setDirty(true)
	t.touchRows()
	t.syncTabForms()
	t.syncRequestSettingsForm()
	a.setStatus(T("已重做"), false)
}

// autoSaveNow reads the clock the auto-save check compares edit and draft
// times with: time.Now unless a test set autoSaveNowFn (a Tester's Now, so
// due times follow its virtual clock).
func (a *app) autoSaveNow() time.Time {
	if a.autoSaveNowFn != nil {
		return a.autoSaveNowFn()
	}
	return time.Now()
}

// autoSaveHeartbeat is how long the auto-save loop sleeps between checks: the
// shortest idle period it waits for is one second (AutoSaveSec=1, or a
// NoAutoSave draft after one second of quiet), so one second keeps both
// prompt without waking for nothing — a wakeup with no dirty tab writes
// nothing.
const autoSaveHeartbeat = time.Second

// startAutoSave hands the auto-save loop to the window's periodic loop
// (periodic.go): one heartbeat between checks, re-armed after each wakeup and
// stopped when the window goes. The view calls it once; a second call re-arms
// the one loop rather than stacking another.
func (a *app) startAutoSave(c *ui.Context) {
	a.autoSaveLoop.enabled = func() bool { return a.autoSavePoll }
	a.autoSaveLoop.wait = func() time.Duration { return autoSaveHeartbeat }
	a.autoSaveLoop.wake = a.autoSaveWake
	a.autoSaveLoop.start(c)
}

// rearmAutoSave reschedules the armed wakeup (a test turning the loop on after
// the view was built).
func (a *app) rearmAutoSave() { a.autoSaveLoop.rearm() }

// autoSaveWake is one wakeup of the timer loop: it saves what is due at the
// app's clock; the loop arms its next check after this returns. The
// preferences AutoSaveSec and NoAutoSave are read on every wakeup, so an edit
// in the settings dialog is seen by the next check.
func (a *app) autoSaveWake() {
	if !a.autoSavePoll {
		return
	}
	a.autoSaveTickAt(a.autoSaveNow())
}

// autoSaveTick saves a dirty request tab after the configured idle period at
// the app's clock. Scratch requests have no ID, so they are left for 「另存为」.
func (a *app) autoSaveTick() {
	a.autoSaveTickAt(a.autoSaveNow())
}

// autoSaveTickAt is autoSaveTick at a given time: the timer loop passes the
// clock it woke at, and a test may pass a Tester's time.
func (a *app) autoSaveTickAt(now time.Time) {
	sec := a.prefs.AutoSaveSec
	t := a.activeTab()
	if t == nil {
		return
	}
	if a.prefs.NoAutoSave || sec <= 0 {
		if !t.Dirty || t.Req == nil || t.Req.ID == "" || now.Sub(t.lastDraft) < time.Second {
			return
		}
		c := a.currentCollection()
		if c != nil && c.Dir != "" {
			if err := saveDraft(c, t.Req); err != nil {
				a.setStatus(T("保存草稿失败：")+err.Error(), true)
			} else {
				t.lastDraft = now
				a.setStatus(T("已保存草稿"), false)
			}
		}
		return
	}
	if !t.Dirty || t.lastEdit.IsZero() {
		return
	}
	if !t.isDoc() && (t.Req == nil || t.Req.ID == "") {
		return
	}
	if now.Sub(t.lastEdit) < time.Duration(sec)*time.Second {
		return
	}
	setEditHistorySource("自动保存")
	defer setEditHistorySource("")
	msg, err := a.saveTab(t)
	if err != nil {
		a.setStatus(T("自动保存失败：")+err.Error(), true)
		return
	}
	a.lastSaved = now
	a.setStatus(T("已自动保存：")+msg, false)
}
