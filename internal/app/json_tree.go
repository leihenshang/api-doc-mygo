package app

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"api-doc-mygo/internal/jsonview"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// jsonTreeNode is one value of a JSON document plus the identity the view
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

// jsonListRow is one visible row of the flattened JSON tree: the node plus
// the punctuation that depends on its siblings (close brace, trailing comma).
// The tree view draws only the rows in view, so a 400KB body with tens of
// thousands of nodes costs a few dozen elements per frame instead of all of
// them.
type jsonListRow struct {
	node  *jsonTreeNode
	last  bool
	close string // "}" or "]" for an expanded container's closing row, else ""
}

// jsonIndexedRow pairs a row with its index, which ui.List keys rows by.
type jsonIndexedRow struct {
	idx int
	row jsonListRow
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// jsonTree is one reusable JSON tree view: the parsed tree, the fold state
// and the virtual list position of the view that owns it. The response pane,
// the request body editor and the response sample editor each keep one, so a
// 400KB body costs a few dozen rows per frame in all three places instead of
// tens of thousands of elements.
type jsonTree struct {
	body      string
	root      *jsonTreeNode
	depth     int             // 0 all, 1-3 collapse deeper containers
	collapsed map[string]bool // paths the user collapsed/expanded by hand
	rows      []jsonListRow   // flattened visible rows for the virtual list
	rowsTree  *jsonTreeNode
	rowsDepth int
	rowsSig   string
	// rev is the fold state's revision: a disclosure triangle or a depth preset
	// changes what rows the list holds, and the list follows this signal.
	rev *ui.Signal[int]
}

// revision is the fold state's revision signal, made on first use.
func (t *jsonTree) revision() *ui.Signal[int] {
	if t.rev == nil {
		t.rev = ui.NewSignal(0)
	}
	return t.rev
}

// touch rebuilds the list after the folds or the depth changed.
func (t *jsonTree) touch() {
	sig := t.revision()
	sig.Set(sig.Peek() + 1)
}

// ensure parses body at most once and resets the fold state when the text
// changes. ok is false for anything that is not a JSON object or array.
func (t *jsonTree) ensure(body string) bool {
	if t.root != nil && t.body == body {
		return true
	}
	root, ok := parseJSONTree(body)
	t.body, t.root = body, root
	t.collapsed = nil
	t.rows, t.rowsTree, t.rowsSig = nil, nil, ""
	return ok
}

// setDepth applies a global fold preset (0 all, 1-3) and drops per-node
// manual folds, as the response toolbar's picker has always done.
func (t *jsonTree) setDepth(depth int) {
	if t.depth == depth {
		return
	}
	t.depth = depth
	t.collapsed = nil
	t.rows, t.rowsTree, t.rowsSig = nil, nil, ""
	t.touch()
}

// reset drops everything derived from the body, keeping the body text so the
// tree is rebuilt from it when it comes back. Used when a hidden tab lets go
// of its caches.
func (t *jsonTree) reset() {
	*t = jsonTree{}
}

func (t *jsonTree) collapsedAt(n *jsonTreeNode) bool {
	if v, ok := t.collapsed[n.path]; ok {
		return v
	}
	return t.depth > 0 && n.depth >= t.depth
}

func (t *jsonTree) toggle(n *jsonTreeNode) {
	if t.collapsed == nil {
		t.collapsed = map[string]bool{}
	}
	t.collapsed[n.path] = !t.collapsedAt(n)
	// The rows around this node change: the list is rebuilt for them.
	t.touch()
}

// rowsFor returns the flattened rows of the tree as it is currently folded.
// Rebuilt only when the fold state changes, then cached.
func (t *jsonTree) rowsFor() []jsonListRow {
	sig := t.foldSignature()
	if t.rowsTree == t.root && t.rowsDepth == t.depth && t.rowsSig == sig {
		return t.rows
	}
	t.rows = flattenJSONTree(t.root, t)
	t.rowsTree = t.root
	t.rowsDepth = t.depth
	t.rowsSig = sig
	return t.rows
}

// foldSignature summarizes the manual folds as a stable string, so the
// flattened row list is rebuilt only when the user folds or unfolds something.
func (t *jsonTree) foldSignature() string {
	if len(t.collapsed) == 0 {
		return ""
	}
	paths := make([]string, 0, len(t.collapsed))
	for p := range t.collapsed {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b strings.Builder
	for _, p := range paths {
		b.WriteString(p)
		b.WriteByte('=')
		if t.collapsed[p] {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
		b.WriteByte('\x00')
	}
	return b.String()
}

// parseJSONTree parses a JSON object or array into the foldable tree shape.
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

// flattenJSONTree walks the fold-visible part of the tree in document order.
func flattenJSONTree(root *jsonTreeNode, t *jsonTree) []jsonListRow {
	var rows []jsonListRow
	var walk func(n *jsonTreeNode, last bool)
	walk = func(n *jsonTreeNode, last bool) {
		if !n.container {
			rows = append(rows, jsonListRow{node: n, last: last})
			return
		}
		collapsed := n.empty || t.collapsedAt(n)
		if collapsed {
			rows = append(rows, jsonListRow{node: n, last: last})
			return
		}
		rows = append(rows, jsonListRow{node: n, last: last})
		for i, child := range n.children {
			walk(child, i == len(n.children)-1)
		}
		close := "}"
		if n.array {
			close = "]"
		}
		rows = append(rows, jsonListRow{node: n, last: last, close: close})
	}
	walk(root, true)
	return rows
}

// view draws the browser-style disclosure rows through a virtual list: only
// the rows in view are built. The triangle sits in a fixed slot before the
// key, so a nested object keeps its text aligned with its siblings whether it
// is open or closed. fixedHeight bounds the list when the host pane scrolls
// itself (the request body and response sample editors); 0 lets the list grow
// to fill its parent, as in the response pane.
func (t *jsonTree) view(fixedHeight float32) {
	c := ui.Current()
	_ = c
	dark := c.Theme().Dark
	// The list is rebuilt when a node is folded or unfolded: the rows it holds
	// and the triangle beside each of them both follow the fold state, which
	// lives in a plain map.
	ui.DynamicOn(t.revision().Get, func(int) {
		t.viewList(dark, fixedHeight)
	})
}

func (t *jsonTree) viewList(dark bool, fixedHeight float32) {
	rows := t.rowsFor()
	indexed := make([]jsonIndexedRow, len(rows))
	for i, row := range rows {
		indexed[i] = jsonIndexedRow{idx: i, row: row}
	}
	list := ui.List(indexed, func(it jsonIndexedRow) int { return it.idx }, func(it jsonIndexedRow, _ ui.ListRow) {
		row := it.row
		if row.close != "" {
			jsonTreeCloseRow(row)
			return
		}
		jsonTreeRow(t, row, dark)
	}).Style(style.Width(style.Fill), style.Padding(10), style.Background(style.Palette.Background), style.Radius(8))
	if fixedHeight > 0 {
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		list = list.Style(style.Height(fixedHeight))
	} else {
		// TODO(mygo 1.0): .Fill is an attribute now: put s.Width(s.Fill), s.Height(s.Fill) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		list = list.Style(style.Grow(1)).Style(style.Width(style.Fill), style.Height(style.Fill))
	}
}

// jsonTreePane draws the JSON tree for text at a fixed height; when text is
// not a JSON object or array it prints a hint and lets the caller fall back to
// its source editor. The request body and the response sample both use it.
func jsonTreePane(tree *jsonTree, text string, height float32) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !tree.ensure(text) {
		ui.Text(T("内容不是 JSON 对象或数组，无法显示树形")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		return false
	}
	tree.view(height)
	return true
}

func jsonTreeCloseRow(row jsonListRow) {
	c := ui.Current()
	_ = c
	n := row.node
	indent := float32(n.depth) * 14
	ui.Row().Style(style.MinHeight(20), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .Width(indent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(indent))
		ui.Box().Style(style.Width(14))
		ui.Spans(jsonPunct(row.close+jsonComma(row.last), c.Theme().Dark)).
			Style(style.Font("monospace"), style.FontSize(12)).Selectable()
	})
}

func jsonTreeRow(t *jsonTree, row jsonListRow, dark bool) {
	n := row.node
	indent := float32(n.depth) * 14
	if !n.container {
		ui.Row().Style(style.MinHeight(20), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Width(indent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(indent))
			ui.Box().Style(style.Width(14))
			line := append(jsonKeySpans(n, dark), ui.Span{Text: n.value, Style: style.TextColor(jsonview.Color(n.kind, dark))})
			ui.Spans(append(line, jsonPunct(jsonComma(row.last), dark)...)).
				Style(style.Font("monospace"), style.FontSize(12)).Selectable()
		})
		return
	}
	open, close := "{", "}"
	if n.array {
		open, close = "[", "]"
	}
	collapsed := n.empty || t.collapsedAt(n)
	spans := append(jsonKeySpans(n, dark), jsonPunct(open, dark)...)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if collapsed {
		if !n.empty {
			spans = append(spans, ui.Span{Text: "…", Style: style.TextColor(jsonview.Color(jsonview.Punct, dark))})
		}
		spans = append(spans, jsonPunct(close+jsonComma(row.last), dark)...)
		ui.Row().Style(style.MinHeight(20), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Width(indent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(indent))
			if n.empty {
				ui.Box().Style(style.Width(14))
			} else {
				jsonTriangle(t, n, false)
			}
			ui.Spans(spans).Style(style.Font("monospace"), style.FontSize(12)).Selectable()
		})
		return
	}
	ui.Row().Style(style.MinHeight(20), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .Width(indent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(indent))
		jsonTriangle(t, n, true)
		ui.Spans(spans).Style(style.Font("monospace"), style.FontSize(12)).Selectable()
	})
}

func jsonTriangle(t *jsonTree, n *jsonTreeNode, open bool) {
	b := ui.ButtonBase().Label(T("收起")).Style(style.Width(14), style.Height(16), style.Padding(0), style.Radius(3), style.NoShrink(true))
	if !open {
		b.Label(T("展开"))
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(style.Palette.SurfaceHover))
	}
	b.Children(func() {
		icon := ui.Icon(iconJSONTriangle).Style(style.FontSize(9), style.TextColor(style.Palette.TextMuted))
		if open {
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			icon.Style(style.Rotate(90))
		}
	})
	b.OnClick(func() {
		t.toggle(n)
	})
}

func jsonKeySpans(n *jsonTreeNode, dark bool) []ui.Span {
	if !n.hasKey {
		return nil
	}
	return []ui.Span{
		{Text: jsonQuote(n.key), Style: style.TextColor(jsonview.Color(jsonview.Key, dark))},
		{Text: ": ", Style: style.TextColor(jsonview.Color(jsonview.Punct, dark))},
	}
}

func jsonPunct(s string, dark bool) []ui.Span {
	if s == "" {
		return nil
	}
	return []ui.Span{{Text: s, Style: style.TextColor(jsonview.Color(jsonview.Punct, dark))}}
}

func jsonComma(last bool) string {
	if last {
		return ""
	}
	return ","
}

var iconJSONTriangle = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18" fill="currentColor"><path d="M5 3l8 6-8 6z"/></svg>`))
