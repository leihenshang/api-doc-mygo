package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// This file bridges the app's plain-field state (still read and written by
// handlers and background code) to the signal-based 1.0 widgets. Each helper
// keeps a signal for the widget and writes the user's changes back into the
// field through OnChange (for input widgets) or an Effect (for splits).

func dialogSignal(p *bool) *ui.Signal[bool] {
	sig := ui.NewSignal(*p)
	ui.Effect(func() {
		v := sig.Get()
		if v != *p {
			*p = v
		}
	})
	return sig
}

func splitSignal(p *float32) *ui.Signal[float32] {
	sig := ui.NewSignal(*p)
	ui.Effect(func() {
		v := sig.Get()
		if v != *p {
			*p = v
		}
	})
	return sig
}

// appInput keeps the chained methods of a text input after the app's own
// Style/Placeholder/Label calls, which the 1.0 element API returns as a plain
// ui.Element.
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

func textInputField(p *string) *appInput {
	sig := ui.NewSignal(*p)
	in := &appInput{TextInputElement: ui.TextInput(sig)}
	in.OnChange(func() {
		*p = sig.Get()
	})
	return in
}

func textAreaField(p *string) *ui.TextAreaElement {
	sig := ui.NewSignal(*p)
	ta := ui.TextArea(sig)
	ta.OnChange(func() {
		*p = sig.Get()
	})
	return ta
}

func checkboxField(p *bool, label string) ui.Element {
	sig := ui.NewSignal(*p)
	return ui.Checkbox(sig, label).OnChange(func() {
		*p = sig.Get()
	})
}

func checkboxStateField(p *ui.CheckState, label string) ui.Element {
	sig := ui.NewSignal(*p)
	return ui.CheckboxState(sig, label).OnChange(func() {
		*p = ui.CheckState(sig.Get())
	})
}

func switchField(p *bool, labels ...string) ui.Element {
	label := ""
	if len(labels) > 0 {
		label = labels[0]
	}
	sig := ui.NewSignal(*p)
	return ui.Switch(sig, label).OnChange(func() {
		*p = sig.Get()
	})
}

func selectField(p *string, options []string) ui.Element {
	sig := ui.NewSignal(*p)
	return ui.Select(sig, options).OnChange(func() {
		*p = sig.Get()
	})
}

func segmentedField(p *int, labels ...string) *ui.ChoiceElement {
	sig := ui.NewSignal(*p)
	el := ui.Segmented(sig, labels...)
	el.OnChange(func() {
		*p = sig.Get()
	})
	return el
}

// modalPanel is the old ui.Modal(open, body) shell: the dialog body is built
// inside ui.Dialog, whose panel is styled by the caller afterwards.
func modalPanel(open *bool, body func(panel ui.Element)) {
	ui.Dialog(dialogSignal(open), body)
}

// treeCompat is a local, non-virtualized stand-in for the pre-1.0
// ui.TreeBase()/TreeItemParts builder API, so the sidebar tree keeps its
// row-building code while 1.0's data-driven ui.Tree replaces it.
type compatTree struct {
	Root compatTreeRoot
}

type compatTreeRoot struct {
	el ui.Element
}

func (r compatTreeRoot) Children(fn func()) {
	r.el.Children(fn)
}

type compatTreeItem struct {
	wrap ui.Element
	Row  ui.Element
}

func (it *compatTreeItem) Group(fn func()) {
	if it.wrap != (ui.Element{}) {
		it.wrap.Children(fn)
	}
}

func newCompatTree() *compatTree {
	el := ui.Column().Style(style.Gap(0), style.Width(style.Fill))
	return &compatTree{Root: compatTreeRoot{el: el}}
}

func (t *compatTree) Item(open *bool) *compatTreeItem {
	it := &compatTreeItem{}
	it.wrap = ui.Column().Style(style.Gap(0), style.Width(style.Fill))
	it.wrap.Children(func() {
		it.Row = ui.Row()
	})
	return it
}
