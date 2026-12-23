package app

import (
	"context"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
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
	Res              *result
	exampleName      string
	exampleUID       string
	formattedBody    string // response body formatted in place; "" means original
	formattedSrc     string // body the formatting was derived from (auto-invalidates)
	formattedKind    string // json | xml, for the toggle label
	Dirty            bool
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
	paramsSig    string
	urlSig       string
	syncSeeded   bool // 是否已经为 paramSig 播过基线（首次画帧不改 URL）
	undo         []*Request
	redo         []*Request
	undoBase     *Request
	undoAt       time.Time
	lastEdit     time.Time
	lastDraft    time.Time
	Sending      bool
	sendCancel   context.CancelFunc
	StreamEvents []StreamEvent
	Section      int
	// sectionSig and respSectionSig mirror Section/RespSection for the view: the
	// segment row's chosen chip and the pane it shows follow them, and each is
	// seeded from its field the first time the view asks.
	sectionSig     *ui.Signal[int]
	respSectionSig *ui.Signal[int]
	DocsMode       int // request docs segment: 0 rendered, 1 Markdown source
	BodyMode       int // request body segment: 0 source, 1 field table
	RespFieldsMode int // response fields segment: 0 sample, 1 headers, 2 field table
	RespSection    int
	Raw            bool
	Seq            int
	splitSet       bool
	splitVertical  bool
	panePercent    float32
	paneVertical   float32
	// tableWidths keeps the draggable name-column width of each request table
	// (query/header/form/fields…), in DIPs, for this tab.
	tableWidths map[string]*float32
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
