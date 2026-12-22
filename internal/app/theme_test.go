package app

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The toolbar toggle must change both the app's displayed state and the
// appearance source passed to mygo, then flip back cleanly.
func TestToggleThemeState(t *testing.T) {
	old := setThemeSource
	var calls []mygo.ThemeSource
	setThemeSource = func(s mygo.ThemeSource) { calls = append(calls, s) }
	t.Cleanup(func() { setThemeSource = old })

	a := testApp()
	a.themeSource = mygo.ThemeLight
	tt := ui.NewTester(a.view, 1120, 760)
	if _, ok := tt.Find("深色模式"); !ok {
		t.Fatalf("light state should offer dark mode: %q", tt.Texts())
	}

	if err := tt.Click("深色模式"); err != nil {
		t.Fatalf("click dark mode: %v", err)
	}
	if a.themeSource != mygo.ThemeDark {
		t.Errorf("app theme = %q, want dark", a.themeSource)
	}
	tt.Frame()
	if _, ok := tt.Find("浅色模式"); !ok {
		t.Errorf("dark state should offer light mode: %q", tt.Texts())
	}

	if err := tt.Click("浅色模式"); err != nil {
		t.Fatalf("click light mode: %v", err)
	}
	if a.themeSource != mygo.ThemeLight {
		t.Errorf("app theme = %q, want light", a.themeSource)
	}
	if len(calls) != 2 || calls[0] != mygo.ThemeDark || calls[1] != mygo.ThemeLight {
		t.Errorf("theme source calls = %v, want [dark light]", calls)
	}
}

// URL variable colors are derived from c.Theme() each frame, so the same
// document renders with light and dark token/background colors.
func TestURLHighlightFollowsTheme(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a := testApp()
		a.openRequest(a.collections[0].Requests[0])
		var theme *ui.Theme
		view := func() {
			c := ui.Current()
			theme = c.Theme()
			a.view()
		}
		tt := ui.NewTesterWith(view, 1120, 760, ui.TesterOptions{Dark: dark})
		tt.Frame()

		if theme.Dark != dark {
			t.Errorf("dark=%v but theme.Dark=%v", dark, theme.Dark)
		}
		h := a.activeTab().URLHL
		if h == nil || h.state.Theme == nil {
			t.Fatalf("URL editor theme missing for dark=%v", dark)
		}
		if got := h.state.Theme.Tokens[editor.TokenVariable].Color; got != theme.Accent {
			t.Errorf("dark=%v token color = %v, want accent %v", dark, got, theme.Accent)
		}
		if len(h.state.TextBackgrounds) == 0 {
			t.Fatalf("dark=%v has no variable backgrounds", dark)
		}
		for _, b := range h.state.TextBackgrounds {
			if b.Color != theme.Accent.Alpha(0.18) && b.Color != theme.Danger.Alpha(0.18) {
				t.Errorf("dark=%v background %v is not themed", dark, b.Color)
			}
		}
	}
}
