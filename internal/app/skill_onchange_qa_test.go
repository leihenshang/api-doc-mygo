package app

// OnChange 迁移验收用例：控件写信号，ui.Watch（watchAfterChange）把真实编辑写回
// 普通模型字段；外部同步写入模型再同步信号时不触发副作用（不误置 Dirty、不重复执行）。

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The central form cell binding: a value synced from the model into the
// field's signal is not an edit and does not reach set; a change the widget
// makes reaches set once.
func TestFormCellBindSkipsSyncAndAppliesEditOnce(t *testing.T) {
	var f formCells
	var set []string
	tt := ui.NewTester(func() {
		in := f.input("k", "init", func(v string) { set = append(set, v) })
		in.Label("K")
	}, 240, 120)
	tt.Frame()
	if len(set) != 0 {
		t.Fatalf("initial subscription called set: %v", set)
	}

	// The model moved and the page syncs the field to it: no edit happened.
	f.strs.sync("k", "external")
	tt.Frame()
	if len(set) != 0 {
		t.Fatalf("sync was taken for an edit: %v", set)
	}

	// The widget writes its signal: one edit.
	if c := f.strs.cells["k"]; c == nil {
		t.Fatal("form cell missing")
	} else {
		c.sig.Set("user")
	}
	tt.Frame()
	if len(set) != 1 || set[0] != "user" {
		t.Fatalf("user edit reached set %v, want [user]", set)
	}

	// Another sync back and forth stays quiet.
	f.strs.sync("k", "synced")
	tt.Frame()
	if len(set) != 1 {
		t.Fatalf("a second sync was taken for an edit: %v", set)
	}
}

// Typing in the request title writes the model and marks the tab dirty; a
// model change synced back into the field afterwards does not mark it dirty.
func TestRequestTitleEditMarksDirtyAndSyncDoesNot(t *testing.T) {
	a := testApp()
	r := a.collections[0].Folders[0].Requests[0]
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tb := a.activeTab()
	tb.Dirty = false
	tt.Frame()

	clickInput(t, tt, "请求名称")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("改名后的请求")
	tt.Frame()
	if tb.Req.Name != "改名后的请求" {
		t.Fatalf("title edit did not reach the request: %q", tb.Req.Name)
	}
	if !tb.Dirty {
		t.Error("a title edit did not mark the tab dirty")
	}

	// The model changed elsewhere (a load, an undo's replacement) and the
	// page syncs the field to it: the field follows, the dirty flag does not.
	tb.Dirty = false
	tb.Req.Name = "外部改名"
	tb.syncTabForms()
	tt.Frame()
	if tb.Dirty {
		t.Error("a synced title was taken for an edit and marked the tab dirty")
	}
	if !tt.HasText("外部改名") {
		t.Errorf("the field did not follow the synced title: %q", tt.Texts())
	}
}

// The request URL field marks the tab dirty on an edit through its watch, as
// its old OnChange did, and the URL reaches the params sync.
func TestRequestURLEditMarksDirty(t *testing.T) {
	a := testApp()
	r := a.collections[0].Folders[0].Requests[0]
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tb := a.activeTab()
	tb.Req.URL = "http://example.test/api"
	tb.syncTabForms()
	tb.Dirty = false
	tt.Frame()

	clickInput(t, tt, "请求地址")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("http://example.test/api?page=2")
	tt.Frame()
	if tb.Req.URL != "http://example.test/api?page=2" {
		t.Fatalf("URL edit did not reach the request: %q", tb.Req.URL)
	}
	if !tb.Dirty {
		t.Error("a URL edit did not mark the tab dirty")
	}
}

// Editing the tree filter writes the filter field the rows and the root
// snapshot read; the clear button clears it.
func TestTreeFilterEditWritesField(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	clickInput(t, tt, "过滤请求")
	tt.Type("用户")
	tt.Frame()
	if a.filter != "用户" {
		t.Fatalf("filter field = %q, want 用户", a.filter)
	}
	if a.filterSignal().Peek() != "用户" {
		t.Errorf("filter signal = %q", a.filterSignal().Peek())
	}
	if err := tt.Click("Clear"); err != nil {
		t.Fatalf("clear filter: %v", err)
	}
	tt.Frame()
	if a.filter != "" {
		t.Errorf("filter field stayed %q after clearing", a.filter)
	}
}

// Editing the history filter writes the history filter field and its signal.
func TestHistoryFilterEditWritesField(t *testing.T) {
	a := testApp()
	a.history = goldenHistory()
	a.historyOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	clickInput(t, tt, "历史过滤")
	tt.Type("users")
	tt.Frame()
	if a.historyFilter != "users" {
		t.Fatalf("history filter = %q, want users", a.historyFilter)
	}
	if a.historyFilterSignal().Peek() != "users" {
		t.Errorf("history filter signal = %q", a.historyFilterSignal().Peek())
	}
}

// Typing in the command palette writes the query field, its signal (the rows
// follow it) and resets the chosen row to the first.
func TestPaletteQueryEditWritesFieldAndSignal(t *testing.T) {
	a := testApp()
	a.paletteOpen.Set(true)
	a.paletteSelected = 3
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	clickInput(t, tt, "命令搜索")
	tt.Type("设置")
	tt.Frame()
	if a.paletteQuery != "设置" {
		t.Fatalf("palette query = %q, want 设置", a.paletteQuery)
	}
	if got := a.paletteQuerySignal().Peek(); got != "设置" {
		t.Errorf("palette query signal = %q, want 设置", got)
	}
	if a.paletteSelected != 0 {
		t.Errorf("paletteSelected = %d, want 0 after typing", a.paletteSelected)
	}
	if !tt.HasText("设置") {
		t.Errorf("the filtered rows did not follow the query: %q", tt.Texts())
	}
}

// Editing the sync server draft writes the draft field the bind button reads;
// a draft set through the setter shows in the field without another write.
func TestSyncDraftEditWritesField(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	a.syncOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	clickInput(t, tt, "同步服务器")
	tt.Type("http://127.0.0.1:9999")
	tt.Frame()
	if a.syncServerDraft != "http://127.0.0.1:9999" {
		t.Fatalf("server draft = %q", a.syncServerDraft)
	}
	if got := a.syncServerSignal().Peek(); got != "http://127.0.0.1:9999" {
		t.Errorf("server signal = %q", got)
	}
	// The setter writes field and signal: the field follows and no loop runs.
	a.setSyncServerDraft("https://sync.example.test")
	tt.Frame()
	if !tt.HasText("https://sync.example.test") {
		t.Errorf("the field did not follow the setter: %q", tt.Texts())
	}
}

// Editing the scope auth fields writes the scope's model and marks its state
// dirty.
func TestScopeAuthEditMarksDirty(t *testing.T) {
	a := testApp()
	a.openCollectionScope()
	s := a.collectionScopeState(a.currentCollection())
	if s == nil {
		t.Fatal("no collection scope state")
	}
	s.Settings.Auth = &AuthDefaults{Type: "basic"}
	s.Dirty = false
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	// The auth group sits below the inline tables and scripts: scroll the page
	// until its fields show.
	visible := func() bool {
		for _, ai := range tt.AccessAll() {
			if ai.Name == "范围用户名" && !ai.Offscreen && ai.Bounds.W > 1 {
				return true
			}
		}
		return false
	}
	for i := 0; i < 12 && !visible(); i++ {
		tt.Scroll(ui.Point{X: 500, Y: 420}, 0, 300)
		tt.Frame()
	}
	clickInput(t, tt, "范围用户名")
	tt.Type("alice")
	tt.Frame()
	if got := ensureAuthForTest(s).User; got != "alice" {
		t.Fatalf("scope auth user = %q, want alice", got)
	}
	if !s.Dirty {
		t.Error("editing the scope auth did not mark the scope dirty")
	}
}

func ensureAuthForTest(s *ScopeState) *AuthDefaults {
	if s.Settings.Auth == nil {
		s.Settings.Auth = &AuthDefaults{}
	}
	return s.Settings.Auth
}

// Picking 导出 in the transfer chip switches the dialog's mode through its
// watch; the dialog is rebuilt for the export controls.
func TestTransferModeChipSwitchesMode(t *testing.T) {
	a := testApp()
	a.openTransfer(transferImport)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if a.transferMode != transferImport {
		t.Fatalf("mode = %q, want import", a.transferMode)
	}
	if err := tt.Click("导出"); err != nil {
		t.Fatalf("click 导出: %v", err)
	}
	tt.Frame()
	if a.transferMode != transferExport {
		t.Fatalf("mode = %q, want export after clicking 导出", a.transferMode)
	}
	if !tt.HasText("导出格式") && !tt.HasText("导出") {
		t.Errorf("the export controls did not show: %q", tt.Texts())
	}
}
