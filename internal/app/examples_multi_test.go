package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func exampleFixture(t *testing.T) (*collection, *Request) {
	t.Helper()
	c := newImportCollection(t)
	r, err := createRequest(c, "", "List")
	if err != nil {
		t.Fatal(err)
	}
	return c, r
}

func TestResponseExamplesMultipleNamedAndManaged(t *testing.T) {
	c, r := exampleFixture(t)
	ok, err := saveResponseExample(c, r, "成功响应", "正常返回", &result{Status: 200, Body: `{"ok":true}`})
	if err != nil {
		t.Fatal(err)
	}
	bad, err := saveResponseExample(c, r, "参数错误", "", &result{Status: 400, Body: `{"error":"bad"}`})
	if err != nil {
		t.Fatal(err)
	}
	if ok.UID == "" || bad.UID == "" || ok.UID == bad.UID {
		t.Fatalf("uids = %q / %q", ok.UID, bad.UID)
	}
	if _, err := saveResponseExample(c, r, "成功响应", "", &result{Status: 200}); err == nil {
		t.Fatal("duplicate name accepted")
	}
	all := loadResponseExamples(c, r)
	if len(all) != 2 {
		t.Fatalf("examples = %+v", all)
	}
	if _, err := os.Stat(filepath.Join(examplesDir(c, r), ok.UID+".json")); err != nil {
		t.Errorf("example file missing: %v", err)
	}

	if err := renameResponseExample(c, r, ok.UID, "成功（改名）", "备注"); err != nil {
		t.Fatal(err)
	}
	renamed := findResponseExample(c, r, ok.UID)
	if renamed == nil || renamed.Name != "成功（改名）" || renamed.Note != "备注" {
		t.Fatalf("renamed = %+v", renamed)
	}
	if err := setResponseExampleDefault(c, r, bad.UID); err != nil {
		t.Fatal(err)
	}
	if got := responseExampleDefault(c, r); got != bad.UID {
		t.Errorf("default = %q, want %q", got, bad.UID)
	}
	if err := deleteResponseExample(c, r, bad.UID); err != nil {
		t.Fatal(err)
	}
	if got := responseExampleDefault(c, r); got != "" {
		t.Errorf("default survived delete: %q", got)
	}
	if len(loadResponseExamples(c, r)) != 1 {
		t.Error("delete left the wrong count")
	}
}

func TestMockPicksDefaultThenSuccess(t *testing.T) {
	c, r := exampleFixture(t)
	good, _ := saveResponseExample(c, r, "好", "", &result{Status: 200, Body: `{"ok":true}`})
	bad, _ := saveResponseExample(c, r, "坏", "", &result{Status: 500, Body: `{"error":true}`})
	examples := loadResponseExamples(c, r)
	if examples[0].UID != bad.UID {
		t.Fatalf("newest example = %q", examples[0].UID)
	}
	if got := pickMockExample(c, r, examples); got == nil || got.UID != good.UID {
		t.Fatalf("fallback = %+v, want the 2xx example", got)
	}
	if err := setResponseExampleDefault(c, r, bad.UID); err != nil {
		t.Fatal(err)
	}
	if got := pickMockExample(c, r, loadResponseExamples(c, r)); got == nil || got.UID != bad.UID {
		t.Fatalf("default = %+v, want the 500 example", got)
	}
}

func TestResponseExampleDialogSavesNamed(t *testing.T) {
	c, r := exampleFixture(t)
	a := newApp([]*collection{c})
	a.openRequest(r)
	tab := a.activeTab()
	tab.Res = &result{Status: 201, Body: `{"ok":true}`, ContentType: "application/json"}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("响应示例菜单"); err != nil {
		t.Fatal(err)
	}
	if err := chooseMenuItem(tt, "存为示例…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.exampleOpen.Get() {
		t.Fatalf("dialog did not open: %q", a.status)
	}
	a.exampleNameDraft, a.exampleNoteDraft = "创建成功", "201"
	if err := tt.Click("保存响应示例"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.exampleOpen.Get() {
		t.Error("dialog stayed open after save")
	}
	if len(tab.Req.Examples) != 1 || tab.Req.Examples[0].Name != "创建成功" || tab.exampleUID == "" {
		t.Fatalf("examples = %+v, selected = %q", tab.Req.Examples, tab.exampleUID)
	}
}

// The response menu is grouped: example selection, example management, then
// saving/deriving actions, with separators between the three.
func TestResponseExampleMenuGroups(t *testing.T) {
	c, r := exampleFixture(t)
	if _, err := saveResponseExample(c, r, "好", "", &result{Status: 200, Body: `{"ok":true}`}); err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.openRequest(r)
	tab := a.activeTab()
	tab.Res = &result{Status: 200, Body: `{"ok":true}`, ContentType: "application/json"}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("响应示例菜单"); err != nil {
		t.Fatal(err)
	}
	menu := menuLabels(tt)
	idx := func(label string) int {
		for i, v := range menu {
			if strings.Contains(v, label) {
				return i
			}
		}
		return -1
	}
	sep1, sep2 := -1, -1
	for i, v := range menu {
		if v != "-" {
			continue
		}
		if sep1 < 0 {
			sep1 = i
		} else {
			sep2 = i
		}
	}
	if sep1 < 0 || sep2 < 0 {
		t.Fatalf("menu groups missing separators: %q", menu)
	}
	item, manage, action := idx("好"), idx("删除当前示例"), idx("存为示例…")
	if !(item >= 0 && item < sep1 && manage > sep1 && manage < sep2 && action > sep2) {
		t.Fatalf("menu groups out of order: %q", menu)
	}
}
