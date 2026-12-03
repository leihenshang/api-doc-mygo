package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestParseMermaidFlowchart(t *testing.T) {
	src := `flowchart TD
  A[开始] --> B{是否继续?}
  B -->|是| C((执行))
  B -- 否 --> D(结束)
  C -.-> D
  C ==> E[[子流程]]
`
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != mermaidFlow || d.Direction != "TD" {
		t.Fatalf("kind=%v dir=%q", d.Kind, d.Direction)
	}
	f := d.Flow
	if len(f.Nodes) != 5 || len(f.Edges) != 5 {
		t.Fatalf("nodes=%d edges=%d", len(f.Nodes), len(f.Edges))
	}
	for id, want := range map[string]flowShape{
		"A": flowRect, "B": flowDiamond, "C": flowCircle, "D": flowRounded, "E": flowRect,
	} {
		if got := f.ByID[id]; got == nil || got.Shape != want {
			t.Errorf("%s shape=%v want %v", id, got, want)
		}
	}
	if f.ByID["A"].Label != "开始" || f.ByID["B"].Label != "是否继续?" {
		t.Errorf("labels: %+v %+v", f.ByID["A"], f.ByID["B"])
	}
	edge := func(from, to string) *flowEdge {
		for _, e := range f.Edges {
			if e.From == from && e.To == to {
				return e
			}
		}
		return nil
	}
	if e := edge("B", "C"); e == nil || e.Label != "是" || e.Head != flowArrow {
		t.Errorf("B->C = %+v", e)
	}
	if e := edge("B", "D"); e == nil || e.Label != "否" {
		t.Errorf("B->D = %+v", e)
	}
	if e := edge("C", "D"); e == nil || e.Style != flowDashed {
		t.Errorf("C->D = %+v", e)
	}
	if e := edge("C", "E"); e == nil || e.Style != flowThick {
		t.Errorf("C->E = %+v", e)
	}
}

func TestParseMermaidBranchesAndQuotes(t *testing.T) {
	d, err := parseMermaid("graph LR\n A[\"第一行<br/>第二行\"] --> B & C\n B --> A\n")
	if err != nil {
		t.Fatal(err)
	}
	if d.Direction != "LR" {
		t.Errorf("direction %q", d.Direction)
	}
	if len(d.Flow.Nodes) != 3 || len(d.Flow.Edges) != 3 {
		t.Fatalf("nodes=%d edges=%d", len(d.Flow.Nodes), len(d.Flow.Edges))
	}
	if got := d.Flow.ByID["A"].Label; got != "第一行\n第二行" {
		t.Errorf("label %q", got)
	}
}

func TestParseMermaidSequence(t *testing.T) {
	src := `sequenceDiagram
  participant U as 用户
  actor S as 服务
  U->>S: 请求
  S-->>U: 响应
  Note over U,S: 一次往返
  alt 成功
    S-->>U: 200
  else 失败
    S-->>U: 500
  end
`
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	s := d.Sequence
	if len(s.Participants) != 2 {
		t.Fatalf("participants=%d", len(s.Participants))
	}
	if !s.ByID["S"].Actor || s.ByID["U"].Label != "用户" {
		t.Errorf("participants: %+v", s.Participants)
	}
	var messages, starts, elses int
	for _, ev := range s.Events {
		switch ev.Kind {
		case seqMessage:
			messages++
			if ev.Text == "响应" && !ev.Dashed {
				t.Error("response should be dashed")
			}
		case seqBlockStart:
			starts++
		case seqBlockElse:
			elses++
		}
	}
	if messages != 4 || starts != 1 || elses != 1 {
		t.Errorf("messages=%d starts=%d elses=%d", messages, starts, elses)
	}
}

func TestParseMermaidHeaderAndOpenArrow(t *testing.T) {
	d, err := parseMermaid("flowchart LR; node-1[开始]-->node-2")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Flow.Nodes) != 2 || d.Flow.ByID["node-1"] == nil {
		t.Fatalf("nodes: %+v", d.Flow.Nodes)
	}

	s, err := parseMermaid("sequenceDiagram\n A->B: 打开\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Sequence.Events[0].Head; got != flowOpen {
		t.Errorf("-> should be an open arrow, got %v", got)
	}
}

func TestParseMermaidRejectsUnsupported(t *testing.T) {
	for _, src := range []string{
		"pie\n \"a\": 1",
		"flowchart TD\n subgraph one\n A-->B\n end",
		"sequenceDiagram\n alt x\n A->>B: hi",
	} {
		if _, err := parseMermaid(src); err == nil {
			t.Errorf("expected error for %q", src)
		}
	}
}

func TestLayoutFlowchartDirectionsAndOverlap(t *testing.T) {
	src := "flowchart TD\n A[开始] --> B{判断} --> C[结束]\n A --> C\n"
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	var l *flowLayout
	tt := ui.NewTester(func(c *ui.Context) {
		l = layoutFlowchart(c, d.Flow)
		ui.Box(c).Size(1, 1)
	}, 800, 600)
	tt.Frame()
	if l == nil || l.W <= 0 || l.H <= 0 || len(l.Nodes) != 3 {
		t.Fatalf("layout=%+v", l)
	}
	a, b, c := l.Nodes["A"], l.Nodes["B"], l.Nodes["C"]
	if a.Y+a.H > b.Y {
		t.Errorf("A should be above B: %+v %+v", a, b)
	}
	if b.Y+b.H > c.Y {
		t.Errorf("B should be above C: %+v %+v", b, c)
	}
	for id1, r1 := range l.Nodes {
		for id2, r2 := range l.Nodes {
			if id1 == id2 {
				continue
			}
			if r1.X < r2.X+r2.W && r1.X+r1.W > r2.X && r1.Y < r2.Y+r2.H && r1.Y+r1.H > r2.Y {
				t.Errorf("%s overlaps %s: %+v %+v", id1, id2, r1, r2)
			}
		}
	}

	lr, err := parseMermaid("graph LR\n A --> B\n")
	if err != nil {
		t.Fatal(err)
	}
	var l2 *flowLayout
	ui.NewTester(func(c *ui.Context) {
		l2 = layoutFlowchart(c, lr.Flow)
		ui.Box(c).Size(1, 1)
	}, 400, 200).Frame()
	if a, b := l2.Nodes["A"], l2.Nodes["B"]; a.X+a.W > b.X {
		t.Errorf("LR: A should be left of B: %+v %+v", a, b)
	}
}

func TestLayoutAllDirectionsAndCycle(t *testing.T) {
	for _, dir := range []string{"TD", "BT", "LR", "RL"} {
		src := "flowchart " + dir + "\n A[开始] --> B{判断} --> C[结束]\n A --> C\n B --> A\n"
		d, err := parseMermaid(src)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		var l *flowLayout
		ui.NewTester(func(c *ui.Context) {
			l = layoutFlowchart(c, d.Flow)
			ui.Box(c).Size(1, 1)
		}, 500, 300).Frame()
		if l.W <= 0 || l.H <= 0 {
			t.Fatalf("%s: layout %+v", dir, l)
		}
		for id, r := range l.Nodes {
			if r.X < 0 || r.Y < 0 || r.X+r.W > l.W || r.Y+r.H > l.H {
				t.Errorf("%s: %s out of bounds: %+v in %gx%g", dir, id, r, l.W, l.H)
			}
		}
	}
}

func TestLayoutSequenceAndNote(t *testing.T) {
	src := `sequenceDiagram
  participant A
  actor B as 服务
  A->>B: 请求
  Note over A,B: 提示
  Note right of B: 备注
  B-->>A: 响应
`
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	var l *seqLayout
	ui.NewTester(func(c *ui.Context) {
		l = layoutSequence(c, d.Sequence)
		ui.Box(c).Size(1, 1)
	}, 700, 400).Frame()
	if len(l.Columns) != 2 || len(l.Events) != 4 || l.W <= 0 || l.H <= 0 {
		t.Fatalf("layout: %+v", l)
	}
	var notes int
	for _, ev := range l.Events {
		if ev.Ev.Kind == seqNote && ev.Note.W > 0 && ev.Note.H > 0 {
			notes++
		}
	}
	if notes != 2 {
		t.Errorf("notes=%d", notes)
	}
}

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

// The request editor's 文档 segment switches between source and a Markdown
// preview backed by the same Mermaid hook.
func TestRequestDocsPreviewMermaid(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tb := a.activeTab()
	tb.Section = 8
	tb.Req.Docs = "```mermaid\nsequenceDiagram\n A->>B: 请求\n B-->>A: 响应\n```\n"
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("预览"); err != nil {
		t.Fatalf("click docs preview: %v", err)
	}
	tt.Frame()
	if tb.DocsMode != 1 {
		t.Fatalf("docs mode = %d, want preview", tb.DocsMode)
	}
	if !tt.HasText("Mermaid 时序图（2 个参与者，2 条消息）") {
		t.Fatalf("request docs preview has no diagram: %q", tt.Texts())
	}
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("click docs edit: %v", err)
	}
	if tb.DocsMode != 0 {
		t.Fatalf("docs mode = %d, want edit", tb.DocsMode)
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

	e2 := newMDEditor("```mermaid\npie\n \"a\": 1\n```\n")
	e2.mode, e2.lastMode = modePreview, modePreview
	tt2 := ui.NewTester(func(c *ui.Context) { e2.body(c, false) }, 900, 700)
	tt2.Frame()
	text := strings.Join(tt2.Texts(), "\n")
	if !strings.Contains(text, "Mermaid 渲染失败") || !strings.Contains(text, "pie") {
		t.Fatalf("fallback missing: %q", text)
	}
}
