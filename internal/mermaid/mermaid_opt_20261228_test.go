package mermaid

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A forward edge that skips layers must not run through the nodes sitting in
// between: the router leaves the source, detours beside the intermediate
// layers, and enters the target from the far side.
func TestLayoutLongEdgeAvoidsInterveningNodes(t *testing.T) {
	cases := []string{
		"flowchart TD\n  A --> B --> C --> D\n  A --> D\n",
		"flowchart LR\n  A --> B --> C --> D\n  A --> D\n",
		"flowchart TD\n  A --> B --> C\n  A --> C\n  D --> B\n  A -->|长标签| D\n",
		"flowchart RL\n  A --> B --> C\n  A --> C\n",
		"flowchart BT\n  A --> B --> C --> D\n  A --> D\n",
	}
	for ci, src := range cases {
		d, err := parseMermaid(src)
		if err != nil {
			t.Fatalf("case %d: %v", ci, err)
		}
		var l *flowLayout
		ui.NewTester(func() {
			l = layoutFlowchart(d.Flow)
			ui.Box().Style(style.Width(1), style.Height(1))
		}, 1000, 800).Frame()
		for _, e := range l.Edges {
			for i := 0; i+1 < len(e.Pts); i++ {
				a, b := e.Pts[i], e.Pts[i+1]
				for id, r := range l.Nodes {
					if id == e.Edge.From || id == e.Edge.To {
						continue
					}
					if segmentHitsRect(a, b, r) {
						t.Errorf("case %d edge %s→%s seg %+v→%+v crosses node %s %+v", ci, e.Edge.From, e.Edge.To, a, b, id, r)
					}
				}
			}
		}
	}
}

// A long label in an LR gap must not sit on top of the next column's node: the
// gap grows with the label's width.
func TestLayoutLRGapFitsLabels(t *testing.T) {
	src := `flowchart LR
  A["开始"] -->|很长的标签文本甲| B["中间"]
  B -->|很长的标签文本乙| C["结束"]
  A -->|分支标签丙| D["旁路"]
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
	for _, e := range l.Edges {
		if e.LabelW == 0 {
			continue
		}
		chip := ui.Rect{
			X: e.Label.X - e.LabelW/2 - 2, Y: e.Label.Y - e.LabelH/2 - 1,
			W: e.LabelW + 4, H: e.LabelH + 2,
		}
		for id, r := range l.Nodes {
			if rectsOverlap(chip, r) {
				t.Errorf("label of %s→%s %+v overlaps node %s %+v", e.Edge.From, e.Edge.To, chip, id, r)
			}
		}
	}
	// Columns must be far enough apart that a long label fits between them.
	if a, b := l.Nodes["A"], l.Nodes["B"]; b.X-(a.X+a.W) < 100 {
		t.Errorf("LR gap too small for the labelled edge: A %+v B %+v", a, b)
	}
}

// A vertical chart budgets gap room for a backward (upward) edge label too,
// even though the edge itself routes around the outside.
func TestLayoutBackwardGapBudget(t *testing.T) {
	src := `flowchart TD
  A --> B
  B --> C
  C --> D
  D -->|非常长的回退标签文本| A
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
	if l == nil {
		t.Fatal("no layout")
	}
	// The gap between the first two layers must be at least the label height
	// plus the base padding, so the chip is not clipped by the row below.
	a, b := l.Nodes["A"], l.Nodes["B"]
	if gap := b.Y - (a.Y + a.H); gap < 46+17 {
		t.Errorf("gap above B = %v, want room for the backward label", gap)
	}
}

// `style`, `classDef`, `class` and `linkStyle` apply fill/stroke/text/width to
// the model, and a malformed property never fails the diagram.
func TestParseStylesApplied(t *testing.T) {
	src := `flowchart TD
  A[开始] --> B[结束]
  style A fill:#ff0000,stroke:#333,stroke-width:3px
  classDef hot fill:#00ff00,color:#000
  class B hot
  linkStyle 0 stroke:#0000ff,stroke-width:2px
  style Missing fill:#fff
`
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	a, b := d.Flow.ByID["A"].Style, d.Flow.ByID["B"].Style
	if a == nil || !a.HasFill || !a.HasStroke || a.LineWidth != 3 {
		t.Errorf("A style = %+v", a)
	}
	if b == nil || !b.HasFill || !b.HasText {
		t.Errorf("B style = %+v", b)
	}
	ov := d.Flow.Edges[0].Override
	if ov == nil || !ov.HasStroke || ov.LineWidth != 2 {
		t.Errorf("edge style = %+v", ov)
	}

	// A style directive on an unknown id or with garbage properties is ignored.
	if _, err := parseMermaid("flowchart TD\n A --> B\n style Nope fill:notacolor\n"); err != nil {
		t.Errorf("bad style should not fail parsing: %v", err)
	}
}

// `autonumber` numbers the messages from the parsed start/step, and a `actor`
// header takes the taller stick-figure layout with its label below the figure.
func TestLayoutSequenceActorAndAutoNumber(t *testing.T) {
	src := `sequenceDiagram
  autonumber 10 5
  actor A as 用户
  participant B
  A->>B: 一条非常非常非常非常非常非常非常非常非常非常长的消息文本需要换行
  B-->>A: 响应
`
	d, err := parseMermaid(src)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Sequence.AutoNumber || d.Sequence.NumStart != 10 || d.Sequence.NumStep != 5 {
		t.Fatalf("autonumber = %+v", d.Sequence)
	}
	var l *seqLayout
	ui.NewTester(func() {
		l = layoutSequence(d.Sequence)
		ui.Box().Style(style.Width(1), style.Height(1))
	}, 900, 600).Frame()
	if len(l.Columns) != 2 || !l.Columns[0].P.Actor {
		t.Errorf("cols = %+v", l.Columns)
	}
	var nums []int
	for _, ev := range l.Events {
		if ev.Ev.Kind == seqMessage {
			nums = append(nums, ev.Number)
			// The long label wraps instead of widening the layout to its full
			// text width.
			if ev.TextW > seqLabelWrap {
				t.Errorf("message label width %v exceeds wrap %v", ev.TextW, seqLabelWrap)
			}
		}
	}
	if len(nums) != 2 || nums[0] != 10 || nums[1] != 15 {
		t.Errorf("numbers = %v, want [10 15]", nums)
	}
	if l.Columns[0].Header.H < seqHeaderActorH {
		t.Errorf("actor header height %v < %v", l.Columns[0].Header.H, seqHeaderActorH)
	}
}

// The pie canvas grows with its longest legend label and its slice count, so a
// tall legend or a wide label is never clipped by the old fixed box.
func TestPieSizeAdaptsToContent(t *testing.T) {
	small, _ := parseMermaid("pie\n \"a\": 1\n")
	many, _ := parseMermaid("pie title 流量\n" +
		" \"本标签非常非常非常非常非常非常非常非常长\": 1\n" +
		" \"b\": 1\n \"c\": 1\n \"d\": 1\n \"e\": 1\n \"f\": 1\n \"g\": 1\n \"h\": 1\n \"i\": 1\n \"j\": 1\n \"k\": 1\n \"l\": 1\n")
	var w1, h1, w2, h2 float32
	ui.NewTester(func() {
		w1, h1 = pieSize(small.Pie)
		w2, h2 = pieSize(many.Pie)
		ui.Box().Style(style.Width(1), style.Height(1))
	}, 900, 600).Frame()
	if w2 <= w1 || h2 <= h1 {
		t.Errorf("pie size did not grow: small %gx%g many %gx%g", w1, h1, w2, h2)
	}
}

// The parse cache evicts the least recently used entry, keeping the hot drafts
// while many new sources stream past.
func TestMermaidCacheEvictsLRU(t *testing.T) {
	mermaidCache.Lock()
	saved := mermaidCache.entries
	savedClock := mermaidCache.clock
	mermaidCache.entries = map[string]mermaidEntry{}
	mermaidCache.clock = 0
	mermaidCache.Unlock()
	defer func() {
		mermaidCache.Lock()
		mermaidCache.entries = saved
		mermaidCache.clock = savedClock
		mermaidCache.Unlock()
	}()

	hot := "flowchart TD\n A --> B\n"
	if _, err := mermaidFor(hot); err != nil {
		t.Fatal(err)
	}
	first := "flowchart LR\n A --> B\na\n"
	if _, err := mermaidFor(first); err != nil {
		t.Fatal(err)
	}
	// Fill the cache with distinct sources, without touching hot or first.
	for i := 0; i < mermaidCacheMax-2; i++ {
		src := "flowchart RL\n A --> B\nx" + string(rune('a'+i%26)) + string(rune('0'+i/26)) + "\n"
		if _, err := mermaidFor(src); err != nil {
			t.Fatal(err)
		}
	}
	// Touch hot so it becomes the most recent, then add one more: the oldest
	// untouched entry (first) is the one evicted.
	if _, err := mermaidFor(hot); err != nil {
		t.Fatal(err)
	}
	if _, err := mermaidFor("flowchart TD\n X --> Y\n"); err != nil {
		t.Fatal(err)
	}

	mermaidCache.Lock()
	_, hotAlive := mermaidCache.entries[hot]
	_, oldAlive := mermaidCache.entries[first]
	n := len(mermaidCache.entries)
	mermaidCache.Unlock()
	if !hotAlive {
		t.Error("hot entry was evicted; LRU should keep it")
	}
	if oldAlive {
		t.Error("old entry survived when the cache was full")
	}
	if n > mermaidCacheMax {
		t.Errorf("cache grew past its cap: %d", n)
	}
}
