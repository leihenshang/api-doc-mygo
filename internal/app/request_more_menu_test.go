package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// maxMenuIconInk counts the pixels in the icon column (left of the label)
// that differ from the row's background: a menu item drawn with an icon has
// ink there, one without an icon is blank.
func menuIconInk(tt *ui.Tester, row menuRow) int {
	img := tt.Image()
	br, bg, bb := visColorAt(img, row.bounds.X+2, row.bounds.Y+row.bounds.H/2)
	ink := 0
	x0, x1 := int(row.bounds.X+6), int(row.bounds.X+26)
	y0, y1 := int(row.bounds.Y)+2, int(row.bounds.Y+row.bounds.H)-2
	for x := x0; x < x1; x++ {
		for y := y0; y < y1; y++ {
			r, g, b := visColorAt(img, float32(x), float32(y))
			if absDiffI(int(r), int(br))+absDiffI(int(g), int(bg))+absDiffI(int(b), int(bb)) > 60 {
				ink++
			}
		}
	}
	return ink
}

func absDiffI(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

// The request ⋯ menu carries 编辑记录 (the old clock button) as its first item,
// followed by the cURL, code, URL and load test actions, and every item has an
// icon.
func TestRequestMoreMenuItemsAndIcons(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Folders[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if _, ok := tt.Find("历史记录"); ok {
		t.Error("the clock history button should no longer sit in the title row")
	}
	if err := tt.Click("请求更多"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	labels := menuLabels(tt)
	want := []string{T("编辑记录"), T("导入 CURL"), T("导出 CURL"), T("代码生成"), T("格式化 URL"), T("压力测试")}
	if len(labels) != len(want) {
		t.Fatalf("menu labels = %q, want %q", labels, want)
	}
	for i := range want {
		if labels[i] != want[i] {
			t.Errorf("menu item %d = %q, want %q", i, labels[i], want[i])
		}
	}
	rows := menuRows(tt)
	if len(rows) != len(want) {
		t.Fatalf("menu rows = %d, want %d", len(rows), len(want))
	}
	for i, row := range rows {
		if ink := menuIconInk(tt, row); ink == 0 {
			t.Errorf("menu item %q (%d) has no icon in its icon column", row.name, i)
		}
	}
	closeMenu(tt)
	tt.Frame()

	// 编辑记录 opens the edit history dialog positioned at the current request.
	if err := tt.Click("请求更多"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := chooseMenuItem(tt, T("编辑记录")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.editHistoryOpen.Get() {
		t.Fatal("编辑记录 did not open the edit history dialog")
	}
}
