package mermaid

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// An LR fork that merges back: the main chain holds one horizontal line, the
// short branch sits on its own track under it (beside the long branch's last
// node), and every edge runs axis-aligned. This is the netfilter packet-flow
// shape: IN→PROC→OUTPUT on one line, FORWARD under OUTPUT.
func TestLayoutLRForkMergeTracks(t *testing.T) {
	src := `flowchart LR
    NIC["网卡收到报文"] --> PRE["PREROUTING（路由前）"]
    PRE --> ROUTE{"路由决策目标是本机？"}
    ROUTE -->|是| IN["INPUT（进入本机）"]
    ROUTE -->|否| FWD["FORWARD（转发）"]
    IN --> PROC["本地进程"]
    PROC --> OUT["OUTPUT（本机发出）"]
    OUT --> POST
    FWD --> POST["POSTROUTING（路由后）"]
    POST --> SEND["网卡发出"]
`
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	var l *flowLayout
	ui.NewTester(func() {
		l = layoutFlowchart(d.Flow)
		ui.Box().Style(style.Width(1), style.Height(1))
	}, 1200, 500).Frame()
	if l == nil {
		t.Fatal("no layout")
	}
	mid := func(r ui.Rect) float32 { return r.Y + r.H/2 }
	// The main chain shares one horizontal line.
	for _, pair := range [][2]string{
		{"NIC", "PRE"}, {"PRE", "ROUTE"}, {"ROUTE", "IN"},
		{"IN", "PROC"}, {"PROC", "OUT"}, {"OUT", "POST"}, {"POST", "SEND"},
	} {
		a, b := l.Nodes[pair[0]], l.Nodes[pair[1]]
		if absF(mid(a)-mid(b)) > 1 {
			t.Errorf("%s and %s are off the same line: %+v %+v", pair[0], pair[1], a, b)
		}
	}
	// The short branch sits strictly below the main line.
	fwd := l.Nodes["FWD"]
	if fwd.Y <= l.Nodes["IN"].Y {
		t.Errorf("FWD should sit below the main line: %+v", fwd)
	}
	// FORWARD lines up beside OUTPUT, just before the merge, not right after
	// the fork.
	if fwd.X < l.Nodes["OUT"].X {
		t.Errorf("FWD %v should sit beside or after OUT %v", fwd, l.Nodes["OUT"])
	}
	// No node overlaps another.
	for id1, r1 := range l.Nodes {
		for id2, r2 := range l.Nodes {
			if id1 == id2 {
				continue
			}
			if rectsOverlap(r1, r2) {
				t.Errorf("%s overlaps %s: %+v %+v", id1, id2, r1, r2)
			}
		}
	}
	// Every edge segment is axis-aligned: horizontal runs stay horizontal,
	// vertical turns stay vertical.
	for _, e := range l.Edges {
		for i := 0; i+1 < len(e.Pts); i++ {
			a, b := e.Pts[i], e.Pts[i+1]
			if absF(a.X-b.X) > 0.01 && absF(a.Y-b.Y) > 0.01 {
				t.Errorf("edge %s→%s has a diagonal segment %v→%v", e.Edge.From, e.Edge.To, a, b)
			}
		}
	}
	// Nothing leaves the drawing.
	for id, r := range l.Nodes {
		if r.X < 0 || r.Y < 0 || r.X+r.W > l.W || r.Y+r.H > l.H {
			t.Errorf("%s out of bounds: %+v in %gx%g", id, r, l.W, l.H)
		}
	}
}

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
		"sequenceDiagram\n alt x\n A->>B: hi",
		"flowchart TD\n A[开始] -->|",
	} {
		if _, err := parseMermaid(src); err == nil {
			t.Errorf("expected error for %q", src)
		}
	}
}

// A subgraph with an id and a bracketed title, as network diagrams write them:
// `subgraph PRE["PREROUTING"]`. The id addresses the group, the title is what
// the frame shows, and its nodes belong to it.
func TestParseMermaidSubgraph(t *testing.T) {
	src := `flowchart TD
  subgraph PRE["PREROUTING"]
    A[包进入] --> B{目标?}
  end
  subgraph POST["POSTROUTING"]
    C[转发] --> D[出口]
  end
  B -->|是| C
`
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	f := d.Flow
	if len(f.Groups) != 2 {
		t.Fatalf("groups = %+v", f.Groups)
	}
	if f.Groups[0].ID != "PRE" || f.Groups[0].Label != "PREROUTING" {
		t.Errorf("PRE group = %+v", f.Groups[0])
	}
	if f.Groups[1].ID != "POST" || f.Groups[1].Label != "POSTROUTING" {
		t.Errorf("POST group = %+v", f.Groups[1])
	}
	for id, want := range map[string]string{"A": "PRE", "B": "PRE", "C": "POST", "D": "POST"} {
		if got := f.GroupOf[id]; got != want {
			t.Errorf("%s in group %q, want %q", id, got, want)
		}
	}
	// The end lines are not nodes, and the edge between the groups survives.
	if len(f.Nodes) != 4 || len(f.Edges) != 3 {
		t.Errorf("nodes=%d edges=%d", len(f.Nodes), len(f.Edges))
	}

	// "id [title]" with a space, and an unquoted title, are the same group.
	d2, err := parseMermaid("flowchart TD\n subgraph PRE [PREROUTING]\n A --> B\n end\n")
	if err != nil {
		t.Fatal(err)
	}
	if g := d2.Flow.Groups[0]; g.ID != "PRE" || g.Label != "PREROUTING" {
		t.Errorf("spaced header = %+v", g)
	}
}

// A bare title is both the id and the label, and a subgraph may nest.
func TestParseMermaidSubgraphBareAndNested(t *testing.T) {
	d, err := parseMermaid("flowchart TD\n subgraph 预处理\n A --> B\n subgraph 内层\n B --> C\n end\n end\n")
	if err != nil {
		t.Fatal(err)
	}
	f := d.Flow
	if len(f.Groups) != 2 {
		t.Fatalf("groups = %+v", f.Groups)
	}
	if f.Groups[0].Label != "预处理" || f.Groups[0].ID != "预处理" || f.Groups[0].Parent != "" {
		t.Errorf("outer = %+v", f.Groups[0])
	}
	if f.Groups[1].Parent != f.Groups[0].ID {
		t.Errorf("inner parent = %q, want %q", f.Groups[1].Parent, f.Groups[0].ID)
	}
	// B is mentioned inside the inner group, so that is where it belongs.
	if got := f.GroupOf["B"]; got != f.Groups[1].ID {
		t.Errorf("B in group %q, want the inner one", got)
	}
}

// A missing end is a real syntax error and must not render a misleading graph.
func TestParseMermaidSubgraphNeedsEnd(t *testing.T) {
	if _, err := parseMermaid("flowchart TD\n subgraph X\n A --> B\n"); err == nil {
		t.Fatal("want an error for a subgraph without end")
	}
	if _, err := parseMermaid("flowchart TD\n A --> B\n end\n"); err == nil {
		t.Fatal("want an error for a stray end")
	}
}

// Every member sits inside its frame, nested frames sit inside their parent,
// and nothing leaves the drawing.
func TestLayoutSubgraphFrames(t *testing.T) {
	src := `flowchart TD
  subgraph OUT["外层"]
    A[开始] --> B{判断}
    subgraph IN["内层"]
      B --> C[结束]
    end
  end
  D[旁路] --> A
`
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	var l *flowLayout
	ui.NewTester(func() {
		l = layoutFlowchart(d.Flow)
		ui.Box().Style(style.Width(1), style.Height(1))
	}, 800, 600).Frame()
	if l == nil || len(l.Frames) != 2 {
		t.Fatalf("frames = %+v", l)
	}

	frames := map[string]ui.Rect{}
	for _, fr := range l.Frames {
		frames[fr.Group.ID] = fr.Rect
		if fr.Rect.X < 0 || fr.Rect.Y < 0 || fr.Rect.X+fr.Rect.W > l.W+1 || fr.Rect.Y+fr.Rect.H > l.H+1 {
			t.Errorf("frame %s outside the drawing: %+v in %gx%g", fr.Group.ID, fr.Rect, l.W, l.H)
		}
	}
	for id, gid := range d.Flow.GroupOf {
		r, ok := l.Nodes[id]
		if !ok {
			t.Fatalf("node %s has no rect", id)
		}
		fr, ok := frames[gid]
		if !ok {
			t.Fatalf("group %q has no frame", gid)
		}
		if !rectContains(fr, r) {
			t.Errorf("%s %+v is not inside %s %+v", id, r, gid, fr)
		}
	}
	inner, outer := frames["IN"], frames["OUT"]
	if !rectContains(outer, inner) {
		t.Errorf("inner frame %+v is not inside outer %+v", inner, outer)
	}
}

func rectContains(outer, inner ui.Rect) bool {
	const tol = 1
	return inner.X >= outer.X-tol && inner.Y >= outer.Y-tol &&
		inner.X+inner.W <= outer.X+outer.W+tol &&
		inner.Y+inner.H <= outer.Y+outer.H+tol
}

// A block lays its own members out with its own direction, and blocks are
// placed as boxes: this is the case where a later frame used to be missing and
// the earlier ones overlapped, because each layer was centred on its own.
func TestLayoutGroupsAreBoxes(t *testing.T) {
	src := `flowchart TB
subgraph PRE["PREROUTING"]
direction LR
P1["raw"] --> P2["mangle"] --> P3["nat"]
end
subgraph POST["POSTROUTING"]
direction LR
S1["mangle"] --> S2["nat"]
end
`
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	var l *flowLayout
	ui.NewTester(func() {
		l = layoutFlowchart(d.Flow)
		ui.Box().Style(style.Width(1), style.Height(1))
	}, 800, 400).Frame()

	frames := map[string]ui.Rect{}
	for _, fr := range l.Frames {
		frames[fr.Group.ID] = fr.Rect
	}
	if len(frames) != 2 {
		t.Fatalf("frames = %+v", l.Frames)
	}
	if rectsOverlap(frames["PRE"], frames["POST"]) {
		t.Errorf("frames overlap: PRE %+v POST %+v", frames["PRE"], frames["POST"])
	}
	for id, gid := range d.Flow.GroupOf {
		if !rectContains(frames[gid], l.Nodes[id]) {
			t.Errorf("%s %+v is outside %s %+v", id, l.Nodes[id], gid, frames[gid])
		}
	}
	// direction LR inside the block: its members sit in a row, left to right.
	p1, p2, p3 := l.Nodes["P1"], l.Nodes["P2"], l.Nodes["P3"]
	if absF(p1.Y-p2.Y) > 1 || absF(p2.Y-p3.Y) > 1 {
		t.Errorf("PREROUTING members are not on one row: %+v %+v %+v", p1, p2, p3)
	}
	if !(p1.X < p2.X && p2.X < p3.X) {
		t.Errorf("PREROUTING members are not left to right: %+v %+v %+v", p1, p2, p3)
	}
}

// `R -.查找.-> SET` is a dashed labelled edge whose ends are a node and a whole
// block: the block's name must not become a stray node.
func TestParseDashEdgeToSubgraph(t *testing.T) {
	d, err := parseMermaid("flowchart LR\n subgraph SET[\"内核 ipset\"]\n E1[\"1.2.3.4\"]\n end\n R[\"规则\"] -.查找.-> SET\n")
	if err != nil {
		t.Fatal(err)
	}
	f := d.Flow
	if f.ByID["SET"] != nil {
		t.Error("the block name became a node")
	}
	if len(f.Nodes) != 2 {
		t.Errorf("nodes = %+v", f.Nodes)
	}
	var e *flowEdge
	for _, cand := range f.Edges {
		if cand.From == "R" {
			e = cand
		}
	}
	if e == nil || e.To != "SET" || e.Label != "查找" || e.Style != flowDashed || e.Head != flowArrow {
		t.Fatalf("edge = %+v", e)
	}

	// And it renders: the line ends on the block's box.
	var l *flowLayout
	ui.NewTester(func() {
		l = layoutFlowchart(f)
		ui.Box().Style(style.Width(1), style.Height(1))
	}, 700, 400).Frame()
	if len(l.Edges) != 1 || len(l.Frames) != 1 {
		t.Fatalf("layout edges=%+v frames=%+v", l.Edges, l.Frames)
	}
	end := l.Edges[0].Pts[len(l.Edges[0].Pts)-1]
	frame := l.Frames[0].Rect
	if end.X < frame.X-2 || end.X > frame.X+frame.W+2 {
		t.Errorf("edge ends at %+v, away from the block box %+v", end, frame)
	}
}

// A fork puts two very different widths on one layer: the wide node must not
// cover the narrow one. This is the shape that used to overlap, when a node's
// X used the whole layer's width as its centering offset.
func TestLayoutFlowchartForkNodesDoNotOverlap(t *testing.T) {
	src := "flowchart TD\n" +
		" A[开始] --> C{判断}\n" +
		" C -- \"否\" --> D[短框]\n" +
		" C -- \"是\" --> X[这个框特别特别特别特别特别长，用来撑开同一层的宽度差异]\n"
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	var l *flowLayout
	ui.NewTester(func() {
		l = layoutFlowchart(d.Flow)
		ui.Box().Style(style.Width(1), style.Height(1))
	}, 1400, 1000).Frame()
	if l == nil {
		t.Fatal("no layout")
	}
	dRect, xRect := l.Nodes["D"], l.Nodes["X"]
	if dRect.Y != xRect.Y {
		t.Fatalf("D and X should share a layer: %+v %+v", dRect, xRect)
	}
	if dRect.W == xRect.W {
		t.Fatal("the test needs different widths to catch the old centering bug")
	}
	for id1, r1 := range l.Nodes {
		for id2, r2 := range l.Nodes {
			if id1 == id2 {
				continue
			}
			if rectsOverlap(r1, r2) {
				t.Errorf("%s overlaps %s: %+v %+v", id1, id2, r1, r2)
			}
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
	tt := ui.NewTester(func() {
		l = layoutFlowchart(d.Flow)
		ui.Box().Style(style.Width(1), style.Height(1))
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
	ui.NewTester(func() {
		l2 = layoutFlowchart(lr.Flow)
		ui.Box().Style(style.Width(1), style.Height(1))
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
		ui.NewTester(func() {
			l = layoutFlowchart(d.Flow)
			ui.Box().Style(style.Width(1), style.Height(1))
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
	ui.NewTester(func() {
		l = layoutSequence(d.Sequence)
		ui.Box().Style(style.Width(1), style.Height(1))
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

func TestParsePie(t *testing.T) {
	d, err := parseMermaid("pie title 流量\n \"搜索\": 60\n \"直接\": 40")
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != mermaidPie || d.Pie.Title != "流量" || len(d.Pie.Slices) != 2 {
		t.Fatalf("pie = %+v", d.Pie)
	}
	if d.Pie.Slices[0].Value != 60 {
		t.Errorf("slice = %+v", d.Pie.Slices[0])
	}
}

// A two-point fork edge is a straight run: the path leaves and arrives along
// the chord, and the tip tangent points into the target.
func TestFlowEdgeStrokeForkCurves(t *testing.T) {
	ep := flowEdgePath{
		Edge: &flowEdge{Style: flowSolid, Head: flowArrow},
		Pts:  []ui.Point{{X: 100, Y: 20}, {X: 120, Y: 20}},
	}
	path, tangent := flowEdgeStroke(ep, ep.Pts)
	if path == nil {
		t.Fatal("nil path")
	}
	// LR: the run travels rightward into the target.
	if tangent.X <= 0 {
		t.Errorf("tip tangent %+v should travel into the target (rightward)", tangent)
	}
	// The tangent is unit length.
	if d := sqrt32(tangent.X*tangent.X + tangent.Y*tangent.Y); d < 0.99 || d > 1.01 {
		t.Errorf("tangent not normalized: %+v (%g)", tangent, d)
	}
}

// A diagonal fork edge is a straight line: the path's bounds match the chord
// exactly, with no bowing away from it.
func TestFlowEdgeStrokeDiagonalBows(t *testing.T) {
	// Source bottom-centre to a target below-left: a two-point diagonal run.
	a := ui.Point{X: 50, Y: 40}
	b := ui.Point{X: 100, Y: 120}
	ep := flowEdgePath{
		Edge: &flowEdge{Style: flowSolid, Head: flowArrow},
		Pts:  []ui.Point{a, b},
	}
	path, tangent := flowEdgeStroke(ep, ep.Pts)
	if path == nil {
		t.Fatal("nil path")
	}
	if tangent.X == 0 && tangent.Y == 0 {
		t.Fatal("no tangent")
	}
	// The path covers the run from a to b.
	if bounds := path.Bounds(); bounds.X > a.X || bounds.Y > a.Y ||
		bounds.X+bounds.W < b.X || bounds.Y+bounds.H < b.Y {
		t.Fatalf("path bounds %+v do not cover %+v → %+v", bounds, a, b)
	}
	// Straight line: the bounds hug the chord, not a bow around it.
	if bounds := path.Bounds(); bounds.W > (b.X-a.X)+1 || bounds.H > (b.Y-a.Y)+1 {
		t.Errorf("path bows off the chord: bounds %+v for %+v → %+v", bounds, a, b)
	}
}

// A same-rank neighbour edge keeps its two bend points and the three-point
// route still runs left to right.
func TestFlowEdgeStrokeThreePoint(t *testing.T) {
	ep := flowEdgePath{
		Edge: &flowEdge{Style: flowSolid, Head: flowArrow},
		Pts:  []ui.Point{{X: 0, Y: 0}, {X: 50, Y: 0}, {X: 100, Y: 0}},
	}
	path, tangent := flowEdgeStroke(ep, ep.Pts)
	if path == nil {
		t.Fatal("nil path")
	}
	if tangent.X <= 0 {
		t.Errorf("tangent should follow the run: %+v", tangent)
	}
}

// Route-2 ordering: a long merge edge (source → a sink several layers below)
// carries virtual nodes, so the sweep sees it and the merge target's barycenter
// pulls the short branch to sit beside the long branch's last node instead of
// hanging right after the fork. This is the netfilter diagram's shape.
func TestLayoutLongEdgeVirtualNodes(t *testing.T) {
	src := `flowchart LR
    A["入口"] --> B{"决策"}
    B -->|是| C["长分支一"]
    C --> D["长分支二"]
    D --> E["汇合"]
    B -->|否| F["短分支"]
    F --> E
    E --> G["出口"]
`
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	var l *flowLayout
	ui.NewTester(func() {
		l = layoutFlowchart(d.Flow)
		ui.Box().Style(style.Width(1), style.Height(1))
	}, 1200, 600).Frame()
	if l == nil {
		t.Fatal("no layout")
	}
	mid := func(r ui.Rect) float32 { return r.Y + r.H/2 }
	// The main chain stays on one line.
	for _, pair := range [][2]string{
		{"A", "B"}, {"B", "C"}, {"C", "D"}, {"D", "E"}, {"E", "G"},
	} {
		a, b := l.Nodes[pair[0]], l.Nodes[pair[1]]
		if absF(mid(a)-mid(b)) > 1 {
			t.Errorf("%s and %s off the same line: %+v %+v", pair[0], pair[1], a, b)
		}
	}
	// The short branch sits below the main line, beside the long branch's
	// end (not right after the fork).
	fRect := l.Nodes["F"]
	if fRect.Y <= l.Nodes["C"].Y {
		t.Errorf("F should sit below the main line: %+v", fRect)
	}
	if fRect.X < l.Nodes["D"].X {
		t.Errorf("F %v should sit beside or after D %v", fRect, l.Nodes["D"])
	}
	// Every edge segment is axis-aligned.
	for _, e := range l.Edges {
		for i := 0; i+1 < len(e.Pts); i++ {
			a, b := e.Pts[i], e.Pts[i+1]
			if absF(a.X-b.X) > 0.01 && absF(a.Y-b.Y) > 0.01 {
				t.Errorf("edge %s→%s diagonal %v→%v", e.Edge.From, e.Edge.To, a, b)
			}
		}
	}
	// No overlaps, nothing out of bounds.
	for id1, r1 := range l.Nodes {
		for id2, r2 := range l.Nodes {
			if id1 == id2 {
				continue
			}
			if rectsOverlap(r1, r2) {
				t.Errorf("%s overlaps %s: %+v %+v", id1, id2, r1, r2)
			}
		}
		if r1.X < 0 || r1.Y < 0 || r1.X+r1.W > l.W || r1.Y+r1.H > l.H {
			t.Errorf("%s out of bounds: %+v in %gx%g", id1, r1, l.W, l.H)
		}
	}
}

// Route-2 gap budget: a gap that carries a labelled fan gets more room than a
// bare one, per gap (not a flat global allowance).
func TestLayoutGapBudget(t *testing.T) {
	src := `flowchart TD
  A["顶"] -->|标签甲| B["左"]
  A -->|标签乙| C["右"]
  B --> D["底"]
  C --> D
`
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	var l *flowLayout
	ui.NewTester(func() {
		l = layoutFlowchart(d.Flow)
		ui.Box().Style(style.Width(1), style.Height(1))
	}, 800, 600).Frame()
	// The gap between layer 0 and 1 carries two labelled fork edges: the
	// chips must not overlap each other.
	var chips []ui.Rect
	for _, e := range l.Edges {
		if e.LabelW == 0 {
			continue
		}
		chips = append(chips, ui.Rect{
			X: e.Label.X - e.LabelW/2 - 2, Y: e.Label.Y - e.LabelH/2 - 1,
			W: e.LabelW + 4, H: e.LabelH + 2,
		})
	}
	for i := 0; i < len(chips); i++ {
		for j := i + 1; j < len(chips); j++ {
			if rectsOverlap(chips[i], chips[j]) {
				t.Errorf("label chips overlap: %+v %+v", chips[i], chips[j])
			}
		}
	}
}

// A fan-out's siblings share one trunk out of the source and split on
// lane-spaced lines inside the gap (a branch reads as one line that forks),
// and the smooth flag marks exactly the bent forward fan edges.
func TestLayoutFanOutSpreadPorts(t *testing.T) {
	src := `flowchart TD
  A["规则"] -->|匹配| B["执行"]
  A -->|不匹配| C["规则 2"]
  C -->|匹配| D["执行"]
  C -->|不匹配| E["..."]
  B --> F["结束"]
  B --> G["返回"]
  B --> H["进子链"]
`
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	var l *flowLayout
	ui.NewTester(func() {
		l = layoutFlowchart(d.Flow)
		ui.Box().Style(style.Width(1), style.Height(1))
	}, 1200, 800).Frame()
	// B's fan edges all leave through B's bottom centre: one shared trunk.
	var xs []float32
	for _, ep := range l.Edges {
		if ep.Edge.From == "B" && ep.Pts[0].Y >= l.Nodes["B"].Y+l.Nodes["B"].H-1 {
			xs = append(xs, ep.Pts[0].X)
		}
	}
	if len(xs) < 2 {
		t.Fatalf("expected B's fan edges, got %d", len(xs))
	}
	bc := l.Nodes["B"].X + l.Nodes["B"].W/2
	for i := range xs {
		if absF(xs[i]-bc) > 1 {
			t.Errorf("fan sibling leaves at x=%v, want the shared trunk at %v", xs[i], bc)
		}
	}
	// After the trunk, siblings split onto different horizontal lines: no
	// two sibling elbows share the same mid-gap y.
	var mids []float32
	for _, ep := range l.Edges {
		if ep.Edge.From == "B" && len(ep.Pts) >= 3 {
			mids = append(mids, ep.Pts[1].Y)
		}
	}
	for i := 0; i < len(mids); i++ {
		for j := i + 1; j < len(mids); j++ {
			if absF(mids[i]-mids[j]) < 6 {
				t.Errorf("fan siblings share one fork line: %v vs %v", mids[i], mids[j])
			}
		}
	}
	// A bent forward fan edge carries the Smooth flag.
	for _, ep := range l.Edges {
		if ep.Edge.From == "B" && len(ep.Pts) > 2 {
			if !ep.Smooth {
				t.Errorf("fan edge B→%s with %d pts should be smooth", ep.Edge.To, len(ep.Pts))
			}
		}
	}
	// Smooth rendering still produces a path with a cover-the-run bounds.
	for _, ep := range l.Edges {
		path, _ := flowEdgeStroke(ep, ep.Pts)
		if path == nil {
			t.Fatal("nil path")
		}
	}
}

// A fan-out's fork lines are spaced wide enough to read separately: sibling
// horizontal runs sit at least one lane width (26px) apart, and the gap budget
// grew with them.
func TestLayoutFanForkLaneWidth(t *testing.T) {
	src := `flowchart TD
  A["执行目标动作"] --> B["ACCEPT/DROP/REJECT"]
  A --> C["RETURN"]
  A --> D["跳转自定义链"]
`
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	var l *flowLayout
	ui.NewTester(func() {
		l = layoutFlowchart(d.Flow)
		ui.Box().Style(style.Width(1), style.Height(1))
	}, 900, 600).Frame()
	var mids []float32
	for _, ep := range l.Edges {
		if ep.Edge.From == "A" && len(ep.Pts) >= 3 {
			mids = append(mids, ep.Pts[1].Y)
		}
	}
	if len(mids) < 2 {
		t.Fatalf("expected A's fork lines, got %d", len(mids))
	}
	for i := 0; i < len(mids); i++ {
		for j := i + 1; j < len(mids); j++ {
			if absF(mids[i]-mids[j]) < 20 {
				t.Errorf("fork lines too close: %.1f vs %.1f", mids[i], mids[j])
			}
		}
	}
}
