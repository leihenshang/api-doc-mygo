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

func drawPie(p *ui.Painter, r ui.Rect, pie *pieChart, t *ui.Theme) {
	total := 0.0
	for _, s := range pie.Slices {
		total += s.Value
	}
	if total <= 0 {
		return
	}
	cx, cy := r.X+110, r.Y+105
	radius := float32(85)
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
		p.Text(p.ShapeText(pie.Title, style.FontSize(13), 0), r.X+20, r.Y+8, t.Text)
	}
	ly := r.Y + 24
	for i, s := range pie.Slices {
		color := colors[i%len(colors)]
		p.Fill(ui.Rect{X: r.X + 220, Y: ly + 3, W: 10, H: 10}, color, 2)
		label := s.Label
		if pie.ShowData {
			label += fmt.Sprintf("  %.0f (%.0f%%)", s.Value, s.Value/total*100)
		}
		p.Text(p.ShapeText(label, style.FontSize(11.5), 0), r.X+238, ly, t.Text)
		ly += 22
	}
}
