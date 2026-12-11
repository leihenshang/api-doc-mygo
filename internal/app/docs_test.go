package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func testDiskCollection(t *testing.T) *collection {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 文档测试\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// createDoc writes a .md with frontmatter, attaches it to the tree and can be
// loaded back from disk — the same shape api-doc-go uses.
func TestCreateDocRoundTrip(t *testing.T) {
	c := testDiskCollection(t)

	d, err := createDoc(c, "", "快速开始")
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "快速开始" || d.ID == "" {
		t.Fatalf("doc %+v", d)
	}
	path := filepath.Join(c.Dir, "docs", "快速开始.md")
	if b, err := os.ReadFile(path); err != nil {
		t.Fatalf("doc not written: %v", err)
	} else {
		s := string(b)
		if !strings.Contains(s, "uid: "+d.ID) || !strings.Contains(s, "name: 快速开始") || !strings.Contains(s, "seq: 1") {
			t.Errorf("frontmatter missing in %q", s)
		}
		if !strings.Contains(s, "# 快速开始") {
			t.Errorf("body missing in %q", s)
		}
	}
	if got := allDocs(c); len(got) != 1 || got[0].ID != d.ID {
		t.Fatalf("doc not attached to in-memory tree: %+v", got)
	}

	// Reload from disk and verify frontmatter/body round-trip.
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := allDocs(c2); len(got) != 1 || got[0].Name != "快速开始" || got[0].Content != d.Content {
		t.Errorf("reload = %+v, want %+v", got, d)
	}
}

// A document created in a folder lands in that folder and is found by uid.
func TestCreateDocInFolder(t *testing.T) {
	c := testDiskCollection(t)
	if err := os.MkdirAll(filepath.Join(c.Dir, "用户中心"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.Dir, "用户中心", "folder.yml"), []byte("info:\n  name: 用户中心\n  type: folder\n  seq: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}

	d, err := createDoc(c, "用户中心", "鉴权说明")
	if err != nil {
		t.Fatal(err)
	}
	if d.Folder != "用户中心" {
		t.Errorf("folder = %q", d.Folder)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "用户中心", "鉴权说明.md")); err != nil {
		t.Fatalf("not in folder: %v", err)
	}
	if got := findDoc(c, d.ID); got == nil || got.Name != "鉴权说明" {
		t.Errorf("findDoc = %+v", got)
	}
	if len(findFolder(c, "用户中心").Docs) != 1 {
		t.Errorf("folder docs = %+v", findFolder(c, "用户中心").Docs)
	}
}

// Full flow: new document from the tree node -> dialog -> editor tab -> edit ->
// save -> reload from disk. Content written in the editor must survive.
func TestDocNewEditSaveFlow(t *testing.T) {
	c := testDiskCollection(t)

	// Attach the app to this on-disk collection and open a document from a tree node.
	a := newApp([]*collection{c})
	a.newDocAt("", "接口约定")
	if got := allDocs(a.collections[0]); len(got) != 1 {
		t.Fatalf("docs = %+v", got)
	}
	if len(a.tabs) != 1 || !a.activeTab().isDoc() {
		t.Fatalf("expected an open document tab, got %+v", a.tabs)
	}

	// Edit the document through the embedded editor, then save. A document now
	// opens in 分屏, so the edit goes through the source buffer — the text the
	// view writes to, and the one currentSource() reads back.
	tab := a.activeTab()
	tab.Md.code.Buffer.Reset("# 接口约定\n\n## 鉴权\n\n使用 Bearer Token。\n")
	tab.Md.source = tab.Md.code.Buffer.String()
	tab.Md.dirty = true
	a.saveActive()
	if tab.Md.dirty || tab.Dirty {
		t.Error("tab should be clean after save")
	}

	// Reload from disk: the body the user typed is there.
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	docs := allDocs(c2)
	if len(docs) != 1 {
		t.Fatalf("docs after reload = %+v", docs)
	}
	got := docs[0].Content
	if !strings.Contains(got, "## 鉴权") || !strings.Contains(got, "Bearer Token") {
		t.Errorf("saved content = %q", got)
	}

	// The saved document is shown again when opened from the tree.
	a2 := newApp([]*collection{c2})
	a2.openDoc(docs[0])
	if !a2.activeTab().isDoc() || !strings.Contains(a2.activeTab().Md.source, "Bearer Token") {
		t.Errorf("reopened doc = %+v", a2.activeTab().Md)
	}
}

// UI flow: click the tree's "new document" icon, type a name in the dialog,
// confirm, and the editor tab opens with the document. The dialog's location
// selector keeps the ability to create documents in a specific folder.
func TestViewCreateDocFromTree(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})

	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("新建文档"); err != nil {
		t.Fatalf("tree new-doc button: %v", err)
	}
	if !a.newDocOpen {
		t.Fatal("new-document dialog should open")
	}
	if err := tt.Click("文档名称"); err != nil {
		t.Fatalf("name field: %v", err)
	}
	tt.Type("测试文档")
	if err := tt.Click("确认新建文档"); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if !a.activeTab().isDoc() || a.activeTab().title() != "测试文档" {
		t.Errorf("doc tab = %+v", a.activeTab())
	}
	if !tt.HasText("测试文档") {
		t.Errorf("tree/tab should show the new document: %q", tt.Texts())
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "docs", "测试文档.md")); err != nil {
		t.Errorf("doc file missing: %v", err)
	}
}

// Saving from a source-mode document must persist the source text, not the
// stale rich-text projection.
func TestDocSaveFromSourceMode(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	a.newDocAt("", "源码文档")
	tab := a.activeTab()

	tab.Md.mode = modeSource
	tab.Md.code.Buffer.Reset("# 源码写的\n\n```go\nfmt.Println(\"hi\")\n```\n")
	a.saveActive()

	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if docs := allDocs(c2); len(docs) != 1 || !strings.Contains(docs[0].Content, "```go") || !strings.Contains(docs[0].Content, "源码写的") {
		t.Errorf("source edits lost on save: %+v", docs)
	}
}

// Invalid names are rejected without touching disk.
func TestCreateDocRejectsBadName(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createDoc(c, "", "  "); err == nil {
		t.Fatal("empty name should fail")
	}
	if _, err := createDoc(c, "", "../escape"); err == nil {
		t.Fatal("path separator should fail")
	}
	if entries, err := os.ReadDir(c.Dir); err != nil || len(entries) != 1 {
		t.Errorf("unexpected files after rejected create: %v %v", entries, err)
	}
}

// A document tab has a nil Req. Opening a request afterwards must skip it
// instead of panicking (the crash reported by the dev server).
func TestOpenRequestWithDocTabPresent(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	a.newDocAt("", "说明")

	r := newRequest()
	r.ID = "list.yml"
	r.Name = "列表"
	a.openRequest(r)
	if len(a.tabs) != 2 {
		t.Fatalf("tabs = %+v", a.tabs)
	}
	got := a.activeTab()
	if got == nil || got.isDoc() || got.Req == nil || got.Req.ID != "list.yml" {
		t.Fatalf("active tab = %+v", got)
	}

	// Opening the same request again reuses the request tab, not the doc tab.
	a.openDoc(allDocs(c)[0])
	a.openRequest(r)
	if a.active != 1 || len(a.tabs) != 2 {
		t.Errorf("reopen: active=%d tabs=%d, want 1/2", a.active, len(a.tabs))
	}
}

// Exact UI reproduction of the dev-server crash: open a document tab, then
// click a request in the collection tree.
func TestViewClickRequestWithDocTabPresent(t *testing.T) {
	a := testApp()
	a.openDoc(&mdDoc{ID: "tmp-doc", Name: "说明"})

	tt := ui.NewTester(a.view, 1120, 760)
	// Roots start folded; expand the demo root and its folder, then click the
	// request the way a user would.
	if err := tt.Click("集合行 示例集合"); err != nil {
		t.Fatalf("expand demo root: %v", err)
	}
	if err := tt.Click("分组行 用户中心"); err != nil {
		t.Fatalf("expand demo folder: %v", err)
	}
	if err := tt.Click("用户列表"); err != nil {
		t.Fatalf("click request in tree: %v", err)
	}
	// Clicking the collection row now opens its overview as well, so the strip
	// holds the document, the overview and the request.
	if len(a.tabs) != 3 {
		t.Fatalf("tabs = %+v", a.tabs)
	}
	if got := a.activeTab(); got == nil || got.isDoc() || got.Req == nil || got.Req.Name != "用户列表" {
		t.Fatalf("active tab after click = %+v", got)
	}
	if a.selected != "用户中心/用户列表.yml" {
		t.Errorf("tree selection = %q, want the clicked request", a.selected)
	}
}

// HTTP-only actions must refuse to run when a document tab is active instead
// of dereferencing its nil Req (send shortcut, save-as dialog).
func TestHTTPActionsOnDocTabAreNoops(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	a.newDocAt("", "文档")

	a.send()
	// The message is in the corner stack now, not the bar.
	if !a.statusErr || !toastMentions(a, "请求") {
		t.Errorf("send should report a missing request; err=%v toasts=%+v", a.statusErr, a.errToasts)
	}
	a.saveAs("不该创建")
	if !a.statusErr {
		t.Errorf("saveAs should report an error, status = %q", a.status)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "不该创建.yml")); err == nil {
		t.Error("saveAs on a document tab must not write a request")
	}
	if len(a.tabs) != 1 || !a.activeTab().isDoc() {
		t.Errorf("document tab changed: %+v", a.tabs)
	}
}
