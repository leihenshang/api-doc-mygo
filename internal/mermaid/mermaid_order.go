package mermaid

import (
	"sort"
	"strconv"

	"github.com/egoist/mygo/ui"
)

// 路线二（dagre 级布局）的排序层：长边虚拟节点 + barycenter 多轮迭代 +
// 交叉计数择优。设计依据 doc/api-doc-mygo设计文档/Mermaid渲染方案.md 第 4 节。
//
// 一条跨 N 层的边在中间各层插入“虚拟节点”，排序时它们与其他节点一样参与
// 中值计算——这正是长边此前“看不见”的根治方案：merge/fork 的拉扯通过链
// 上的虚拟节点逐层传导，而不是靠逐案加权补丁。

// orderNode 是排序阶段的一个成员：真实节点，或一条长边链上的虚拟节点。
type orderNode struct {
	id   string // 虚拟节点是 "from\x00to\x00rank"，真实节点是自身 ID
	real *flowNode
	// chain 是该虚拟节点所属的长边链：链上每一层一个成员，rank 从 from
	// 侧到 to 侧递增。真实节点为 nil。
	chain *edgeChain
	// chainIdx 是本成员在 chain.members 里的下标。
	chainIdx int
}

// edgeChain 是一条被虚拟节点拆开的长边（from→to 跨多层）。
type edgeChain struct {
	from, to *flowNode
	// members 按层序：members[0] 占 fromRank+1 层…最后占 toRank-1 层。
	members []*orderNode
}

// orderGraph 是排序阶段的分层结构：layer r 的成员（真实 + 虚拟）。
type orderGraph struct {
	layers [][]*orderNode
	byID   map[string]*orderNode
	// edges 是所有相邻层之间的 (from, to) 有序对，其中长边只保留相邻
	// 段：from→v1、v1→v2、…、vLast→to。交叉计数与中值都基于它。
	edges [][2]string
	// rankOfID is the layer index every member sits on, built once so the
	// crossing count and the sweeps do not rescan the layers for it.
	rankOfID map[string]int
	// in/out are adjacency lists for the sweeps: the neighbours to the
	// previous / next layer.
	in, out []map[string][]string
	// groupOf 与 order 保持 subgraph 成员聚集（与旧实现相同的语义）。
	groupOf map[string]int
}

// buildOrderGraph 把已分层的真实节点与长边链装进排序结构。
func buildOrderGraph(f *flowchart, rank map[string]int, layers [][]*flowNode) *orderGraph {
	g := &orderGraph{byID: map[string]*orderNode{}}
	for _, layer := range layers {
		var row []*orderNode
		for _, n := range layer {
			on := &orderNode{id: n.ID, real: n}
			g.byID[n.ID] = on
			row = append(row, on)
		}
		g.layers = append(g.layers, row)
	}
	// 长边（跨 >1 层且非自环）拆成链，虚拟节点落进中间层。
	for _, e := range f.Edges {
		if e.From == e.To {
			continue
		}
		r1, r2 := rank[e.From], rank[e.To]
		if r2 < r1 { // backward edge 走外侧通道，不参与链拆分
			continue
		}
		span := r2 - r1
		if span < 2 {
			continue
		}
		ch := &edgeChain{from: f.ByID[e.From], to: f.ByID[e.To]}
		for r := r1 + 1; r < r2; r++ {
			on := &orderNode{
				id:       e.From + "\x00" + e.To + "\x00" + strconv.Itoa(r),
				chain:    ch,
				chainIdx: len(ch.members),
			}
			ch.members = append(ch.members, on)
			g.byID[on.id] = on
			g.layers[r] = append(g.layers[r], on)
		}
	}
	// 相邻段：真实边保持原样，长边按链分段。
	for _, e := range f.Edges {
		if e.From == e.To {
			continue
		}
		r1, r2 := rank[e.From], rank[e.To]
		if r2 < r1 {
			g.edges = append(g.edges, [2]string{e.From, e.To})
			continue
		}
		if r2-r1 < 2 {
			g.edges = append(g.edges, [2]string{e.From, e.To})
			continue
		}
		var prev = e.From
		chID := e.From + "\x00" + e.To + "\x00"
		for r := r1 + 1; r < r2; r++ {
			id := chID + strconv.Itoa(r)
			g.edges = append(g.edges, [2]string{prev, id})
			prev = id
		}
		g.edges = append(g.edges, [2]string{prev, e.To})
	}
	g.buildIndex()
	return g
}

// buildIndex snapshots the layer of every member and the in/out adjacency
// lists, so crossings() and sweep() do constant-time lookups per edge instead
// of rescanning the whole graph for every pair or neighbour.
func (g *orderGraph) buildIndex() {
	g.rankOfID = make(map[string]int, len(g.byID))
	g.in = make([]map[string][]string, len(g.layers))
	g.out = make([]map[string][]string, len(g.layers))
	for r, row := range g.layers {
		g.in[r] = make(map[string][]string, len(row))
		g.out[r] = make(map[string][]string, len(row))
		for _, on := range row {
			g.rankOfID[on.id] = r
		}
	}
	nextIn := make([]map[string][]string, len(g.layers))
	for i := range g.layers {
		nextIn[i] = map[string][]string{}
	}
	for _, e := range g.edges {
		a, b := e[0], e[1]
		if ra, ok := g.rankOfID[a]; ok && ra+1 < len(g.layers) {
			if rb, ok := g.rankOfID[b]; ok && rb == ra+1 {
				nextIn[rb][b] = append(nextIn[rb][b], a)
				g.out[ra][a] = append(g.out[ra][a], b)
			}
		}
	}
	// A backward edge's endpoints sit on different layers in reverse order;
	// it is not part of the adjacent-layer barycenter pass.
	for r := range g.layers {
		g.in[r] = nextIn[r]
	}
}

// crossings 统计相邻两层之间同层内的交叉数：对每对共享层位的边 (a→b),
// (c→d)，若 a、c 在同层且 b、d 在同层而顺序相反，记一次交叉。backward 边
// 的两端可能同层或隔层反向，跳过不在此层配对的情况即可。
func (g *orderGraph) crossings() int {
	pos := map[string]int{}
	for _, row := range g.layers {
		for i, on := range row {
			pos[on.id] = i
		}
	}
	// Group the adjacent-layer edges by (source rank, target rank) once, so a
	// dense graph does not test every pair of unrelated edges.
	type key struct{ ra, rb int }
	byPair := map[key][]int{}
	for i, e := range g.edges {
		a, b := e[0], e[1]
		if _, ok := pos[a]; !ok {
			continue
		}
		if _, ok := pos[b]; !ok {
			continue
		}
		ra, oka := g.rankOfID[a]
		rb, okb := g.rankOfID[b]
		if !oka || !okb {
			continue
		}
		byPair[key{ra, rb}] = append(byPair[key{ra, rb}], i)
	}
	total := 0
	for _, idxs := range byPair {
		for ii := 0; ii < len(idxs); ii++ {
			i := idxs[ii]
			a, b := g.edges[i][0], g.edges[i][1]
			pa, pb := pos[a], pos[b]
			for jj := ii + 1; jj < len(idxs); jj++ {
				j := idxs[jj]
				c, d := g.edges[j][0], g.edges[j][1]
				if (pa < pos[c]) != (pb < pos[d]) {
					total++
				}
			}
		}
	}
	return total
}

// rankOf answers id's layer index; built once by buildIndex.
func (g *orderGraph) rankOf(id string) int {
	if r, ok := g.rankOfID[id]; ok {
		return r
	}
	return -1
}

// sweep 按方向做一轮 barycenter 排序：down=true 从第 1 层向下扫，false 从
// 倒数第 2 层向上扫。无邻居的成员保持当前位次。
func (g *orderGraph) sweep(down bool) {
	posIn := func(row []*orderNode) map[string]int {
		m := map[string]int{}
		for i, on := range row {
			m[on.id] = i
		}
		return m
	}
	r0, r1, step := 1, len(g.layers)-1, 1
	if !down {
		r0, r1, step = len(g.layers)-2, 0, -1
	}
	for r := r0; step > 0 && r <= r1 || step < 0 && r >= r1; r += step {
		adjRow := r - 1
		if !down {
			adjRow = r + 1
		}
		if adjRow < 0 || adjRow >= len(g.layers) {
			continue
		}
		adj := posIn(g.layers[adjRow])
		cur := posIn(g.layers[r])
		key := func(on *orderNode) float32 {
			var sum, cnt float32
			if down {
				for _, nb := range g.in[r][on.id] {
					if p, ok := adj[nb]; ok {
						sum += float32(p)
						cnt++
					}
				}
			} else {
				for _, nb := range g.out[r][on.id] {
					if p, ok := adj[nb]; ok {
						sum += float32(p)
						cnt++
					}
				}
			}
			if cnt == 0 {
				return float32(cur[on.id])
			}
			return sum / cnt
		}
		sort.SliceStable(g.layers[r], func(i, j int) bool {
			ka, kb := key(g.layers[r][i]), key(g.layers[r][j])
			if ka != kb {
				return ka < kb
			}
			// 平局按群组聚集，保持 subgraph 成员相邻。
			if g.groupOf != nil {
				ga, gb := g.groupOf[g.layers[r][i].id], g.groupOf[g.layers[r][j].id]
				if ga != gb {
					return ga < gb
				}
			}
			return cur[g.layers[r][i].id] < cur[g.layers[r][j].id]
		})
	}
}

// orderByCrossings 跑多轮正反 barycenter，每轮后统计交叉，取交叉最少的一
// 个序。返回每个真实节点在其层内的最终下标。
func (g *orderGraph) orderByCrossings() {
	best := g.cloneLayers()
	bestCross := g.crossings()
	for round := 0; round < 4; round++ {
		g.sweep(true)
		g.sweep(false)
		g.sweep(true)
		if c := g.crossings(); c < bestCross {
			bestCross = c
			best = g.cloneLayers()
		}
		if bestCross == 0 {
			break
		}
	}
	g.restoreLayers(best)
}

func (g *orderGraph) cloneLayers() [][]*orderNode {
	out := make([][]*orderNode, len(g.layers))
	for r, row := range g.layers {
		out[r] = append([]*orderNode(nil), row...)
	}
	return out
}

func (g *orderGraph) restoreLayers(from [][]*orderNode) {
	for r := range g.layers {
		g.layers[r] = from[r]
	}
}

// applyOrder 把排序结果写回 layers（真实节点层，虚拟节点被丢弃，长边由
// 布局层的 flowEdgePoints 照常路由）。
func (g *orderGraph) applyOrder(layers [][]*flowNode) {
	for r, row := range g.layers {
		layer := make([]*flowNode, 0, len(row))
		for _, on := range row {
			if on.real != nil {
				layer = append(layer, on.real)
			}
		}
		layers[r] = layer
	}
}

// alignVerticalByPriority 是 Brandes–Köpf priority 方法的简化实现，用于垂
// 直布局的横向坐标：第 0 层按层宽居中落下；从第 1 层起，按“声源强度”排序
// 逐个认领位置——目标是前驱中心的均值（多前驱时）。已放置的低优先级成员
// 会被推向旁边（保持层内顺序），不会被跨越。无前驱的成员最后填空。
// 结果写进 rects（Y 用 layerY[r] 按层高居中）。
//
// 返回 dropped：被挤得离父太远的组，改为贴父下沉半层（错层显示），调用
// 方把它们的 Y 加上 dy。
// droppedGroup 记录一个被挤离父节点的组：它不横向让位，而是下沉到层 r
// 与 r+1 之间的一条独立「错层带」里，挂在父节点正下方。调用方负责按带
// 高重排后续层并放置成员。
type droppedGroup struct {
	id string
	// layer 是组所在的原层号；height 是组内最高成员的高度。
	layer  int
	height float32
}

func alignVerticalByPriority(f *flowchart, layers [][]*flowNode, rank map[string]int,
	sizes map[string]ui.Point, rects map[string]ui.Rect, layerY []float32, gap float32) []droppedGroup {
	in, _ := f.adjacency()
	var dropped []droppedGroup
	for r, layer := range layers {
		if len(layer) == 0 {
			continue
		}
		layerH := float32(0)
		for _, n := range layer {
			if h := sizes[n.ID].Y; h > layerH {
				layerH = h
			}
		}
		yFor := func(n *flowNode) float32 { return layerY[r] + (layerH-sizes[n.ID].Y)/2 }
		// 第 0 层：在以 0 为中心的坐标系里从左排开（收尾统一平移）。
		if r == 0 {
			var w float32
			for _, n := range layer {
				w += sizes[n.ID].X
			}
			w += gap * float32(len(layer)-1)
			x := -w / 2
			for _, n := range layer {
				nw := sizes[n.ID].X
				rects[n.ID] = ui.Rect{X: x, Y: yFor(n), W: nw, H: sizes[n.ID].Y}
				x += nw + gap
			}
			continue
		}
		// 声源强度：多前驱强于少前驱；前驱越近权重越高（链续优先）。
		type claim struct {
			n     *flowNode
			score float32
			goal  float32 // 前驱中心均值
			has   bool
		}
		claims := make([]claim, len(layer))
		for i, n := range layer {
			claims[i] = claim{n: n}
			var sum float32
			var cnt float32
			for _, e := range in[n.ID] {
				if rank[e.From] >= rank[n.ID] {
					continue
				}
				pr, ok := rects[e.From]
				if !ok {
					continue
				}
				d := rank[n.ID] - rank[e.From]
				if d < 1 {
					d = 1
				}
				claims[i].score += 1 / float32(d)
				sum += pr.X + pr.W/2
				cnt++
			}
			if cnt > 0 {
				claims[i].has = true
				claims[i].goal = sum / cnt
			}
		}
		sort.SliceStable(claims, func(i, j int) bool { return claims[i].score > claims[j].score })
		// 同一目标（同一前驱群）的成员作为一组：整组围绕 goal 对称展开，
		// 组按 goal 排序后从左到右解冲突。一个扇出的孩子们因此居中挂在
		// 父节点下方，而不是逐个向右级联堆叠。
		type block struct {
			goal float32
			w    float32
			ids  []string
		}
		var blocks []block
		byGoal := map[float32]int{}
		// 组内间距（与下方展开时一致：舒适下限 + 5/6 gap）。
		inGap := gap * 5 / 6
		if inGap < 44 {
			inGap = 44
		}
		for i := range claims {
			if !claims[i].has {
				continue
			}
			gi, ok := byGoal[claims[i].goal]
			if !ok {
				gi = len(blocks)
				byGoal[claims[i].goal] = gi
				blocks = append(blocks, block{goal: claims[i].goal})
			}
			b := &blocks[gi]
			if len(b.ids) > 0 {
				b.w += inGap
			}
			b.w += sizes[claims[i].n.ID].X
			b.ids = append(b.ids, claims[i].n.ID)
		}
		// 组间比常规 gap 松：不同父的组之间留出明显的分界。
		outGap := gap * 5 / 3
		sort.SliceStable(blocks, func(i, j int) bool {
			return blocks[i].goal-blocks[i].w/2 < blocks[j].goal-blocks[j].w/2
		})
		placedID := map[string]float32{}
		var prevEnd float32
		havePrev := false
		// 第一遍：按 goal 排序、从左到右解冲突（右推）。
		starts := make([]float32, len(blocks))
		for bi := range blocks {
			b := &blocks[bi]
			start := b.goal - b.w/2
			if havePrev && start < prevEnd+outGap {
				start = prevEnd + outGap
			}
			starts[bi] = start
			prevEnd = start + b.w
			havePrev = true
		}
		// 第二遍：向各自 goal 回拉——组仍按序排列、不与前组重叠，但尽量
		// 挪回自己的父节点下方，避免被上一组一路推到画布边缘。回拉后仍
		// 离父超过阈值的组，改为「贴父 + 下沉半层」：横向挤不下时宁可
		// 占一条半层带，也不把分组推到画布边缘看不清。
		for bi := 1; bi < len(blocks); bi++ {
			want := blocks[bi].goal - blocks[bi].w/2
			floor := starts[bi-1] + blocks[bi-1].w + outGap
			if want < floor {
				want = floor
			}
			if want < starts[bi] {
				shift := starts[bi] - want
				for bj := bi; bj < len(blocks); bj++ {
					starts[bj] -= shift
				}
			}
		}
		const dropAway = 120 // 组中心偏离父中心超过此值即下沉
		droppedBlocks := map[int]bool{}
		for bi := range blocks {
			b := &blocks[bi]
			center := starts[bi] + b.w/2
			if absF(center-b.goal) > dropAway {
				// 贴父放置：横向可与未下沉的组交叠（它将坐进独立的
				// 错层带）；与同样下沉的前一组仍按序右推避免同带重叠。
				newStart := b.goal - b.w/2
				for bj := 0; bj < bi; bj++ {
					if droppedBlocks[bj] {
						over := starts[bj] + blocks[bj].w + outGap
						if newStart < over {
							newStart = over
						}
					}
				}
				starts[bi] = newStart
				droppedBlocks[bi] = true
				h := float32(0)
				for _, id := range b.ids {
					if sh := sizes[id].Y; sh > h {
						h = sh
					}
				}
				for _, id := range b.ids {
					dropped = append(dropped, droppedGroup{id: id, layer: r, height: h})
				}
			}
		}
		for bi := range blocks {
			b := &blocks[bi]
			start := starts[bi]
			for _, id := range b.ids {
				placedID[id] = start
				start += sizes[id].X + inGap
			}
		}
		// 无前驱的成员填在所有组的右侧。
		for i := range claims {
			if claims[i].has {
				continue
			}
			x := float32(0)
			if havePrev {
				x = prevEnd + gap
			}
			placedID[claims[i].n.ID] = x
			prevEnd = x + sizes[claims[i].n.ID].X
			havePrev = true
		}
		for _, n := range layer {
			rects[n.ID] = ui.Rect{X: placedID[n.ID], Y: yFor(n), W: sizes[n.ID].X, H: sizes[n.ID].Y}
		}
	}
	// 收尾：把以 0 为中心的坐标系平移到 flowPad 起。
	minX := float32(1 << 30)
	for _, r := range rects {
		if r.X < minX {
			minX = r.X
		}
	}
	if minX == float32(1<<30) {
		return dropped
	}
	dx := -minX + flowPad
	for id, r := range rects {
		r.X += dx
		rects[id] = r
	}
	return dropped
}
