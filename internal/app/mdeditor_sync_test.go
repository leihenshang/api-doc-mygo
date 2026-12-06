package app

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// longMDDoc is long enough that both panes have somewhere to scroll: one
// heading and one paragraph per block, repeated, so the source is many lines
// and the rendering is many rows.
func longMDDoc() string {
	return strings.Repeat("## 段落标题\n\n这是很长的一段正文，用来把两侧都撑到需要滚动的高度。\n\n", 60)
}

// newSplitTester builds a split editor in a window and lays it out once, so
// the editor has a viewport and the preview has its MaxY.
func newSplitTester(t *testing.T, src string) (*mdEditor, *ui.Tester) {
	t.Helper()
	e := newMDEditor(src)
	e.mode, e.lastMode = modeSplit, modeSplit
	tt := ui.NewTester(e.view, 1200, 700)
	// Two frames: the first lays the panes out and gives the preview its
	// MaxY, which the second already has.
	tt.Frame()
	tt.Frame()
	if e.previewScroll.MaxY <= 0 {
		t.Fatalf("预览没有超出视口，MaxY=%v，测试文档不够长", e.previewScroll.MaxY)
	}
	return e, tt
}

// sourceSpan is how far the source can scroll: what splitSync divides by.
func sourceSpan(e *mdEditor) float64 {
	return e.code.LineTop(e.lineCount()) - e.code.ViewportHeight()
}

// Scrolling the source moves the preview to the same proportion of its own
// content, and stopping there leaves it alone.
func TestMDSplitScrollFollowsSource(t *testing.T) {
	e, tt := newSplitTester(t, longMDDoc())
	span := sourceSpan(e)
	if span <= 1 {
		t.Fatalf("源码不可滚动，span=%v", span)
	}

	e.code.SetScrollY(span / 2)
	tt.Frame()

	want := float32(0.5 * float64(e.previewScroll.MaxY))
	if diff := math.Abs(float64(e.previewScroll.Y - want)); diff > 8 {
		t.Errorf("滚到一半：预览 Y=%v，期望 ≈%v（差 %v）", e.previewScroll.Y, want, diff)
	}
	if !e.synced || math.Abs(e.lastSourceY-e.code.ScrollY()) > 0.5 {
		t.Errorf("同步状态未记录：synced=%v last=%v y=%v", e.synced, e.lastSourceY, e.code.ScrollY())
	}

	// A frame without a source scroll must not rewrite the preview: every
	// write would stop the preview's own inertia.
	y := e.previewScroll.Y
	e.previewScroll.Y = y + 100 // as if the user scrolled the preview
	tt.Frame()
	if e.previewScroll.Y != y+100 {
		t.Errorf("源码未动时预览被改写：Y=%v，期望 %v", e.previewScroll.Y, y+100)
	}
}

// A source move under half a DIP is noise, not a scroll: it must not rewrite
// the preview, which would jitter it while the wheel settles.
func TestMDSplitScrollIgnoresTinyMoves(t *testing.T) {
	e, tt := newSplitTester(t, longMDDoc())
	e.code.SetScrollY(sourceSpan(e) / 3)
	tt.Frame()
	before := e.previewScroll.Y

	e.code.SetScrollY(e.code.ScrollY() + 0.2)
	tt.Frame()
	if e.previewScroll.Y != before {
		t.Errorf("0.2 DIP 的移动改写了预览：%v → %v", before, e.previewScroll.Y)
	}
}

// Scrolling past the end pins the preview at its own end rather than running
// the ratio past 1.
func TestMDSplitScrollStopsAtEnd(t *testing.T) {
	e, tt := newSplitTester(t, longMDDoc())
	e.code.SetScrollY(math.MaxFloat64)
	tt.Frame()

	if diff := math.Abs(float64(e.previewScroll.Y - e.previewScroll.MaxY)); diff > 8 {
		t.Errorf("滚到底：预览 Y=%v，期望 MaxY=%v（差 %v）", e.previewScroll.Y, e.previewScroll.MaxY, diff)
	}
	if r := e.sourceRatio(e.code.ScrollY()); r != 1 {
		t.Errorf("到底的进度 = %v，期望 1", r)
	}
}

// With the switch off the two panes scroll on their own.
func TestMDSplitScrollOff(t *testing.T) {
	e, tt := newSplitTester(t, longMDDoc())
	e.syncScroll = false
	e.code.SetScrollY(sourceSpan(e) / 2)
	tt.Frame()

	if e.previewScroll.Y != 0 {
		t.Errorf("关闭同步后预览仍被移动：Y=%v", e.previewScroll.Y)
	}
}

// Turning the switch back on aligns at once, without waiting for a scroll.
func TestMDSplitScrollRealignsWhenTurnedOn(t *testing.T) {
	e, tt := newSplitTester(t, longMDDoc())
	e.syncScroll = false
	e.code.SetScrollY(sourceSpan(e) / 2)
	tt.Frame()

	e.syncScroll, e.synced = true, false
	tt.Frame()
	if e.previewScroll.Y == 0 {
		t.Error("重新打开同步后预览没有立即对齐")
	}
}

// A new document starts both panes at the top.
func TestMDSplitScrollResetOnReload(t *testing.T) {
	e, _ := newSplitTester(t, longMDDoc())
	e.code.SetScrollY(sourceSpan(e) / 2)
	e.previewScroll.Y, e.lastSourceY, e.synced = 300, 300, true

	e.reload("# 新文档\n")
	if e.previewScroll.Y != 0 || e.synced || e.lastSourceY != 0 {
		t.Errorf("reload 未重置同步状态：Y=%v synced=%v last=%v", e.previewScroll.Y, e.synced, e.lastSourceY)
	}
}

// The document tab's footer carries the switch, and turning it off is kept in
// the preferences the app saves. This covers the wiring the state tests above
// cannot see: which editor the tab builds, and what its toggle calls.
func TestMDSyncScrollSwitchInDocTab(t *testing.T) {
	a := testApp()
	a.openDoc(&mdDoc{ID: "sync-doc", Name: "sync.md", Path: "sync.md", Content: longMDDoc()})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("同步滚动"); err != nil {
		t.Fatalf("点击同步滚动: %v", err)
	}
	tt.Frame()

	tab := a.activeTab()
	if tab == nil || tab.Md == nil {
		t.Fatal("文档页签没有编辑器")
	}
	if tab.Md.syncScroll {
		t.Error("点击后编辑器仍开着同步")
	}
	if !a.prefs.NoSyncScroll {
		t.Error("关闭同步没有记进设置，下次打开文档又会打开它")
	}
}
