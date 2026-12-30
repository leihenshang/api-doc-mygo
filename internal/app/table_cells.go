package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// This file holds the editing state of the request editor's key/value tables
// (parameters, headers, variables, form fields and the inline scope tables)
// and of the environment dialog's variable table.
//
// The cells used to be wrapped per row and per build: every control got a
// throwaway ui.Signal seeded from its model field, and OnChange wrote the
// value back through a pointer into the slice. That made the widgets follow
// nothing but their own edit: a row rebuilt after a reorder was new signals
// over the same data, and a row the ui.For kept could end up holding a
// pointer into a slice the model had already replaced.
//
// Here the cells live on the owner instead (the tab for its tables, the scope
// state for its inline tables, the app for the environment dialog), keyed by
// the row's own identity. The controls bind those signals directly and write
// the model by key when they change; when the model moves under them — a URL
// sync adding a parameter, an undo restoring a request, a test writing the
// slice — the row's snapshot no longer matches and the row is made again with
// fresh signals over the new values.

// kvRowCells is the editing state of one key/value row: one signal per cell
// and a snapshot of the model row they were seeded from. The snapshot is what
// tells an edit the table itself made (it updates both sides, keeping the row)
// from a change made elsewhere (the row is made again over what the model
// holds now).
type kvRowCells struct {
	gen     int
	name    *ui.Signal[string]
	value   *ui.Signal[string]
	desc    *ui.Signal[string]
	enabled *ui.Signal[bool]
	file    *ui.Signal[bool]

	mName, mValue, mDesc string
	mEnabled, mFile      bool
}

// newKVRowCells starts the cells of one row from what the model holds now.
func newKVRowCells(gen int, row KV) *kvRowCells {
	return &kvRowCells{
		gen:      gen,
		name:     ui.NewSignal(row.Name),
		value:    ui.NewSignal(row.Value),
		desc:     ui.NewSignal(row.Description),
		enabled:  ui.NewSignal(row.Enabled),
		file:     ui.NewSignal(row.Type == "file"),
		mName:    row.Name,
		mValue:   row.Value,
		mDesc:    row.Description,
		mEnabled: row.Enabled,
		mFile:    row.Type == "file",
	}
}

// matches reports whether the model row is still the row these cells were
// seeded from (and that every edit through the cells wrote back).
func (c *kvRowCells) matches(row KV) bool {
	return c.mName == row.Name && c.mValue == row.Value && c.mDesc == row.Description &&
		c.mEnabled == row.Enabled && c.mFile == (row.Type == "file")
}

// kvRowItem is one row of a key/value table for ui.For: the key that stays
// with the row, where it sits (for the numbered labels) and which generation
// of cells it shows, so a row whose cells were made again is rebuilt too.
type kvRowItem struct {
	key string
	idx int
	gen int
}

// kvTableCells is the editing state of one table: its rows by key and the
// generation counter that tells a replaced row from a kept one.
//
// synced is bumped when reconcile has brought the cells in line with the
// model; the ui.For reads the list (which only looks at what reconcile left)
// under that signal, so a row added, removed, reordered or changed elsewhere
// is rebuilt with the cells of the model as it stands now.
type kvTableCells struct {
	rows    map[string]*kvRowCells
	nextGen int
	synced  ui.Signal[int]
}

// kvRowKey names row i: its own UID when it has one (a row with a UID keeps
// its cells through a reorder), its place otherwise (a row the model gave no
// id is its place). used carries the keys taken in this pass, so a duplicate
// UID falls back to the place rather than colliding.
func kvRowKey(rows []KV, used map[string]bool, i int) string {
	if i >= 0 && i < len(rows) && rows[i].UID != "" {
		if k := "u:" + rows[i].UID; !used[k] {
			used[k] = true
			return k
		}
	}
	k := "i:" + strconv.Itoa(i)
	used[k] = true
	return k
}

// kvRowIndexOf finds the model row a cell key names: a UID key finds the row
// wherever a reorder moved it, a place key is that place. It reports -1 when
// the row is gone (the slice shrank before the handler ran), so a handler
// never writes past the model.
func kvRowIndexOf(rows []KV, key string) int {
	if strings.HasPrefix(key, "u:") {
		uid := key[len("u:"):]
		for i := range rows {
			if rows[i].UID == uid {
				return i
			}
		}
		return -1
	}
	if strings.HasPrefix(key, "i:") {
		if n, err := strconv.Atoi(key[len("i:"):]); err == nil && n >= 0 && n < len(rows) {
			return n
		}
	}
	return -1
}

// reconcile brings the cell state in line with the model: rows whose model
// values still match their snapshot keep their cells, and a row changed
// elsewhere — or one that is new — starts over from what the model holds, with
// a fresh generation so ui.For builds it again. Cell state of rows that are
// gone is dropped in the same pass. It makes the signals a new row needs, so
// it runs in the component's body or a Watch's apply, never while a binding
// computes.
func (c *kvTableCells) reconcile(rows []KV) {
	if c.rows == nil {
		c.rows = map[string]*kvRowCells{}
	}
	used := make(map[string]bool, len(rows))
	for i := range rows {
		k := kvRowKey(rows, used, i)
		cell := c.rows[k]
		if cell == nil || !cell.matches(rows[i]) {
			c.nextGen++
			c.rows[k] = newKVRowCells(c.nextGen, rows[i])
		}
	}
	for k := range c.rows {
		if !used[k] {
			delete(c.rows, k)
		}
	}
}

// list is the table's rows for ui.For, read from what reconcile left: keys,
// places and the generation of each row's cells. It creates nothing, so the
// binding can run it whenever the synced signal moves.
func (c *kvTableCells) list(rows []KV) []kvRowItem {
	out := make([]kvRowItem, len(rows))
	used := make(map[string]bool, len(rows))
	for i := range rows {
		k := kvRowKey(rows, used, i)
		gen := 0
		if cell := c.rows[k]; cell != nil {
			gen = cell.gen
		}
		out[i] = kvRowItem{key: k, idx: i, gen: gen}
	}
	return out
}

// envVarCells is the environment dialog's table state: the variables of one
// environment by key, with the same snapshot rule as the request tables, and
// the signal of the environment's own name field.
type envVarCells struct {
	rows    map[string]*envVarRowCells
	nextGen int
	// name is the editing signal of the environment's 环境名 field; nameAt is
	// the model name it was seeded from (or written to), so a rename made
	// elsewhere (a reload, a test) starts it over when the pane is built.
	name   *ui.Signal[string]
	nameAt string
}

// envVarRowCells is the editing state of one environment variable row.
type envVarRowCells struct {
	gen     int
	name    *ui.Signal[string]
	value   *ui.Signal[string]
	enabled *ui.Signal[bool]
	secret  *ui.Signal[bool]

	mName, mValue string
	mEnabled      bool
	mSecret       bool
}

func newEnvVarRowCells(gen int, row KV) *envVarRowCells {
	return &envVarRowCells{
		gen:      gen,
		name:     ui.NewSignal(row.Name),
		value:    ui.NewSignal(row.Value),
		enabled:  ui.NewSignal(row.Enabled),
		secret:   ui.NewSignal(row.Secret),
		mName:    row.Name,
		mValue:   row.Value,
		mEnabled: row.Enabled,
		mSecret:  row.Secret,
	}
}

// newEnvVarRowCellsFor builds the cells of variable row i of env: a secret
// row loaded from disk keeps its plaintext in env.Secrets (its inline Value
// is empty), so the "show secrets" switch must seed the field from there.
// mValue still mirrors the model row so matches keeps returning true.
func newEnvVarRowCellsFor(gen int, env *environment, i int, row KV) *envVarRowCells {
	c := newEnvVarRowCells(gen, row)
	if env != nil {
		if shown := env.DisplayValue(i); shown != c.mValue {
			c.value = ui.NewSignal(shown)
		}
	}
	return c
}

func (c *envVarRowCells) matches(row KV) bool {
	return c.mName == row.Name && c.mValue == row.Value && c.mEnabled == row.Enabled && c.mSecret == row.Secret
}

// envVarItem is one variable row of the environment table for ui.For: its
// key, its place (for the numbered labels and the writes) and the generation
// of its cells.
type envVarItem struct {
	idx int
	key string
	gen int
}

// items reconciles the environment table's cells with env.Vars: a variable
// whose model row still matches its snapshot keeps its cells, one changed
// elsewhere (a reorder renumbering a place keyed row, an external write, a
// new variable) starts over from the model with a fresh generation, and the
// cells of variables that are gone are dropped.
func (c *envVarCells) items(env *environment) []envVarItem {
	vars := env.Vars
	if c.rows == nil {
		c.rows = map[string]*envVarRowCells{}
	}
	out := make([]envVarItem, len(vars))
	used := make(map[string]bool, len(vars))
	for i := range vars {
		k := envVarKey(vars, used, i)
		cell := c.rows[k]
		if cell == nil || !cell.matches(vars[i]) || (cell.mValue == "" && env.DisplayValue(i) != "") {
			cell = newEnvVarRowCellsFor(c.nextGen, env, i, vars[i])
			c.nextGen++
			c.rows[k] = cell
		}
		out[i] = envVarItem{idx: i, key: k, gen: cell.gen}
	}
	for k := range c.rows {
		if !used[k] {
			delete(c.rows, k)
		}
	}
	return out
}

// envVarKey names variable i the way kvRowKey names a table row: by its own
// UID (a variable the app added has one), by its place otherwise.
func envVarKey(vars []KV, used map[string]bool, i int) string {
	if i >= 0 && i < len(vars) && vars[i].UID != "" {
		if k := "u:" + vars[i].UID; !used[k] {
			used[k] = true
			return k
		}
	}
	k := "i:" + strconv.Itoa(i)
	used[k] = true
	return k
}

// envCellTable is the variable table state of one environment, made on first
// use. The app holds it because the environment is a plain model value the
// dialog swaps and reloads; the map goes with the environments the app still
// has (see pruneEnvCells).
func (a *app) envCellTable(env *environment) *envVarCells {
	if a.envCells == nil {
		a.envCells = map[*environment]*envVarCells{}
	}
	c := a.envCells[env]
	if c == nil {
		c = &envVarCells{}
		a.envCells[env] = c
	}
	return c
}

// envNameSignal returns the env dialog's 环境名 field signal for env: the one
// kept while it still holds the model name, a fresh one seeded from the model
// otherwise. It creates a signal, so it runs while the pane is built.
func (a *app) envNameSignal(env *environment) *ui.Signal[string] {
	c := a.envCellTable(env)
	if c.name == nil || c.nameAt != env.Name {
		c.name = ui.NewSignal(env.Name)
		c.nameAt = env.Name
	}
	return c.name
}

// pruneEnvCells drops the table state kept for environments a collection no
// longer holds (a reload builds new ones, a delete drops one), so the state
// does not outlive what it edits.
func (a *app) pruneEnvCells(col *collection) {
	if len(a.envCells) == 0 || col == nil {
		return
	}
	live := make(map[*environment]bool, len(col.Envs))
	for _, e := range col.Envs {
		if e != nil {
			live[e] = true
		}
	}
	for e := range a.envCells {
		if !live[e] {
			delete(a.envCells, e)
		}
	}
}

// textInputSignal is a compact text cell bound directly to its row's signal.
// It is the signal twin of textInputField: the table cells of the request
// editor and the environment dialog do not seed a local signal per build.
func textInputSignal(value *ui.Signal[string]) *appInput {
	return &appInput{TextInputElement: ui.TextInput(value)}
}

// kvCells returns the editing state of one table on a tab (query, header,
// var, form, ...), made on first use and kept for the tab's lifetime.
func (t *tab) kvCells(key string) *kvTableCells {
	if t.kvCellSets == nil {
		t.kvCellSets = map[string]*kvTableCells{}
	}
	c := t.kvCellSets[key]
	if c == nil {
		c = &kvTableCells{}
		t.kvCellSets[key] = c
	}
	return c
}

// kvCells returns the editing state of one inline scope table, kept on the
// scope state so it survives the pane being drawn again.
func (s *ScopeState) kvCells(key string) *kvTableCells {
	if s.kvCellSets == nil {
		s.kvCellSets = map[string]*kvTableCells{}
	}
	c := s.kvCellSets[key]
	if c == nil {
		c = &kvTableCells{}
		s.kvCellSets[key] = c
	}
	return c
}

// rowsSignal is the revision of the inline scope tables: adding, removing or
// reordering a row bumps it, and the tables draw the model again.
func (s *ScopeState) rowsSignal() *ui.Signal[int] {
	if s.rowsSig == nil {
		s.rowsSig = ui.NewSignal(0)
	}
	return s.rowsSig
}

// touchRows bumps the inline tables' revision.
func (s *ScopeState) touchRows() {
	sig := s.rowsSignal()
	sig.Set(sig.Peek() + 1)
}
