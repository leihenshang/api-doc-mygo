package xmlview

import "testing"

func TestParseXML(t *testing.T) {
	doc, ok := Parse(`<root id="1"><name>demo</name></root>`)
	if !ok {
		t.Fatal("valid XML not recognized")
	}
	if doc.Text != `<root id="1"><name>demo</name></root>` {
		t.Errorf("text changed: %q", doc.Text)
	}
	if len(doc.Spans(false)) == 0 || len(doc.Spans(true)) == 0 {
		t.Error("spans not built")
	}
}

func TestRejectsPlainText(t *testing.T) {
	if _, ok := Parse("hello"); ok {
		t.Fatal("plain text parsed as XML")
	}
}
