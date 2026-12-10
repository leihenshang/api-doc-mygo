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
		p.Stroke(fr, skin.ClusterBorder, 8, 1)
		if label := frame.Group.Label; label != "" {
			p.RichText(fr.X+10, fr.Y+3, fr.W-20, ui.Span{Text: label, Size: skin.TitleFont, Color: skin.ClusterLabel})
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
		path, tangent := flowEdgeStroke(e, pts)
		p.StrokePath(path, width, skin.Line)
		if e.Edge.Head != flowNone {
			tip := pts[len(pts)-1]
			// The arrow follows the curve's tangent, not the chord between the
			// last two points, so it keeps pointing into the node on a bend.
			drawArrowHead(p, tip, ui.Point{X: tip.X - tangent.X*10, Y: tip.Y - tangent.Y*10}, e.Edge.Head, skin.Line)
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
		p.Text(chip.X+2, chip.Y+1, e.Edge.Label, skin.EdgeFont, skin.EdgeLabel)
	}
}

func drawFlowNode(p *ui.Painter, r ui.Rect, n *flowNode, t *ui.Theme, skin flowTheme) {
	switch n.Shape {
	case flowDiamond:
		path := ui.Path{}
		path.MoveTo(r.X+r.W/2, r.Y)
		path.LineTo(r.X+r.W, r.Y+r.H/2)
		path.LineTo(r.X+r.W/2, r.Y+r.H)
		path.LineTo(r.X, r.Y+r.H/2)
		path.Close()
		p.FillPath(&path, skin.NodeFill)
		p.StrokePath(&path, 1, skin.NodeBorder)
	case flowCircle:
		path := ellipsePath(r.X+r.W/2, r.Y+r.H/2, r.W/2, r.H/2)
		p.FillPath(path, skin.NodeFill)
		p.StrokePath(path, 1, skin.NodeBorder)
	default:
		radius := skin.RectRadius
		if n.Shape == flowRounded {
			radius = skin.RoundedRadius
			if r.H/2 < radius {
				radius = r.H / 2
			}
		}
		p.Fill(r, skin.NodeFill, radius)
		p.Stroke(r, skin.NodeBorder, radius, 1)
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
	drawCenteredText(p, inner, text, skin.Font, skin.NodeText)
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
