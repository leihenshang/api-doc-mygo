package app

import (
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

// unevenMDDoc is the case the proportion mapping drifted on: blocks whose
// rendered height bears no relation to their source length. A fence of two
// lines renders tall, the paragraphs between them render short.
func unevenMDDoc() string {
	var sb strings.Builder
	sb.WriteString("## 顶部\n\n开场段落。\n\n")
	for i := 0; i < 40; i++ {
		sb.WriteString("### 小节 ")
		sb.WriteString(itoa(i))
		sb.WriteString("\n\n```mermaid\ngraph TD\n  A --> B\n  B --> C\n  B --> D\n```\n\n")
		sb.WriteString("紧跟的一段短说明。\n\n")
	}
	return sb.String()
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
	if e.previewScroll.MaxY() <= 0 {
		t.Fatalf("预览没有超出视口，MaxY=%v，测试文档不够长", e.previewScroll.MaxY())
	}
	return e, tt
}

// sourceSpan is how far the source can scroll.
func sourceSpan(e *mdEditor) float64 {
	return e.code.LineTop(e.lineCount()) - e.code.ViewportHeight()
}

// The anchor names the block the source's top line falls in, which is what the
// preview aligns to: it is the last block starting at or before that line.
func TestMDAnchorNamesTopBlock(t *testing.T) {
	e, _ := newSplitTester(t, longMDDoc())

	e.code.SetScrollY(0)
	e.splitSync()
	top := "#L1"
	if e.anchor != top {
		t.Errorf("顶部锚点 = %q，期望 %q", e.anchor, top)
	}

	// Scrolled into the middle: the anchor names a block further down, and the
	// line it names is the block's first line, not the top line itself.
	e.code.SetScrollY(sourceSpan(e) / 2)
	e.splitSync()
	line := e.topSourceLine()
	b := e.blockAtLine(line)
	if e.anchor != "#L"+itoa(b.line+1) {
		t.Errorf("中段锚点 = %q，期望块起始行 %d", e.anchor, b.line+1)
	}
	if b.line > line {
		t.Errorf("块起始行 %d 在顶部行 %d 之后", b.line, line)
	}
}

// Every line inside a block names that block: a fence's lines are one block, so
// scrolling within the fence does not change the anchor and does not move the
// preview again.
func TestMDAnchorStableWithinBlock(t *testing.T) {
	e, tt := newSplitTester(t, unevenMDDoc())

	// Find the fence's first line, then scroll a few lines into it.
	var fenceLine = -1
	for _, b := range mdBlocks(e.code.Buffer.String()) {
		if b.line > 0 && strings.HasPrefix(linesOf(e.code.Buffer.String())[b.line], "```") {
			fenceLine = b.line
			break
		}
	}
	if fenceLine < 0 {
		t.Fatal("测试文档里没有找到围栏块")
	}

	e.code.SetScrollY(e.code.LineTop(fenceLine))
	e.splitSync()
	first := e.anchor
	tt.Frame()

	e.code.SetScrollY(e.code.LineTop(fenceLine + 1))
	e.splitSync()
	if e.anchor != first {
		t.Errorf("围栏内部换行改变了锚点：%q → %q", first, e.anchor)
	}
}

// A frame that does not move the top block writes no anchor: the preview must
// not be scrolled again, which would fight a user dragging it.
func TestMDAnchorUnchangedWithoutSourceMove(t *testing.T) {
	e, tt := newSplitTester(t, longMDDoc())

	e.code.SetScrollY(sourceSpan(e) / 3)
	tt.Frame()
	before := e.previewScroll.Y()
	anchorBefore := e.anchor

	tt.Frame()
	if e.anchor != anchorBefore {
		t.Errorf("源码未动时锚点变了：%q → %q", anchorBefore, e.anchor)
	}
	if e.previewScroll.Y() != before {
		t.Errorf("源码未动时预览被移动：%v → %v", before, e.previewScroll.Y())
	}
}

// With the switch off the panes scroll on their own, and no anchor is sent.
func TestMDAnchorOff(t *testing.T) {
	e, tt := newSplitTester(t, longMDDoc())
	e.setSyncScroll(false)
	e.code.SetScrollY(sourceSpan(e) / 2)
	tt.Frame()

	if e.anchor != "" {
		t.Errorf("关闭同步后仍设置了锚点：%q", e.anchor)
	}
	if e.previewScroll.Y() != 0 {
		t.Errorf("关闭同步后预览仍被移动：Y=%v", e.previewScroll.Y())
	}
}

// Turning the switch back on aligns at once, without waiting for a scroll.
func TestMDAnchorRealignsWhenTurnedOn(t *testing.T) {
	e, tt := newSplitTester(t, longMDDoc())
	e.setSyncScroll(false)
	e.code.SetScrollY(sourceSpan(e) / 2)
	tt.Frame()

	e.setSyncScroll(true)
	tt.Frame()
	if e.anchor == "" {
		t.Error("重新打开同步后没有立即对齐")
	}
	if e.previewScroll.Y() == 0 {
		t.Error("重新打开同步后预览仍停在顶部")
	}
}

// A new document starts at its top, with no anchor left over.
func TestMDAnchorResetOnReload(t *testing.T) {
	e, _ := newSplitTester(t, longMDDoc())
	e.code.SetScrollY(sourceSpan(e) / 2)
	e.splitSync()
	if e.anchor == "" {
		t.Fatal("滚动后应有锚点")
	}

	e.reload("# 新文档\n")
	if e.anchor != "" || e.synced || e.anchorLine != 0 || e.previewScroll.Y() != 0 {
		t.Errorf("reload 未重置同步状态：anchor=%q synced=%v line=%v Y=%v",
			e.anchor, e.synced, e.anchorLine, e.previewScroll.Y())
	}
}

// mdAnchorLine reads what splitSync writes and nothing else, so other anchors
// still fall back to the heading of their slug.
func TestMDAnchorLineParsing(t *testing.T) {
	cases := []struct {
		name string
		line int
		ok   bool
	}{
		{"#L1", 0, true},
		{"L12", 11, true},
		{"#L1200", 1199, true},
		{"install", 0, false},
		{"#install", 0, false},
		{"#L", 0, false},
		{"#Lx", 0, false},
		{"#L0", 0, false},
		{"", 0, false},
	}
	for _, c := range cases {
		line, ok := mdAnchorLine(c.name)
		if ok != c.ok || (ok && line != c.line) {
			t.Errorf("mdAnchorLine(%q) = (%d, %v)，期望 (%d, %v)", c.name, line, ok, c.line, c.ok)
		}
	}
}

// linesOf splits src as the block offsets count it.
func linesOf(src string) []string { return strings.Split(src, "\n") }

// The document tab's footer carries the switch, and turning it off is kept in
// the preferences the app saves. This covers the wiring the state tests above
// cannot see: which editor the tab builds, and what its toggle calls.
func TestMDSyncScrollSwitchInDocTab(t *testing.T) {
	a := testApp()
	a.openDoc(&mdDoc{ID: "sync-doc", Name: "sync.md", Path: "sync.md", Content: longMDDoc()})
	// 文档默认以预览打开（mdDefaultMode=preview）；同步滚动开关只在分屏里出现。
	a.activeTab().Md.mode = modeSplit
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

// Scrolling reads no text out of the rope while the source is unchanged, so
// the parsed blocks are reused until the buffer version moves.
func TestMDBlocksReusedUntilSourceChanges(t *testing.T) {
	e, _ := newSplitTester(t, longMDDoc())
	if got := e.blockAtLine(0); got.line != 0 {
		t.Fatalf("top block line = %d, want 0", got.line)
	}
	before := e.blocks
	if len(before) == 0 {
		t.Fatal("blocks were not parsed")
	}
	e.blockAtLine(len(before))
	if &e.blocks[0] != &before[0] {
		t.Error("an unchanged source re-parsed the blocks")
	}

	e.code.Buffer.Set("# 新标题\n\n新正文\n")
	e.blockAtLine(0)
	if &e.blocks[0] == &before[0] {
		t.Error("an edited source reused the stale blocks")
	}
}
