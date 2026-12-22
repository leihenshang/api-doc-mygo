package mermaid

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	seqPad      float32 = 18
	seqGap      float32 = 30
	seqHeaderH  float32 = 32
	seqRow      float32 = 34
	seqNoteFont float32 = 11.5
)

type seqColumn struct {
	P      *seqParticipant
	X      float32 // left
	W      float32
	Center float32
	Header ui.Rect
}

type seqEventLayout struct {
	Ev     *seqEvent
	Y      float32
	X1, X2 float32
	TextW  float32
	TextH  float32
	Note   ui.Rect
}

type seqDivider struct {
	Y     float32
	Label string
}

type seqFrame struct {
	Kind, Label string
	Top, Bottom float32
	Depth       int
	Else        []seqDivider
}

type seqLayout struct {
	W, H      float32
	Columns   []seqColumn
	Events    []seqEventLayout
	Frames    []seqFrame
	LifeTop   float32
	LifeBot   float32
	HeaderTop float32
}

func layoutSequence(s *sequenceDiagram) *seqLayout {
	c := ui.Current()
	widths := make([]float32, len(s.Participants))
	for i, p := range s.Participants {
		w, _ := measureLines(p.Label, 12.5)
		widths[i] = w + 28
		if widths[i] < 86 {
			widths[i] = 86
		}
	}
	cols := make([]seqColumn, len(s.Participants))
	x := seqPad
	for i, p := range s.Participants {
		cols[i] = seqColumn{P: p, X: x, W: widths[i], Center: x + widths[i]/2}
		x += widths[i] + seqGap
	}
	contentW := x - seqGap - seqPad
	headerTop := seqPad
	headerBottom := headerTop + seqHeaderH
	for i := range cols {
		cols[i].Header = ui.Rect{X: cols[i].X, Y: headerTop, W: cols[i].W, H: seqHeaderH}
	}
	colByID := map[string]int{}
	for i, col := range cols {
		colByID[col.P.ID] = i
	}

	layout := &seqLayout{Columns: cols, HeaderTop: headerTop, LifeTop: headerBottom}
	y := headerBottom + 26
	var stack []int
	maxRight := seqPad + contentW

	for _, ev := range s.Events {
		el := seqEventLayout{Ev: ev, Y: y}
		switch ev.Kind {
		case seqBlockStart:
			layout.Frames = append(layout.Frames, seqFrame{
				Kind: ev.Block, Label: ev.Text, Top: y - 8, Depth: len(stack),
			})
			stack = append(stack, len(layout.Frames)-1)
			y += 16
		case seqBlockElse:
			if len(stack) > 0 {
				fi := stack[len(stack)-1]
				layout.Frames[fi].Else = append(layout.Frames[fi].Else, seqDivider{Y: y, Label: ev.Text})
			}
			y += 14
		case seqBlockEnd:
			if len(stack) > 0 {
				fi := stack[len(stack)-1]
				layout.Frames[fi].Bottom = y + 4
				stack = stack[:len(stack)-1]
			}
			y += 12
		case seqNote:
			el.Note = noteRect(ev, cols, colByID, y)
			l := c.ShapeText(ev.Text, style.FontSize(seqNoteFont), el.Note.W-16)
			el.TextW, el.TextH = l.Width, l.Height
			h := el.TextH + 16
			if h < 30 {
				h = 30
			}
			el.Note.H = h
			el.X1 = cols[colByID[ev.From]].Center
			el.X2 = el.X1
			if ev.To != "" {
				el.X2 = cols[colByID[ev.To]].Center
			}
			y += h + 12
			if el.Note.X+el.Note.W > maxRight {
				maxRight = el.Note.X + el.Note.W
			}
		default:
			el.X1 = cols[colByID[ev.From]].Center
			el.X2 = cols[colByID[ev.To]].Center
			el.TextW, el.TextH = measureLines(ev.Text, 11.5)
			if ev.From == ev.To {
				el.TextW += 12
			}
			y += seqRow
		}
		layout.Events = append(layout.Events, el)
		if ev.Kind == seqMessage {
			right := (el.X1+el.X2)/2 + el.TextW/2
			if ev.From == ev.To {
				right = el.X1 + 58
			}
			if right > maxRight {
				maxRight = right
			}
		}
	}
	layout.LifeBot = y - 4
	layout.H = y + seqPad
	layout.W = maxRight + seqPad
	return layout
}

func noteRect(ev *seqEvent, cols []seqColumn, colByID map[string]int, y float32) ui.Rect {
	from := cols[colByID[ev.From]]
	switch ev.NoteAt {
	case seqNoteLeft:
		return ui.Rect{X: maxFloat(seqPad, from.X-130), Y: y - 4, W: 120}
	case seqNoteRight:
		return ui.Rect{X: from.X + from.W + 10, Y: y - 4, W: 120}
	default:
		to := from
		if ev.To != "" {
			to = cols[colByID[ev.To]]
		}
		if to.X < from.X {
			from, to = to, from
		}
		return ui.Rect{X: from.X, Y: y - 4, W: to.X + to.W - from.X}
	}
}
