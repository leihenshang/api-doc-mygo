package app

import (
	"testing"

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

	root, ok := tab.jsonTreeFor(tab.Res.Body)
	if !ok {
		t.Fatal("no tree")
	}
	user := findJSONNode(root, "$.user")
	if user == nil {
		t.Fatal("$.user missing")
	}
	tab.toggleJSONNode(user)
	tt.Frame()
	if tt.HasText(`"name": "alice"`) {
		t.Error("collapsed user still rendered its children")
	}
	if !tt.HasText(`"user": {…}`) {
		t.Errorf("collapsed user row missing: %q", tt.Texts())
	}

	tab.toggleJSONNode(user)
	tt.Frame()
	if !tt.HasText(`"name": "alice"`) {
		t.Error("expanded user did not restore its children")
	}
}

func TestJSONTreeDepthPresetAndManualFold(t *testing.T) {
	tab := &tab{jsonDepth: 1}
	tree, ok := tab.jsonTreeFor(`{"a":{"b":{"c":1}},"d":2}`)
	if !ok {
		t.Fatal("no tree")
	}
	aNode := findJSONNode(tree, "$.a")
	bNode := findJSONNode(tree, "$.a.b")
	if aNode == nil || bNode == nil {
		t.Fatal("nodes missing")
	}
	if !tab.jsonCollapsedAt(aNode) || !tab.jsonCollapsedAt(bNode) {
		t.Error("depth 1 should collapse first-level containers")
	}
	tab.toggleJSONNode(aNode)
	if tab.jsonCollapsedAt(aNode) {
		t.Error("manual triangle should expand a preset-collapsed node")
	}
	if !tab.jsonCollapsedAt(bNode) {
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
