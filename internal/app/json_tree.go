package app

import (
	"encoding/json"
	"sort"
	"strconv"

	"api-doc-mygo/internal/jsonview"

	"github.com/egoist/mygo/ui"
)

// jsonTreeNode is one value of a response body plus the identity the view
// uses for per-node folds. Paths stay stable while the body is unchanged.
type jsonTreeNode struct {
	key       string // object key; arrays and the root have none
	hasKey    bool
	path      string
	kind      jsonview.Kind
	value     string
	children  []*jsonTreeNode
	container bool
	empty     bool
	array     bool
	depth     int
}

func parseJSONTree(body string) (*jsonTreeNode, bool) {
	trimmed := body
	if len(trimmed) == 0 {
		return nil, false
	}
	var v any
	if err := json.Unmarshal([]byte(trimmed), &v); err != nil {
		return nil, false
	}
	switch v.(type) {
	case map[string]any, []any:
	default:
		return nil, false
	}
	return buildJSONTree(v, "", "$", 0), true
}

func buildJSONTree(v any, key, path string, depth int) *jsonTreeNode {
	n := &jsonTreeNode{key: key, path: path, depth: depth}
	switch x := v.(type) {
	case map[string]any:
		n.container, n.empty = true, len(x) == 0
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			child := buildJSONTree(x[k], k, path+"."+k, depth+1)
			child.hasKey = true
			n.children = append(n.children, child)
		}
	case []any:
		n.container, n.empty, n.array = true, len(x) == 0, true
		for i, item := range x {
			n.children = append(n.children, buildJSONTree(item, "", path+"["+strconv.Itoa(i)+"]", depth+1))
		}
	case string:
		n.kind = jsonview.String
		n.value = jsonQuote(x)
	case float64:
		n.kind = jsonview.Number
		b, _ := json.Marshal(x)
		n.value = string(b)
	case bool, nil:
		n.kind = jsonview.Literal
		b, _ := json.Marshal(x)
		n.value = string(b)
	}
	return n
}

func jsonQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func (t *tab) jsonTreeFor(body string) (*jsonTreeNode, bool) {
	if t.jsonTree != nil && t.jsonTreeBody == body {
		return t.jsonTree, true
	}
	tree, ok := parseJSONTree(body)
	t.jsonTree, t.jsonTreeBody = tree, body
	t.jsonCollapsed = nil
	return tree, ok
}

func (t *tab) jsonCollapsedAt(n *jsonTreeNode) bool {
	if v, ok := t.jsonCollapsed[n.path]; ok {
		return v
	}
	return t.jsonDepth > 0 && n.depth >= t.jsonDepth
}

func (t *tab) toggleJSONNode(n *jsonTreeNode) {
	if t.jsonCollapsed == nil {
		t.jsonCollapsed = map[string]bool{}
	}
	t.jsonCollapsed[n.path] = !t.jsonCollapsedAt(n)
}

// jsonTreeView draws the browser-style disclosure rows. The triangle sits in
// a fixed slot before the key, so a nested object keeps its text aligned with
// its siblings whether it is open or closed.
func (a *app) jsonTreeView(c *ui.Context, tab *tab, root *jsonTreeNode) {
	dark := c.Theme().Dark
	ui.Column(c).Gap(0).Children(func() {
		a.jsonTreeNodeRow(c, tab, root, dark, true)
	})
}

func (a *app) jsonTreeNodeRow(c *ui.Context, tab *tab, n *jsonTreeNode, dark bool, last bool) {
	indent := float32(n.depth) * 14
	if !n.container {
		ui.Row(c).MinHeight(20).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(indent)
			ui.Box(c).Width(14)
			line := append(jsonKeySpans(n, dark), ui.Span{Text: n.value, Color: jsonview.Color(n.kind, dark)})
			ui.RichText(c, append(line, jsonPunct(jsonComma(last), dark)...)...).
				Font("monospace").FontSize(12).Selectable()
		})
		return
	}
	open, close := "{", "}"
	if n.array {
		open, close = "[", "]"
	}
	collapsed := n.empty || tab.jsonCollapsedAt(n)
	spans := append(jsonKeySpans(n, dark), jsonPunct(open, dark)...)
	if collapsed {
		if !n.empty {
			spans = append(spans, ui.Span{Text: "…", Color: jsonview.Color(jsonview.Punct, dark)})
		}
		spans = append(spans, jsonPunct(close+jsonComma(last), dark)...)
		ui.Row(c).MinHeight(20).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(indent)
			if n.empty {
				ui.Box(c).Width(14)
			} else {
				a.jsonTriangle(c, tab, n, false)
			}
			ui.RichText(c, spans...).Font("monospace").FontSize(12).Selectable()
		})
		return
	}
	ui.Row(c).MinHeight(20).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Width(indent)
		a.jsonTriangle(c, tab, n, true)
		ui.RichText(c, spans...).Font("monospace").FontSize(12).Selectable()
	})
	for i, child := range n.children {
		a.jsonTreeNodeRow(c, tab, child, dark, i == len(n.children)-1)
	}
	ui.Row(c).MinHeight(20).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Width(indent)
		ui.Box(c).Width(14)
		ui.RichText(c, jsonPunct(close+jsonComma(last), dark)...).Font("monospace").FontSize(12).Selectable()
	})
}

func (a *app) jsonTriangle(c *ui.Context, tab *tab, n *jsonTreeNode, open bool) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(T("收起")).Width(14).Height(16).Padding(0).Radius(3).Shrink(0)
	if !open {
		b.Label(T("展开"))
	}
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		icon := ui.Icon(c, iconJSONTriangle).FontSize(9).TextColor(t.TextMuted)
		if open {
			icon.Rotate(90)
		}
	})
	if b.Clicked() {
		tab.toggleJSONNode(n)
	}
}

func jsonKeySpans(n *jsonTreeNode, dark bool) []ui.Span {
	if !n.hasKey {
		return nil
	}
	return []ui.Span{
		{Text: jsonQuote(n.key), Color: jsonview.Color(jsonview.Key, dark)},
		{Text: ": ", Color: jsonview.Color(jsonview.Punct, dark)},
	}
}

func jsonPunct(s string, dark bool) []ui.Span {
	if s == "" {
		return nil
	}
	return []ui.Span{{Text: s, Color: jsonview.Color(jsonview.Punct, dark)}}
}

func jsonComma(last bool) string {
	if last {
		return ""
	}
	return ","
}

var iconJSONTriangle = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18" fill="currentColor"><path d="M5 3l8 6-8 6z"/></svg>`))
