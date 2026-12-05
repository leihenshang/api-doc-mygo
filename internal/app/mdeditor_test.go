package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 切换视图不得重写源码：源码就是唯一真相，代码块语言（```go、```mermaid）
// 必须原样留着。
func TestMDModeSwitchKeepsSource(t *testing.T) {
	e := newMDEditor(mdDemoSource)
	e.switchMode(modeSource, modePreview)
	if !strings.Contains(e.source, "```go") {
		t.Errorf("未编辑时切换模式不应重写 source: %q", e.source)
	}
	if !strings.Contains(e.code.Buffer.String(), "```go") {
		t.Error("切到源码模式后 buffer 应保留原始 Markdown")
	}
}

// 模式切换要把当前模式的编辑结果收进 source，再让目标模式加载。
func TestMDSwitchMode(t *testing.T) {
	e := newMDEditor("# 标题\n\n正文\n")

	// 源码编辑后切到预览：buffer 收进 source。
	e.mode, e.lastMode = modePreview, modeSource
	e.code.Buffer.Reset("# 标题\n\n改过的正文\n")
	e.switchMode(modeSource, modePreview)
	if !strings.Contains(e.source, "改过的正文") {
		t.Errorf("source after source->preview = %q", e.source)
	}
	if got := e.code.Buffer.String(); !strings.Contains(got, "# 标题") {
		t.Errorf("源码 buffer = %q", got)
	}

	// 源码 → 分屏：分屏读 source，不改写它。
	before := e.source
	e.mode = modeSplit
	e.switchMode(modePreview, modeSplit)
	if e.source != before {
		t.Errorf("切到分屏改变了 source: %q", e.source)
	}

	// 预览只读 source，不改变它。
	before = e.source
	e.switchMode(modeSplit, modePreview)
	if e.source != before {
		t.Errorf("预览改变了 source: %q", e.source)
	}
}

// 三种模式都要能无错渲染，并且点击分段控件能切换模式。
func TestMDViewModes(t *testing.T) {
	e := newMDEditor(mdDemoSource)
	tt := ui.NewTester(e.view, 1200, 820)
	if !tt.HasText("MD 编辑器 · 可行性实验") {
		t.Errorf("标题未显示: %v", tt.Texts())
	}
	for _, mode := range []int{modeSource, modePreview, modeSplit} {
		e.mode = mode
		tt.Frame()
		if e.mode != mode {
			t.Fatalf("mode %d lost", mode)
		}
	}
	// 点击分段控件切换模式。
	if err := tt.Click("源码"); err != nil {
		t.Fatalf("点击源码: %v", err)
	}
	tt.Frame()
	if e.mode != modeSource {
		t.Errorf("点击源码后 mode=%d", e.mode)
	}
	if err := tt.Click("预览"); err != nil {
		t.Fatalf("点击预览: %v", err)
	}
	tt.Frame()
	if e.mode != modePreview {
		t.Errorf("点击预览后 mode=%d", e.mode)
	}
	e.mode, e.lastMode = modeSplit, modeSplit
	tt.Frame()

	if err := tt.Click("载入示例"); err != nil {
		t.Fatalf("载入示例: %v", err)
	}
	if e.status != "已载入示例文档" {
		t.Errorf("status = %q", e.status)
	}
}
