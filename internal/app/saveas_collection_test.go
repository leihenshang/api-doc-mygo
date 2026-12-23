package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// writeDiskCollection writes a minimal disk collection with one folder per
// name and loads it.
func writeDiskCollection(t *testing.T, dir, name string, folders ...string) *collection {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: "+name+"\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range folders {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(f)), 0o755); err != nil {
			t.Fatal(err)
		}
		base := filepath.Base(f)
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(f), "folder.yml"), []byte("info:\n  name: "+base+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// clickSelectOption opens the drop-down named selectName and picks the option
// whose label is option.
func clickSelectOption(t *testing.T, tt *ui.Tester, selectName, option string) {
	t.Helper()
	clickSelect(t, tt, selectName)
	tt.Frame()
	if err := tt.Click(option); err != nil {
		t.Fatalf("pick %q from %q: %v", option, selectName, err)
	}
	tt.Frame()
}

// The save-as dialog's collection picker writes the chosen collection and
// rebuilds the folder list below it: picking another disk collection offers
// that collection's folders, and saving lands the request in it.
func TestSaveAsDialogSwitchesCollectionAndRefreshesFolders(t *testing.T) {
	dirA, dirB := t.TempDir(), t.TempDir()
	colA := writeDiskCollection(t, dirA, "甲集合")
	colB := writeDiskCollection(t, dirB, "乙集合", "组B")
	a := newApp([]*collection{colA, colB})
	a.setActiveCollection(0)
	a.newScratch()
	a.activeTab().Req.URL = "https://example.test/switch"
	a.saveActive()
	if !a.saveAsOpen.Get() {
		t.Fatalf("save-as did not open: %q", a.status)
	}
	if a.saveAsCol != dirA {
		t.Fatalf("initial target = %q, want %q", a.saveAsCol, dirA)
	}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("目标集合") || !tt.HasText("目标分组") {
		t.Fatalf("dialog controls missing: %q", tt.Texts())
	}

	// Picking the other collection records it, resets the folder and redraws
	// the folder options for that collection.
	clickSelectOption(t, tt, "目标集合", "乙集合")
	if a.saveAsCol != dirB {
		t.Fatalf("chosen collection = %q, want %q", a.saveAsCol, dirB)
	}
	if a.saveAsFolder != "" {
		t.Errorf("folder after switching = %q, want root", a.saveAsFolder)
	}
	clickSelect(t, tt, "目标分组")
	tt.Frame()
	if !tt.HasText("组B/") {
		t.Fatalf("folder list did not refresh for the chosen collection: %q", tt.Texts())
	}
	if err := tt.Click("组B/"); err != nil {
		t.Fatalf("pick folder: %v", err)
	}
	tt.Frame()
	if a.saveAsFolder != "组B" {
		t.Fatalf("chosen folder = %q, want 组B", a.saveAsFolder)
	}

	clickInput(t, tt, "另存为名称")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("switched")
	tt.Frame()
	if err := tt.Click("确认另存为"); err != nil {
		t.Fatalf("save: %v", err)
	}
	tt.Frame()
	path := filepath.Join(dirB, "组B", "switched.yml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("request not saved into the chosen collection: %v (status=%q err=%q)", err, a.status, a.saveAsErr)
	}
	if !strings.Contains(string(data), "https://example.test/switch") {
		t.Errorf("saved file lacks the URL:\n%s", data)
	}
	if got := a.currentCollection(); got == nil || got.Dir != dirB {
		t.Errorf("current collection = %+v, want %q", got, dirB)
	}
}

// The new-document dialog's location picker writes the chosen folder and the
// document lands there.
func TestNewDocDialogPicksFolder(t *testing.T) {
	dir := t.TempDir()
	col := writeDiskCollection(t, dir, "集合", "组一", "组二")
	a := newApp([]*collection{col})
	a.setActiveCollection(0)
	a.newDocOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("文档位置") || !tt.HasText("文档名称") {
		t.Fatalf("new doc controls missing: %q", tt.Texts())
	}
	clickSelectOption(t, tt, "文档位置", "组二/")
	if a.newDocLoc != "组二/" {
		t.Fatalf("picked location = %q, want 组二/", a.newDocLoc)
	}
	clickInput(t, tt, "文档名称")
	tt.Type("placed")
	tt.Frame()
	if err := tt.Click("确认新建文档"); err != nil {
		t.Fatalf("create doc: %v", err)
	}
	tt.Frame()
	if _, err := os.Stat(filepath.Join(dir, "组二", "placed.md")); err != nil {
		t.Errorf("document not created under the picked folder: %v", err)
	}
}

// clickStepperButton presses the 增加/减少 button that sits on the same row as
// the field label (the stepper's own accessible name is its key).
func clickStepperButton(t *testing.T, tt *ui.Tester, fieldLabel, buttonLabel string) {
	t.Helper()
	lab, ok := tt.AccessNamed(fieldLabel)
	if !ok {
		t.Fatalf("field label %q not found", fieldLabel)
	}
	var best ui.AccessInfo
	found := false
	bestDy := float32(0)
	for _, ai := range tt.AccessAll() {
		if ai.Name != buttonLabel || ai.Role != ui.RoleButton || ai.Offscreen || ai.Bounds.W <= 1 {
			continue
		}
		dy := ai.Bounds.Y - lab.Bounds.Y
		if dy < -24 || dy > 30 {
			continue
		}
		if dy < 0 {
			dy = -dy
		}
		if !found || dy < bestDy {
			best, found, bestDy = ai, true, dy
		}
	}
	if !found {
		t.Fatalf("no %s button on the row of %q", buttonLabel, fieldLabel)
	}
	tt.ClickAt(ui.Point{X: best.Bounds.X + best.Bounds.W/2, Y: best.Bounds.Y + best.Bounds.H/2})
}

// The request settings pane's steppers bind persistent signals and write the
// request's numeric settings back: stepping 超时 / 最大重定向次数 updates the
// model, and 减少 stops at the lower bound.
func TestRequestSettingsSteppersWrite(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	r.TimeoutSec = 0
	r.MaxRedirects = 0
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tb := a.activeTab()
	tb.setSection(9) // 设置
	tt.Frame()
	if !tt.HasText("最大重定向次数") {
		t.Fatalf("request settings pane not drawn: %q", tt.Texts())
	}

	clickStepperButton(t, tt, "超时", T("增加"))
	tt.Frame()
	if tb.Req.TimeoutSec != 1 {
		t.Errorf("timeout after one step = %d, want 1", tb.Req.TimeoutSec)
	}
	clickStepperButton(t, tt, "超时", T("增加"))
	tt.Frame()
	if tb.Req.TimeoutSec != 2 {
		t.Errorf("timeout after two steps = %d, want 2", tb.Req.TimeoutSec)
	}
	clickStepperButton(t, tt, "超时", T("减少"))
	tt.Frame()
	if tb.Req.TimeoutSec != 1 {
		t.Errorf("timeout after stepping down = %d, want 1", tb.Req.TimeoutSec)
	}

	clickStepperButton(t, tt, "最大重定向次数", T("增加"))
	tt.Frame()
	if tb.Req.MaxRedirects != 1 {
		t.Errorf("max redirects after one step = %d, want 1", tb.Req.MaxRedirects)
	}
	// The input field shows the stepped value ("1" for timeout, "1" too);
	// stepping the redirect field once more gives 2.
	clickStepperButton(t, tt, "最大重定向次数", T("增加"))
	tt.Frame()
	if tb.Req.MaxRedirects != 2 {
		t.Errorf("max redirects after two steps = %d, want 2", tb.Req.MaxRedirects)
	}
}
