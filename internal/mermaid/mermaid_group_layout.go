package mermaid

// 分组布局：有 subgraph 的流程图先按组拆开——每组用自己（或图的）方向独立布局，
// 组内节点与组内边都在这一层解决；随后每个组缩成一个盒子，连同组外的节点一起
// 参与外层分层。这样组框不会因为各层独立居中而互相压住，组内的 `direction`
// 也能生效。

import (
	"sort"

	"github.com/egoist/mygo/ui"
)

// groupNodePrefix marks the placeholder that stands for a whole subgraph in the
// outer layout. A NUL byte cannot appear in a Mermaid id, so it never collides.
const groupNodePrefix = "group\x00"

// layoutGrouped lays out a graph whose top level has subgraphs, and returns nil
// when it has none so the flat layout handles those.
func layoutGrouped(c *ui.Context, f *flowchart) *flowLayout {
	tops := make([]*flowGroup, 0, len(f.Groups))
	for _, g := range f.Groups {
		if g.Parent == "" {
			tops = append(tops, g)
		}
	}
	if len(tops) == 0 {
		return nil
	}

	// members is every node under a group, nested ones included: a parent frame
	// has to hold what its children hold.
	members := map[string]map[string]bool{}
	var collect func(id string) map[string]bool
	collect = func(id string) map[string]bool {
		if m, ok := members[id]; ok {
			return m
		}
		m := map[string]bool{}
		for nid, gid := range f.GroupOf {
			if gid == id {
				m[nid] = true
			}
		}
		for _, ch := range f.Groups {
			if ch.Parent != id {
				continue
			}
			for nid := range collect(ch.ID) {
				m[nid] = true
			}
		}
		members[id] = m
		return m
	}
	// topOf says which top-level block a node belongs to; "" means it sits
	// outside every subgraph.
	topOf := map[string]string{}
	for _, g := range tops {
		for nid := range collect(g.ID) {
			topOf[nid] = g.ID
		}
	}

	// Lay each block out on its own. Nested groups come along, with their
	// parent link cut where it pointed at the block being laid out.
	type part struct {
		layout *flowLayout
		w, h   float32
	}
	parts := map[string]*part{}
	for _, g := range tops {
		sub := &flowchart{
			Direction: dirOr(g.Direction, f.Direction),
			ByID:      map[string]*flowNode{},
			GroupOf:   map[string]string{},
		}
		inside := collect(g.ID)
		descendants := map[string]bool{}
		var walk func(id string)
		walk = func(id string) {
			for _, ch := range f.Groups {
				if ch.Parent != id || descendants[ch.ID] {
					continue
				}
				descendants[ch.ID] = true
				walk(ch.ID)
			}
		}
		walk(g.ID)
		for _, n := range f.Nodes {
			if !inside[n.ID] {
				continue
			}
			sub.Nodes = append(sub.Nodes, n)
			sub.ByID[n.ID] = n
			if gid := f.GroupOf[n.ID]; gid != "" && descendants[gid] {
				sub.GroupOf[n.ID] = gid
			}
		}
		for _, e := range f.Edges {
			if inside[e.From] && inside[e.To] {
				sub.Edges = append(sub.Edges, e)
			}
		}
		for _, ch := range f.Groups {
			if !descendants[ch.ID] {
				continue
			}
			cp := *ch
			if cp.Parent == g.ID {
				cp.Parent = "" // it is a top-level block of the sub-layout now
			}
			sub.Groups = append(sub.Groups, &cp)
		}
		l := layoutFlowchart(c, sub)
		// The block's box also carries its title strip, so the outer layout
		// reserves that room and the title never lands on a neighbour.
		parts[g.ID] = &part{layout: l, w: l.W, h: l.H + frameTitleH}
	}

	// Outer layout: each block is one box, nodes outside every block are
	// themselves.
	outer := &flowchart{Direction: f.Direction, ByID: map[string]*flowNode{}, GroupOf: map[string]string{}}
	unitOf := func(nodeID string) string {
		// An edge may name a block instead of a node inside it.
		if f.groupByID(nodeID) != nil {
			return groupNodePrefix + nodeID
		}
		if gid := topOf[nodeID]; gid != "" {
			return groupNodePrefix + gid
		}
		return nodeID
	}
	for _, g := range tops {
		p := parts[g.ID]
		id := groupNodePrefix + g.ID
		n := &flowNode{ID: id, Label: g.Label, FixedW: p.w, FixedH: p.h}
		outer.Nodes = append(outer.Nodes, n)
		outer.ByID[id] = n
	}
	for _, n := range f.Nodes {
		if topOf[n.ID] != "" {
			continue
		}
		outer.Nodes = append(outer.Nodes, n)
		outer.ByID[n.ID] = n
	}
	for _, e := range f.Edges {
		a, b := unitOf(e.From), unitOf(e.To)
		if a == b {
			continue
		}
		outer.Edges = append(outer.Edges, &flowEdge{
			From: a, To: b, Label: e.Label, Style: e.Style, Head: e.Head,
		})
	}
	ol := layoutFlowchart(c, outer)

	l := &flowLayout{W: ol.W, H: ol.H, Nodes: map[string]ui.Rect{}}
	for _, n := range f.Nodes {
		if topOf[n.ID] != "" {
			continue
		}
		if r, ok := ol.Nodes[n.ID]; ok {
			l.Nodes[n.ID] = r
		}
	}
	for _, g := range tops {
		p := parts[g.ID]
		gr, ok := ol.Nodes[groupNodePrefix+g.ID]
		if !ok {
			continue
		}
		l.Frames = append(l.Frames, flowFrame{Group: g, Rect: gr})
		// The block's own layout starts at its padding; the title strip sits
		// above it, inside the box the outer layout gave.
		offX, offY := gr.X, gr.Y+frameTitleH
		for nid, r := range p.layout.Nodes {
			l.Nodes[nid] = ui.Rect{X: offX + r.X, Y: offY + r.Y, W: r.W, H: r.H}
		}
		for _, fr := range p.layout.Frames {
			l.Frames = append(l.Frames, flowFrame{Group: fr.Group, Rect: ui.Rect{
				X: offX + fr.Rect.X, Y: offY + fr.Rect.Y, W: fr.Rect.W, H: fr.Rect.H,
			}})
		}
		for _, e := range p.layout.Edges {
			ep := e
			ep.Pts = shiftPoints(e.Pts, offX, offY)
			ep.Label = ui.Point{X: e.Label.X + offX, Y: e.Label.Y + offY}
			l.Edges = append(l.Edges, ep)
		}
	}
	// Edges between blocks: the two members are far apart now, so the line
	// leaves each one on the side facing the other and meets in the gap. An end
	// that names a block resolves to that block's box.
	rectOf := func(id string) (ui.Rect, bool) {
		if r, ok := l.Nodes[id]; ok {
			return r, true
		}
		for cur := f.groupByID(id); cur != nil; cur = f.groupByID(cur.Parent) {
			if r, ok := ol.Nodes[groupNodePrefix+cur.ID]; ok {
				return r, true
			}
			if cur.Parent == "" {
				break
			}
		}
		return ui.Rect{}, false
	}
	for _, e := range f.Edges {
		if unitOf(e.From) == unitOf(e.To) {
			continue
		}
		from, okF := rectOf(e.From)
		to, okT := rectOf(e.To)
		if !okF || !okT {
			continue
		}
		ep := flowEdgePath{Edge: e, Pts: groupEdgePoints(from, to)}
		if e.Label != "" {
			ep.LabelW, ep.LabelH = measureLines(c, e.Label, flowEdgeFontSkin)
			if at, ok := longestSegmentMidpoint(ep.Pts); ok {
				ep.Label = placeEdgeLabel(at, ep.LabelW, ep.LabelH, l.Nodes)
			}
		}
		l.Edges = append(l.Edges, ep)
	}
	for _, n := range f.Nodes {
		if r, ok := l.Nodes[n.ID]; ok {
			l.NodeList = append(l.NodeList, flowNodeBox{Node: n, Rect: r})
		}
	}
	maxX, maxY := l.W, l.H
	grow := func(x, y float32) {
		if x > maxX {
			maxX = x
		}
		if y > maxY {
			maxY = y
		}
	}
	for _, fr := range l.Frames {
		grow(fr.Rect.X+fr.Rect.W+flowPad, fr.Rect.Y+fr.Rect.H+flowPad)
	}
	for _, ep := range l.Edges {
		for _, pt := range ep.Pts {
			grow(pt.X+flowPad, pt.Y+flowPad)
		}
		if ep.LabelW > 0 {
			grow(ep.Label.X+ep.LabelW/2+flowPad, ep.Label.Y+ep.LabelH/2+flowPad)
		}
	}
	l.W, l.H = maxX, maxY
	return l
}

// groupEdgePoints joins two members of different blocks: it leaves each on the
// side that faces the other and runs through the gap between the boxes.
func groupEdgePoints(from, to ui.Rect) []ui.Point {
	cx1, cy1 := from.X+from.W/2, from.Y+from.H/2
	cx2, cy2 := to.X+to.W/2, to.Y+to.H/2
	dx, dy := cx2-cx1, cy2-cy1
	if absF(dx) >= absF(dy) {
		fromX, toX := from.X+from.W, to.X
		if dx < 0 {
			fromX, toX = from.X, to.X+to.W
		}
		mid := (fromX + toX) / 2
		return []ui.Point{
			{X: fromX, Y: cy1},
			{X: mid, Y: cy1},
			{X: mid, Y: cy2},
			{X: toX, Y: cy2},
		}
	}
	fromY, toY := from.Y+from.H, to.Y
	if dy < 0 {
		fromY, toY = from.Y, to.Y+to.H
	}
	mid := (fromY + toY) / 2
	return []ui.Point{
		{X: cx1, Y: fromY},
		{X: cx1, Y: mid},
		{X: cx2, Y: mid},
		{X: cx2, Y: toY},
	}
}

func shiftPoints(pts []ui.Point, dx, dy float32) []ui.Point {
	out := make([]ui.Point, len(pts))
	for i, p := range pts {
		out[i] = ui.Point{X: p.X + dx, Y: p.Y + dy}
	}
	return out
}

// dirOr prefers a block's own direction over the diagram's.
func dirOr(own, diagram string) string {
	if own != "" {
		return own
	}
	return diagram
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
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
