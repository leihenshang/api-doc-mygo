package app

import (
	"testing"

	"api-doc-mygo/internal/i18n"

	"github.com/egoist/mygo/ui"
)

// TestUILanguageSwitchesInPlace drives the real view: the same app object draws
// Chinese, then English, then Chinese again after the picker is used. This is
// the W01 acceptance check that a switch needs no restart and leaves no label
// behind in the other language.
func TestUILanguageSwitchesInPlace(t *testing.T) {
	defer setUILang(langZH)
	setUILang(langZH)
	a := testApp()
	a.settingsOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("外观") || !tt.HasText("语言") {
		t.Fatalf("Chinese settings missing labels: %q", tt.Texts())
	}

	setUILang(langEN)
	tt.Frame()
	if !tt.HasText("Appearance") || !tt.HasText("Language") {
		t.Fatalf("English settings missing labels: %q", tt.Texts())
	}
	if tt.HasText("外观") {
		t.Errorf("Chinese label still drawn in English mode: %q", tt.Texts())
	}

	// The picker itself writes the preference and switches back.
	if err := tt.Click("中文"); err != nil {
		t.Fatalf("language picker: %v", err)
	}
	tt.Frame()
	if i18n.Current() != langZH {
		t.Fatalf("uiLang = %q after picking Chinese", i18n.Current())
	}
	if a.prefs.Language != langZH {
		t.Errorf("prefs.Language = %q, want it persisted", a.prefs.Language)
	}
	if !tt.HasText("外观") {
		t.Errorf("labels did not switch back: %q", tt.Texts())
	}
}
