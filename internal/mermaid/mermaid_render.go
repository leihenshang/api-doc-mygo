package mermaid

import (
	"fmt"
	"sync"

	"api-doc-mygo/internal/i18n"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Options returns the single Markdown configuration used by document tabs and
// by the request-docs preview: both render ```mermaid with the same parser,
// cache and fallback. markdown.View only reads the options.
func Options() *markdown.Options {
	return &markdown.Options{
		Code: map[string]func(*markdown.CodeBlockView){
			"mermaid": mermaidCodeBlock,
		},
	}
}

// mermaidCodeBlock is the markdown.Options.Code hook for ```mermaid fences.
func mermaidCodeBlock(b *markdown.CodeBlockView) {
	// The fence is still being typed: showing the source avoids a diagram
	// flickering on every keystroke, as markdown.CodeBlockView.Open asks.
	if ui.Untrack(func() bool { return b.Open() }) {
		markdown.DefaultCodeBlock(b)
		return
	}
	d, err := mermaidFor(ui.Untrack(func() string { return b.Code() }))
	if err != nil {
		mermaidFallback(b, err)
		return
	}
	mermaidView(d)
}

// mermaidCache is shared by every Markdown view in the app. Parsing depends
// only on the fence's source, so one entry serves a document tab and the
// request docs alike. A generation stamp makes it an LRU instead of wiping
// every entry when one new source shows up.
var mermaidCache = struct {
	sync.Mutex
	entries map[string]mermaidEntry
	clock   uint64
}{entries: map[string]mermaidEntry{}}

type mermaidEntry struct {
	d   *mermaidDiagram
	err error
	// used is the clock tick of the last lookup; the longest-idle entry is
	// the one dropped when the cache is full.
	used uint64
}

const mermaidCacheMax = 60

func mermaidFor(src string) (*mermaidDiagram, error) {
	mermaidCache.Lock()
	defer mermaidCache.Unlock()
	mermaidCache.clock++
	if ent, ok := mermaidCache.entries[src]; ok {
		ent.used = mermaidCache.clock
		mermaidCache.entries[src] = ent
		return ent.d, ent.err
	}
	d, err := parseMermaid(src)
	if len(mermaidCache.entries) >= mermaidCacheMax {
		// Evict the least recently used entry rather than throwing away all
		// of them: while typing, the hot entries are the current drafts.
		var oldest string
		var oldestTick uint64
		first := true
		for k, e := range mermaidCache.entries {
			if first || e.used < oldestTick {
				oldest, oldestTick, first = k, e.used, false
			}
		}
		if oldest != "" {
			delete(mermaidCache.entries, oldest)
		}
	}
	mermaidCache.entries[src] = mermaidEntry{d: d, err: err, used: mermaidCache.clock}
	return d, err
}

func mermaidFallback(b *markdown.CodeBlockView, err error) {
	ui.Column().Style(style.Gap(6)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(6), style.Padding(6, 8), style.Background(style.Palette.
			Warning.Alpha(0.12)), style.Radius(4)).Children(func() {
			ui.Text(i18n.T("Mermaid 渲染失败：")+err.Error()).Style(style.FontSize(11.5), style.TextColor(style.Palette.
				Warning), style.Grow(1))
		})
		markdown.DefaultCodeBlock(b)
	})
}

// mermaidView shows a diagram at its natural size, in a horizontal scroller so
// a wide graph never widens the whole Markdown page.
func mermaidView(d *mermaidDiagram) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	label := i18n.T("Mermaid 图")
	switch d.Kind {
	case mermaidFlow:
		label = i18n.Tf("Mermaid 流程图（%d 个节点，%d 条边）", len(d.Flow.Nodes), len(d.Flow.Edges))
		l := layoutFor(d)
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Height(l.H), style.Width(style.Fill)).ScrollbarAxes(true, false).Children(func() {
			ui.Box().Style(style.Width(l.W), style.Height(l.H)).Role(ui.RoleImage).Label(label).
				Draw(func(p *ui.Painter, r ui.Rect) { drawFlow(p, r, l, t) })
		})
	case mermaidPie:
		label = i18n.Tf("Mermaid 饼图（%d 项）", len(d.Pie.Slices))
		w, h := pieSize(d.Pie)
		ui.Box().Style(style.Width(w), style.Height(h)).Role(ui.RoleImage).Label(label).
			Draw(func(p *ui.Painter, r ui.Rect) { drawPie(p, r, d.Pie, t) })
	case mermaidSequence:
		msgs := 0
		for _, ev := range d.Sequence.Events {
			if ev.Kind == seqMessage {
				msgs++
			}
		}
		label = i18n.Tf("Mermaid 时序图（%d 个参与者，%d 条消息）", len(d.Sequence.Participants), msgs)
		l := seqLayoutFor(d)
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Height(l.H), style.Width(style.Fill)).ScrollbarAxes(true, false).Children(func() {
			ui.Box().Style(style.Width(l.W), style.Height(l.H)).Role(ui.RoleImage).Label(label).
				Draw(func(p *ui.Painter, r ui.Rect) { drawSequence(p, r, l, t) })
		})
	}
}

// Layouts are pure functions of the parsed diagram, so the view may rebuild
// every frame without re-laying out the same graph: one cache entry per
// diagram keeps the last flow/sequence layout alive across redraws.
var mermaidLayouts = struct {
	sync.Mutex
	flow map[*flowchart]*flowLayout
	seq  map[*sequenceDiagram]*seqLayout
}{flow: map[*flowchart]*flowLayout{}, seq: map[*sequenceDiagram]*seqLayout{}}

const mermaidLayoutCacheMax = 32

func layoutFor(d *mermaidDiagram) *flowLayout {
	mermaidLayouts.Lock()
	if l, ok := mermaidLayouts.flow[d.Flow]; ok {
		mermaidLayouts.Unlock()
		return l
	}
	mermaidLayouts.Unlock()
	l := layoutFlowchart(d.Flow)
	mermaidLayouts.Lock()
	if len(mermaidLayouts.flow) >= mermaidLayoutCacheMax {
		mermaidLayouts.flow = map[*flowchart]*flowLayout{}
	}
	mermaidLayouts.flow[d.Flow] = l
	mermaidLayouts.Unlock()
	return l
}

func seqLayoutFor(d *mermaidDiagram) *seqLayout {
	mermaidLayouts.Lock()
	if l, ok := mermaidLayouts.seq[d.Sequence]; ok {
		mermaidLayouts.Unlock()
		return l
	}
	mermaidLayouts.Unlock()
	l := layoutSequence(d.Sequence)
	mermaidLayouts.Lock()
	if len(mermaidLayouts.seq) >= mermaidLayoutCacheMax {
		mermaidLayouts.seq = map[*sequenceDiagram]*seqLayout{}
	}
	mermaidLayouts.seq[d.Sequence] = l
	mermaidLayouts.Unlock()
	return l
}

func drawFlow(p *ui.Painter, r ui.Rect, l *flowLayout, t *ui.Theme) {
	skin := flowThemeFor(t)
	at := func(q ui.Point) ui.Point { return ui.Point{X: r.X + q.X, Y: r.Y + q.Y} }
	box := func(b ui.Rect) ui.Rect {
		return ui.Rect{X: r.X + b.X, Y: r.Y + b.Y, W: b.W, H: b.H}
	}
	// Subgraph frames go down first: edges and nodes read on top of the wash,
	// which is what makes a crossing edge legible.
	for _, frame := range l.Frames {
		fr := box(frame.Rect)
		p.Fill(fr, skin.ClusterFill, 8)
		p.Border(fr, skin.ClusterBorder, 1, 8)
		if label := frame.Group.Label; label != "" {
			p.RichText(fr.X+10, fr.Y+3, fr.W-20, ui.Span{Text: label, Style: style.Of(style.FontSize(skin.TitleFont), style.TextColor(skin.ClusterLabel))})
		}
	}
	for _, e := range l.Edges {
		pts := make([]ui.Point, len(e.Pts))
		for i, q := range e.Pts {
			pts[i] = at(q)
		}
		width := skin.LineWidth
		if e.Edge.Style == flowThick {
			width = skin.ThickWidth
		}
		lineColor := skin.Line
		dashed := e.Edge.Style == flowDashed
		if ov := e.Edge.Override; ov != nil {
			if ov.HasStroke {
				lineColor = ov.Stroke
			}
			if ov.LineWidth > 0 {
				width = ov.LineWidth
			}
			if ov.Dash {
				dashed = true
			}
		}
		path, tangent := flowEdgeStroke(e, pts)
		if dashed && e.Edge.Style != flowDashed {
			path.Dash(0, 5, 4)
		}
		p.StrokePath(path, width, lineColor)
		if e.Edge.Head != flowNone {
			tip := pts[len(pts)-1]
			// The arrow follows the curve's tangent, not the chord between the
			// last two points, so it keeps pointing into the node on a bend.
			drawArrowHead(p, tip, ui.Point{X: tip.X - tangent.X*10, Y: tip.Y - tangent.Y*10}, e.Edge.Head, lineColor)
		}
	}
	for _, n := range l.NodeList {
		drawFlowNode(p, box(n.Rect), n.Node, t, skin)
	}
	for _, e := range l.Edges {
		if e.LabelW == 0 {
			continue
		}
		x, y := r.X+e.Label.X, r.Y+e.Label.Y
		chip := ui.Rect{X: x - e.LabelW/2 - 2, Y: y - e.LabelH/2 - 1, W: e.LabelW + 4, H: e.LabelH + 2}
		p.Fill(chip, skin.EdgeLabelBg, 3)
		p.Text(p.ShapeText(e.Edge.Label, style.FontSize(skin.EdgeFont), 0), chip.X+2, chip.Y+1, skin.EdgeLabel)
	}
}

func drawFlowNode(p *ui.Painter, r ui.Rect, n *flowNode, t *ui.Theme, skin flowTheme) {
	fill, border, textColor := skin.NodeFill, skin.NodeBorder, skin.NodeText
	if st := n.Style; st != nil {
		if st.HasFill {
			fill = st.Fill
		}
		if st.HasStroke {
			border = st.Stroke
		}
		if st.HasText {
			textColor = st.Text
		}
	}
	switch n.Shape {
	case flowDiamond:
		path := ui.Path{}
		path.MoveTo(r.X+r.W/2, r.Y)
		path.LineTo(r.X+r.W, r.Y+r.H/2)
		path.LineTo(r.X+r.W/2, r.Y+r.H)
		path.LineTo(r.X, r.Y+r.H/2)
		path.Close()
		p.FillPath(&path, fill)
		p.StrokePath(&path, 1, border)
	case flowCircle:
		path := ellipsePath(r.X+r.W/2, r.Y+r.H/2, r.W/2, r.H/2)
		p.FillPath(path, fill)
		p.StrokePath(path, 1, border)
	default:
		radius := skin.RectRadius
		if n.Shape == flowRounded {
			radius = skin.RoundedRadius
			if r.H/2 < radius {
				radius = r.H / 2
			}
		}
		p.Fill(r, fill, radius)
		p.Border(r, border, 1, radius)
	}
	text := n.Label
	if text == "" {
		text = n.ID
	}
	inner := r
	inner.X += 8
	inner.W -= 16
	if n.Shape == flowDiamond {
		inner.X += 8
		inner.W -= 16
	}
	drawCenteredText(p, inner, text, skin.Font, textColor)
}

func drawSequence(p *ui.Painter, r ui.Rect, l *seqLayout, t *ui.Theme) {
	atX := func(x float32) float32 { return r.X + x }
	atY := func(y float32) float32 { return r.Y + y }
	left := l.Columns[0].X - 10
	last := l.Columns[len(l.Columns)-1]
	right := last.X + last.W + 10

	// Blocks first: fills sit under lifelines and messages.
	for _, f := range l.Frames {
		inset := float32(f.Depth) * 8
		fr := ui.Rect{X: atX(left + inset), Y: atY(f.Top), W: right - left - inset*2, H: f.Bottom - f.Top}
		p.Fill(fr, t.Warning.Alpha(0.035), 4)
		p.Border(fr, t.Warning.Alpha(0.35), 1, 4)
	}
	for _, c := range l.Columns {
		path := ui.Path{}
		path.MoveTo(atX(c.Center), atY(l.LifeTop))
		path.LineTo(atX(c.Center), atY(l.LifeBot))
		path.Dash(0, 4, 4)
		p.StrokePath(&path, 1, t.Border)
		h := c.Header
		hr := ui.Rect{X: atX(h.X), Y: atY(h.Y), W: h.W, H: h.H}
		if c.P.Actor {
			drawActorHeader(p, hr, c.P.Label, t)
			continue
		}
		p.Fill(hr, t.SurfaceHover, 5)
		p.Border(hr, t.Border, 1, 5)
		drawCenteredText(p, hr, c.P.Label, 12.5, t.Text)
	}
	for _, ev := range l.Events {
		switch ev.Ev.Kind {
		case seqMessage:
			drawSeqMessage(p, ev, atX, atY, t)
		case seqNote:
			nr := ui.Rect{X: atX(ev.Note.X), Y: atY(ev.Note.Y), W: ev.Note.W, H: ev.Note.H}
			p.Fill(nr, t.Warning.Alpha(0.10), 4)
			p.Border(nr, t.Warning.Alpha(0.45), 1, 4)
			p.RichText(nr.X+8, nr.Y+7, nr.W-16, ui.Span{Text: ev.Ev.Text, Style: style.Of(style.FontSize(seqNoteFont), style.TextColor(t.Text))})
		}
	}
	// Frame tabs and else dividers sit above the messages.
	for _, f := range l.Frames {
		inset := float32(f.Depth) * 8
		fr := ui.Rect{X: atX(left + inset), Y: atY(f.Top), W: right - left - inset*2, H: f.Bottom - f.Top}
		label := f.Kind
		if f.Label != "" {
			label += " " + f.Label
		}
		tl := p.ShapeText(label, style.FontSize(10.5), 0)
		tab := ui.Rect{X: fr.X + 8, Y: fr.Y, W: tl.Width + 14, H: tl.Height + 6}
		p.Fill(tab, t.Warning.Alpha(0.20), 3)
		p.Text(tl, tab.X+7, tab.Y+3, t.Warning)
		for _, d := range f.Else {
			y := atY(d.Y)
			path := ui.Path{}
			path.MoveTo(fr.X, y)
			path.LineTo(fr.X+fr.W, y)
			path.Dash(0, 4, 4)
			p.StrokePath(&path, 1, t.Warning.Alpha(0.5))
			if d.Label != "" {
				label := "else " + d.Label
				dl := p.ShapeText(label, style.FontSize(10), 0)
				p.Fill(ui.Rect{X: fr.X + 8, Y: y - 7, W: dl.Width + 12, H: 14}, t.Background, 2)
				p.Text(dl, fr.X+10, y-7, t.TextMuted)
			}
		}
	}
}

func drawSeqMessage(p *ui.Painter, ev seqEventLayout, atX, atY func(float32) float32, t *ui.Theme) {
	x1, x2, y := atX(ev.X1), atX(ev.X2), atY(ev.Y)
	label := ev.Ev.Text
	if ev.Number > 0 {
		label = fmt.Sprintf("%d. %s", ev.Number, label)
	}
	if ev.X1 == ev.X2 {
		pts := []ui.Point{
			{X: x1, Y: y},
			{X: x1 + 40, Y: y},
			{X: x1 + 40, Y: y + 14},
			{X: x1 + 2, Y: y + 14},
		}
		strokePolyline(p, pts, ev.Ev.Dashed, 1.2, t.TextMuted)
		drawArrowHead(p, pts[len(pts)-1], pts[len(pts)-2], ev.Ev.Head, t.TextMuted)
		tl := p.ShapeText(label, style.FontSize(seqMsgFont), seqLabelWrap)
		p.Text(tl, x1+8, y-tl.Height-2, t.Text)
		return
	}
	start, end := ui.Point{X: x1, Y: y}, ui.Point{X: x2, Y: y}
	strokePolyline(p, []ui.Point{start, end}, ev.Ev.Dashed, 1.2, t.TextMuted)
	drawArrowHead(p, end, start, ev.Ev.Head, t.TextMuted)
	if label != "" {
		tl := p.ShapeText(label, style.FontSize(seqMsgFont), seqLabelWrap)
		p.Text(tl, (x1+x2)/2-tl.Width/2, y-tl.Height-2, t.Text)
	}
}

// drawActorHeader draws a sequence `actor` as the stick figure Mermaid uses:
// a head circle and a short body, with its label below, so it reads apart
// from a `participant` box.
func drawActorHeader(p *ui.Painter, hr ui.Rect, label string, t *ui.Theme) {
	cx := hr.X + hr.W/2
	top := hr.Y + 1
	head := float32(6)
	// Head
	p.StrokePath(ellipsePath(cx, top+head, head, head), 1.4, t.Text)
	// Body, arms, legs
	path := ui.Path{}
	path.MoveTo(cx, top+head*2)
	path.LineTo(cx, top+head*2+11)
	path.MoveTo(cx-7, top+head*2+5)
	path.LineTo(cx+7, top+head*2+5)
	path.MoveTo(cx, top+head*2+11)
	path.LineTo(cx-5, top+head*2+18)
	path.MoveTo(cx, top+head*2+11)
	path.LineTo(cx+5, top+head*2+18)
	p.StrokePath(&path, 1.4, t.Text)
	tl := p.ShapeText(label, style.FontSize(11.5), hr.W)
	p.Text(tl, cx-tl.Width/2, top+head*2+21, t.Text)
}

func drawCenteredText(p *ui.Painter, r ui.Rect, text string, size float32, color style.Color) {
	if text == "" {
		return
	}
	tl := p.ShapeText(text, style.FontSize(size), r.W)
	p.Text(tl, r.X+(r.W-tl.Width)/2, r.Y+(r.H-tl.Height)/2, color)
}

func strokePolyline(p *ui.Painter, pts []ui.Point, dashed bool, width float32, color style.Color) {
	if len(pts) < 2 {
		return
	}
	path := ui.Path{}
	path.MoveTo(pts[0].X, pts[0].Y)
	for _, q := range pts[1:] {
		path.LineTo(q.X, q.Y)
	}
	if dashed {
		path.Dash(0, 5, 4)
	}
	p.StrokePath(&path, width, color)
}

// flowEdgeStroke builds the path of a flowchart edge and the unit direction
// the line points at its tip. Edges are straight polylines: a run goes
// straight from point to point and turns a corner only where the route says
// so, which is the orthogonal "elbow" look a technical flowchart expects — no
// basis curves.
//
// A Smooth edge (a fan-out sibling) instead leaves straight out of its node,
// rounds each bend with a cubic that starts and ends tangent to the runs, and
// arrives straight into its target: the "straight first, curve after" shape.
// Its verticals leave and enter at an angle, so a sibling's horizontal run
// meets it at a clean X instead of riding along it.
//
// The tangent follows the last segment, so an arrow into a node keeps
// pointing the way the line arrives.
func flowEdgeStroke(e flowEdgePath, pts []ui.Point) (path *ui.Path, tangent ui.Point) {
	if len(pts) < 2 {
		return &ui.Path{}, ui.Point{X: 1}
	}
	path = &ui.Path{}
	if e.Smooth && len(pts) >= 2 {
		smoothEdgePath(e, pts, path)
		tangent = normalized(sub(pts[len(pts)-1], pts[len(pts)-2]))
		if e.Edge.Style == flowDashed {
			path.Dash(0, 5, 4)
		}
		return path, tangent
	}
	path.MoveTo(pts[0].X, pts[0].Y)
	for _, q := range pts[1:] {
		path.LineTo(q.X, q.Y)
	}
	tangent = normalized(sub(pts[len(pts)-1], pts[len(pts)-2]))
	if tangent.X == 0 && tangent.Y == 0 {
		tangent = ui.Point{X: 1}
	}
	if e.Edge.Style == flowDashed {
		path.Dash(0, 5, 4)
	}
	return path, tangent
}

// smoothEdgePath draws the polyline as straight runs joined by rounded
// corners: at every bend it walks straight for r, curves to the point r past
// the bend, and continues straight. r is a fraction of the shorter adjoining
// run, so a short leg still keeps some straight part at its node.
func smoothEdgePath(e flowEdgePath, pts []ui.Point, path *ui.Path) {
	const maxR = float32(16)
	radius := func(i int) float32 {
		a := dist(pts[i-1], pts[i])
		b := dist(pts[i], pts[i+1])
		r := minFloat(minFloat(a, b)/3, maxR)
		if r < 2 {
			r = 2
		}
		return r
	}
	path.MoveTo(pts[0].X, pts[0].Y)
	for i := 1; i+1 < len(pts); i++ {
		r := radius(i)
		// The point where the straight run ends and the corner starts.
		in := normalized(sub(pts[i], pts[i-1]))
		cornerIn := sub(pts[i], scaled(in, r))
		// The point where the corner ends and the next straight run begins.
		out := normalized(sub(pts[i+1], pts[i]))
		cornerOut := add(pts[i], scaled(out, r))
		path.LineTo(cornerIn.X, cornerIn.Y)
		// A quadratic with the bend as control passes through both corner
		// points tangent to the runs.
		path.QuadTo(pts[i].X, pts[i].Y, cornerOut.X, cornerOut.Y)
	}
	last := pts[len(pts)-1]
	path.LineTo(last.X, last.Y)
}

func add(a, b ui.Point) ui.Point { return ui.Point{X: a.X + b.X, Y: a.Y + b.Y} }
func sub(a, b ui.Point) ui.Point { return ui.Point{X: a.X - b.X, Y: a.Y - b.Y} }
func scaled(a ui.Point, s float32) ui.Point {
	return ui.Point{X: a.X * s, Y: a.Y * s}
}
func normalized(a ui.Point) ui.Point {
	d := sqrt32(a.X*a.X + a.Y*a.Y)
	if d <= 0 {
		return ui.Point{X: 1}
	}
	return ui.Point{X: a.X / d, Y: a.Y / d}
}

func drawArrowHead(p *ui.Painter, tip, from ui.Point, head flowHead, color style.Color) {
	if head == flowNone {
		return
	}
	dx, dy := tip.X-from.X, tip.Y-from.Y
	d := sqrt32(dx*dx + dy*dy)
	if d == 0 {
		return
	}
	ux, uy := dx/d, dy/d
	switch head {
	case flowCross:
		ax, ay := -uy, ux
		path := ui.Path{}
		path.MoveTo(tip.X-ax*4.8, tip.Y-ay*4.8)
		path.LineTo(tip.X+ax*4.8, tip.Y+ay*4.8)
		path.MoveTo(tip.X+ax*4.8, tip.Y-ay*4.8)
		path.LineTo(tip.X-ax*4.8, tip.Y+ay*4.8)
		p.StrokePath(&path, 1.4, color)
	case flowCircleHead:
		path := ellipsePath(tip.X-ux*4.8, tip.Y-uy*4.8, 4.8, 4.8)
		p.StrokePath(path, 1.4, color)
	case flowOpen:
		back := ui.Point{X: tip.X - ux*9.6, Y: tip.Y - uy*9.6}
		path := ui.Path{}
		path.MoveTo(back.X-uy*4.8, back.Y+ux*4.8)
		path.LineTo(tip.X, tip.Y)
		path.LineTo(back.X+uy*4.8, back.Y-ux*4.8)
		p.StrokePath(&path, 1.4, color)
	default:
		base := ui.Point{X: tip.X - ux*10.8, Y: tip.Y - uy*10.8}
		path := ui.Path{}
		path.MoveTo(tip.X, tip.Y)
		path.LineTo(base.X-uy*5.4, base.Y+ux*5.4)
		path.LineTo(base.X+uy*5.4, base.Y-ux*5.4)
		path.Close()
		p.FillPath(&path, color)
	}
}

func ellipsePath(cx, cy, rx, ry float32) *ui.Path {
	const k = 0.5522848
	path := &ui.Path{}
	path.MoveTo(cx+rx, cy)
	path.CubeTo(cx+rx, cy+ry*k, cx+rx*k, cy+ry, cx, cy+ry)
	path.CubeTo(cx-rx*k, cy+ry, cx-rx, cy+ry*k, cx-rx, cy)
	path.CubeTo(cx-rx, cy-ry*k, cx-rx*k, cy-ry, cx, cy-ry)
	path.CubeTo(cx+rx*k, cy-ry, cx+rx, cy-ry*k, cx+rx, cy)
	path.Close()
	return path
}
