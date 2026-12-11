package mermaid

import "github.com/egoist/mygo/ui"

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
