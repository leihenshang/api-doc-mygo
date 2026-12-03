package xmlview

import (
	"strings"
	"testing"
)

func TestParseDepthCollapses(t *testing.T) {
	body := `<root><a><b>deep</b></a><c>kept</c></root>`
	doc, ok := ParseDepth(body, 1)
	if !ok {
		t.Fatal("not parsed")
	}
	if !strings.Contains(doc.Text, "…") || !strings.Contains(doc.Text, "root") {
		t.Errorf("collapsed = %q", doc.Text)
	}
	if strings.Contains(doc.Text, "deep") {
		t.Errorf("deep content not collapsed: %q", doc.Text)
	}
}
