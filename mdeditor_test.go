package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// 富文本导出的 Markdown 必须保住示例里的关键结构，否则「富文本 ⇄ 源码」
// 的往返就不可行。
func TestMDRoundTrip(t *testing.T) {
	md := richtext.ParseMarkdown(mdDemoSource).Markdown()
	// 注意：mygo 的 richtext 往返不保留代码块语言标记（```go 导出为 ```），
	// 这是组件本身的限制；这里断言代码块内容与其他结构仍在。
	for _, want := range []string{"# MyGo MD", "**富文本编辑器**", "- [x]", "```", "func main()", "| 模式 |", "[链接]"} {
		if !strings.Contains(md, want) {
			t.Errorf("导出的 Markdown 缺少 %q:\n%s", want, md)
		}
	}
}

// 未编辑富文本时切换模式，不应重新序列化源码，否则会丢掉代码块语言等
// richtext 不保留的信息。
func TestMDModeSwitchKeepsSource(t *testing.T) {
	e := newMDEditor(mdDemoSource)
	e.switchMode(modeRich, modePreview)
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

	// 富文本 → 源码
	e.mode, e.lastMode = modeSource, modeRich
	e.switchMode(modeRich, modeSource)
	if !strings.Contains(e.source, "# 标题") {
		t.Errorf("source after rich->source = %q", e.source)
	}
	if got := e.code.Buffer.String(); !strings.Contains(got, "# 标题") {
		t.Errorf("源码 buffer = %q", got)
	}

	// 源码 → 富文本：解析后富文本应反映新内容。
	e.code.Buffer.Reset("# 改过的标题\n\n新正文 **加粗**\n")
	e.mode = modeRich
	e.switchMode(modeSource, modeRich)
	exported := e.doc.Text().Markdown()
	if !strings.Contains(exported, "改过的标题") || !strings.Contains(exported, "**加粗**") {
		t.Errorf("富文本未反映源码修改: %q", exported)
	}
	if !strings.Contains(e.source, "改过的标题") {
		t.Errorf("source 未随源码更新: %q", e.source)
	}

	// 预览只读 source，不改变它。
	before := e.source
	e.switchMode(modeRich, modePreview)
	if e.source != before {
		t.Errorf("预览改变了 source: %q", e.source)
	}
}

// 三种模式都要能无错渲染，并且点击分段控件能切换模式。
func TestMDViewModes(t *testing.T) {
	e := newMDEditor(mdDemoSource)
	tt := ui.NewTester(e.view, 1200, 820)
	if !tt.HasText("MD 富文本编辑器 · 可行性实验") {
		t.Errorf("标题未显示: %v", tt.Texts())
	}
	for _, mode := range []int{modeSource, modePreview, modeRich} {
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
	e.mode, e.lastMode = modeRich, modeRich
	tt.Frame()

	// 富文本模式应显示工具栏按钮。
	if err := tt.Click("载入示例"); err != nil {
		t.Fatalf("载入示例: %v", err)
	}
	if e.status != "已载入示例文档" {
		t.Errorf("status = %q", e.status)
	}
}

// 富文本模式支持 Markdown 快捷输入：输入 "# " 自动变标题。
func TestMDMarkdownShortcut(t *testing.T) {
	e := newMDEditor("")
	tt := ui.NewTester(e.view, 1200, 820)
	tt.Press(500, 420)
	tt.Release(500, 420)
	for _, r := range "# My Title" {
		tt.Type(string(r))
	}
	md := e.doc.Text().Markdown()
	if !strings.Contains(md, "# My Title") {
		t.Errorf("快捷输入未生成标题: %q", md)
	}
	if !strings.Contains(e.source, "# My Title") {
		t.Errorf("快捷输入未同步 source: %q", e.source)
	}
}
