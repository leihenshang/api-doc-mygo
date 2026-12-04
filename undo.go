package main

import (
	"reflect"
	"time"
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
	cur := t.Req.clone()
	if t.undoBase == nil {
		t.undoBase = cur
		return
	}
	if reflect.DeepEqual(t.undoBase, cur) {
		return
	}
	now := time.Now()
	if now.Sub(t.undoAt) >= undoMergeWindow {
		t.undo = append(t.undo, t.undoBase.clone())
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
	t.undoBase = t.Req.clone()
	t.undoAt = time.Now()
	t.lastEdit = time.Now()
}

func (a *app) undoActive() {
	t := a.activeRequestTab()
	if t == nil || len(t.undo) == 0 {
		return
	}
	cur := t.Req.clone()
	t.redo = append(t.redo, cur)
	prev := t.undo[len(t.undo)-1]
	t.undo = t.undo[:len(t.undo)-1]
	t.Req = prev
	t.undoBase = prev.clone()
	t.undoAt = time.Now()
	t.Dirty = true
	a.setStatus(T("已撤销"), false)
}

func (a *app) redoActive() {
	t := a.activeRequestTab()
	if t == nil || len(t.redo) == 0 {
		return
	}
	cur := t.Req.clone()
	t.undo = append(t.undo, cur)
	next := t.redo[len(t.redo)-1]
	t.redo = t.redo[:len(t.redo)-1]
	t.Req = next
	t.undoBase = next.clone()
	t.undoAt = time.Now()
	t.Dirty = true
	a.setStatus(T("已重做"), false)
}

// autoSaveTick saves a dirty request tab after the configured idle period.
// Scratch requests have no ID, so they are left for 「另存为」.
func (a *app) autoSaveTick() {
	sec := a.prefs.AutoSaveSec
	t := a.activeTab()
	if t == nil {
		return
	}
	if a.prefs.NoAutoSave || sec <= 0 {
		if !t.Dirty || t.Req == nil || t.Req.ID == "" || time.Since(t.lastDraft) < time.Second {
			return
		}
		c := a.currentCollection()
		if c != nil && c.Dir != "" {
			if err := saveDraft(c, t.Req); err != nil {
				a.setStatus(T("保存草稿失败：")+err.Error(), true)
			} else {
				t.lastDraft = time.Now()
				a.setStatus(T("已保存草稿"), false)
			}
		}
		return
	}
	if t == nil || !t.Dirty || t.lastEdit.IsZero() {
		return
	}
	if !t.isDoc() && (t.Req == nil || t.Req.ID == "") {
		return
	}
	if time.Since(t.lastEdit) < time.Duration(sec)*time.Second {
		return
	}
	msg, err := a.saveTab(t)
	if err != nil {
		a.setStatus(T("自动保存失败：")+err.Error(), true)
		return
	}
	a.lastSaved = time.Now()
	a.setStatus(T("已自动保存：")+msg, false)
}
