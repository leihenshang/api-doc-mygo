package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMDDemoMermaidRenders(t *testing.T) {
	e := newMDEditor(mdDemoSource)
	e.mode, e.lastMode = modePreview, modePreview
	tt := ui.NewTester(func(c *ui.Context) { e.body(c, true) }, 1000, 1000)
	tt.Frame()
	if !tt.HasText("Mermaid 流程图") || !tt.HasText("Mermaid 时序图") {
		t.Fatalf("demo diagrams missing: %q", tt.Texts())
	}
	if tt.HasText("Mermaid 渲染失败") {
		t.Fatalf("demo Mermaid failed: %q", tt.Texts())
	}
}

// A document opened from the tree renders Mermaid in its embedded preview.
func TestDocTabRendersMermaid(t *testing.T) {
	a := testApp()
	a.openDoc(&mdDoc{
		ID: "mermaid.md", Name: "Mermaid 文档", Path: "docs/mermaid.md",
		Content: "## 图\n\n```mermaid\nflowchart LR\n A[开始] --> B[结束]\n```\n",
	})
	tb := a.activeTab()
	if tb == nil || tb.Md == nil {
		t.Fatal("document tab was not opened")
	}
	tb.Md.mode, tb.Md.lastMode = modePreview, modePreview
	tt := ui.NewTester(a.view, 1100, 800)
	tt.Frame()
	if !tt.HasText("Mermaid 流程图（2 个节点，1 条边）") {
		t.Fatalf("document preview has no diagram: %q", tt.Texts())
	}
}

// The request editor's 文档 segment renders the Markdown, with 编辑 switching to
// the source; both share the Mermaid hook a document tab uses.
func TestRequestDocsPreviewMermaid(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tb := a.activeTab()
	tb.Section = 8
	tb.Req.Docs = "```mermaid\nsequenceDiagram\n A->>B: 请求\n B-->>A: 响应\n```\n"
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	// The segment renders by default: the source is the exception, not the rule.
	if tb.DocsMode != 0 {
		t.Fatalf("docs mode = %d, want rendered", tb.DocsMode)
	}
	if !tt.HasText("Mermaid 时序图（2 个参与者，2 条消息）") {
		t.Fatalf("request docs has no diagram: %q", tt.Texts())
	}
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("click docs edit: %v", err)
	}
	tt.Frame()
	if tb.DocsMode != 1 {
		t.Fatalf("docs mode = %d, want source", tb.DocsMode)
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatalf("click docs done: %v", err)
	}
	tt.Frame()
	if tb.DocsMode != 0 {
		t.Fatalf("docs mode = %d, want rendered", tb.DocsMode)
	}
	if !tt.HasText("Mermaid 时序图（2 个参与者，2 条消息）") {
		t.Fatalf("request docs preview has no diagram after editing: %q", tt.Texts())
	}
}

func TestMermaidPreviewFallbackAndA11y(t *testing.T) {
	e := newMDEditor("```mermaid\nflowchart TD\n A[开始] --> B[结束]\n```\n")
	e.mode, e.lastMode = modePreview, modePreview
	tt := ui.NewTester(func(c *ui.Context) {
		e.body(c, false)
	}, 900, 700)
	tt.Frame()
	if !tt.HasText("Mermaid 流程图（2 个节点，1 条边）") {
		t.Fatalf("diagram label missing: %q", tt.Texts())
	}

	e2 := newMDEditor("```mermaid\ngantt\n title A\n```\n")
	e2.mode, e2.lastMode = modePreview, modePreview
	tt2 := ui.NewTester(func(c *ui.Context) { e2.body(c, false) }, 900, 700)
	tt2.Frame()
	text := strings.Join(tt2.Texts(), "\n")
	if !strings.Contains(text, "Mermaid 渲染失败") || !strings.Contains(text, "gantt") {
		t.Fatalf("fallback missing: %q", text)
	}
}

func TestMermaidPiePreview(t *testing.T) {
	e := newMDEditor("```mermaid\npie\n \"a\": 1\n```\n")
	e.mode, e.lastMode = modePreview, modePreview
	tt := ui.NewTester(func(c *ui.Context) { e.body(c, false) }, 900, 700)
	tt.Frame()
	if !tt.HasText("Mermaid 饼图（1 项）") {
		t.Fatalf("pie label missing: %q", tt.Texts())
	}
}
