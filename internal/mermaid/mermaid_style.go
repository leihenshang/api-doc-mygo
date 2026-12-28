package mermaid

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
)

// mermaid_style.go holds the CSS-like style layer Mermaid writes as
// `style node ...`, `classDef`, `class`, and `linkStyle ...`. The renderer only
// draws geometry, so the honest subset is colour, text colour, stroke width
// and dashed strokes; everything else is ignored without failing the diagram.

// parseFlowClassDef records `className fill:#f9f,stroke:#333,stroke-width:2px`.
func parseFlowClassDef(defs map[string]*flowStyle, rest string) {
	name, props, ok := strings.Cut(strings.TrimSpace(rest), " ")
	if !ok || name == "" {
		return
	}
	st := parseFlowStyle(props)
	if st == nil {
		return
	}
	defs[name] = mergeFlowStyle(defs[name], st)
}

// parseFlowClassAssign records `X,Y className`.
func parseFlowClassAssign(classes map[string]string, rest string) {
	rest = strings.TrimSpace(rest)
	i := strings.LastIndexAny(rest, " \t")
	if i < 0 {
		return
	}
	idsPart, cls := rest[:i], strings.TrimSpace(rest[i+1:])
	if cls == "" {
		return
	}
	for _, id := range splitFlowClassList(idsPart) {
		classes[id] = cls
	}
}

// splitFlowClassList reads the comma-separated node ids of a `class` line.
// Mermaid also accepts a trailing `:::` form on nodes elsewhere, but the flat
// `class` directive is the common one and this matches it.
func splitFlowClassList(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// parseLinkStyleIndexes reads `0,2` or `default`; default selects every edge.
func parseLinkStyleIndexes(rangePart string, n int) []int {
	rangePart = strings.TrimSpace(rangePart)
	if rangePart == "default" {
		out := make([]int, n)
		for i := range out {
			out[i] = i
		}
		return out
	}
	var out []int
	for _, part := range strings.Split(rangePart, ",") {
		i, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || i < 0 || i >= n {
			continue
		}
		out = append(out, i)
	}
	return out
}

// parseFlowStyle parses `key:value,key:value` into the subset the renderer
// honours. It returns nil when nothing usable was found.
func parseFlowStyle(props string) *flowStyle {
	st := &flowStyle{}
	for _, part := range strings.Split(props, ",") {
		key, val, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.TrimSpace(val)
		switch key {
		case "fill":
			if c, ok := parseCSSColor(val); ok {
				st.Fill, st.HasFill = c, true
			}
		case "stroke":
			if c, ok := parseCSSColor(val); ok {
				st.Stroke, st.HasStroke = c, true
			}
		case "color", "textcolor":
			if c, ok := parseCSSColor(val); ok {
				st.Text, st.HasText = c, true
			}
		case "stroke-width":
			if w, ok := parseCSSLength(val); ok && w > 0 {
				st.LineWidth = w
			}
		case "stroke-dasharray":
			st.Dash = val != "" && val != "none" && val != "0"
		}
	}
	if !st.HasFill && !st.HasStroke && !st.HasText && st.LineWidth == 0 && !st.Dash {
		return nil
	}
	return st
}

// mergeFlowStyle layers over onto base, with over's set fields winning. A nil
// base starts from an empty style.
func mergeFlowStyle(base, over *flowStyle) *flowStyle {
	if over == nil {
		return base
	}
	out := &flowStyle{}
	if base != nil {
		*out = *base
	}
	if over.HasFill {
		out.Fill, out.HasFill = over.Fill, true
	}
	if over.HasStroke {
		out.Stroke, out.HasStroke = over.Stroke, true
	}
	if over.HasText {
		out.Text, out.HasText = over.Text, true
	}
	if over.LineWidth > 0 {
		out.LineWidth = over.LineWidth
	}
	if over.Dash {
		out.Dash = true
	}
	return out
}

// parseCSSLength reads a CSS length such as `2`, `2px`, or `1.5px`.
func parseCSSLength(v string) (float32, bool) {
	v = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(v)), "px")
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 32)
	if err != nil || f <= 0 || f > 20 {
		return 0, false
	}
	return float32(f), true
}

// cssNamedColors is the common subset of CSS colour keywords Mermaid examples
// use. A full table is not worth the bytes; unknown names fall back to default.
var cssNamedColors = map[string][3]uint8{
	"black":     {0, 0, 0},
	"white":     {255, 255, 255},
	"red":       {255, 0, 0},
	"green":     {0, 128, 0},
	"blue":      {0, 0, 255},
	"yellow":    {255, 255, 0},
	"orange":    {255, 165, 0},
	"purple":    {128, 0, 128},
	"gray":      {128, 128, 128},
	"grey":      {128, 128, 128},
	"lightgray": {211, 211, 211},
	"darkgray":  {169, 169, 169},
	"pink":      {255, 192, 203},
	"cyan":      {0, 255, 255},
	"teal":      {0, 128, 128},
	"navy":      {0, 0, 128},
	"lime":      {0, 255, 0},
}

// parseCSSColor reads `#rgb`, `#rrggbb`, `rgb(r,g,b)`, or a named colour.
// `transparent` and `none` are rejected so the theme default wins.
func parseCSSColor(v string) (s.Color, bool) {
	v = strings.TrimSpace(v)
	lower := strings.ToLower(v)
	if lower == "" || lower == "none" || lower == "transparent" {
		return s.Color{}, false
	}
	if strings.HasPrefix(lower, "#") {
		if len(lower) == 4 {
			// #rgb expands to #rrggbb
			lower = "#" + string([]byte{lower[1], lower[1], lower[2], lower[2], lower[3], lower[3]})
		}
		if len(lower) != 7 {
			return s.Color{}, false
		}
		for _, r := range lower[1:] {
			if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
				return s.Color{}, false
			}
		}
		return s.Hex(lower), true
	}
	if strings.HasPrefix(lower, "rgb(") && strings.HasSuffix(lower, ")") {
		parts := strings.Split(lower[4:len(lower)-1], ",")
		if len(parts) == 3 {
			var rgb [3]uint8
			for i, part := range parts {
				n, err := strconv.Atoi(strings.TrimSpace(part))
				if err != nil || n < 0 || n > 255 {
					return s.Color{}, false
				}
				rgb[i] = uint8(n)
			}
			return s.RGB(rgb[0], rgb[1], rgb[2]), true
		}
		return s.Color{}, false
	}
	if rgb, ok := cssNamedColors[lower]; ok {
		return s.RGB(rgb[0], rgb[1], rgb[2]), true
	}
	return s.Color{}, false
}
