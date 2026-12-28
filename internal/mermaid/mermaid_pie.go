package mermaid

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type pieSlice struct {
	Label string
	Value float64
}

type pieChart struct {
	Title    string
	ShowData bool
	Slices   []pieSlice
}

func parsePie(lines []string) (*pieChart, error) {
	p := &pieChart{}
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if line == "showData" || line == "showData true" {
			p.ShowData = true
			continue
		}
		if strings.HasPrefix(strings.ToLower(line), "title ") {
			p.Title = strings.TrimSpace(line[len("title "):])
			continue
		}
		label, value, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("饼图行格式应为 \"标签\": 数值：%s", line)
		}
		label = strings.Trim(strings.TrimSpace(label), `"'`)
		n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("饼图数值无效：%s", line)
		}
		if label == "" {
			return nil, fmt.Errorf("饼图标签不能为空")
		}
		p.Slices = append(p.Slices, pieSlice{Label: label, Value: n})
	}
	if len(p.Slices) == 0 {
		return nil, fmt.Errorf("饼图没有数据")
	}
	return p, nil
}

func piePalette(t *ui.Theme) []style.Color {
	return []style.Color{
		t.Accent,
		t.Success,
		t.Warning,
		t.Danger,
		style.RGB(0x8e, 0x7c, 0xf0),
		style.RGB(0x2a, 0xb6, 0xc2),
		t.TextMuted,
	}
}

const (
	piePad    float32 = 18
	pieRadius float32 = 85
	pieRow    float32 = 22
)

// pieSize measures the canvas a pie needs: the chart plus the widest legend
// label and enough rows for every slice, so a long label or a tall legend is
// never clipped by a fixed 430x230 box.
func pieSize(pie *pieChart) (w, h float32) {
	total := 0.0
	for _, s := range pie.Slices {
		total += s.Value
	}
	var legendW float32
	for _, s := range pie.Slices {
		label := s.Label
		if pie.ShowData {
			label += fmt.Sprintf("  %.0f (%.0f%%)", s.Value, s.Value/total*100)
		}
		lw, _ := measureLines(label, 11.5)
		if lw > legendW {
			legendW = lw
		}
	}
	titleH := float32(0)
	if pie.Title != "" {
		_, th := measureLines(pie.Title, 13)
		titleH = th + 8
	}
	legendX := piePad + pieRadius*2 + 16
	w = legendX + legendW + piePad
	if w < 430 {
		w = 430
	}
	h = piePad*2 + pieRadius*2
	if m := titleH + 20 + float32(len(pie.Slices))*pieRow + piePad; m > h {
		h = m
	}
	if h < 230 {
		h = 230
	}
	return w, h
}

func drawPie(p *ui.Painter, r ui.Rect, pie *pieChart, t *ui.Theme) {
	total := 0.0
	for _, s := range pie.Slices {
		total += s.Value
	}
	if total <= 0 {
		return
	}
	cx, cy := r.X+piePad+pieRadius, r.Y+piePad+pieRadius+10
	radius := pieRadius
	angle := -math.Pi / 2
	colors := piePalette(t)
	for i, s := range pie.Slices {
		sweep := 2 * math.Pi * s.Value / total
		path := ui.Path{}
		path.MoveTo(cx, cy)
		steps := 48
		for j := 0; j <= steps; j++ {
			a := angle + sweep*float64(j)/float64(steps)
			path.LineTo(cx+radius*float32(math.Cos(a)), cy+radius*float32(math.Sin(a)))
		}
		path.Close()
		color := colors[i%len(colors)]
		p.FillPath(&path, color)
		p.StrokePath(&path, 1, t.Background)
		angle += sweep
	}
	if pie.Title != "" {
		p.Text(p.ShapeText(pie.Title, style.FontSize(13), 0), r.X+piePad, r.Y+8, t.Text)
	}
	legendX := r.X + piePad + pieRadius*2 + 16
	ly := r.Y + piePad + 4
	for i, s := range pie.Slices {
		color := colors[i%len(colors)]
		p.Fill(ui.Rect{X: legendX, Y: ly + 3, W: 10, H: 10}, color, 2)
		label := s.Label
		if pie.ShowData {
			label += fmt.Sprintf("  %.0f (%.0f%%)", s.Value, s.Value/total*100)
		}
		p.Text(p.ShapeText(label, style.FontSize(11.5), 0), legendX+18, ly, t.Text)
		ly += pieRow
	}
}
