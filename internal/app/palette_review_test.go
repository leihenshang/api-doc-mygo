package app

// Regression tests for the palette/open-collection review:
// doc/api-doc-mygo优化记录/代码审核/20261214/打开集合与全局搜索代码审查.md.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func bigCollection(n int) *collection {
	c := &collection{Name: "big"}
	for i := 0; i < n; i++ {
		c.Requests = append(c.Requests, &Request{Name: "req", Method: "GET", URL: "https://api.test/x"})
	}
	return c
}

// S1: commands must always be reachable, however many requests there are.
func TestPaletteKeepsCommandsVisible(t *testing.T) {
	for _, n := range []int{0, 5, 30, 400} {
		a := newApp([]*collection{bigCollection(n)})
		a.paletteQuery = ""
		cmds := a.paletteCommands()
		actions := 0
		for _, c := range cmds {
			if c.kind == cmdKindAction {
				actions++
			}
		}
		if actions == 0 {
			t.Errorf("请求 %d 条时命令为 0 条（列表被资源挤满）", n)
		}
	}
	// Small collections still get both, rather than a short list.
	a := newApp([]*collection{bigCollection(2)})
	a.paletteQuery = ""
	cmds := a.paletteCommands()
	if len(cmds) < 6 {
		t.Errorf("小集合下列表只有 %d 条，应让资源补满", len(cmds))
	}
}

// S2: the "打开：" label prefix must not make every request match "打开".
func TestPaletteQueryMatchesResourceNames(t *testing.T) {
	a := newApp([]*collection{bigCollection(30)})
	a.paletteQuery = "打开"
	cmds := a.paletteCommands()

	var resources int
	var labels []string
	for _, c := range cmds {
		if c.kind != cmdKindAction {
			resources++
		} else {
			labels = append(labels, c.label)
		}
	}
	if resources != 0 {
		t.Errorf("搜「打开」命中 %d 条资源，应只命中命令", resources)
	}
	// The two commands that really say 打开 must be there.
	joined := strings.Join(labels, "|")
	if !strings.Contains(joined, T("打开集合…")) {
		t.Errorf("「打开集合…」没出现：%v", labels)
	}
}

// S2 sanity: a request whose name contains the query still matches.
func TestPaletteMatchesByName(t *testing.T) {
	c := &collection{Name: "x"}
	c.Requests = append(c.Requests, &Request{Name: "登录接口", Method: "POST", URL: "https://a.test/login"})
	a := newApp([]*collection{c})
	a.paletteQuery = "登录"
	found := false
	for _, cmd := range a.paletteCommands() {
		if cmd.kind == cmdKindRequest && strings.Contains(cmd.label, "登录接口") {
			found = true
		}
	}
	if !found {
		t.Error("按名字搜不到请求")
	}
}

// M4: exceeding the cap is reported, not silent.
func TestPaletteReportsTotalBeyondCap(t *testing.T) {
	a := newApp([]*collection{bigCollection(50)})
	a.paletteQuery = "req"
	cmds := a.paletteCommands()
	if len(cmds) > paletteMaxTotal {
		t.Fatalf("返回 %d 条，超过上限 %d", len(cmds), paletteMaxTotal)
	}
	if a.paletteTotal <= len(cmds) {
		t.Errorf("paletteTotal = %d，应大于显示的 %d 条", a.paletteTotal, len(cmds))
	}
}

// M5: a root whose directory is gone is removed, not left pointing at nothing.
func TestReloadDropsMissingCollection(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "opencollection.yml")
	if err := os.WriteFile(manifest, []byte("info:/n  name: 将被删除\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	b := &collection{Name: "保留", Dir: t.TempDir()}
	a := newApp([]*collection{c, b})

	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	a.reloadCollectionInner(c, true)

	if len(a.collections) != 1 || a.collections[0].Name != "保留" {
		t.Fatalf("目录消失后集合列表 = %v，应只剩保留的那个", namesOf(a.collections))
	}
	// setStatus(..., true) routes the text to the error toast rather than the
	// status line, so that is where the explanation lives.
	toast := ""
	for _, e := range a.errToasts {
		toast += e.Text
	}
	if !strings.Contains(toast, "已从列表移除") {
		t.Errorf("没有说明原因：status=%q toasts=%q", a.status, toast)
	}
}

func namesOf(cols []*collection) []string {
	out := make([]string, 0, len(cols))
	for _, c := range cols {
		out = append(out, c.Name)
	}
	return out
}
