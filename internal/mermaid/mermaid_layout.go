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
	flowLineGap float32 = 4
	// framePad and frameTitleH are the room a subgraph frame takes around its
	// members: an inset on every side, plus a strip for its title.
	framePad    float32 = 8
	frameTitleH float32 = 16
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
	if n.FixedW > 0 && n.FixedH > 0 {
		return n.FixedW, n.FixedH
	}
	tw, th := measureLines(c, n.Label, flowFontSkin)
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
// polylines. It intentionally avoids a full Sugiyama implementation: one
// forward and one backward median sweep remove the worst crossings.
func layoutFlowchart(c *ui.Context, f *flowchart) *flowLayout {
	// A graph with top-level subgraphs is laid out group by group: each block
	// gets its own layout (and its own direction), then the blocks are placed
	// as single boxes. That is what keeps their frames apart and lets a block
	// lay its members out sideways while the diagram flows downwards.
	if l := layoutGrouped(c, f); l != nil {
		return l
	}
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
				for _, e := range f.Edges {
					if e.To != id {
						continue
					}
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
				for _, e := range f.Edges {
					if e.To != n.ID {
						continue
					}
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
			r1, r2 int
			label  bool
			labelH float32
			from   string
		}
		var spans []span
		for _, e := range f.Edges {
			if e.From == e.To {
				continue
			}
			r1, r2 := rank[e.From], rank[e.To]
			if r2 < r1 {
				r1, r2 = r2, r1
			}
			s := span{r1: r1, r2: r2, from: e.From}
			if e.Label != "" {
				s.label = true
				_, h := measureLines(c, e.Label, flowEdgeFontSkin)
				s.labelH = h
			}
			spans = append(spans, s)
		}
		// 每个间隙：标签高度 + 同源扇出穿过该间隙的额外车道数。
		laneW := float32(26) // 与 flowEdgePoints laneY 一致：分叉线之间的间距
		for g := 0; g < len(gapAfter); g++ {
			var need float32
			fanOut := map[string]int{}
			for _, s := range spans {
				if s.r1 <= g && g < s.r2 {
					if s.label && s.labelH+8 > need {
						need = s.labelH + 8
					}
					fanOut[s.from]++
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
	rects := map[string]ui.Rect{}
	var totalW, totalH float32
	if horizontal {
		totalW = flowGapX * float32(len(layers)-1)
		for _, w := range layerW {
			totalW += w
		}
		// The tracks already stacked up the whole height, padding included.
		totalH = trackMax[0]
		for t := 1; t < numTracks; t++ {
			totalH += flowGapY + trackMax[t]
		}
	} else {
		for _, h := range layerH {
			totalH += h
		}
		// 层 r 与 r+1 之间用 gapAfter[r]：共 len(layers)-1 个间隙。
		for g := 0; g+1 < len(layers); g++ {
			totalH += gapAfter[g]
		}
		for _, w := range layerW {
			if w > totalW {
				totalW = w
			}
		}
	}

	x := flowPad
	for r, layer := range layers {
		if !horizontal {
			continue
		}
		for _, n := range layer {
			w, h := sizes[n.ID].X, sizes[n.ID].Y
			t := trackOf[n.ID]
			// Centre on the track: all nodes on a track align by their
			// middles, so a chain reads as one straight line even when
			// box heights differ.
			ty := trackTop[t] + (trackMax[t]-h)/2
			rects[n.ID] = ui.Rect{X: x + (layerW[r]-w)/2, Y: ty, W: w, H: h}
		}
		x += layerW[r] + flowGapX
	}
	if !horizontal {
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
				y += layerH[r] + gapAfter[r]
			}
		}
		dropped := alignVerticalByPriority(f, layers, rank, sizes, rects, layerY, flowGapX)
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
					if h := sizes[n.ID].Y; h > layerH[r] {
						layerH[r] = h
					}
				}
			}
			y := flowPad
			for r := range layers {
				layerY[r] = y
				if r+1 < len(layers) {
					y += layerH[r] + gapAfter[r]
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
	layout.Frames = flowGroupFrames(c, f, rects)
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
		// A fan-out (several edges from one node) bends its elbows smoothly:
		// the hard folds used to stack one sibling's vertical onto another's
		// horizontal run. Only forward edges with an actual bend (more than
		// two points) are smoothed; a straight two-point run stays straight,
		// and folds into a merge point keep the crisp orthogonal shape.
		smooth := len(outLane[e.From]) > 1 && rank[e.To] > rank[e.From] && len(pts) > 2
		ep := flowEdgePath{Edge: e, Pts: pts, Smooth: smooth}
		if e.Label != "" {
			ep.LabelW, ep.LabelH = measureLines(c, e.Label, flowEdgeFontSkin)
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

// flowGroupFrames boxes every subgraph around its members. Groups nest, so the
// frames are built leaves first: a parent wraps its children's frames as well
// as the nodes listed in it directly. A frame also has to be wide enough for
// its title, which is often longer than the nodes under it.
func flowGroupFrames(c *ui.Context, f *flowchart, rects map[string]ui.Rect) []flowFrame {
	if len(f.Groups) == 0 {
		return nil
	}
	byID := map[string]*flowGroup{}
	children := map[string][]string{}
	for _, g := range f.Groups {
		byID[g.ID] = g
		if g.Parent != "" {
			children[g.Parent] = append(children[g.Parent], g.ID)
		}
	}
	boxes := map[string]ui.Rect{}
	var build func(id string)
	build = func(id string) {
		if _, done := boxes[id]; done {
			return
		}
		var box ui.Rect
		has := false
		add := func(r ui.Rect) {
			if !has {
				box, has = r, true
				return
			}
			x, y := minFloat(box.X, r.X), minFloat(box.Y, r.Y)
			box = ui.Rect{
				X: x, Y: y,
				W: maxFloat(box.X+box.W, r.X+r.W) - x,
				H: maxFloat(box.Y+box.H, r.Y+r.H) - y,
			}
		}
		for nid, gid := range f.GroupOf {
			if gid != id {
				continue
			}
			if r, ok := rects[nid]; ok {
				add(r)
			}
		}
		for _, cid := range children[id] {
			build(cid)
			if r, ok := boxes[cid]; ok {
				add(r)
			}
		}
		if !has {
			return
		}
		box.X -= framePad
		box.Y -= framePad + frameTitleH
		box.W += framePad * 2
		box.H += framePad*2 + frameTitleH
		if g := byID[id]; g != nil && g.Label != "" {
			if tw, _ := measureLines(c, g.Label, flowTitleFontSkin); box.W < tw+framePad*2+8 {
				// Grow around the members instead of to one side, so a wide
				// title does not push the frame into its neighbour.
				need := tw + framePad*2 + 8
				box.X -= (need - box.W) / 2
				box.W = need
			}
		}
		boxes[id] = box
	}
	for _, g := range f.Groups {
		if g.Parent == "" {
			build(g.ID)
		}
	}
	out := make([]flowFrame, 0, len(boxes))
	for _, g := range f.Groups {
		if r, ok := boxes[g.ID]; ok {
			out = append(out, flowFrame{Group: g, Rect: r})
		}
	}
	// Outermost first, so an inner frame is filled over its parent's wash.
	sort.SliceStable(out, func(i, j int) bool {
		return flowGroupDepth(byID, out[i].Group.ID) < flowGroupDepth(byID, out[j].Group.ID)
	})
	return out
}

// flowGroupDepth is how many parents a group sits inside; 0 for a top-level one.
func flowGroupDepth(byID map[string]*flowGroup, id string) int {
	depth := 0
	for g := byID[id]; g != nil && g.Parent != ""; g = byID[g.Parent] {
		depth++
		if depth > len(byID) {
			break // a cycle in Parent, which the parser cannot produce
		}
	}
	return depth
}

func minFloat(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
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

func flowEdgePoints(dir string, fromRank, toRank int, from, to ui.Rect, self bool, channel float32, lane int) []ui.Point {
	horizontal := dir == "LR" || dir == "RL"
	backward := toRank < fromRank
	// laneGap spreads a fork's edges over the gap between two layers: each
	// sibling gets its own horizontal line, so a fan-out's runs do not stack
	// onto one another (and onto each other's labels).
	laneY := func(base float32) float32 { return base + float32(lane)*26 }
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
						{X: from.X + from.W/2, Y: to.Y + to.H/2},
						{X: to.X + to.W/2, Y: to.Y + to.H/2},
						{X: to.X + to.W/2, Y: to.Y},
					}
				}
				return []ui.Point{
					{X: from.X + from.W/2, Y: from.Y},
					{X: from.X + from.W/2, Y: to.Y + to.H/2},
					{X: to.X + to.W/2, Y: to.Y + to.H/2},
					{X: to.X + to.W/2, Y: to.Y + to.H},
				}
			}
			// Different tracks: an elbow instead of a diagonal. Going down,
			// the line turns right after the source column and runs along
			// the target's track (below the main row); going up, it runs on
			// its own track and turns up just before the target column.
			// Either way it never cuts through a node on the row it leaves.
			// The lane nudges the turn point so fork siblings do not share
			// one vertical.
			fy1, fy2 := from.Y+from.H/2, to.Y+to.H/2
			laneX := func(x float32) float32 { return x + float32(lane)*24 }
			if dir == "RL" {
				if fy2 > fy1 {
					turn := laneX(from.X - 14)
					if turn < to.X+to.W+4 {
						turn = to.X + to.W + 4
					}
					return []ui.Point{
						{X: from.X, Y: fy1},
						{X: turn, Y: fy1},
						{X: turn, Y: fy2},
						{X: to.X + to.W, Y: fy2},
					}
				}
				turn := laneX(to.X + to.W + 14)
				if turn > from.X-4 {
					turn = from.X - 4
				}
				return []ui.Point{
					{X: from.X, Y: fy1},
					{X: turn, Y: fy1},
					{X: turn, Y: fy2},
					{X: to.X + to.W, Y: fy2},
				}
			}
			if absF(fy1-fy2) < 1 {
				return []ui.Point{{X: from.X + from.W, Y: fy1}, {X: to.X, Y: fy2}}
			}
			if fy2 > fy1 {
				turn := laneX(from.X + from.W + 14)
				if turn > to.X-4 {
					turn = to.X - 4
				}
				return []ui.Point{
					{X: from.X + from.W, Y: fy1},
					{X: turn, Y: fy1},
					{X: turn, Y: fy2},
					{X: to.X, Y: fy2},
				}
			}
			turn := laneX(to.X - 14)
			if turn < from.X+from.W+4 {
				turn = from.X + from.W + 4
			}
			return []ui.Point{
				{X: from.X + from.W, Y: fy1},
				{X: turn, Y: fy1},
				{X: turn, Y: fy2},
				{X: to.X, Y: fy2},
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
					{X: to.X + to.W/2, Y: from.Y + from.H/2},
					{X: to.X + to.W/2, Y: to.Y + to.H/2},
					{X: to.X, Y: to.Y + to.H/2},
				}
			}
			return []ui.Point{
				{X: from.X, Y: from.Y + from.H/2},
				{X: to.X + to.W/2, Y: from.Y + from.H/2},
				{X: to.X + to.W/2, Y: to.Y + to.H/2},
				{X: to.X + to.W, Y: to.Y + to.H/2},
			}
		}
		// Different columns: leave the bottom, run across the gap between
		// the two layers, and enter the target's top — the orthogonal elbow
		// a layered flowchart expects, not a diagonal. A fork's siblings
		// all leave through the source's centre and share a short trunk
		// first, then split inside the gap on lane-spaced lines (a branch
		// reads as one line coming off the node that forks, not as several
		// separate stitches), so their verticals never stack either.
		fx1, fx2 := from.X+from.W/2, to.X+to.W/2
		if dir == "BT" {
			if absF(fx1-fx2) < 1 {
				return []ui.Point{{X: fx1, Y: from.Y}, {X: fx2, Y: to.Y + to.H}}
			}
			mid := laneY((from.Y + to.Y + to.H) / 2)
			return []ui.Point{
				{X: fx1, Y: from.Y},
				{X: fx1, Y: mid},
				{X: fx2, Y: mid},
				{X: fx2, Y: to.Y + to.H},
			}
		}
		if absF(fx1-fx2) < 1 {
			return []ui.Point{{X: fx1, Y: from.Y + from.H}, {X: fx2, Y: to.Y}}
		}
		mid := laneY((from.Y + from.H + to.Y) / 2)
		return []ui.Point{
			{X: fx1, Y: from.Y + from.H},
			{X: fx1, Y: mid},
			{X: fx2, Y: mid},
			{X: fx2, Y: to.Y},
		}
	}
	return []ui.Point{
		{X: from.X + from.W, Y: from.Y + from.H/2},
		{X: channel, Y: from.Y + from.H/2},
		{X: channel, Y: to.Y + to.H/2},
		{X: to.X + to.W, Y: to.Y + to.H/2},
	}
}

// placeEdgeLabel puts the label right on its edge, centred at the midpoint of
// the longest run. Only when a node sits under that point does it nudge aside
// (nearest offset first), so the chip keeps hugging the line instead of
// floating far from it.
func placeEdgeLabel(at ui.Point, w, h float32, nodes map[string]ui.Rect) ui.Point {
	// The nearest workable offsets, closest first: on the line itself, then
	// just above or below it, then a bit farther. The chip has a background
	// fill, so covering the line reads as a label riding the line.
	offsets := []ui.Point{
		{X: 0, Y: 0}, {X: 0, Y: -h/2 - 4}, {X: 0, Y: h/2 + 4},
		{X: 0, Y: -h/2 - 14}, {X: 0, Y: h/2 + 14},
		{X: -w/2 - 8, Y: 0}, {X: w/2 + 8, Y: 0},
	}
	for _, off := range offsets {
		p := ui.Point{X: at.X + off.X, Y: at.Y + off.Y}
		chip := ui.Rect{X: p.X - w/2 - 2, Y: p.Y - h/2 - 1, W: w + 4, H: h + 2}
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
	return ui.Point{X: at.X, Y: at.Y - h/2 - 14}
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
