package app

import "github.com/egoist/mygo/ui"

// watchAfterChange runs apply after the initial subscription when get moves to
// a value that differs from what model holds. Controls write their bound
// signal directly; the model (prefs, Request, tab fields, ...) stays the value
// that saving, sending and the sync layer read. A write that came the other
// way — the model changed and the field's signal was synced to it — already
// equals model() and is skipped, so only real edits run the side effects and
// write back. model may be nil for UI-only signals.
//
// This replaces the old control.OnChange callbacks the mygo maintenance guide
// asks callers not to use for moving a value back into an ordinary field.
func watchAfterChange[T comparable](get func() T, model func() T, apply func(T)) {
	first := true
	ui.Watch(get, func(v, _ T) {
		if first {
			first = false
			return
		}
		if model != nil && v == model() {
			return
		}
		apply(v)
	})
}

// watchEveryChange is watchAfterChange for a control whose signal is its own
// value and has no ordinary model field to compare against: apply runs on
// every change after the initial subscription.
func watchEveryChange[T comparable](get func() T, apply func(T)) {
	watchAfterChange(get, nil, apply)
}
