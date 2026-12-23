package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// appInput keeps the chained methods (Style/Placeholder/Label/OnChange...) of
// a text input after the app's own calls: the 1.0 element API returns a plain
// ui.Element from Style, which would drop them. It is only the type wrapper the
// signal-bound input helpers (singleLineInputSignal, textInputSignal) return.
//
// The old pointer helpers are gone: forms bind persistent signals instead
// (formCells in form_cells.go and the settingsForm), table cells hold their
// keys' cells (table_cells.go), and steppers/segments take signals
// (numberStepperSignal, compactSegmentedSignal).
type appInput struct {
	*ui.TextInputElement
}

func (a *appInput) Style(attrs ...style.Attr) *appInput {
	a.TextInputElement.Style(attrs...)
	return a
}

func (a *appInput) Label[V ui.StringValue](v V) *appInput {
	a.TextInputElement.Label(v)
	return a
}

func (a *appInput) Tooltip[V ui.StringValue](v V) *appInput {
	a.TextInputElement.Tooltip(v)
	return a
}

func (a *appInput) Placeholder[V ui.StringValue](v V) *appInput {
	a.TextInputElement.Placeholder(v)
	return a
}

func (a *appInput) AutoFocus(options ...ui.FocusOptions) *appInput {
	a.TextInputElement.AutoFocus(options...)
	return a
}

func (a *appInput) Password[V ui.BoolValue](v V) *appInput {
	a.TextInputElement.Password(v)
	return a
}

func (a *appInput) OnSubmit(fn func()) *appInput {
	a.TextInputElement.OnSubmit(fn)
	return a
}

func (a *appInput) OnChange(fn func()) *appInput {
	a.TextInputElement.OnChange(fn)
	return a
}

func (a *appInput) OnTextKey(fn func(ui.TextKey) bool) *appInput {
	a.TextInputElement.OnTextKey(fn)
	return a
}

func (a *appInput) OnShortcut(mods ui.Modifiers, key ui.Key, fn func()) *appInput {
	a.TextInputElement.OnShortcut(mods, key, fn)
	return a
}

func (a *appInput) Focus(options ...ui.FocusOptions) {
	a.TextInputElement.Focus(options...)
}
