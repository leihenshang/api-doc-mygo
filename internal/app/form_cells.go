package app

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// formCell is one bound form field's editing state: a signal the control
// binds, and the model value the signal and the field last agreed on.
//
// The model stays the source that is saved, sent and serialized; the signal
// is what the widget follows while the dialog or page is up. A change the
// widget makes to its signal is watched (bind) and written into the model
// once, recording the value it agreed on; a value the model got from
// elsewhere (a load, an import, a test, an undo) is picked up when the field
// is drawn again — or explicitly with sync where the page is not drawn again,
// and sync records the value first so the watch does not mistake the write
// for a user edit.
type formCell[T comparable] struct {
	sig *ui.Signal[T]
	at  T
}

// cellStore holds a form's cells by field key. The zero value is ready to
// use; its owner is held by pointer so the map and signals are never copied.
type cellStore[T comparable] struct {
	cells map[string]*formCell[T]
}

// get returns the signal a field binds as the page is built: the one kept
// from the last build while the model still holds the value it was seeded
// from, and a fresh one seeded from what the model holds now otherwise. It
// creates a signal, so it runs while the component is built, never inside a
// binding.
func (s *cellStore[T]) get(key string, cur T) *ui.Signal[T] {
	if s.cells == nil {
		s.cells = map[string]*formCell[T]{}
	}
	c := s.cells[key]
	if c == nil || c.at != cur {
		c = &formCell[T]{sig: ui.NewSignal(cur), at: cur}
		s.cells[key] = c
	}
	return c.sig
}

// wrote records the value a control wrote into the model, so the cell and
// the model stay in agreement and the next build keeps the same signal.
func (s *cellStore[T]) wrote(key string, v T) {
	if s.cells == nil {
		s.cells = map[string]*formCell[T]{}
	}
	if c := s.cells[key]; c != nil {
		c.at = v
		return
	}
	s.cells[key] = &formCell[T]{sig: ui.NewSignal(v), at: v}
}

// sync writes a model value changed outside the control into the cell's
// signal (where writes are reported: a handler, a Watch's apply, an
// AfterFrame bridge), so a field that is not being rebuilt follows it too.
// The snapshot is recorded first, so the field's watch sees the write as
// already agreed on and does not run the model's side effects for it.
func (s *cellStore[T]) sync(key string, cur T) {
	if s.cells == nil {
		return
	}
	c := s.cells[key]
	if c == nil || c.at == cur {
		return
	}
	c.at = cur
	c.sig.Set(cur)
}

// bind watches the signal a field binds and writes an edit into the model: a
// value the cell's snapshot has not recorded is the user's change, so the
// snapshot follows and set runs once.
//
// The first run of the watch is the subscription itself, not an edit, and is
// skipped. A write the page made itself (sync set the snapshot before moving
// the signal) already matches and is skipped too, so only real edits reach
// set and the side effects (Dirty, saving, switching) it carries. A signal
// that is no longer the cell's — the model moved on and get made a new one —
// is ignored.
func (s *cellStore[T]) bind(key string, sig *ui.Signal[T], set func(T)) {
	first := true
	ui.Watch(sig.Get, func(v, _ T) {
		if first {
			first = false
			return
		}
		c := s.cells[key]
		if c == nil || c.sig != sig || c.at == v {
			return
		}
		c.at = v
		set(v)
	})
}

// formCells groups a page's or tab's bound form fields by value type, so one
// owner can keep signals for its strings, flags and numbers.
type formCells struct {
	strs   cellStore[string]
	bools  cellStore[bool]
	ints   cellStore[int]
	floats cellStore[float64]
	states cellStore[ui.CheckState]
	tools  *toolsState
}

// toolsState is the tools page's own state: the input and output text and the
// status line, held as persistent signals the text areas and the status line
// bind directly. Nothing persists them and no model field mirrors them, so
// they are made once and simply set (see view_tools.go).
type toolsState struct {
	input  *ui.Signal[string]
	output *ui.Signal[string]
	msg    *ui.Signal[string]
	err    *ui.Signal[bool]
}

// tool returns the tools page's signals, making them on first use.
func (f *formCells) tool() *toolsState {
	if f.tools == nil {
		f.tools = &toolsState{
			input:  ui.NewSignal(""),
			output: ui.NewSignal(""),
			msg:    ui.NewSignal(""),
			err:    ui.NewSignal(false),
		}
	}
	return f.tools
}

// rowCellSet is the persistent cell state of a table whose rows are plain
// structs without ids (body fields, response fields, assertions): the rows
// are keyed by their place, the snapshot tells an edit the table made from a
// change made elsewhere, and a row whose model row changed gets a new
// generation so ui.For builds it again over the new values.
type rowCellSet[T any, C any] struct {
	rows    map[string]*C
	nextGen int
	synced  ui.Signal[int]
	newCell func(gen int, row T) *C
	matches func(c *C, row T) bool
	genOf   func(c *C) int
}

// rowItem is one row of such a table for ui.For.
type rowItem struct {
	key string
	idx int
	gen int
}

// reconcile brings the cells in line with the model, as kvTableCells does for
// the keyed tables: rows that still match keep their cells, rows that changed
// elsewhere (or are new) start over with a fresh generation, and the cells of
// rows that are gone are dropped. It makes the signals a new row needs, so it
// runs in the component's body or a Watch's apply.
func (s *rowCellSet[T, C]) reconcile(rows []T) {
	if s.rows == nil {
		s.rows = map[string]*C{}
	}
	live := make(map[string]bool, len(rows))
	for i := range rows {
		k := rowPosKey(i)
		live[k] = true
		c := s.rows[k]
		if c == nil || !s.matches(c, rows[i]) {
			s.nextGen++
			s.rows[k] = s.newCell(s.nextGen, rows[i])
		}
	}
	for k := range s.rows {
		if !live[k] {
			delete(s.rows, k)
		}
	}
}

// list is the rows for ui.For from what reconcile left: places and the
// generation of each row's cells. It creates nothing, so the binding may run
// it whenever the synced signal moves.
func (s *rowCellSet[T, C]) list(rows []T) []rowItem {
	out := make([]rowItem, len(rows))
	for i := range rows {
		gen := 0
		if c := s.rows[rowPosKey(i)]; c != nil {
			gen = s.genOf(c)
		}
		out[i] = rowItem{key: rowPosKey(i), idx: i, gen: gen}
	}
	return out
}

// cell returns the cell a row item shows, or nil once the row is gone.
func (s *rowCellSet[T, C]) cell(item rowItem) *C {
	if s.rows == nil {
		return nil
	}
	return s.rows[item.key]
}

// rowPosKey names a row by its place; these tables' rows carry no id, so the
// place is the identity the model gives them.
func rowPosKey(i int) string { return "i:" + strconv.Itoa(i) }

// rowPosOf reads the place out of a place key, or -1 when it names none.
func rowPosOf(key string) int {
	if len(key) < 3 || key[:2] != "i:" {
		return -1
	}
	n, err := strconv.Atoi(key[2:])
	if err != nil || n < 0 {
		return -1
	}
	return n
}

// Cells of the body field table (tab.Req.Fields).
type fieldRowCells struct {
	gen      int
	name     *ui.Signal[string]
	typ      *ui.Signal[string]
	required *ui.Signal[bool]
	example  *ui.Signal[string]
	desc     *ui.Signal[string]

	mName, mTyp, mExample, mDesc string
	mRequired                    bool
}

func newFieldRowCells(gen int, row Field) *fieldRowCells {
	return &fieldRowCells{
		gen:  gen,
		name: ui.NewSignal(row.Name), typ: ui.NewSignal(row.Type), required: ui.NewSignal(row.Required),
		example: ui.NewSignal(row.Example), desc: ui.NewSignal(row.Description),
		mName: row.Name, mTyp: row.Type, mRequired: row.Required, mExample: row.Example, mDesc: row.Description,
	}
}

func (c *fieldRowCells) matches(row Field) bool {
	return c.mName == row.Name && c.mTyp == row.Type && c.mRequired == row.Required &&
		c.mExample == row.Example && c.mDesc == row.Description
}

// Cells of the response field table (tab.Req.RespDoc.Params).
type respParamRowCells struct {
	gen      int
	name     *ui.Signal[string]
	typ      *ui.Signal[string]
	required *ui.Signal[bool]
	desc     *ui.Signal[string]

	mName, mTyp, mDesc string
	mRequired          bool
}

func newRespParamRowCells(gen int, row respParam) *respParamRowCells {
	return &respParamRowCells{
		gen:  gen,
		name: ui.NewSignal(row.FieldName), typ: ui.NewSignal(row.Type), required: ui.NewSignal(row.Required),
		desc:  ui.NewSignal(row.Description),
		mName: row.FieldName, mTyp: row.Type, mRequired: row.Required, mDesc: row.Description,
	}
}

func (c *respParamRowCells) matches(row respParam) bool {
	return c.mName == row.FieldName && c.mTyp == row.Type && c.mRequired == row.Required && c.mDesc == row.Description
}

// Cells of the assertion table (tab.Req.Assertions).
type assertRowCells struct {
	gen  int
	name *ui.Signal[string]
	expr *ui.Signal[string]

	mName, mExpr string
}

func newAssertRowCells(gen int, row Assertion) *assertRowCells {
	return &assertRowCells{gen: gen, name: ui.NewSignal(row.Name), expr: ui.NewSignal(row.Expr), mName: row.Name, mExpr: row.Expr}
}

func (c *assertRowCells) matches(row Assertion) bool {
	return c.mName == row.Name && c.mExpr == row.Expr
}

// fieldCellSet, respParamCellSet and assertCellSet are the table state kept
// on the tab (see model.go): one per table, made on first use.
func (t *tab) fieldCellSet() *rowCellSet[Field, fieldRowCells] {
	if t.fieldCells == nil {
		t.fieldCells = &rowCellSet[Field, fieldRowCells]{
			newCell: newFieldRowCells,
			matches: (*fieldRowCells).matches,
			genOf:   func(c *fieldRowCells) int { return c.gen },
		}
	}
	return t.fieldCells
}

func (t *tab) respParamCellSet() *rowCellSet[respParam, respParamRowCells] {
	if t.respParamCells == nil {
		t.respParamCells = &rowCellSet[respParam, respParamRowCells]{
			newCell: newRespParamRowCells,
			matches: (*respParamRowCells).matches,
			genOf:   func(c *respParamRowCells) int { return c.gen },
		}
	}
	return t.respParamCells
}

func (t *tab) assertCellSet() *rowCellSet[Assertion, assertRowCells] {
	if t.assertCells == nil {
		t.assertCells = &rowCellSet[Assertion, assertRowCells]{
			newCell: newAssertRowCells,
			matches: (*assertRowCells).matches,
			genOf:   func(c *assertRowCells) int { return c.gen },
		}
	}
	return t.assertCells
}

// syncTabForms brings the tab's bound field signals in line with the request
// the tab holds now: an undo or redo swaps the whole request, and the inputs
// bound to its fields should show the swapped values at once rather than on
// the next rebuild. It runs in a handler, so setting the signals is allowed.
func (t *tab) syncTabForms() {
	if t.forms == nil || t.Req == nil {
		return
	}
	f := t.forms
	f.strs.sync("req-name", t.Req.Name)
	f.strs.sync("req-method", t.Req.Method)
	f.strs.sync("req-url", t.Req.URL)
	f.strs.sync("body-type", t.Req.BodyType)
	f.strs.sync("req-docs", t.Req.Docs)
	f.strs.sync("auth-type", t.Req.AuthType)
	f.strs.sync("auth-user", t.Req.AuthUser)
	f.strs.sync("auth-pass", t.Req.AuthPass)
	f.strs.sync("auth-token", t.Req.AuthToken)
	f.strs.sync("auth-key", t.Req.AuthKey)
	f.strs.sync("auth-value", t.Req.AuthValue)
	if g := t.Req.GRPC; g != nil {
		f.strs.sync("grpc-target", g.Target)
		f.strs.sync("grpc-service", g.Service)
		f.strs.sync("grpc-method", g.Method)
		f.strs.sync("grpc-proto", g.Proto)
		f.strs.sync("grpc-imports", strings.Join(g.Imports, ", "))
		stream := g.Stream
		if stream == "" {
			stream = "unary"
		}
		f.strs.sync("grpc-stream", stream)
		f.strs.sync("grpc-message", g.Message)
		compress := g.Compress
		if compress == "" {
			compress = "identity"
		}
		f.strs.sync("grpc-compress", compress)
		tlsMode := "none"
		if g.TLS != nil && g.TLS.Mode != "" && g.TLS.Mode != "tls" {
			tlsMode = "none"
		} else if g.TLS != nil && g.TLS.Mode == "tls" {
			tlsMode = "tls"
		}
		f.strs.sync("grpc-tls-mode", tlsMode)
		if g.TLS != nil {
			f.strs.sync("grpc-tls-ca", g.TLS.CA)
			f.strs.sync("grpc-tls-cert", g.TLS.Cert)
			f.strs.sync("grpc-tls-key", g.TLS.Key)
			f.bools.sync("grpc-tls-skip", g.TLS.InsecureSkipVerify)
		}
	}
}

// input binds a text input to a string field: the persistent signal (seeded
// from cur when the model moved on) is what the input shows, and a change
// calls set and records the value in the cell. It is the signal twin of the
// compat singleLineInput/textInputField; the caller adds its own Style/Label.
func (f *formCells) input(key, cur string, set func(string)) *appInput {
	sig := f.strs.get(key, cur)
	in := &appInput{TextInputElement: ui.TextInput(sig)}
	// The shared single-line frame: the same size and inset singleLineInput
	// gives (callers' later Style attrs override what they set themselves).
	in.Style(s.Height(appControlHeight), s.Padding(0, appControlPadX), s.FontSize(12))
	f.strs.bind(key, sig, set)
	return in
}

// textarea binds a multi-line field's TextArea to its persistent signal.
func (f *formCells) textarea(key, cur string, set func(string)) *ui.TextAreaElement {
	sig := f.strs.get(key, cur)
	ta := ui.TextArea(sig)
	f.strs.bind(key, sig, set)
	return ta
}

// checkbox binds a check box to a boolean field.
func (f *formCells) checkbox(key string, cur bool, label string, set func(bool)) ui.Element {
	sig := f.bools.get(key, cur)
	f.bools.bind(key, sig, set)
	return ui.Checkbox(sig, label)
}

// checkboxState binds a tri-state check box to a CheckState field.
func (f *formCells) checkboxState(key string, cur ui.CheckState, label string, set func(ui.CheckState)) ui.Element {
	sig := f.states.get(key, cur)
	f.states.bind(key, sig, set)
	return ui.CheckboxState(sig, label)
}

// switchBox binds a switch to a boolean field.
func (f *formCells) switchBox(key string, cur bool, label string, set func(bool)) ui.Element {
	sig := f.bools.get(key, cur)
	f.bools.bind(key, sig, set)
	return ui.Switch(sig, "").Label(label)
}

// selectStr binds a drop-down to a string field. The choice is a signal the
// picker writes; bind carries the edit into the model.
func (f *formCells) selectStr(key, cur string, options []string, set func(string)) ui.Element {
	sig := f.strs.get(key, cur)
	f.strs.bind(key, sig, set)
	return ui.Select(sig, options)
}

// ensureForms returns the tab's persistent form cells, made on first use.
func (t *tab) ensureForms() *formCells {
	if t.forms == nil {
		t.forms = &formCells{}
	}
	return t.forms
}

// ensureForms returns the app's persistent form cells for dialogs and panels
// not tied to a tab, made on first use.
func (a *app) ensureForms() *formCells {
	if a.forms == nil {
		a.forms = &formCells{}
	}
	return a.forms
}

// ensureForms returns the scope state's persistent form cells: the scope
// settings editor (scripts, auth) stays up across rebuilds of its page.
func (s *ScopeState) ensureForms() *formCells {
	if s.forms == nil {
		s.forms = &formCells{}
	}
	return s.forms
}

// mockRootFormKey names the per-collection Mock enable box's form cell: the
// route list panel and the collection panel draw the same switch, so the
// scope ("col" for the collection panel, "list" for the route list) keeps
// their elements' cells apart while each follows the same model flag.
func mockRootFormKey(scope string, col *collection) string {
	return "mock-on:" + scope + ":" + mockRootKey(col)
}

// runnerPanelKey names the runner panel's collection in the form cells of
// its selection boxes, so two collections' runners do not share cells.
func (a *app) runnerPanelKey() string {
	if c := a.currentCollection(); c != nil {
		return collectionKey(c)
	}
	return ""
}
