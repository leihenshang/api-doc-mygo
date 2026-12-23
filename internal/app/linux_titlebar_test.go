package app

import (
	"strings"
	"testing"
)

func TestTitleBarStyleSizesWindowButtons(t *testing.T) {
	old := setGTKCSS
	t.Cleanup(func() { setGTKCSS = old })
	var got string
	setGTKCSS = func(css string) error {
		got = css
		return nil
	}
	applyTitleBarStyle()
	if !strings.Contains(got, "windowcontrols button > image") || !strings.Contains(got, "32px") {
		t.Fatalf("title bar style = %q, want the 32px window-button rule", got)
	}
}
