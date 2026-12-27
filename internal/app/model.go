package app

import (
	"context"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tab is one open item: a request (Req), a markdown document (Doc), or the
// collection overview (Overview). Req is nil for document and overview tabs;
// the MD editor state lives in Md.
type tab struct {
	Overview         bool         // collection overview tab, shown as a normal closeable tab
	Scope            *ScopeState  // set for folder/collection scope-settings tabs
	Conflict         *conflictTab // set for a sync conflict difference tab
	Req              *Request
	Doc              *mdDoc
	Md               *mdEditor
	URLHL            *urlHighlight                     // experimental inline URL variable editor
	BodyHL           *jsonHighlight                    // editable request body with response-colored JSON
	RespSampleHL     *jsonHighlight                    // editable response sample with response-colored JSON
	bodyEditHeight   float32                           // dragged height of the request body editor, 0 = default
	sampleEditHeight float32                           // dragged height of the response sample editor, 0 = default
	jsonDoc          *jsonDoc                          // formatted body; its tokens and spans are built on demand
	jsonTree         jsonTree                          // response JSON tree view (parsed tree + fold + list state)
	bodyTree         jsonTree                          // request body JSON tree view
	respSampleTree   jsonTree                          // response sample JSON tree view
	BodyTreeOn       bool                              // request body shows the JSON tree instead of the source editor
	RespSampleTreeOn bool                              // response sample shows the JSON tree instead of the source editor
	xmlDoc           *xmlDoc                           // colored XML response body
	findView         *findViewCache                    // line projection of the flat response while find is open
	findList         *ui.ListElement[findViewRow, int] // scroll position of the virtualized find view
	findScrollKey    string                            // last match key scrolled to in findList
	findTextC        findTextCache                     // cached search text of the response (find.go)
	findMatchC       findMatchCache                    // cached matches of the current search (find.go)
	Res              *result
	exampleName      string
	exampleUID       string
	// viewingExample marks that the pane shows a picked saved example or
	// history response rather than the request's own live/unsent state.
	viewingExample bool
	formattedBody  string // response body formatted in place; "" means original
	formattedSrc   string // body the formatting was derived from (auto-invalidates)
	formattedKind  string // json | xml, for the toggle label
	Dirty          bool
	// serverDeleted marks a tab whose item was removed on the server: the tab
	// keeps its content for Save As instead of closing. Cleared when the tab
	// is refreshed or saved as a copy.
	serverDeleted bool
	// colDir records which collection a document tab belongs to. A request tab
	// carries this on Req.Root; a document has no such field, and a server
	// delete removes it from the tree, so the tab needs its own pointer to
	// resolve the collection for Save As and refresh.
	colDir string
	// 地址栏与参数表互相跟随：两个指纹记录上一次画帧看到的样子，
	// 谁的指纹变了就朝另一侧同步（见 syncURLAndParams）。
	paramsSig             string
	urlSig                string
	syncSeeded            bool // 是否已经为 paramSig 播过基线（首次画帧不改 URL）
	undo                  []*Request
	redo                  []*Request
	undoBase              *Request
	undoAt                time.Time
	lastEdit              time.Time
	lastDraft             time.Time
	Sending               bool
	sendCancel            context.CancelFunc
	StreamEvents          []StreamEvent
	StreamEventsTruncated bool // 事件数到上限，后面的已丢弃（正文另有字节上限）
	Section               int
	// sectionSig and respSectionSig mirror Section/RespSection for the view: the
	// segment row's chosen chip and the pane it shows follow them, and each is
	// seeded from its field the first time the view asks.
	sectionSig     *ui.Signal[int]
	respSectionSig *ui.Signal[int]
	// rawSig, bodyTreeSig and respSampleTreeSig mirror Raw, BodyTreeOn and
	// RespSampleTreeOn for the view: the two tree switches and the raw toggle
	// change what the panes draw, so those panes follow the signals.
	rawSig            *ui.Signal[bool]
	bodyTreeSig       *ui.Signal[bool]
	respSampleTreeSig *ui.Signal[bool]
	// kvCellSets is the editing state of the tab's key/value tables, by table
	// key (query, header, var, ...): the cells the controls bind (table_cells.go).
	kvCellSets map[string]*kvTableCells
	// forms holds the persistent editing signals of the tab's bound form
	// fields, and the three cell sets below those of its plain-struct tables
	// (body fields, response fields, assertions) — see form_cells.go.
	forms          *formCells
	fieldCells     *rowCellSet[Field, fieldRowCells]
	respParamCells *rowCellSet[respParam, respParamRowCells]
	assertCells    *rowCellSet[Assertion, assertRowCells]
	// dirtySig mirrors the tab's unsaved mark for the strip: the dot beside the
	// title follows it, since the view is built once and typing in the editor
	// only sets a plain field.
	dirtySig *ui.Signal[bool]
	// respSig counts what the response pane shows changing: a send starting or
	// arriving, an example or a history entry picked, a format toggle. The pane
	// is rebuilt from it, because Res and Sending are plain fields.
	respSig *ui.Signal[int]
	// editorSig counts changes to how the request body is shown (its type, the
	// source/field-table segment, the JSON tree switch): the editor is rebuilt
	// from it, since those choices live in plain fields.
	editorSig *ui.Signal[int]
	// rowsSig counts edits to the request's tables (a row added, removed,
	// reordered or switched to a file): the rows are rebuilt from it, since the
	// slices they come from are plain fields.
	rowsSig        *ui.Signal[int]
	DocsMode       int // request docs segment: 0 rendered, 1 Markdown source
	docsModeSig    *ui.Signal[int]
	BodyMode       int // request body segment: 0 source, 1 field table
	RespFieldsMode int // response fields segment: 0 sample + field table, 1 headers
	RespSection    int
	Raw            bool
	Seq            int
	splitSet       bool
	splitVertical  bool
	panePercentS   *ui.Signal[float32]
	paneVerticalS  *ui.Signal[float32]
	// tableWidths keeps the draggable name-column width of each request table
	// (query/header/form/fields…), in DIPs, for this tab. colSigs holds the same
	// widths as the signals the column splits follow (see tableColSignal).
	tableWidths map[string]*float32
	colSigs     map[string]*ui.Signal[float32]
}

// panePercentValue, panePercentSignal, paneVerticalValue and paneVerticalSignal
// hold the request/response split ratio as signals. The splitter writes the
// signal directly; methods below read it. The value passed to the signal
// constructor is only used the first time the tab builds its split.
func (t *tab) panePercentValue() float32 {
	if t.panePercentS == nil {
		return 0
	}
	return t.panePercentS.Peek()
}

func (t *tab) panePercentSignal(initial float32) *ui.Signal[float32] {
	if t.panePercentS == nil {
		t.panePercentS = ui.NewSignal(initial)
	}
	return t.panePercentS
}

func (t *tab) setPanePercent(v float32) {
	t.panePercentS = ui.NewSignal(v)
}

func (t *tab) paneVerticalValue() float32 {
	if t.paneVerticalS == nil {
		return 0
	}
	return t.paneVerticalS.Peek()
}

func (t *tab) paneVerticalSignal(initial float32) *ui.Signal[float32] {
	if t.paneVerticalS == nil {
		t.paneVerticalS = ui.NewSignal(initial)
	}
	return t.paneVerticalS
}

func (t *tab) setPaneVertical(v float32) {
	if t.paneVerticalS == nil {
		t.paneVerticalS = ui.NewSignal(v)
	} else {
		t.paneVerticalS.Set(v)
	}
}

// sectionSignal is the request section the tab shows, as a signal: the segment
// row and the pane below it both follow a click. The plain Section field stays
// the source of truth and seeds the signal on first use.
func (t *tab) sectionSignal() *ui.Signal[int] {
	if t.sectionSig == nil {
		t.sectionSig = ui.NewSignal(t.Section)
	}
	return t.sectionSig
}

func (t *tab) setSection(i int) {
	t.Section = i
	t.sectionSignal().Set(i)
}

// respSectionSignal is the response segment (body, headers, cookies, asserts).
func (t *tab) respSectionSignal() *ui.Signal[int] {
	if t.respSectionSig == nil {
		t.respSectionSig = ui.NewSignal(t.RespSection)
	}
	return t.respSectionSig
}

func (t *tab) setRespSection(i int) {
	t.RespSection = i
	t.respSectionSignal().Set(i)
}

// respSignal is the revision of the response pane.
func (t *tab) respSignal() *ui.Signal[int] {
	if t.respSig == nil {
		t.respSig = ui.NewSignal(0)
	}
	return t.respSig
}

// touchResp rebuilds the response pane after what it shows changed.
func (t *tab) touchResp() {
	if t == nil {
		return
	}
	sig := t.respSignal()
	sig.Set(sig.Peek() + 1)
}

func (t *tab) pickResponseExample(ex responseExample) {
	t.exampleName, t.exampleUID = ex.Name, ex.UID
	t.viewingExample = true
	t.Res = exampleResult(ex)
	t.setRaw(false)
	t.touchResp()
}

// returnFromResponseExample leaves the saved example or history response and
// returns the pane to the unsent state it has right after opening the tab.
func (t *tab) returnFromResponseExample() {
	t.Res = nil
	t.StreamEvents = nil
	t.StreamEventsTruncated = false
	t.resetResponseExampleMark()
	t.touchResp()
}

// resetResponseExampleMark drops the selection marks without touching Res, for
// paths (send, delete, sync removal) that already own what Res should be.
func (t *tab) resetResponseExampleMark() {
	t.exampleName, t.exampleUID = "", ""
	t.viewingExample = false
}

// editorSignal is the revision of the request body editor.
func (t *tab) editorSignal() *ui.Signal[int] {
	if t.editorSig == nil {
		t.editorSig = ui.NewSignal(0)
	}
	return t.editorSig
}

// touchEditor rebuilds the body editor after its type or view mode changed.
func (t *tab) touchEditor() {
	if t == nil {
		return
	}
	sig := t.editorSignal()
	sig.Set(sig.Peek() + 1)
}

// rowsSignal is the revision of the tab's key/value tables.
func (t *tab) rowsSignal() *ui.Signal[int] {
	if t.rowsSig == nil {
		t.rowsSig = ui.NewSignal(0)
	}
	return t.rowsSig
}

// touchRows tells the tables that a row was added, removed or reordered.
func (t *tab) touchRows() {
	if t == nil {
		return
	}
	sig := t.rowsSignal()
	sig.Set(sig.Peek() + 1)
}

// dirtySignal mirrors the unsaved mark for the tab strip.
func (t *tab) dirtySignal() *ui.Signal[bool] {
	if t.dirtySig == nil {
		t.dirtySig = ui.NewSignal(t.Dirty)
	}
	return t.dirtySig
}

// setDirty marks the tab saved or unsaved in the field and in the signal the
// strip's dot follows.
func (t *tab) setDirty(v bool) {
	t.Dirty = v
	t.dirtySignal().Set(v)
}

// docsModeSignal mirrors DocsMode for the request docs pane: 编辑 and 完成
// swap the pane between the rendered Markdown and its source.
func (t *tab) docsModeSignal() *ui.Signal[int] {
	if t.docsModeSig == nil {
		t.docsModeSig = ui.NewSignal(t.DocsMode)
	}
	return t.docsModeSig
}

// setDocsMode switches the request docs pane between rendered (0) and source (1).
func (t *tab) setDocsMode(v int) {
	t.DocsMode = v
	t.docsModeSignal().Set(v)
}

// rawSignal mirrors Raw for the response pane.
func (t *tab) rawSignal() *ui.Signal[bool] {
	if t.rawSig == nil {
		t.rawSig = ui.NewSignal(t.Raw)
	}
	return t.rawSig
}

// setRaw turns the raw body on or off, in the field and in the signal the pane
// follows.
func (t *tab) setRaw(v bool) {
	t.Raw = v
	t.rawSignal().Set(v)
}

// bodyTreeOnSignal mirrors BodyTreeOn for the request body editor.
func (t *tab) bodyTreeOnSignal() *ui.Signal[bool] {
	if t.bodyTreeSig == nil {
		t.bodyTreeSig = ui.NewSignal(t.BodyTreeOn)
	}
	return t.bodyTreeSig
}

// setBodyTreeOn switches the request body between the JSON tree and the source
// editor.
func (t *tab) setBodyTreeOn(v bool) {
	t.BodyTreeOn = v
	t.bodyTreeOnSignal().Set(v)
}

// respSampleTreeOnSignal mirrors RespSampleTreeOn for the response sample.
func (t *tab) respSampleTreeOnSignal() *ui.Signal[bool] {
	if t.respSampleTreeSig == nil {
		t.respSampleTreeSig = ui.NewSignal(t.RespSampleTreeOn)
	}
	return t.respSampleTreeSig
}

// setRespSampleTreeOn switches the response sample between the tree and the
// source editor.
func (t *tab) setRespSampleTreeOn(v bool) {
	t.RespSampleTreeOn = v
	t.respSampleTreeOnSignal().Set(v)
}

func (t *tab) isDoc() bool      { return t != nil && t.Doc != nil }
func (t *tab) isOverview() bool { return t != nil && t.Overview }

// title is the label shown in the tab bar and used in status messages.
func (t *tab) title() string {
	if t.isOverview() {
		return T("概览")
	}
	if t.Scope != nil {
		return t.Scope.Title
	}
	if t.Conflict != nil {
		return t.Conflict.rec.Name
	}
	if t.isDoc() {
		return t.Doc.Name
	}
	if t.Req != nil {
		return t.Req.Name
	}
	return ""
}

func statusColor(status int, failed bool, danger, success, text s.Color) s.Color {
	if failed || status >= 400 {
		return danger
	}
	if status >= 200 && status < 300 {
		return success
	}
	return text
}

func displayName(r *Request) string {
	if r.Folder == "" {
		return r.Name
	}
	return r.Folder + "/" + r.Name
}
