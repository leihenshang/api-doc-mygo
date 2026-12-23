package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// metaUIDCollection builds a collection whose manifest carries a uid, plus one
// request, one folder and one document with their own uids. The tests below
// need identifiers that are not paths, so a match on {id} proves the uid was
// used rather than the relative path falling through by luck.
func metaUIDCollection(t *testing.T) *collection {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("opencollection.yml", "info:\n  name: 提示测试\nmeta:\n  uid: collection-111\nopencollection: 1.0.0\n")
	write("登录.yml", "info:\n  name: 登录\n  type: http\nmeta:\n  uid: request-222\nhttp:\n  method: GET\n  url: https://api.example.com/login\n")
	write("认证/folder.yml", "info:\n  name: 认证\n  type: folder\nmeta:\n  uid: folder-333\n")
	write("认证/说明.md", "---\nuid: doc-444\nname: 说明\n---\n正文\n")

	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// promptFor copies through the real menu entry point and returns what reached
// the clipboard. writeClipboard is stubbed: mygo's Clipboard needs a real
// window, so a headless run would block instead of recording the text.
func promptFor(t *testing.T, a *app, uid, kind, name string, col *collection) string {
	t.Helper()
	var got string
	orig := writeClipboard
	writeClipboard = func(s string) { got = s }
	t.Cleanup(func() { writeClipboard = orig })
	a.copyPromptTo(col, uid, kind, name)
	return got
}

// Each row type writes a sentence naming its own uid, so an agent handed the
// text can call the tool that takes an id.
func TestCopyPromptForEveryResource(t *testing.T) {
	c := metaUIDCollection(t)
	a := newApp([]*collection{c})
	if a.prefs.CopyPromptTemplate != "" && !strings.Contains(a.prefs.CopyPrompt("x", "c", "k", "n"), "x") {
		t.Fatalf("template does not substitute {id}")
	}

	req := findRequestByUID(c, "request-222")
	if req == nil {
		t.Fatal("request uid not loaded")
	}
	got := promptFor(t, a, req.UID, T("请求"), req.Name, c)
	if !strings.Contains(got, "request-222") || !strings.Contains(got, "登录") {
		t.Errorf("request prompt = %q, want the uid and the name", got)
	}

	f := allFolders(c)[0]
	if got := promptFor(t, a, f.UID, T("分组"), f.Name, c); !strings.Contains(got, "folder-333") {
		t.Errorf("folder prompt = %q, want the folder uid", got)
	}

	d := allDocs(c)[0]
	if got := promptFor(t, a, d.ID, T("文档"), d.Name, c); !strings.Contains(got, "doc-444") {
		t.Errorf("doc prompt = %q, want the doc uid", got)
	}

	got = promptFor(t, a, c.UID, T("集合"), c.Name, c)
	if !strings.Contains(got, "collection-111") || !strings.Contains(got, "提示测试") {
		t.Errorf("collection prompt = %q, want the collection uid and name", got)
	}
}

// The template is a setting: a custom one must be used verbatim, with only the
// placeholders substituted.
func TestCopyPromptUsesCustomTemplate(t *testing.T) {
	c := metaUIDCollection(t)
	a := newApp([]*collection{c})
	a.prefs.CopyPromptTemplate = "读取 {id}（{kind}）"

	if got := promptFor(t, a, "request-222", T("请求"), "登录", c); got != "读取 request-222（请求）" {
		t.Errorf("custom template output = %q, want the placeholders filled in", got)
	}
}

// An empty template falls back to the built-in sentence instead of copying an
// empty string, so a settings file written before the field existed still works.
func TestCopyPromptFallsBackToDefault(t *testing.T) {
	c := metaUIDCollection(t)
	a := newApp([]*collection{c})
	a.prefs.CopyPromptTemplate = ""

	got := promptFor(t, a, "request-222", T("请求"), "登录", c)
	if got == "" || !strings.Contains(got, "request-222") {
		t.Errorf("empty template produced %q, want the built-in sentence", got)
	}
}

// A copied prompt is a success, not a failure: it belongs in the status bar,
// and the corner stack is reserved for errors.
func TestCopyPromptReportsInStatusBarNotToast(t *testing.T) {
	c := metaUIDCollection(t)
	a := newApp([]*collection{c})

	// Stub the clipboard: mygo's Clipboard needs a real window and would block
	// a headless run before the assertions below ever execute.
	orig := writeClipboard
	writeClipboard = func(string) {}
	t.Cleanup(func() { writeClipboard = orig })

	a.copyPromptTo(c, "request-222", T("请求"), "登录")

	if len(a.errToasts) != 0 {
		t.Errorf("copying raised an error toast: %+v", a.errToasts)
	}
	if !strings.Contains(a.status, "已复制提示信息") {
		t.Errorf("status = %q, want the copy confirmation", a.status)
	}
}

// The menus carry the item on all four row types. Driving the real menus is
// what proves each one is wired, not just that the helper works.
func TestCopyPromptItemInEveryMenu(t *testing.T) {
	c := metaUIDCollection(t)
	a := newApp([]*collection{c})
	a.setBranchOpen(collectionKey(c), true)
	for _, f := range c.Folders {
		a.setBranchOpen(folderKey(c, f), true)
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	for _, row := range []string{"集合行 提示测试", "分组行 认证", "请求行 登录", "文档行 说明"} {
		if err := tt.RightClick(row); err != nil {
			t.Errorf("right click %s: %v", row, err)
			continue
		}
		menu := menuLabels(tt)
		closeMenu(tt)
		if !containsItem(menu, "复制提示信息") {
			t.Errorf("%s menu has no 复制提示信息: %v", row, menu)
		}
	}
}

// The sample collection is not on disk and has no manifest, so it has no uid:
// the item is there but disabled rather than copying an empty id.
func TestSampleCollectionCopyPromptIsDisabled(t *testing.T) {
	sample := demoCollection()
	if sample.UID != "" {
		t.Fatalf("sample collection should have no uid, got %q", sample.UID)
	}
	a := newApp([]*collection{sample})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.RightClick("集合行 " + sample.Name); err != nil {
		t.Fatalf("right click: %v", err)
	}
	menu := menuLabels(tt)
	closeMenu(tt)
	if !containsItem(menu, "复制提示信息") {
		t.Fatalf("item missing from the sample collection menu: %v", menu)
	}
	// Choosing a disabled item must not reach the handler, so nothing is copied.
	copied := ""
	orig := writeClipboard
	writeClipboard = func(s string) { copied = s }
	t.Cleanup(func() { writeClipboard = orig })
	if err := chooseMenuItem(tt, "复制提示信息"); err == nil && copied != "" {
		t.Errorf("disabled item copied %q, want nothing", copied)
	}
}

func containsItem(menu []string, want string) bool {
	for _, m := range menu {
		if strings.Contains(m, want) {
			return true
		}
	}
	return false
}
