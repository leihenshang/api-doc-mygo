package jsonview

import (
	"strings"
	"testing"
)

func TestParseDepth(t *testing.T) {
	body := `{"a":{"b":{"c":1}},"items":[{"id":1}]}`
	full, ok := ParseDepth(body, 0)
	if !ok || !strings.Contains(full.Text, `"c": 1`) {
		t.Fatalf("full = %q", full.Text)
	}
	one, _ := ParseDepth(body, 1)
	if !strings.Contains(one.Text, "{…}") || strings.Contains(one.Text, `"c"`) {
		t.Errorf("depth 1 = %q", one.Text)
	}
	two, _ := ParseDepth(body, 2)
	if strings.Contains(two.Text, `"c"`) {
		t.Errorf("depth 2 = %q", two.Text)
	}
}
