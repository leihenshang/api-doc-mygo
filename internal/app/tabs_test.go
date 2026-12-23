package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The trailing + opens a scratch request, and closing a tab to the left keeps
// the tab that was active active.
func TestTabBarAddAndCloseLeft(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)

	if err := tt.Click("新建请求"); err != nil {
		t.Fatalf("click tab plus: %v", err)
	}
	if err := chooseMenuItem(tt, "新建请求"); err != nil {
		t.Fatalf("choose new HTTP request: %v", err)
	}
	if len(a.tabs) != 2 || a.active != 1 {
		t.Fatalf("tabs after +: len=%d active=%d", len(a.tabs), a.active)
	}
	scratch := a.tabs[1]
	tt.Frame()

	if err := tt.Click("关闭 " + a.tabs[0].title()); err != nil {
		t.Fatalf("click tab close: %v", err)
	}
	if len(a.tabs) != 1 || a.tabs[0] != scratch || a.active != 0 {
		t.Fatalf("after closing left tab: len=%d active=%d", len(a.tabs), a.active)
	}
}

// A right-click opens the tab menu on that tab, and "关闭其他" keeps only it.
func TestTabContextMenuCloseOthers(t *testing.T) {
	a := testApp()
	c := a.collections[0]
	a.openRequest(c.Requests[0])
	a.openRequest(c.Folders[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	target := a.tabs[1]

	if err := tt.RightClick("标签：" + target.title()); err != nil {
		t.Fatalf("right click tab: %v", err)
	}
	menu := strings.Join(menuLabels(tt), ",")
	for _, item := range []string{"关闭", "关闭其他", "关闭左侧", "关闭右侧", "复制新建", "全部关闭"} {
		if !strings.Contains(menu, item) {
			t.Errorf("tab menu %q missing %q", menu, item)
		}
	}
	if a.active != 1 {
		t.Errorf("right click should activate the tab, active=%d", a.active)
	}
	if err := chooseMenuItem(tt, "关闭其他"); err != nil {
		t.Fatalf("choose close others: %v", err)
	}
	if len(a.tabs) != 1 || a.tabs[0] != target || a.active != 0 {
		t.Fatalf("close others: len=%d active=%d", len(a.tabs), a.active)
	}
}

// Background results use Seq, not the slice index, so reordering or closing a
// tab cannot redirect a result to another request.
func TestTabBySeqAfterReorderAndClose(t *testing.T) {
	a := testApp()
	c := a.collections[0]
	a.openRequest(c.Requests[0])
	a.openRequest(c.Folders[0].Requests[0])
	seq := a.tabs[1].Seq
	a.moveTab(seq, a.tabs[0].Seq)
	if got := a.tabBySeq(seq); got == nil || got.Seq != seq {
		t.Fatalf("tabBySeq after reorder = %+v", got)
	}
	for i, tb := range a.tabs {
		if tb.Seq != seq {
			a.closeTab(i)
			break
		}
	}
	if got := a.tabBySeq(seq); got == nil {
		t.Fatal("moved tab disappeared after closing its neighbor")
	}
	if got := a.tabBySeq(-1); got != nil {
		t.Errorf("unknown seq returned %+v", got)
	}
}

// Dragging one tab onto another reorders them and keeps the active tab.
func TestTabDragReorder(t *testing.T) {
	a := testApp()
	c := a.collections[0]
	a.openRequest(c.Requests[0])
	a.openRequest(c.Folders[0].Requests[0])
	active := a.activeTab()
	tt := ui.NewTester(a.view, 1120, 760)

	from, ok := tt.Find("标签：" + a.tabs[0].title())
	if !ok {
		t.Fatal("first tab not found")
	}
	to, ok := tt.Find("标签：" + a.tabs[1].title())
	if !ok {
		t.Fatal("second tab not found")
	}
	fx, fy := from.X+from.W/2, from.Y+from.H/2
	tx, ty := to.X+to.W/2, to.Y+to.H/2
	tt.Press(ui.Point{X: fx, Y: fy}, 0)
	for k := 1; k <= 4; k++ {
		f := float32(k) / 4
		tt.MoveTo(ui.Point{X: fx + (tx-fx)*f + 10, Y: fy + (ty-fy)*f})
	}
	tt.Release(ui.Point{X: tx, Y: ty})
	tt.Frame()

	if a.tabs[0] != active || len(a.tabs) != 2 {
		t.Fatalf("drag should put the second tab first: tabs=%d", len(a.tabs))
	}
	if a.activeTab() != active {
		t.Error("drag changed the active tab")
	}
}

// Reordering keeps the active tab active; duplicating a request makes a
// scratch copy; closing sides and all behave.
func TestTabMoveDuplicateAndCloseSides(t *testing.T) {
	a := testApp()
	c := a.collections[0]
	reqs := append([]*Request(nil), c.Requests...)
	for _, f := range c.Folders {
		reqs = append(reqs, f.Requests...)
	}
	for _, r := range reqs[:3] {
		a.openRequest(r)
	}
	active := a.activeTab()
	firstSeq := a.tabs[0].Seq

	a.moveTab(firstSeq, a.tabs[2].Seq)
	if a.activeTab() != active {
		t.Fatalf("move changed the active tab: %+v", a.activeTab())
	}
	if a.tabs[len(a.tabs)-1].Seq != firstSeq {
		t.Errorf("moved tab should land after the target: %v", a.tabs)
	}

	n := len(a.tabs)
	a.duplicateTab(a.active)
	if len(a.tabs) != n+1 || a.active != n {
		t.Fatalf("duplicate: len=%d active=%d", len(a.tabs), a.active)
	}
	dup := a.tabs[n]
	if dup.Req == nil || dup.Req.ID != "" || !strings.HasSuffix(dup.Req.Name, "副本") {
		t.Errorf("duplicate tab = %+v", dup)
	}

	a.closeTabsBefore(n)
	if len(a.tabs) != 1 || a.active != 0 || a.tabs[0] != dup {
		t.Fatalf("close before: len=%d active=%d", len(a.tabs), a.active)
	}
	a.closeAllTabs()
	if len(a.tabs) != 0 || a.active != -1 {
		t.Fatalf("close all: len=%d active=%d", len(a.tabs), a.active)
	}
}

// Opening a request is navigation, not an operation result; the status bar
// must not show the request's folder/name path afterwards.
func TestOpenRequestDoesNotWritePathToStatus(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Folders[0].Requests[0])
	if a.status != "" {
		t.Errorf("opening a request wrote status %q", a.status)
	}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if tt.HasText("已打开 用户中心/用户列表") {
		t.Error("status bar still shows the request path")
	}
}

// The tab + menu exposes gRPC beside HTTP; the created tab opens the gRPC
// editor rather than the URL/HTTP form.
func TestTabAddCreatesGRPCRequest(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("新建请求"); err != nil {
		t.Fatal(err)
	}
	if err := chooseMenuItem(tt, "新建 gRPC 请求"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tb := a.activeTab()
	if tb == nil || tb.Req == nil || tb.Req.Kind != "grpc" || tb.Req.GRPC == nil {
		t.Fatalf("gRPC tab = %+v", tb)
	}
	if !tt.HasText("gRPC") || !tt.HasText("gRPC 地址") {
		t.Errorf("gRPC editor not shown: %q", tt.Texts())
	}
}

// Folder creation persists the gRPC kind, not only the tab label.
func TestNewGRPCRequestInFolder(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	a.newRequestInFolderKind("", "grpc")
	if len(a.collections) == 0 || len(a.collections[0].Requests) == 0 {
		t.Fatal("gRPC request not created")
	}
	r := a.collections[0].Requests[0]
	if r.Kind != "grpc" || r.GRPC == nil {
		t.Fatalf("created request = %+v", r)
	}
}

// 页签过多时，滚轮在页签条上会把它横向滚动（方案 A：纵向滚轮映射为横向）。
func TestTabBarWheelScrollsHorizontally(t *testing.T) {
	a := testApp()
	for i := 0; i < 12; i++ {
		a.newScratch()
	}
	tt := ui.NewTester(a.view, 520, 760)
	tt.Frame()

	title := a.tabs[0].title()
	// 从条首开始，避免活动页签的 ScrollIntoView 已把它推到末尾。
	a.tabScroll.ScrollTo(0, 0)
	tt.Frame()
	// 复位后再取矩形：首帧的活动页签会自动滚到末尾，之前量的矩形在视口外。
	r, ok := tt.Find("标签：" + title)
	if !ok {
		t.Fatalf("first tab not found; texts %q", tt.Texts())
	}
	before := a.tabScroll.X()
	tt.Wheel(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, 120, false, 0)
	if a.tabScroll.X() <= before {
		t.Fatalf("wheel did not scroll the strip: X %v -> %v", before, a.tabScroll.X())
	}
}

// 「上一个标签」按钮位于页签条左端（概览已成为滚动区内的普通页签），
// 点击区域加宽到 25 DIP。
func TestPrevTabButtonAfterOverview(t *testing.T) {
	a := testApp()
	a.openOverview()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	// 上一个标签、标签列表、下一个标签都是 ButtonBase，没有显式 Role，
	// 可访问名以「上一个标签 / 标签列表 / 下一个标签」区分。
	prev, ok := tt.AccessNamed(T("上一个标签"))
	if !ok {
		t.Fatal("previous tab button not found")
	}
	// 点击区域应加宽到 25 DIP；Tester 报告的 Bounds 已按内容缩放（zoom）。
	want := 25 * a.zoom
	if d := prev.Bounds.W - want; d > 0.5 || d < -0.5 {
		t.Errorf("previous tab button width = %.1f, want %.1f", prev.Bounds.W, want)
	}

	// 概览是滚动区内的第一个页签，「上一个标签」在其左侧（页签条左端）。
	ov, ok := tt.AccessNamed("标签：概览")
	if !ok {
		t.Fatal("overview tab not found")
	}
	if prev.Bounds.X >= ov.Bounds.X {
		t.Errorf("previous tab button should sit left of the overview tab: prev X=%.1f overview X=%.1f",
			prev.Bounds.X, ov.Bounds.X)
	}
}

// WebSocket is a first-class creation choice, not only a file that happens to
// have kind: websocket.
func TestTabAddCreatesWebSocketRequest(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("新建请求"); err != nil {
		t.Fatal(err)
	}
	if err := chooseMenuItem(tt, "新建 WebSocket 请求"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tb := a.activeTab()
	if tb == nil || tb.Req == nil || tb.Req.Kind != "websocket" {
		t.Fatalf("WebSocket tab = %+v", tb)
	}
	if !tt.HasText("WebSocket") {
		t.Errorf("WebSocket editor not shown: %q", tt.Texts())
	}
}
