package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The compact icon buttons must be findable by their accessible label and
// backed by real SVGs, not system-font glyphs that can render as tofu.
func TestIconButtonsRender(t *testing.T) {
	icons := map[string]*ui.SVG{
		"plus": iconPlus, "close": iconClose, "help": iconHelp, "more": iconMore,
		"chevron": iconChevron, "brand": iconBrand, "clock": iconClock, "code": iconCode,
		"folder": iconFolder, "gear": iconGear, "globe": iconGlobe, "layers": iconLayers,
		"moon": iconMoon, "search": iconSearch, "sort": iconSort, "sun": iconSun,
		"pull": iconPull, "push": iconPush, "wrench": iconWrench, "cloud": iconCloud,
	}
	for name, icon := range icons {
		if icon == nil {
			t.Errorf("SVG icon %q failed to parse", name)
		}
	}
	if iconPull == iconPush {
		t.Error("pull and push must use different icons")
	}
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	for _, label := range []string{"切换集合", "环境设置", "设置", "请求更多", "打开集合目录", "关闭 临时请求"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("icon button %q not found: %q", label, tt.Texts())
		}
	}
}

// The standalone MD editor used to stack a title plus two description lines
// above the toolbar, leaving a wide empty band. It is now one line.
func TestMDCompactHeader(t *testing.T) {
	e := newMDEditor(mdDemoSource)
	tt := ui.NewTester(e.view, 1200, 820)
	if !tt.HasText("MD 编辑器 · 可行性实验") {
		t.Error("compact heading missing")
	}
	// The old long descriptions must not reappear as separate lines.
	for _, old := range []string{
		"三种视图共用一份 Markdown 源码：富文本编辑",
		"试试：工具栏改格式，或在富文本里输入",
		"富文本 / 源码 / 预览共用一份 Markdown",
	} {
		if tt.HasText(old) {
			t.Errorf("verbose header line still present: %q", old)
		}
	}
}
