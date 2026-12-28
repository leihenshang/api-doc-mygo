// Mermaid 图表：把 Markdown 里的 ```mermaid 代码块解析成轻量图模型，
// 再用 mygo 原生 Painter 绘制，不引入 JS 运行时或浏览器内核。文档页签预览与
// 请求「文档」分段预览共用这套实现。
//
// 支持范围（刻意做成可失败的子集）：
//   - flowchart / graph：TD/TB/LR/RL/BT，矩形/圆角/菱形/圆形节点，
//     实线/虚线/粗线，箭头/无箭头/x/o 端点，边标签，`&` 多目标，
//     subgraph（含嵌套，框住成员节点）；`style`/`classDef`/`class`/
//     `linkStyle` 的填充、边框、文字色、线宽与虚线被绘制（其余 CSS 属性忽略）；
//   - sequenceDiagram：participant/actor（火柴人外观）、消息、Note、alt/loop/opt/par 等块、
//     autonumber 编号。
//
// 双向箭头不属于本次可行性验证，解析时明确报错并回退；其余样式/交互指令忽略，不影响图形结构。
package mermaid

import (
	"fmt"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
)

type mermaidKind int

const (
	mermaidFlow mermaidKind = iota
	mermaidSequence
	mermaidPie
)

type mermaidDiagram struct {
	Kind      mermaidKind
	Direction string
	Flow      *flowchart
	Sequence  *sequenceDiagram
	Pie       *pieChart
}

// parseMermaid parses the body of a ```mermaid fence. It is deliberately
// strict: an unsupported construct returns an error so the preview can show
// the original code plus a readable reason instead of a misleading drawing.
func parseMermaid(src string) (*mermaidDiagram, error) {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var body []string
	kind := ""
	for _, raw := range lines {
		line := strings.TrimSpace(stripMermaidComment(raw))
		if line == "" || strings.HasPrefix(line, "%%{") {
			continue
		}
		if kind == "" {
			switch {
			case strings.HasPrefix(line, "flowchart"), line == "graph", strings.HasPrefix(line, "graph "):
				kind = "flow"
			case strings.HasPrefix(line, "sequenceDiagram"):
				kind = "sequence"
			case line == "pie", strings.HasPrefix(line, "pie "):
				kind = "pie"
			default:
				return nil, fmt.Errorf("不支持的 Mermaid 图类型 %q（当前支持 flowchart / graph、sequenceDiagram）", firstWord(line))
			}
			body = append(body, line)
			continue
		}
		body = append(body, line)
	}
	if kind == "" {
		return nil, fmt.Errorf("Mermaid 代码块为空")
	}

	switch kind {
	case "flow":
		dir, rest, err := parseFlowHeader(body)
		if err != nil {
			return nil, err
		}
		f, err := parseFlowchart(rest)
		if err != nil {
			return nil, err
		}
		f.Direction = dir
		return &mermaidDiagram{Kind: mermaidFlow, Direction: dir, Flow: f}, nil
	case "sequence":
		s, err := parseSequence(body[1:])
		if err != nil {
			return nil, err
		}
		return &mermaidDiagram{Kind: mermaidSequence, Sequence: s}, nil
	case "pie":
		pieBody := body[1:]
		if rest := strings.TrimSpace(strings.TrimPrefix(body[0], "pie")); rest != "" {
			pieBody = append([]string{rest}, pieBody...)
		}
		p, err := parsePie(pieBody)
		if err != nil {
			return nil, err
		}
		return &mermaidDiagram{Kind: mermaidPie, Pie: p}, nil
	}
	return nil, fmt.Errorf("不支持的 Mermaid 图")
}

func parseFlowHeader(lines []string) (dir string, rest []string, err error) {
	first := strings.TrimSpace(lines[0])
	header := first
	// A statement may follow the direction after a semicolon, as in
	// "flowchart TD; A-->B".
	if i := strings.Index(first, ";"); i >= 0 {
		header = strings.TrimSpace(first[:i])
		rest = append(rest, strings.TrimSpace(first[i+1:]))
	}
	fields := strings.Fields(header)
	if len(fields) == 0 || (fields[0] != "flowchart" && fields[0] != "graph") {
		return "", nil, fmt.Errorf("第 1 行不是 flowchart/graph")
	}
	dir = "TD"
	if len(fields) > 1 {
		dir = strings.ToUpper(fields[1])
	}
	if !validFlowDirection(dir) {
		return "", nil, fmt.Errorf("不支持的方向 %q（可用 TD/TB/LR/RL/BT）", fields[1])
	}
	rest = append(rest, lines[1:]...)
	return dir, rest, nil
}

// validFlowDirection reports whether d is a direction the layout understands.
func validFlowDirection(d string) bool {
	switch d {
	case "TD", "TB", "LR", "RL", "BT":
		return true
	}
	return false
}

func firstWord(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return s
}

// stripMermaidComment removes a %% comment, except within a quoted label.
func stripMermaidComment(line string) string {
	inQuote := false
	for i := 0; i+1 < len(line); i++ {
		switch line[i] {
		case '"':
			if i == 0 || line[i-1] != '\\' {
				inQuote = !inQuote
			}
		}
		if !inQuote && line[i] == '%' && line[i+1] == '%' {
			return line[:i]
		}
	}
	return line
}

// splitFlowStatements splits on semicolons outside quotes, so labels may
// contain one.
func splitFlowStatements(line string) []string {
	var out []string
	inQuote := false
	start := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			if i == 0 || line[i-1] != '\\' {
				inQuote = !inQuote
			}
		case ';':
			if !inQuote {
				out = append(out, line[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, line[start:])
	return out
}

type flowShape int

const (
	flowRect flowShape = iota
	flowRounded
	flowDiamond
	flowCircle
)

type flowNode struct {
	ID    string
	Label string
	Shape flowShape
	Order int
	// FixedW and FixedH size a node that stands for something else, as a whole
	// subgraph does in the outer layout; zero measures it from its label.
	FixedW, FixedH float32
	// Style overrides the theme defaults when a `style`/`classDef` directive
	// names this node; nil means the theme applies.
	Style *flowStyle
}

type flowEdgeStyle int

const (
	flowSolid flowEdgeStyle = iota
	flowDashed
	flowThick
)

type flowHead int

const (
	flowArrow flowHead = iota
	flowNone
	flowCross
	flowCircleHead
	flowOpen // a two-stroke open arrow, as sequence "->" and "-->" use
)

type flowEdge struct {
	From  string
	To    string
	Label string
	Style flowEdgeStyle
	Head  flowHead
	// Override is the colour/width applied by a `linkStyle` directive; nil
	// means the skin's defaults.
	Override *flowStyle
}

// flowStyle is the subset of Mermaid's CSS-like style directives the native
// renderer can honour: fill, stroke, color, stroke-width and stroke-dasharray.
// It is a pointer-only struct: a directive creates it, the theme covers the
// rest.
type flowStyle struct {
	Fill      s.Color
	HasFill   bool
	Stroke    s.Color
	HasStroke bool
	Text      s.Color
	HasText   bool
	LineWidth float32
	Dash      bool
}

// flowGroup is one subgraph: the frame drawn around its members. Groups nest,
// so Parent names the group this one sits in.
type flowGroup struct {
	ID     string
	Label  string
	Parent string
	Order  int
	// Direction is a `direction LR` written inside the block. Empty means the
	// diagram's own direction.
	Direction string
}

type flowchart struct {
	Direction string
	Nodes     []*flowNode
	ByID      map[string]*flowNode
	Edges     []*flowEdge
	Groups    []*flowGroup
	// GroupOf maps a node to the group that mentioned it last. A node written
	// outside and then connected inside a subgraph belongs to that subgraph,
	// which is what the graph means even though the source order differs.
	GroupOf map[string]string
	// groupClasses/classAssign/style/linkStyles hold `classDef`/`class`/`style`
	// directives until parsing finishes; they are applied once all nodes and
	// edges exist, because a directive may precede the node it styles.
	groupClasses map[string]*flowStyle
	classAssign  map[string]string
	groupStyles  []string
	linkStyles   []string
	// Adjacency is built lazily by adjacency() for the layout passes that used
	// to rescan Edges for every node; nil means not built yet.
	inEdges, outEdges map[string][]*flowEdge
	// curGroup is the subgraph being read, empty at the top level.
	curGroup string
}

// adjacency returns the incoming/outgoing edge lists once and caches them on
// f. Most layout passes need "which edges end at / start from this node"; a
// per-node scan of Edges made those passes quadratic on dense diagrams.
func (f *flowchart) adjacency() (in, out map[string][]*flowEdge) {
	if f.inEdges != nil {
		return f.inEdges, f.outEdges
	}
	in = make(map[string][]*flowEdge, len(f.Nodes))
	out = make(map[string][]*flowEdge, len(f.Nodes))
	for _, e := range f.Edges {
		in[e.To] = append(in[e.To], e)
		out[e.From] = append(out[e.From], e)
	}
	f.inEdges, f.outEdges = in, out
	return in, out
}

func parseFlowchart(lines []string) (*flowchart, error) {
	f := &flowchart{ByID: map[string]*flowNode{}, GroupOf: map[string]string{}, groupClasses: map[string]*flowStyle{}, classAssign: map[string]string{}}
	var stack []*flowGroup
	for _, raw := range lines {
		for _, part := range splitFlowStatements(raw) {
			stmt := strings.TrimSpace(part)
			if stmt == "" {
				continue
			}
			lower := strings.ToLower(stmt)
			switch {
			case strings.HasPrefix(lower, "subgraph"):
				g := f.addGroup(parseSubgraph(stmt, len(f.Groups)))
				if len(stack) > 0 {
					g.Parent = stack[len(stack)-1].ID
				}
				stack = append(stack, g)
				f.curGroup = g.ID
				continue
			case lower == "end":
				if len(stack) == 0 {
					return nil, fmt.Errorf("多余的 end（第 %q 行）", stmt)
				}
				stack = stack[:len(stack)-1]
				f.curGroup = ""
				if len(stack) > 0 {
					f.curGroup = stack[len(stack)-1].ID
				}
				continue
			case strings.HasPrefix(lower, "direction "):
				// A direction inside a subgraph is that block's own; outside
				// one it would contradict the header, so it is ignored.
				if len(stack) > 0 {
					if dir := strings.ToUpper(strings.TrimSpace(stmt[len("direction "):])); validFlowDirection(dir) {
						stack[len(stack)-1].Direction = dir
					}
				}
				continue
			case strings.HasPrefix(lower, "style "):
				f.groupStyles = append(f.groupStyles, stmt[len("style "):])
				continue
			case strings.HasPrefix(lower, "classdef "):
				parseFlowClassDef(f.groupClasses, stmt[len("classdef "):])
				continue
			case strings.HasPrefix(lower, "class "):
				parseFlowClassAssign(f.classAssign, stmt[len("class "):])
				continue
			case strings.HasPrefix(lower, "linkstyle "):
				f.linkStyles = append(f.linkStyles, stmt[len("linkstyle "):])
				continue
			case strings.HasPrefix(lower, "click "):
				// Interactions have no native equivalent; ignore the directive.
				continue
			}
			if err := f.statement(stmt); err != nil {
				return nil, err
			}
		}
	}
	if len(stack) > 0 {
		return nil, fmt.Errorf("subgraph %q 缺少 end", stack[len(stack)-1].Label)
	}
	if len(f.Nodes) == 0 {
		return nil, fmt.Errorf("流程图里没有节点")
	}
	f.resolveGroupRefs()
	f.applyStyles()
	if len(f.Nodes) == 0 {
		return nil, fmt.Errorf("流程图里没有节点")
	}
	return f, nil
}

// applyStyles resolves the collected `style`/`classDef`/`class`/`linkStyle`
// directives now that every node and edge exists. Unknown ids and malformed
// properties are dropped silently: a styling hint must never fail the diagram.
func (f *flowchart) applyStyles() {
	for _, raw := range f.groupStyles {
		head, props, ok := strings.Cut(strings.TrimSpace(raw), " ")
		if !ok {
			continue
		}
		n := f.ByID[head]
		if n == nil {
			continue
		}
		if st := parseFlowStyle(props); st != nil {
			n.Style = mergeFlowStyle(n.Style, st)
		}
	}
	for _, raw := range f.linkStyles {
		rangePart, propsPart, ok := strings.Cut(strings.TrimSpace(raw), " ")
		if !ok {
			continue
		}
		st := parseFlowStyle(propsPart)
		if st == nil {
			continue
		}
		for _, idx := range parseLinkStyleIndexes(rangePart, len(f.Edges)) {
			f.Edges[idx].Override = mergeFlowStyle(f.Edges[idx].Override, st)
		}
	}
	// `class X,Y className` runs after classDef so definitions always win.
	for id, cls := range f.classAssign {
		if def := f.groupClasses[cls]; def != nil {
			if n := f.ByID[id]; n != nil {
				n.Style = mergeFlowStyle(n.Style, def)
			}
		}
	}
}

// resolveGroupRefs drops a node that exists only because an edge named a
// subgraph: in `R --> SET`, where SET is a block, the id names the block, not
// a node. The edge keeps that id and the layout connects it to the block's box.
//
// A node with the same id as a block and no label of its own is the ambiguous
// case; the block wins, which is what Mermaid draws too.
func (f *flowchart) resolveGroupRefs() {
	kept := make([]*flowNode, 0, len(f.Nodes))
	for _, n := range f.Nodes {
		if f.groupByID(n.ID) != nil && n.Label == n.ID && n.Shape == flowRect {
			delete(f.ByID, n.ID)
			delete(f.GroupOf, n.ID)
			continue
		}
		kept = append(kept, n)
	}
	f.Nodes = kept
	for i, n := range f.Nodes {
		n.Order = i
	}
}

// addGroup appends a group, giving it a unique id when the source repeats one.
func (f *flowchart) addGroup(g *flowGroup) *flowGroup {
	base := g.ID
	for n := 2; f.groupByID(g.ID) != nil; n++ {
		g.ID = fmt.Sprintf("%s-%d", base, n)
	}
	f.Groups = append(f.Groups, g)
	return g
}

func (f *flowchart) groupByID(id string) *flowGroup {
	for _, g := range f.Groups {
		if g.ID == id {
			return g
		}
	}
	return nil
}

// parseSubgraph reads a subgraph header. Mermaid accepts a bare title, "id
// [title]" and `id["title"]`; the id addresses the group, the title shows in
// the frame.
func parseSubgraph(stmt string, order int) *flowGroup {
	rest := strings.TrimSpace(stmt[len("subgraph"):])
	g := &flowGroup{Order: order}
	if rest == "" {
		g.ID = fmt.Sprintf("subgraph-%d", order)
		g.Label = g.ID
		return g
	}
	if id, after := scanFlowID(rest); id != "" && strings.HasPrefix(strings.TrimSpace(after), "[") {
		after = strings.TrimSpace(after)
		if label, _, ok := readShapeLabel(after, "[", "]"); ok {
			g.ID = id
			if l := normalizeFlowLabel(label); l != "" {
				g.Label = l
			} else {
				g.Label = id
			}
			return g
		}
	}
	// A bare title is both: "subgraph one" and "subgraph 预处理" name a group
	// that edges refer to by the same text.
	g.Label = normalizeFlowLabel(rest)
	g.ID = g.Label
	if g.ID == "" {
		g.ID = fmt.Sprintf("subgraph-%d", order)
	}
	return g
}

func (f *flowchart) statement(stmt string) error {
	n, rest, err := parseFlowNode(stmt)
	if err != nil {
		return err
	}
	cur := f.addNode(n)
	var last edgeOp
	for {
		rest = strings.TrimSpace(rest)
		if rest == "" {
			return nil
		}
		if strings.HasPrefix(rest, "&") {
			rest = strings.TrimSpace(rest[1:])
			next, r, err := parseFlowNode(rest)
			if err != nil {
				return err
			}
			f.addEdge(cur, f.addNode(next), last)
			cur, rest = f.addNode(next), r
			continue
		}
		op, r, ok, err := parseFlowEdge(rest)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("无法解析边 %q", rest)
		}
		next, r, err := parseFlowNode(r)
		if err != nil {
			return err
		}
		last = op
		f.addEdge(cur, f.addNode(next), op)
		cur, rest = f.addNode(next), r
	}
}

func (f *flowchart) addNode(n *flowNode) *flowNode {
	if ex := f.ByID[n.ID]; ex != nil {
		if n.Label != n.ID || n.Shape != flowRect {
			ex.Label, ex.Shape = n.Label, n.Shape
		}
		if f.curGroup != "" {
			f.GroupOf[n.ID] = f.curGroup
		}
		return ex
	}
	n.Order = len(f.Nodes)
	f.Nodes = append(f.Nodes, n)
	f.ByID[n.ID] = n
	if f.curGroup != "" {
		f.GroupOf[n.ID] = f.curGroup
	}
	return n
}

func (f *flowchart) addEdge(from, to *flowNode, op edgeOp) {
	f.Edges = append(f.Edges, &flowEdge{
		From: from.ID, To: to.ID, Label: op.Label, Style: op.Style, Head: op.Head,
	})
}

// scanFlowID reads a node or group ID off the front of s: letters, digits,
// '_', '.', and '-' when it does not start an edge. It returns the ID and what
// follows it.
func scanFlowID(s string) (id, rest string) {
	i := 0
	for i < len(s) {
		r, size := decodeRune(s[i:])
		ok := unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '.'
		// A hyphen belongs to an ID only when it doesn't start an edge.
		if r == '-' && i+1 < len(s) {
			next, _ := decodeRune(s[i+1:])
			ok = next != '-' && next != '>' && next != '.'
		}
		if !ok {
			break
		}
		i += size
	}
	return s[:i], s[i:]
}

// parseFlowNode reads "A", "A[Label]", "A(Label)", "A{Label}", "A((Label))"
// and their quoted-label forms. It returns what follows the node.
func parseFlowNode(s string) (*flowNode, string, error) {
	s = strings.TrimSpace(s)
	id, rest := scanFlowID(s)
	if id == "" {
		return nil, "", fmt.Errorf("节点缺少 ID：%q", s)
	}
	n := &flowNode{ID: id, Label: id, Shape: flowRect}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return n, "", nil
	}

	var label string
	var after string
	var ok bool
	switch {
	case strings.HasPrefix(rest, "(("):
		label, after, ok = readShapeLabel(rest, "((", "))")
		n.Shape = flowCircle
	case strings.HasPrefix(rest, "(["):
		label, after, ok = readShapeLabel(rest, "([", "])")
		n.Shape = flowRounded
	case strings.HasPrefix(rest, "[["):
		label, after, ok = readShapeLabel(rest, "[[", "]]")
	case strings.HasPrefix(rest, "[("):
		label, after, ok = readShapeLabel(rest, "[(", ")]")
		n.Shape = flowRounded
	case strings.HasPrefix(rest, "[/"):
		label, after, ok = readShapeLabel(rest, "[/", "/]")
	case strings.HasPrefix(rest, "[\\"):
		label, after, ok = readShapeLabel(rest, "[\\", "\\]")
	case strings.HasPrefix(rest, "["):
		label, after, ok = readShapeLabel(rest, "[", "]")
	case strings.HasPrefix(rest, "("):
		label, after, ok = readShapeLabel(rest, "(", ")")
		n.Shape = flowRounded
	case strings.HasPrefix(rest, "{"):
		label, after, ok = readShapeLabel(rest, "{", "}")
		n.Shape = flowDiamond
	default:
		return n, rest, nil
	}
	if !ok {
		return nil, "", fmt.Errorf("节点 %s 的标签没有闭合：%q", id, rest)
	}
	if l := normalizeFlowLabel(label); l != "" {
		n.Label = l
	}
	return n, after, nil
}

// readShapeLabel reads a quoted or raw label after open and requires close.
func readShapeLabel(s, open, close string) (label, rest string, ok bool) {
	body := s[len(open):]
	if strings.HasPrefix(body, `"`) {
		for i := 1; i < len(body); i++ {
			if body[i] != '"' || (i > 0 && body[i-1] == '\\') {
				continue
			}
			if !strings.HasPrefix(body[i+1:], close) {
				return "", "", false
			}
			return strings.ReplaceAll(body[1:i], `\"`, `"`), body[i+1+len(close):], true
		}
		return "", "", false
	}
	i := strings.Index(body, close)
	if i < 0 {
		return "", "", false
	}
	return body[:i], body[i+len(close):], true
}

func normalizeFlowLabel(s string) string {
	s = strings.TrimSpace(s)
	s = strings.NewReplacer("<br/>", "\n", "<br />", "\n", "<br>", "\n", `\n`, "\n").Replace(s)
	return strings.TrimSpace(s)
}

type edgeOp struct {
	Style flowEdgeStyle
	Head  flowHead
	Label string
}

// parseFlowEdge reads an edge operator, including the two label forms
// "A -->|text| B" and "A -- text --> B".
func parseFlowEdge(s string) (edgeOp, string, bool, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return edgeOp{}, "", false, nil
	}
	direct := []struct {
		text string
		op   edgeOp
	}{
		{"-.->", edgeOp{Style: flowDashed, Head: flowArrow}},
		{"-.-", edgeOp{Style: flowDashed, Head: flowNone}},
		{"-->", edgeOp{Style: flowSolid, Head: flowArrow}},
		{"---", edgeOp{Style: flowSolid, Head: flowNone}},
		{"--x", edgeOp{Style: flowSolid, Head: flowCross}},
		{"--o", edgeOp{Style: flowSolid, Head: flowCircleHead}},
		{"==>", edgeOp{Style: flowThick, Head: flowArrow}},
		{"===", edgeOp{Style: flowThick, Head: flowNone}},
	}
	for _, d := range direct {
		if !strings.HasPrefix(s, d.text) {
			continue
		}
		rest := strings.TrimSpace(s[len(d.text):])
		op := d.op
		if strings.HasPrefix(rest, "|") {
			if end := strings.Index(rest[1:], "|"); end >= 0 {
				op.Label = normalizeEdgeLabel(rest[1 : end+1])
				rest = strings.TrimSpace(rest[end+2:])
			}
		}
		return op, rest, true, nil
	}

	// Label between the line and the arrow: "-- text -->".
	var prefix string
	var candidates []string
	switch {
	case strings.HasPrefix(s, "--"):
		prefix = "--"
		candidates = []string{"--x", "--o", "-->", "---"}
	case strings.HasPrefix(s, "=="):
		prefix = "=="
		candidates = []string{"==>", "==="}
	case strings.HasPrefix(s, "-."):
		prefix = "-."
		candidates = []string{".->", ".-"}
	default:
		return edgeOp{}, "", false, nil
	}
	body := s[len(prefix):]
	if body == "" || !unicode.IsSpace(rune(body[0])) {
		// "-.text.->" and "==text==>": Mermaid normally wants spaces around
		// the label, but writing it tight is common enough to accept.
		if body != "" {
			for _, c := range candidates {
				if i := strings.Index(body, c); i > 0 {
					op := edgeOp{Label: normalizeEdgeLabel(body[:i]), Style: edgeStyleOf(c), Head: edgeHeadOf(c)}
					return op, strings.TrimSpace(body[i+len(c):]), true, nil
				}
			}
		}
		if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "=") {
			return edgeOp{}, "", false, fmt.Errorf("无法识别的边运算符 %q", s)
		}
		return edgeOp{}, "", false, nil
	}
	best, at := "", -1
	for _, c := range candidates {
		if i := strings.Index(body, c); i >= 0 && (at < 0 || i < at) {
			best, at = c, i
		}
	}
	if at < 0 {
		return edgeOp{}, "", false, fmt.Errorf("边标签没有闭合：%q", s)
	}
	label := normalizeEdgeLabel(body[:at])
	rest := strings.TrimSpace(body[at+len(best):])
	return edgeOp{Label: label, Style: edgeStyleOf(best), Head: edgeHeadOf(best)}, rest, true, nil
}

// edgeStyleOf reads the line style off a complete edge token.
func edgeStyleOf(tok string) flowEdgeStyle {
	switch {
	case strings.HasPrefix(tok, "=="):
		return flowThick
	case strings.HasPrefix(tok, "."):
		return flowDashed
	}
	return flowSolid
}

// edgeHeadOf reads the end marker off a complete edge token.
func edgeHeadOf(tok string) flowHead {
	switch {
	case strings.HasSuffix(tok, ">"):
		return flowArrow
	case strings.HasSuffix(tok, "x"):
		return flowCross
	case strings.HasSuffix(tok, "o"):
		return flowCircleHead
	}
	return flowNone
}

func normalizeEdgeLabel(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

func decodeRune(s string) (rune, int) {
	for _, r := range s {
		return r, len(string(r))
	}
	return 0, 0
}
