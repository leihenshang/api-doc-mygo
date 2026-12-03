package mermaid

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	flowPad     float32 = 18
	flowGapX    float32 = 54
	flowGapY    float32 = 46
	flowFont    float32 = 12.5
	flowLineGap float32 = 4
)

// measureLines measures a label that may contain newlines, as <br/> becomes.
func measureLines(c *ui.Context, s string, size float32) (w, h float32) {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lw, lh := c.MeasureText(0, ui.Span{Text: line, Size: size})
		if lw > w {
			w = lw
		}
		if lh <= 0 {
			lh = size * 1.3
		}
		h += lh
		if i < len(lines)-1 {
			h += flowLineGap
		}
	}
	return w, h
}

func flowNodeSize(c *ui.Context, n *flowNode) (w, h float32) {
	tw, th := measureLines(c, n.Label, flowFont)
	w, h = tw+24, th+16
	if w < 52 {
		w = 52
	}
	if h < 30 {
		h = 30
	}
	switch n.Shape {
	case flowDiamond:
		w += 30
		h += 14
	case flowCircle:
		d := w
		if h > d {
			d = h
		}
		d += 10
		w, h = d, d
	}
	return w, h
}

type flowNodeBox struct {
	Node *flowNode
	Rect ui.Rect
}

type flowEdgePath struct {
	Edge  *flowEdge
	Pts   []ui.Point
	Label ui.Point
	// LabelW/H are zero without a label.
	LabelW, LabelH float32
}

type flowLayout struct {
	W, H     float32
	Nodes    map[string]ui.Rect
	NodeList []flowNodeBox
	Edges    []flowEdgePath
}

// layoutFlowchart places nodes on layers along the flow direction (longest
// path to a sink, so sources sit first) and routes edges as orthogonal
// polylines. It intentionally avoids a full Sugiyama implementation: one
// forward and one backward median sweep remove the worst crossings.
func layoutFlowchart(c *ui.Context, f *flowchart) *flowLayout {
	out := map[string][]*flowEdge{}
	indeg := map[string]int{}
	for _, n := range f.Nodes {
		indeg[n.ID] = 0
	}
	for _, e := range f.Edges {
		out[e.From] = append(out[e.From], e)
		if e.From != e.To {
			indeg[e.To]++
		}
	}
	// Longest path from the sources, as a layered flow chart expects: a sink
	// on a short branch stays on its branch's layer instead of dropping to
	// the bottom of the whole graph.
	rank := map[string]int{}
	var queue []string
	for _, n := range f.Nodes {
		if indeg[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	done := map[string]bool{}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		done[id] = true
		for _, e := range out[id] {
			if e.To == id {
				continue
			}
			if rank[e.To] < rank[id]+1 {
				rank[e.To] = rank[id] + 1
			}
			indeg[e.To]--
			if indeg[e.To] == 0 {
				queue = append(queue, e.To)
			}
		}
	}
	// Cycles have no sources. Place their nodes after what is already laid
	// out, one after another, so the diagram still terminates and is readable.
	next := 0
	for _, n := range f.Nodes {
		if r := rank[n.ID]; r >= next {
			next = r + 1
		}
	}
	for _, n := range f.Nodes {
		if !done[n.ID] {
			rank[n.ID] = next
			next++
		}
	}

	var layers [][]*flowNode
	for _, n := range f.Nodes {
		r := rank[n.ID]
		for len(layers) <= r {
			layers = append(layers, nil)
		}
		layers[r] = append(layers[r], n)
	}
	orderIn := func(layer []*flowNode) map[string]int {
		m := map[string]int{}
		for i, n := range layer {
			m[n.ID] = i
		}
		return m
	}
	// Forward sweep: order each layer by the median of its predecessors.
	for r := 1; r < len(layers); r++ {
		prev := orderIn(layers[r-1])
		cur := orderIn(layers[r])
		sort.SliceStable(layers[r], func(i, j int) bool {
			a, b := layers[r][i], layers[r][j]
			sa, oka := medianPrev(f, a.ID, prev)
			sb, okb := medianPrev(f, b.ID, prev)
			if oka != okb {
				return oka
			}
			if oka && sa != sb {
				return sa < sb
			}
			return cur[a.ID] < cur[b.ID]
		})
	}
	// Backward sweep: then by successors, from the bottom up.
	for r := len(layers) - 2; r >= 0; r-- {
		next := orderIn(layers[r+1])
		cur := orderIn(layers[r])
		sort.SliceStable(layers[r], func(i, j int) bool {
			a, b := layers[r][i], layers[r][j]
			sa, oka := medianNext(f, a.ID, next)
			sb, okb := medianNext(f, b.ID, next)
			if oka != okb {
				return oka
			}
			if oka && sa != sb {
				return sa < sb
			}
			return cur[a.ID] < cur[b.ID]
		})
	}

	sizes := map[string]ui.Point{}
	layerW := make([]float32, len(layers))
	layerH := make([]float32, len(layers))
	for r, layer := range layers {
		for _, n := range layer {
			w, h := flowNodeSize(c, n)
			sizes[n.ID] = ui.Point{X: w, Y: h}
			if w > layerW[r] {
				layerW[r] = w
			}
			if h > layerH[r] {
				layerH[r] = h
			}
		}
	}

	horizontal := f.Direction == "LR" || f.Direction == "RL"
	rects := map[string]ui.Rect{}
	var totalW, totalH float32
	if horizontal {
		totalW = flowGapX * float32(len(layers)-1)
		for _, w := range layerW {
			totalW += w
		}
		for _, layer := range layers {
			h := flowGapY * float32(len(layer)-1)
			for _, n := range layer {
				h += sizes[n.ID].Y
			}
			if h > totalH {
				totalH = h
			}
		}
	} else {
		totalH = flowGapY * float32(len(layers)-1)
		for _, h := range layerH {
			totalH += h
		}
		for _, w := range layerW {
			if w > totalW {
				totalW = w
			}
		}
	}

	x := flowPad
	for r, layer := range layers {
		if horizontal {
			h := flowGapY * float32(len(layer)-1)
			for _, n := range layer {
				h += sizes[n.ID].Y
			}
			y := flowPad + (totalH-h)/2
			for _, n := range layer {
				w := sizes[n.ID].X
				rects[n.ID] = ui.Rect{X: x + (layerW[r]-w)/2, Y: y, W: w, H: sizes[n.ID].Y}
				y += sizes[n.ID].Y + flowGapY
			}
			x += layerW[r] + flowGapX
			continue
		}
		w := flowLayerWidth(layer, sizes)
		y := flowPad
		for _, h := range layerH[:r] {
			y += h + flowGapY
		}
		cx := flowPad + (totalW-w)/2
		for _, n := range layer {
			nw := sizes[n.ID].X
			rects[n.ID] = ui.Rect{X: cx + (w-nw)/2, Y: y + (layerH[r]-sizes[n.ID].Y)/2, W: nw, H: sizes[n.ID].Y}
			cx += nw + flowGapX
		}
	}

	// Mirror for BT/RL after the natural top-down/left-right placement.
	if f.Direction == "BT" {
		for id, r := range rects {
			r.Y = flowPad + totalH - (r.Y - flowPad) - r.H
			rects[id] = r
		}
	}
	if f.Direction == "RL" {
		for id, r := range rects {
			r.X = flowPad + totalW - (r.X - flowPad) - r.W
			rects[id] = r
		}
	}

	layout := &flowLayout{W: totalW + flowPad*2, H: totalH + flowPad*2, Nodes: rects}
	for _, n := range f.Nodes {
		if r, ok := rects[n.ID]; ok {
			layout.NodeList = append(layout.NodeList, flowNodeBox{Node: n, Rect: r})
		}
	}
	// Backward edges go around the outside of the whole diagram, not through
	// the row of nodes: the channel is below a horizontal chart and right of
	// a vertical one.
	var maxRight, maxBottom float32
	for _, r := range rects {
		if r.X+r.W > maxRight {
			maxRight = r.X + r.W
		}
		if r.Y+r.H > maxBottom {
			maxBottom = r.Y + r.H
		}
	}
	channel := maxRight + 26
	if f.Direction == "LR" || f.Direction == "RL" {
		channel = maxBottom + 26
	}
	for _, e := range f.Edges {
		from, okF := rects[e.From]
		to, okT := rects[e.To]
		if !okF || !okT {
			continue
		}
		pts := flowEdgePoints(f.Direction, rank[e.From], rank[e.To], from, to, e.From == e.To, channel)
		ep := flowEdgePath{Edge: e, Pts: pts}
		if e.Label != "" {
			ep.LabelW, ep.LabelH = measureLines(c, e.Label, 11.5)
			at, ok := longestSegmentMidpoint(pts)
			if ok {
				ep.Label = placeEdgeLabel(at, ep.LabelW, ep.LabelH, rects)
			}
			if x := ep.Label.X + ep.LabelW/2 + flowPad; x > layout.W {
				layout.W = x
			}
			if y := ep.Label.Y + ep.LabelH/2 + flowPad; y > layout.H {
				layout.H = y
			}
		}
		for _, p := range pts {
			if p.X+flowPad > layout.W {
				layout.W = p.X + flowPad
			}
			if p.Y+flowPad > layout.H {
				layout.H = p.Y + flowPad
			}
		}
		layout.Edges = append(layout.Edges, ep)
	}
	return layout
}

func flowLayerWidth(layer []*flowNode, sizes map[string]ui.Point) float32 {
	var w float32
	for i, n := range layer {
		if i > 0 {
			w += flowGapX
		}
		w += sizes[n.ID].X
	}
	return w
}

func medianPrev(f *flowchart, id string, prev map[string]int) (float32, bool) {
	return medianNeighbors(f, id, prev, true)
}

func medianNext(f *flowchart, id string, next map[string]int) (float32, bool) {
	return medianNeighbors(f, id, next, false)
}

func medianNeighbors(f *flowchart, id string, index map[string]int, prev bool) (float32, bool) {
	var xs []int
	for _, e := range f.Edges {
		var other string
		if prev && e.To == id {
			other = e.From
		} else if !prev && e.From == id {
			other = e.To
		} else {
			continue
		}
		if i, ok := index[other]; ok {
			xs = append(xs, i)
		}
	}
	if len(xs) == 0 {
		return 0, false
	}
	sort.Ints(xs)
	return float32(xs[len(xs)/2]), true
}

func flowEdgePoints(dir string, fromRank, toRank int, from, to ui.Rect, self bool, channel float32) []ui.Point {
	horizontal := dir == "LR" || dir == "RL"
	backward := toRank < fromRank
	if self {
		if horizontal {
			y := from.Y + from.H - 8
			return []ui.Point{
				{X: from.X + from.W - 8, Y: y},
				{X: from.X + from.W + 22, Y: y},
				{X: from.X + from.W + 22, Y: from.Y + from.H + 18},
				{X: from.X + from.W/2, Y: from.Y + from.H + 18},
				{X: from.X + from.W/2, Y: from.Y + from.H},
			}
		}
		x := from.X + from.W - 8
		return []ui.Point{
			{X: x, Y: from.Y + from.H - 8},
			{X: x, Y: from.Y + from.H + 18},
			{X: x + 24, Y: from.Y + from.H + 18},
			{X: from.X + from.W/2, Y: from.Y + from.H + 18},
			{X: from.X + from.W/2, Y: from.Y + from.H},
		}
	}
	if horizontal {
		if !backward {
			if fromRank == toRank {
				if from.Y < to.Y {
					return []ui.Point{
						{X: from.X + from.W/2, Y: from.Y + from.H},
						{X: to.X + to.W/2, Y: to.Y},
					}
				}
				return []ui.Point{
					{X: from.X + from.W/2, Y: from.Y},
					{X: to.X + to.W/2, Y: to.Y + to.H},
				}
			}
			if dir == "RL" {
				return []ui.Point{
					{X: from.X, Y: from.Y + from.H/2},
					{X: to.X + to.W, Y: to.Y + to.H/2},
				}
			}
			return []ui.Point{
				{X: from.X + from.W, Y: from.Y + from.H/2},
				{X: to.X, Y: to.Y + to.H/2},
			}
		}
		return []ui.Point{
			{X: from.X + from.W/2, Y: from.Y + from.H},
			{X: from.X + from.W/2, Y: channel},
			{X: to.X + to.W/2, Y: channel},
			{X: to.X + to.W/2, Y: to.Y + to.H},
		}
	}
	if !backward {
		if fromRank == toRank {
			if from.X < to.X {
				return []ui.Point{
					{X: from.X + from.W, Y: from.Y + from.H/2},
					{X: to.X, Y: to.Y + to.H/2},
				}
			}
			return []ui.Point{
				{X: from.X, Y: from.Y + from.H/2},
				{X: to.X + to.W, Y: to.Y + to.H/2},
			}
		}
		if dir == "BT" {
			return []ui.Point{
				{X: from.X + from.W/2, Y: from.Y},
				{X: to.X + to.W/2, Y: to.Y + to.H},
			}
		}
		return []ui.Point{
			{X: from.X + from.W/2, Y: from.Y + from.H},
			{X: to.X + to.W/2, Y: to.Y},
		}
	}
	return []ui.Point{
		{X: from.X + from.W, Y: from.Y + from.H/2},
		{X: channel, Y: from.Y + from.H/2},
		{X: channel, Y: to.Y + to.H/2},
		{X: to.X + to.W, Y: to.Y + to.H/2},
	}
}

// placeEdgeLabel keeps the label off nodes, nudging it above, below or beside
// its edge's midpoint when a shortcut would otherwise cover a node.
func placeEdgeLabel(at ui.Point, w, h float32, nodes map[string]ui.Rect) ui.Point {
	offsets := []ui.Point{
		{X: 0, Y: -14}, {X: 0, Y: 14}, {X: 0, Y: -26}, {X: 0, Y: 26},
		{X: -18, Y: -14}, {X: 18, Y: -14}, {X: -18, Y: 14}, {X: 18, Y: 14},
	}
	for _, off := range offsets {
		p := ui.Point{X: at.X + off.X, Y: at.Y + off.Y}
		chip := ui.Rect{X: p.X - w/2 - 4, Y: p.Y - h/2 - 2, W: w + 8, H: h + 4}
		hit := false
		for _, r := range nodes {
			if rectsOverlap(chip, r) {
				hit = true
				break
			}
		}
		if !hit {
			return p
		}
	}
	return ui.Point{X: at.X, Y: at.Y - 26}
}

func rectsOverlap(a, b ui.Rect) bool {
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}

func longestSegmentMidpoint(pts []ui.Point) (ui.Point, bool) {
	if len(pts) == 0 {
		return ui.Point{}, false
	}
	best := -1
	var bestLen float32
	for i := 0; i+1 < len(pts); i++ {
		d := dist(pts[i], pts[i+1])
		if d > bestLen {
			best, bestLen = i, d
		}
	}
	if best < 0 {
		return pts[0], true
	}
	return ui.Point{
		X: (pts[best].X + pts[best+1].X) / 2,
		Y: (pts[best].Y + pts[best+1].Y) / 2,
	}, true
}

func dist(a, b ui.Point) float32 {
	dx, dy := a.X-b.X, a.Y-b.Y
	return sqrt32(dx*dx + dy*dy)
}

func sqrt32(v float32) float32 {
	if v <= 0 {
		return 0
	}
	x := v
	for i := 0; i < 8; i++ {
		x = (x + v/x) / 2
	}
	return x
}

func maxFloat(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
