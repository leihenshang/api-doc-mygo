package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func findJSONNode(n *jsonTreeNode, path string) *jsonTreeNode {
	if n == nil {
		return nil
	}
	if n.path == path {
		return n
	}
	for _, child := range n.children {
		if got := findJSONNode(child, path); got != nil {
			return got
		}
	}
	return nil
}

func TestJSONTreeFoldsPerNode(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Res = &result{
		Status: 200, StatusText: "OK", Method: "GET", URL: "http://example.test/api",
		Body:        `{"user":{"name":"alice","roles":["admin","dev"]},"ok":true}`,
		ContentType: "application/json",
	}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	for _, want := range []string{`"user": {`, `"name": "alice"`, `"roles": [`, `"ok": true`} {
		if !tt.HasText(want) {
			t.Errorf("tree missing %q: %q", want, tt.Texts())
		}
	}

	if !tab.jsonTree.ensure(tab.Res.Body) {
		t.Fatal("no tree")
	}
	user := findJSONNode(tab.jsonTree.root, "$.user")
	if user == nil {
		t.Fatal("$.user missing")
	}
	tab.jsonTree.toggle(user)
	tt.Frame()
	if tt.HasText(`"name": "alice"`) {
		t.Error("collapsed user still rendered its children")
	}
	if !tt.HasText(`"user": {…}`) {
		t.Errorf("collapsed user row missing: %q", tt.Texts())
	}

	tab.jsonTree.toggle(user)
	tt.Frame()
	if !tt.HasText(`"name": "alice"`) {
		t.Error("expanded user did not restore its children")
	}
}

func TestJSONTreeDepthPresetAndManualFold(t *testing.T) {
	tab := &tab{}
	tab.jsonTree.depth = 1
	if !tab.jsonTree.ensure(`{"a":{"b":{"c":1}},"d":2}`) {
		t.Fatal("no tree")
	}
	aNode := findJSONNode(tab.jsonTree.root, "$.a")
	bNode := findJSONNode(tab.jsonTree.root, "$.a.b")
	if aNode == nil || bNode == nil {
		t.Fatal("nodes missing")
	}
	if !tab.jsonTree.collapsedAt(aNode) || !tab.jsonTree.collapsedAt(bNode) {
		t.Error("depth 1 should collapse first-level containers")
	}
	tab.jsonTree.toggle(aNode)
	if tab.jsonTree.collapsedAt(aNode) {
		t.Error("manual triangle should expand a preset-collapsed node")
	}
	if !tab.jsonTree.collapsedAt(bNode) {
		t.Error("expanding the parent changed the preset for a deeper node")
	}
}

// Clicking the root triangle itself (not just the model) collapses and
// restores the whole tree.
func TestJSONTreeTriangleClick(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Res = &result{Status: 200, StatusText: "OK", Body: `{"a":1,"b":{"c":2}}`, ContentType: "application/json"}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("收起"); err != nil {
		t.Fatalf("root triangle: %v", err)
	}
	tt.Frame()
	if tt.HasText(`"a": 1`) {
		t.Error("root click did not collapse children")
	}
	if !tt.HasText("{…}") {
		t.Errorf("collapsed root row missing: %q", tt.Texts())
	}
	if err := tt.Click("展开"); err != nil {
		t.Fatalf("expand root: %v", err)
	}
	tt.Frame()
	if !tt.HasText(`"a": 1`) {
		t.Error("second click did not expand")
	}
}

// The tree list builds only the rows in view: a large response with tens of
// thousands of nodes must build a bounded number of rows per frame instead of
// every node (which made scrolling and dragging a ~400KB JSON stutter).
func TestJSONTreeLargeBodyBuildsOnlyVisibleRows(t *testing.T) {
	if testing.Short() {
		t.Skip("large body skipped in -short")
	}
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	var b strings.Builder
	b.WriteString(`{"data":[`)
	for b.Len() < 400<<10 {
		b.WriteString(`{"id":123,"name":"用户名称","tags":["x","y"]},`)
	}
	b.WriteString(`{}]}`)
	tab.Res = &result{Status: 200, StatusText: "OK", Method: "GET", URL: "http://example.test/api", Body: b.String(), ContentType: "application/json"}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	rows := len(tab.jsonTree.rowsFor())
	if rows < 5000 {
		t.Fatalf("expected a large tree, got %d rows", rows)
	}
	// A virtual list builds only its viewport (plus overscan), not the whole
	// tree: the visible text list must be far smaller than the row count.
	visibleTexts := len(tt.Texts())
	if visibleTexts > 600 {
		t.Errorf("built %d texts for %d rows; the tree is not virtualized", visibleTexts, rows)
	}
	// And the frame after the first (rows measured) stays cheap and shows
	// the first rows.
	start := time.Now()
	tt.Frame()
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Errorf("steady frame took %v for a 400KB JSON; want < 200ms", d)
	}
	if !tt.HasText(`"name": "用户名称"`) {
		t.Errorf("first rows not rendered: %q", tt.Texts()[:min(5, len(tt.Texts()))])
	}
}

// The request body and the response sample reuse the same JSON tree component:
// turning on 树形 draws the foldable, virtualized rows and folding a node hides
// its children in both places.
func TestJSONTreeReusedByBodyAndSample(t *testing.T) {
	a := testApp()
	r := a.collections[0].Folders[0].Requests[0].Clone()
	r.BodyType = "json"
	r.BodyRaw = `{"name":"api","nested":{"id":1,"tags":["a","b"]}}`
	doc := r.EnsureRespDoc()
	doc.ContentType = respTypeJSON
	doc.Sample = `{"code":0,"data":[{"id":7,"name":"x"}]}`
	a.openRequest(r)
	tab := a.activeTab()
	tt := ui.NewTester(a.view, 1120, 760)

	tab.setSection(1)
	tt.Frame()
	if tab.BodyTreeOn {
		t.Fatal("tree should be off by default")
	}
	tab.setBodyTreeOn(true)
	tt.Frame()
	for _, want := range []string{`"name": "api"`, `"nested": {`, `"id": 1`} {
		if !tt.HasText(want) {
			t.Errorf("request body tree missing %q: %q", want, tt.Texts())
		}
	}
	if tab.bodyTree.root == nil || len(tab.bodyTree.rowsFor()) == 0 {
		t.Fatal("body tree was not built")
	}
	nested := findJSONNode(tab.bodyTree.root, "$.nested")
	if nested == nil {
		t.Fatal("$.nested missing in body tree")
	}
	tab.bodyTree.toggle(nested)
	tt.Frame()
	if tt.HasText(`"id": 1`) {
		t.Error("folding a body tree node did not hide its children")
	}
	if !tt.HasText(`"nested": {…}`) {
		t.Errorf("folded body tree row missing: %q", tt.Texts())
	}

	tab.setSection(4)
	tt.Frame()
	tab.setRespSampleTreeOn(true)
	tt.Frame()
	for _, want := range []string{`"code": 0`, `"data": [`, `"id": 7`} {
		if !tt.HasText(want) {
			t.Errorf("response sample tree missing %q: %q", want, tt.Texts())
		}
	}
	if tab.respSampleTree.root == nil || len(tab.respSampleTree.rowsFor()) == 0 {
		t.Fatal("response sample tree was not built")
	}
	data := findJSONNode(tab.respSampleTree.root, "$.data")
	if data == nil {
		t.Fatal("$.data missing in sample tree")
	}
	tab.respSampleTree.toggle(data)
	tt.Frame()
	if tt.HasText(`"id": 7`) {
		t.Error("folding a sample tree node did not hide its children")
	}
}

// Dragging across rows of the JSON tree selects several rows at once, not
// just the one the pointer started in: the whole list shares one selection.
func TestJSONTreeSelectsAcrossRows(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Res = &result{Status: 200, StatusText: "OK", Method: "GET", URL: "http://example.test/api",
		Body: `{"user":{"name":"alice","roles":["admin","dev"]},"ok":true}`, ContentType: "application/json"}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	from, ok := tt.Find(`"ok": true,`)
	if !ok {
		t.Fatalf("ok row not found: %q", tt.Texts())
	}
	to, ok := tt.Find(`"name": "alice",`)
	if !ok {
		t.Fatalf("name row not found: %q", tt.Texts())
	}
	tt.Drag(
		ui.Point{X: from.X + 2, Y: from.Y + from.H/2},
		ui.Point{X: to.X + to.W - 2, Y: to.Y + to.H/2},
	)
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	got := tt.Clipboard()
	if !strings.Contains(got, "\n") {
		t.Fatalf("selection stayed on one row: %q", got)
	}
	for _, want := range []string{`"ok": true`, `"user": {`, `"name": "alice"`} {
		if !strings.Contains(got, want) {
			t.Errorf("copied selection missing %q: %q", want, got)
		}
	}
}

// Non-JSON text in the body editor falls back to the source editor with a hint
// instead of drawing an empty tree.
func TestJSONTreeBodyFallsBackForNonJSON(t *testing.T) {
	a := testApp()
	r := a.collections[0].Folders[0].Requests[0].Clone()
	r.BodyType = "text"
	r.BodyRaw = `hello world`
	a.openRequest(r)
	tab := a.activeTab()
	tab.setSection(1)
	tab.setBodyTreeOn(true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("内容不是 JSON 对象或数组，无法显示树形") {
		t.Errorf("missing non-JSON hint: %q", tt.Texts())
	}
	if tab.BodyHL == nil || tab.BodyHL.state.Buffer.String() != "hello world" {
		t.Errorf("non-JSON body should stay in the source editor")
	}
}
