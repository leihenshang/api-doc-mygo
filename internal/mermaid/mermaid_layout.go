package mermaid

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	flowPad     float32 = 18
	flowGapX    float32 = 54
	flowGapY    float32 = 46
	flowLineGap float32 = 4
	// flowLaneW / flowLaneX are the spacing between sibling fork lines in a
	// vertical / horizontal gap. The gap budget in flowMeasure and the lane
	// offsets in flowEdgePoints must agree, so both read these constants.
	flowLaneW float32 = 26
	flowLaneX float32 = 24
	// flowPad and frameTitleH are the room a subgraph frame takes around its
	// members: an inset on every side, plus a strip for its title.
	framePad    float32 = 8
	frameTitleH float32 = 16
)

// measureLines measures a label that may contain newlines, as <br/> becomes.
func measureLines(s string, size float32) (w, h float32) {
	c := ui.Current()
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		l := c.ShapeText(line, style.FontSize(size), 0)
		lw, lh := l.Width, l.Height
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

func flowNodeSize(n *flowNode) (w, h float32) {
	if n.FixedW > 0 && n.FixedH > 0 {
		return n.FixedW, n.FixedH
	}
	tw, th := measureLines(n.Label, flowFontSkin)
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
	// Smooth marks a fan-out edge that bends out of its node: the renderer
	// draws it as straight run → cubic corner → straight run instead of a
	// hard elbow, so siblings leaving the same port never stack their
	// verticals onto each other's horizontals.
	Smooth bool
}

type flowLayout struct {
	W, H     float32
	Nodes    map[string]ui.Rect
	NodeList []flowNodeBox
	Edges    []flowEdgePath
	// Frames are the subgraph boxes, outermost first, under everything else.
	Frames []flowFrame
}

// flowFrame is one subgraph drawn around its members.
type flowFrame struct {
	Group *flowGroup
	Rect  ui.Rect
}

// layoutFlowchart places nodes on layers along the flow direction (longest
// path to a sink, so sources sit first) and routes edges as orthogonal
// polylines. Layering, ordering (virtual nodes + multi-round barycenter with
// crossing-count selection), placement (Brandes–Köpf priority in vertical
// charts, tracks in horizontal ones) and routing each have a dedicated pass.
//
// 四步各是一个函数：flowLayers 定层与层内顺序，flowMeasure 量层与间隙的尺寸，
// flowPlace 落坐标，flowRoute 画框与边走线。
func layoutFlowchart(f *flowchart) *flowLayout {
	// A graph with top-level subgraphs is laid out group by group: each block
	// gets its own layout (and its own direction), then the blocks are placed
	// as single boxes. That is what keeps their frames apart and lets a block
	// lay its members out sideways while the diagram flows downwards.
	if l := layoutGrouped(f); l != nil {
		return l
	}
	rank, layers := flowLayers(f)
	m := flowMeasure(f, rank, layers)
	rects, totalW, totalH := flowPlace(f, rank, layers, m)
	return flowRoute(f, rank, rects, totalW, totalH)
}

// flowLayers decides which layer every node sits on and in what order: longest
// path from the sources, then the crossing-count sweep.
func flowLayers(f *flowchart) (map[string]int, [][]*flowNode) {
	_, out := f.adjacency()
	indeg := map[string]int{}
	for _, n := range f.Nodes {
		indeg[n.ID] = 0
	}
	for _, e := range f.Edges {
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
	var topo []string
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		done[id] = true
		topo = append(topo, id)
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
	// Pull each node as late as its earliest successor allows: a short
	// branch that merges back into the main flow then lines up beside where
	// the paths meet (under the long branch's row), instead of hanging
	// right after the fork with a long slack line to the merge point.
	for i := len(topo) - 1; i >= 0; i-- {
		v := topo[i]
		best := -1
		for _, e := range out[v] {
			if e.To == v || !done[e.To] {
				continue
			}
			if best < 0 || rank[e.To] < best {
				best = rank[e.To]
			}
		}
		if best > 0 && rank[v] < best-1 {
			rank[v] = best - 1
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
	// Route 2 ordering: long edges carry virtual nodes through the middle
	// layers, then several barycenter sweeps run and the crossing count
	// picks the best order. A long merge/fork edge then pulls its target
	// through the chain instead of being invisible to the medians.
	og := buildOrderGraph(f, rank, layers)
	if len(f.Groups) > 0 {
		order := map[string]int{}
		for i, g := range f.Groups {
			order[g.ID] = i
		}
		og.groupOf = map[string]int{}
		for _, n := range f.Nodes {
			if gid := f.GroupOf[n.ID]; gid != "" {
				if i, ok := order[gid]; ok {
					og.groupOf[n.ID] = i
				}
			}
		}
	}
	og.orderByCrossings()
	og.applyOrder(layers)
	return rank, layers
}

// flowMetrics is what the measuring pass works out: node sizes, the room each
// layer and each gap between layers needs, and the horizontal track rows.
type flowMetrics struct {
	horizontal bool
	sizes      map[string]ui.Point
	layerW     []float32
	layerH     []float32
	trackOf    map[string]int
	trackMax   map[int]float32
	trackTop   map[int]float32
	numTracks  int
	gapAfter   []float32
	gapX       []float32
}

// flowMeasure measures the layers and the gaps between them: node sizes, the
// track rows a horizontal chart runs on, and each gap's budget (a label's
// height plus one lane per extra fork sibling that crosses it).
func flowMeasure(f *flowchart, rank map[string]int, layers [][]*flowNode) flowMetrics {

	sizes := map[string]ui.Point{}
	layerW := make([]float32, len(layers))
	layerH := make([]float32, len(layers))
	for r, layer := range layers {
		for _, n := range layer {
			w, h := flowNodeSize(n)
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
	// A horizontal layout runs on tracks: one node per track per column, and a
	// chain stays on the track it started on. A main flow then holds one
	// straight line and a branch sits on its own row under it, instead of
	// every column re-centring itself and zig-zagging the flow. Each track
	// is as tall as its tallest member, so the rows line up.
	trackOf := map[string]int{}
	trackMax := map[int]float32{}
	trackTop := map[int]float32{}
	numTracks := 0
	if horizontal {
		in, _ := f.adjacency()
		for _, layer := range layers {
			// Assign tracks in order of preference strength: a node whose
			// predecessors sit close by (an immediate chain continuation)
			// claims its track before a long edge's target that was pulled
			// into this column — otherwise a displaced branch shoves the
			// main chain off its own line.
			type cand struct {
				n     *flowNode
				score float32
			}
			order := make([]cand, len(layer))
			for i, n := range layer {
				order[i] = cand{n: n}
			}
			// Score by predecessor proximity: each incoming edge from a
			// node already on a track adds weight 1/rank-distance, so an
			// immediate predecessor outweighs a fork three columns back.
			for i := range order {
				id := order[i].n.ID
				for _, e := range in[id] {
					if _, ok := trackOf[e.From]; !ok {
						continue
					}
					d := rank[id] - rank[e.From]
					if d < 1 {
						d = 1
					}
					order[i].score += 1 / float32(d)
				}
			}
			sort.SliceStable(order, func(i, j int) bool { return order[i].score > order[j].score })
			taken := map[int]bool{}
			for _, oc := range order {
				n := oc.n
				// The preferred track is where this node's predecessors sit,
				// weighted by closeness (a merge picks the heaviest one,
				// lowest on a tie); a fork's later children take the next
				// free track below.
				votes := map[int]float32{}
				for _, e := range in[n.ID] {
					if t, ok := trackOf[e.From]; ok {
						d := rank[n.ID] - rank[e.From]
						if d < 1 {
							d = 1
						}
						votes[t] += 1 / float32(d)
					}
				}
				pref := -1
				for t, v := range votes {
					if pref < 0 || v > votes[pref] || (v == votes[pref] && t < pref) {
						pref = t
					}
				}
				t := pref
				if t < 0 || taken[t] {
					t = 0
					for taken[t] {
						t++
					}
				}
				trackOf[n.ID] = t
				taken[t] = true
				if t >= numTracks {
					numTracks = t + 1
				}
			}
		}
		for _, n := range f.Nodes {
			t := trackOf[n.ID]
			if h := sizes[n.ID].Y; h > trackMax[t] {
				trackMax[t] = h
			}
		}
		y := flowPad
		for t := 0; t < numTracks; t++ {
			trackTop[t] = y
			y += trackMax[t] + flowGapY
		}
	}
	// Route-2 gap budget: each layer gap gets exactly what runs inside it
	// needs — a label chip's height, plus one lane width per extra fork
	// sibling that crosses the gap — instead of a flat allowance for all
	// gaps whenever any edge anywhere carries a label.
	// gapAfter[r] is the room between layer r and r+1.
	gapAfter := make([]float32, len(layers))
	{
		base := flowGapY
		if len(f.Groups) > 0 {
			base += frameTitleH
		}
		for r := range gapAfter {
			gapAfter[r] = base
		}
		// labelH 需要测量；先收集每条边穿过的层区间。
		type span struct {
			r1, r2   int
			label    bool
			labelH   float32
			from     string
			backward bool
		}
		var spans []span
		for _, e := range f.Edges {
			if e.From == e.To {
				continue
			}
			r1, r2 := rank[e.From], rank[e.To]
			backward := r2 < r1
			if backward {
				r1, r2 = r2, r1
			}
			s := span{r1: r1, r2: r2, from: e.From, backward: backward}
			if e.Label != "" {
				s.label = true
				_, h := measureLines(e.Label, flowEdgeFontSkin)
				s.labelH = h
			}
			spans = append(spans, s)
		}
		// 每个间隙：标签高度 + 同源扇出穿过该间隙的额外车道数。
		laneW := flowLaneW
		for g := 0; g < len(gapAfter); g++ {
			var need float32
			fanOut := map[string]int{}
			for _, s := range spans {
				if s.r1 <= g && g < s.r2 {
					if s.label && s.labelH+8 > need {
						need = s.labelH + 8
					}
					// 反向边贴外侧通道走，不占本层的扇出车道。
					if !s.backward {
						fanOut[s.from]++
					}
				}
			}
			for _, n := range fanOut {
				if n > 1 {
					need += float32(n-1) * laneW
				}
			}
			if need > 0 && base+need > gapAfter[g] {
				gapAfter[g] = base + need
			}
		}
	}
	// 横向布局的间隙同理：标签宽 + 扇出边车道宽，避免长标签压住邻列节点。
	gapX := make([]float32, maxInt(len(layers)-1, 0))
	hBase := flowGapX
	if len(f.Groups) > 0 {
		hBase += frameTitleH
	}
	for g := range gapX {
		gapX[g] = hBase
	}
	if horizontal {
		for g := range gapX {
			var need float32
			fanOut := map[string]int{}
			for _, e := range f.Edges {
				if e.From == e.To {
					continue
				}
				r1, r2 := rank[e.From], rank[e.To]
				if r2 < r1 {
					r1, r2 = r2, r1
				}
				if !(r1 <= g && g < r2) {
					continue
				}
				if e.Label != "" {
					w, _ := measureLines(e.Label, flowEdgeFontSkin)
					if w+16 > need {
						need = w + 16
					}
				}
				fanOut[e.From]++
			}
			for _, n := range fanOut {
				if n > 1 {
					need += float32(n-1) * flowLaneX
				}
			}
			if hBase+need > gapX[g] {
				gapX[g] = hBase + need
			}
		}
	}
	return flowMetrics{
		horizontal: horizontal, sizes: sizes, layerW: layerW, layerH: layerH,
		trackOf: trackOf, trackMax: trackMax, trackTop: trackTop,
		numTracks: numTracks, gapAfter: gapAfter, gapX: gapX,
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// flowPlace puts the nodes where the measurements say: along tracks for a
// horizontal chart, by predecessor centre for a vertical one, plus the drop
// band a squeezed group gets. It also returns the drawing's natural size.
func flowPlace(f *flowchart, rank map[string]int, layers [][]*flowNode, m flowMetrics) (map[string]ui.Rect, float32, float32) {

	rects := map[string]ui.Rect{}
	var totalW, totalH float32
	if m.horizontal {
		for g := range m.gapX {
			totalW += m.gapX[g]
		}
		for _, w := range m.layerW {
			totalW += w
		}
		// The tracks already stacked up the whole height, padding included.
		totalH = m.trackMax[0]
		for t := 1; t < m.numTracks; t++ {
			totalH += flowGapY + m.trackMax[t]
		}
	} else {
		for _, h := range m.layerH {
			totalH += h
		}
		// 层 r 与 r+1 之间用 m.gapAfter[r]：共 len(layers)-1 个间隙。
		for g := 0; g+1 < len(layers); g++ {
			totalH += m.gapAfter[g]
		}
		for _, w := range m.layerW {
			if w > totalW {
				totalW = w
			}
		}
	}

	x := flowPad
	for r, layer := range layers {
		if !m.horizontal {
			continue
		}
		for _, n := range layer {
			w, h := m.sizes[n.ID].X, m.sizes[n.ID].Y
			t := m.trackOf[n.ID]
			// Centre on the track: all nodes on a track align by their
			// middles, so a chain reads as one straight line even when
			// box heights differ.
			ty := m.trackTop[t] + (m.trackMax[t]-h)/2
			rects[n.ID] = ui.Rect{X: x + (m.layerW[r]-w)/2, Y: ty, W: w, H: h}
		}
		x += m.layerW[r]
		if r < len(m.gapX) {
			x += m.gapX[r]
		} else {
			x += flowGapX
		}
	}
	if !m.horizontal {
		// Route-2 alignment: instead of packing each layer from one centred
		// start, nodes with predecessors claim their predecessors' centre
		// (mean over all of them) first — the chain stays straight — and
		// the rest fill the leftover room. Overlaps push sideways, never
		// through a node with a stronger claim.
		y := flowPad
		layerY := make([]float32, len(layers))
		for r := range layers {
			layerY[r] = y
			if r+1 < len(layers) {
				y += m.layerH[r] + m.gapAfter[r]
			}
		}
		dropped := alignVerticalByPriority(f, layers, rank, m.sizes, rects, layerY, flowGapX)
		// 错层带：一个被挤得离父很远的组不再横向让位，而是在层 r 与 r+1
		// 之间插入一条独立行，贴在父节点正下方。带高 = 组高 + 上下间隙；
		// r+1 及之后的层整体下移，所有成员与上下两行都有完整间隙——
		// 「叠在一起」的观感正来自半层偏移与邻行挤在同一纵向窗口。
		if len(dropped) > 0 {
			// 每层的下沉带高度（同层多组取最大）。
			dropH := map[int]float32{}
			dropIDs := map[string]int{}
			for _, d := range dropped {
				if d.height+flowGapY > dropH[d.layer] {
					dropH[d.layer] = d.height + flowGapY
				}
				dropIDs[d.id] = d.layer
			}
			// 重排层 y：层 0 在 flowPad，每层加上层高 + 间隙 + （若该层
			// 有下沉组）带高。
			layerY := make([]float32, len(layers))
			layerH := make([]float32, len(layers))
			for r, layer := range layers {
				for _, n := range layer {
					if h := m.sizes[n.ID].Y; h > layerH[r] {
						layerH[r] = h
					}
				}
			}
			y := flowPad
			for r := range layers {
				layerY[r] = y
				if r+1 < len(layers) {
					y += layerH[r] + m.gapAfter[r]
				}
				if h, ok := dropH[r]; ok {
					y += h
				}
			}
			// 常规成员按新层 y 落位；下沉组成员坐在层 r 的带中间。
			for r, layer := range layers {
				for _, n := range layer {
					rect := rects[n.ID]
					rect.Y = layerY[r] + (layerH[r]-rect.H)/2
					if dr, ok := dropIDs[n.ID]; ok && dr == r {
						// 带（dropH[r] = 组高 + flowGapY）位于层 r 底与
						// r+1 层顶之间，成员在带内按剩余高度居中。
						rect.Y = layerY[r] + layerH[r] + (dropH[r]-rect.H)/2
					}
					rects[n.ID] = rect
				}
			}
			// totalH 重算：以最大底边为准。
			maxBottom := flowPad
			for _, r := range rects {
				if r.Y+r.H+flowPad > maxBottom {
					maxBottom = r.Y + r.H + flowPad
				}
			}
			totalH = maxBottom
		}
	}
	return rects, totalW, totalH
}

// flowRoute finishes the layout once the nodes are placed: mirror for BT/RL,
// frame the subgraphs, then route every edge as an orthogonal polyline and grow
// the drawing where a label reaches past it.
func flowRoute(f *flowchart, rank map[string]int, rects map[string]ui.Rect, totalW, totalH float32) *flowLayout {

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
	layout.Frames = flowGroupFrames(f, rects)
	// A frame reaches outside the padding the nodes were placed in. Shift
	// everything inward and grow the drawing, rather than clipping the box.
	var minX, minY float32
	first := true
	consider := func(r ui.Rect) {
		if first {
			minX, minY, first = r.X, r.Y, false
			return
		}
		if r.X < minX {
			minX = r.X
		}
		if r.Y < minY {
			minY = r.Y
		}
	}
	for _, r := range rects {
		consider(r)
	}
	for _, fr := range layout.Frames {
		consider(fr.Rect)
	}
	var dx, dy float32
	if !first {
		if minX < flowPad {
			dx = flowPad - minX
		}
		if minY < flowPad {
			dy = flowPad - minY
		}
	}
	if dx > 0 || dy > 0 {
		for id, r := range rects {
			r.X += dx
			r.Y += dy
			rects[id] = r
		}
		for i := range layout.Frames {
			layout.Frames[i].Rect.X += dx
			layout.Frames[i].Rect.Y += dy
		}
		layout.W += dx
		layout.H += dy
	}
	for _, fr := range layout.Frames {
		if x := fr.Rect.X + fr.Rect.W + flowPad; x > layout.W {
			layout.W = x
		}
		if y := fr.Rect.Y + fr.Rect.H + flowPad; y > layout.H {
			layout.H = y
		}
	}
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
	// fanLane numbers a node's outgoing edges left-to-right by target
	// position, so siblings of one fork do not share a lane and their runs
	// in the shared gap do not stack onto the same line.
	outLane := map[string]map[string]int{}
	for _, e := range f.Edges {
		_, okF := rects[e.From]
		_, okT := rects[e.To]
		if !okF || !okT {
			continue
		}
		if _, ok := outLane[e.From]; !ok {
			outLane[e.From] = map[string]int{}
		}
		outLane[e.From][e.To] = 0
	}
	for _, lanes := range outLane {
		if len(lanes) < 2 {
			continue
		}
		type target struct {
			id string
			x  float32
		}
		var ts []target
		for to := range lanes {
			ts = append(ts, target{id: to, x: rects[to].X + rects[to].W/2})
		}
		sort.Slice(ts, func(i, j int) bool { return ts[i].x < ts[j].x })
		for i, t := range ts {
			lanes[t.id] = i - len(ts)/2 // centred: -1, 0, 1 for three targets
		}
	}
	for _, e := range f.Edges {
		from, okF := rects[e.From]
		to, okT := rects[e.To]
		if !okF || !okT {
			continue
		}
		lane := outLane[e.From][e.To]
		pts := flowEdgePoints(f.Direction, rank[e.From], rank[e.To], from, to, e.From == e.To, channel, lane)
		// A forward edge that skips layers is routed around the nodes it would
		// otherwise pass straight through: it leaves its source, runs in a
		// corridor beside the intermediate layers, and enters the target from
		// the far side.
		if rank[e.To] > rank[e.From]+1 {
			if body := segmentHitsNode(pts, rects, e.From, e.To); body {
				pts = longEdgePoints(f.Direction, rank[e.From], rank[e.To], from, to, rects, rank, lane)
			}
		}
		// A fan-out (several edges from one node) bends its elbows smoothly:
		// the hard folds used to stack one sibling's vertical onto another's
		// horizontal run. Smooth every forward edge with an actual bend, not
		// just a fan-out: a merge or a single elbow gets the same clean
		// transition, while a straight two-point run stays straight.
		smooth := rank[e.To] > rank[e.From] && len(pts) > 2
		ep := flowEdgePath{Edge: e, Pts: pts, Smooth: smooth}
		if e.Label != "" {
			ep.LabelW, ep.LabelH = measureLines(e.Label, flowEdgeFontSkin)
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
