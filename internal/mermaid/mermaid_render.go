package mermaid

import (
	"fmt"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Options returns the single Markdown configuration used by document tabs and
// by the request-docs preview: both render ```mermaid with the same parser,
// cache and fallback. markdown.View only reads the options.
func Options() *markdown.Options {
	return &markdown.Options{
		Code: map[string]func(*ui.Context, *markdown.CodeBlockView){
			"mermaid": mermaidCodeBlock,
		},
	}
}

// mermaidCodeBlock is the markdown.Options.Code hook for ```mermaid fences.
func mermaidCodeBlock(c *ui.Context, b *markdown.CodeBlockView) {
	// The fence is still being typed: showing the source avoids a diagram
	// flickering on every keystroke, as markdown.CodeBlockView.Open asks.
	if b.Open {
		markdown.DefaultCodeBlock(c, b)
		return
	}
	d, err := mermaidFor(b.Code())
	if err != nil {
		mermaidFallback(c, b, err)
		return
	}
	mermaidView(c, d)
}

// mermaidCache is shared by every Markdown view in the app. Parsing depends
// only on the fence's source, so one entry serves a document tab and the
// request docs alike.
var mermaidCache = struct {
	sync.Mutex
	entries map[string]mermaidEntry
}{entries: map[string]mermaidEntry{}}

type mermaidEntry struct {
	d   *mermaidDiagram
	err error
}

func mermaidFor(src string) (*mermaidDiagram, error) {
	mermaidCache.Lock()
	defer mermaidCache.Unlock()
	if ent, ok := mermaidCache.entries[src]; ok {
		return ent.d, ent.err
	}
	d, err := parseMermaid(src)
	// Keep the cache bounded: the source grows while typing, and old drafts
	// are never needed again.
	if len(mermaidCache.entries) > 60 {
		mermaidCache.entries = map[string]mermaidEntry{}
	}
	mermaidCache.entries[src] = mermaidEntry{d: d, err: err}
	return d, err
}

func mermaidFallback(c *ui.Context, b *markdown.CodeBlockView, err error) {
	t := c.Theme()
	ui.Column(c).Gap(6).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(6, 8).
			Background(t.Warning.Alpha(0.12)).Radius(4).Children(func() {
			ui.Text(c, "Mermaid 渲染失败："+err.Error()).FontSize(11.5).
				TextColor(t.Warning).Grow(1)
		})
		markdown.DefaultCodeBlock(c, b)
	})
}

// mermaidView shows a diagram at its natural size, in a horizontal scroller so
// a wide graph never widens the whole Markdown page.
func mermaidView(c *ui.Context, d *mermaidDiagram) {
	t := c.Theme()
	label := "Mermaid 图"
	switch d.Kind {
	case mermaidFlow:
		label = fmt.Sprintf("Mermaid 流程图（%d 个节点，%d 条边）", len(d.Flow.Nodes), len(d.Flow.Edges))
		l := layoutFlowchart(c, d.Flow)
		ui.ScrollHorizontal(c).Height(l.H).FillWidth().ScrollbarAxes(true, false).Children(func() {
			ui.Box(c).Width(l.W).Height(l.H).Role(ui.RoleImage).Label(label).
				Draw(func(p *ui.Painter, r ui.Rect) { drawFlow(p, r, l, t) })
		})
	case mermaidPie:
		label = fmt.Sprintf("Mermaid 饼图（%d 项）", len(d.Pie.Slices))
		ui.Box(c).Width(430).Height(230).Role(ui.RoleImage).Label(label).
			Draw(func(p *ui.Painter, r ui.Rect) { drawPie(p, r, d.Pie, t) })
	case mermaidSequence:
		msgs := 0
		for _, ev := range d.Sequence.Events {
			if ev.Kind == seqMessage {
				msgs++
			}
		}
		label = fmt.Sprintf("Mermaid 时序图（%d 个参与者，%d 条消息）", len(d.Sequence.Participants), msgs)
		l := layoutSequence(c, d.Sequence)
		ui.ScrollHorizontal(c).Height(l.H).FillWidth().ScrollbarAxes(true, false).Children(func() {
			ui.Box(c).Width(l.W).Height(l.H).Role(ui.RoleImage).Label(label).
				Draw(func(p *ui.Painter, r ui.Rect) { drawSequence(p, r, l, t) })
		})
	}
}

func drawFlow(p *ui.Painter, r ui.Rect, l *flowLayout, t *ui.Theme) {
	at := func(q ui.Point) ui.Point { return ui.Point{X: r.X + q.X, Y: r.Y + q.Y} }
	box := func(b ui.Rect) ui.Rect {
		return ui.Rect{X: r.X + b.X, Y: r.Y + b.Y, W: b.W, H: b.H}
	}
	// Subgraph frames go down first: edges and nodes read on top of the wash,
	// which is what makes a crossing edge legible.
	for _, frame := range l.Frames {
		fr := box(frame.Rect)
		p.Fill(fr, t.Accent.Alpha(0.05), 8)
		p.Stroke(fr, t.Border, 8, 1)
		if label := frame.Group.Label; label != "" {
			p.RichText(fr.X+10, fr.Y+3, fr.W-20, ui.Span{Text: label, Size: 11, Color: t.TextMuted})
		}
	}
	for _, e := range l.Edges {
		pts := make([]ui.Point, len(e.Pts))
		for i, q := range e.Pts {
			pts[i] = at(q)
		}
		width := float32(1.2)
		if e.Edge.Style == flowThick {
			width = 2.2
		}
		path, tangent := flowEdgeStroke(e, pts)
		p.StrokePath(path, width, t.TextMuted)
		if e.Edge.Head != flowNone {
			tip := pts[len(pts)-1]
			// The arrow follows the curve's tangent, not the chord between the
			// last two points, so it keeps pointing into the node on a bend.
			drawArrowHead(p, tip, ui.Point{X: tip.X - tangent.X*10, Y: tip.Y - tangent.Y*10}, e.Edge.Head, t.TextMuted)
		}
	}
	for _, n := range l.NodeList {
		drawFlowNode(p, box(n.Rect), n.Node, t)
	}
	for _, e := range l.Edges {
		if e.LabelW == 0 {
			continue
		}
		x, y := r.X+e.Label.X, r.Y+e.Label.Y
		chip := ui.Rect{X: x - e.LabelW/2 - 4, Y: y - e.LabelH/2 - 2, W: e.LabelW + 8, H: e.LabelH + 4}
		p.Fill(chip, t.Background, 3)
		p.Text(chip.X+4, chip.Y+2, e.Edge.Label, 11.5, t.TextMuted)
	}
}

func drawFlowNode(p *ui.Painter, r ui.Rect, n *flowNode, t *ui.Theme) {
	switch n.Shape {
	case flowDiamond:
		path := ui.Path{}
		path.MoveTo(r.X+r.W/2, r.Y)
		path.LineTo(r.X+r.W, r.Y+r.H/2)
		path.LineTo(r.X+r.W/2, r.Y+r.H)
		path.LineTo(r.X, r.Y+r.H/2)
		path.Close()
		p.FillPath(&path, t.Surface)
		p.StrokePath(&path, 1, t.Border)
	case flowCircle:
		path := ellipsePath(r.X+r.W/2, r.Y+r.H/2, r.W/2, r.H/2)
		p.FillPath(path, t.Surface)
		p.StrokePath(path, 1, t.Border)
	default:
		radius := float32(6)
		if n.Shape == flowRounded {
			radius = 12
			if r.H/2 < radius {
				radius = r.H / 2
			}
		}
		p.Fill(r, t.Surface, radius)
		p.Stroke(r, t.Border, radius, 1)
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
	drawCenteredText(p, inner, text, flowFont, t.Text)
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
		p.Stroke(fr, t.Warning.Alpha(0.35), 4, 1)
	}
	for _, c := range l.Columns {
		path := ui.Path{}
		path.MoveTo(atX(c.Center), atY(l.LifeTop))
		path.LineTo(atX(c.Center), atY(l.LifeBot))
		path.Dash(0, 4, 4)
		p.StrokePath(&path, 1, t.Border)
		h := c.Header
		hr := ui.Rect{X: atX(h.X), Y: atY(h.Y), W: h.W, H: h.H}
		p.Fill(hr, t.SurfaceHover, 5)
		p.Stroke(hr, t.Border, 5, 1)
		drawCenteredText(p, hr, c.P.Label, 12.5, t.Text)
	}
	for _, ev := range l.Events {
		switch ev.Ev.Kind {
		case seqMessage:
			drawSeqMessage(p, ev, atX, atY, t)
		case seqNote:
			nr := ui.Rect{X: atX(ev.Note.X), Y: atY(ev.Note.Y), W: ev.Note.W, H: ev.Note.H}
			p.Fill(nr, t.Warning.Alpha(0.10), 4)
			p.Stroke(nr, t.Warning.Alpha(0.45), 4, 1)
			p.RichText(nr.X+8, nr.Y+7, nr.W-16, ui.Span{Text: ev.Ev.Text, Size: seqNoteFont, Color: t.Text})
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
		w, h := p.MeasureText(0, ui.Span{Text: label, Size: 10.5})
		tab := ui.Rect{X: fr.X + 8, Y: fr.Y, W: w + 14, H: h + 6}
		p.Fill(tab, t.Warning.Alpha(0.20), 3)
		p.Text(tab.X+7, tab.Y+3, label, 10.5, t.Warning)
		for _, d := range f.Else {
			y := atY(d.Y)
			path := ui.Path{}
			path.MoveTo(fr.X, y)
			path.LineTo(fr.X+fr.W, y)
			path.Dash(0, 4, 4)
			p.StrokePath(&path, 1, t.Warning.Alpha(0.5))
			if d.Label != "" {
				label := "else " + d.Label
				w, _ := p.MeasureText(0, ui.Span{Text: label, Size: 10})
				p.Fill(ui.Rect{X: fr.X + 8, Y: y - 7, W: w + 12, H: 14}, t.Background, 2)
				p.Text(fr.X+10, y-7, label, 10, t.TextMuted)
			}
		}
	}
}

func drawSeqMessage(p *ui.Painter, ev seqEventLayout, atX, atY func(float32) float32, t *ui.Theme) {
	x1, x2, y := atX(ev.X1), atX(ev.X2), atY(ev.Y)
	if ev.X1 == ev.X2 {
		pts := []ui.Point{
			{X: x1, Y: y},
			{X: x1 + 40, Y: y},
			{X: x1 + 40, Y: y + 14},
			{X: x1 + 2, Y: y + 14},
		}
		strokePolyline(p, pts, ev.Ev.Dashed, 1.2, t.TextMuted)
		drawArrowHead(p, pts[len(pts)-1], pts[len(pts)-2], ev.Ev.Head, t.TextMuted)
		p.Text(x1+8, y-16, ev.Ev.Text, 11.5, t.Text)
		return
	}
	start, end := ui.Point{X: x1, Y: y}, ui.Point{X: x2, Y: y}
	strokePolyline(p, []ui.Point{start, end}, ev.Ev.Dashed, 1.2, t.TextMuted)
	drawArrowHead(p, end, start, ev.Ev.Head, t.TextMuted)
	if ev.Ev.Text != "" {
		w, _ := p.MeasureText(0, ui.Span{Text: ev.Ev.Text, Size: 11.5})
		p.Text((x1+x2)/2-w/2, y-17, ev.Ev.Text, 11.5, t.Text)
	}
}

func drawCenteredText(p *ui.Painter, r ui.Rect, text string, size float32, color ui.Color) {
	if text == "" {
		return
	}
	span := ui.Span{Text: text, Size: size, Color: color}
	w, h := p.MeasureText(r.W, span)
	p.RichText(r.X+(r.W-w)/2, r.Y+(r.H-h)/2, r.W, span)
}

func strokePolyline(p *ui.Painter, pts []ui.Point, dashed bool, width float32, color ui.Color) {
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
// the curve points at its tip. Mermaid's own basis curve bends every straight
// run: a fork's first segment leaves the source on the side facing the target
// and arcs toward the fork point, instead of cutting the corner diagonally.
//
// It has three shapes, chosen by how many points the route has:
//
//   - two points (straight between nodes): one cubic, with the controls on
//     the port sides, so a fork's edge leaves its node outward and enters the
//     target straight;
//   - three points (same-rank neighbour, one bend): two cubic segments, each
//     control at the bend, so the corner is a smooth round instead of an
//     angle;
//   - four or more (backward and group routes): cubic segments that round
//     every corner, but the ends follow the polyline so the channel and the
//     face-centre detours keep their exact geometry.
func flowEdgeStroke(e flowEdgePath, pts []ui.Point) (path *ui.Path, tangent ui.Point) {
	if len(pts) < 2 {
		return &ui.Path{}, ui.Point{X: 1}
	}
	path = &ui.Path{}
	path.MoveTo(pts[0].X, pts[0].Y)
	if len(pts) == 2 {
		tangent = cubicChord(pts[0], pts[1], e.Out, e.In, path)
		return path, tangent
	}
	if len(pts) == 3 {
		cubicChord(pts[0], pts[1], ui.Point{}, ui.Point{}, path)
		tangent = cubicChord(pts[1], pts[2], ui.Point{}, ui.Point{}, path)
		if e.Edge.Style == flowDashed {
			path.Dash(0, 5, 4)
		}
		return path, tangent
	}
	for i := 1; i < len(pts)-1; i++ {
		cubicChord(pts[i], pts[i+1], ui.Point{}, ui.Point{}, path)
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

// cubicChord appends a cubic Bézier from a to b. out is the side the curve
// leaves a on, in the side it enters b on; when either is zero the control
// sits on the chord, which keeps a multi-point polyline's corner rounding from
// moving the route. The controls sit a third of the run out, which is the
// standard single-arc curve; the returned tangent is the unit direction at b.
func cubicChord(a, b, out, in ui.Point, path *ui.Path) ui.Point {
	d := sub(b, a)
	dist := sqrt32(d.X*d.X + d.Y*d.Y)
	third := dist / 3
	if third <= 0 {
		return normalized(d)
	}
	c1 := a
	if out.X != 0 || out.Y != 0 {
		c1 = add(a, scaled(normalized(out), third))
	} else {
		c1 = add(a, scaled(normalized(d), third))
	}
	c2 := b
	if in.X != 0 || in.Y != 0 {
		c2 = add(b, scaled(normalized(in), third))
	} else {
		c2 = add(b, scaled(normalized(d), -third))
	}
	path.CubeTo(c1.X, c1.Y, c2.X, c2.Y, b.X, b.Y)
	// The tangent at b is the chord's direction… unless the curve enters b on
	// a side: then it arrives facing the node's middle, which is the opposite
	// of the side's outward normal. The arrow head follows it, so a bend keeps
	// pointing into the node.
	if in.X != 0 || in.Y != 0 {
		return scaled(normalized(in), -1)
	}
	return normalized(d)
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

func drawArrowHead(p *ui.Painter, tip, from ui.Point, head flowHead, color ui.Color) {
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
		path.MoveTo(tip.X-ax*4, tip.Y-ay*4)
		path.LineTo(tip.X+ax*4, tip.Y+ay*4)
		path.MoveTo(tip.X+ax*4, tip.Y-ay*4)
		path.LineTo(tip.X-ax*4, tip.Y+ay*4)
		p.StrokePath(&path, 1.4, color)
	case flowCircleHead:
		path := ellipsePath(tip.X-ux*4, tip.Y-uy*4, 4, 4)
		p.StrokePath(path, 1.4, color)
	case flowOpen:
		back := ui.Point{X: tip.X - ux*8, Y: tip.Y - uy*8}
		path := ui.Path{}
		path.MoveTo(back.X-uy*4, back.Y+ux*4)
		path.LineTo(tip.X, tip.Y)
		path.LineTo(back.X+uy*4, back.Y-ux*4)
		p.StrokePath(&path, 1.4, color)
	default:
		base := ui.Point{X: tip.X - ux*9, Y: tip.Y - uy*9}
		path := ui.Path{}
		path.MoveTo(tip.X, tip.Y)
		path.LineTo(base.X-uy*4.5, base.Y+ux*4.5)
		path.LineTo(base.X+uy*4.5, base.Y-ux*4.5)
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
