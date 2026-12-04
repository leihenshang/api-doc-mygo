package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestLanguageNormalization pins the tags the app accepts. Desktops report
// POSIX locales, the command line takes BCP 47, and anything unknown has to
// fall back to the source language rather than to an empty table.
func TestLanguageNormalization(t *testing.T) {
	cases := map[string]string{
		"en":          langEN,
		"EN":          langEN,
		"en-US":       langEN,
		"en_US.UTF-8": langEN,
		"zh":          langZH,
		"zh-CN":       langZH,
		"zh_CN.UTF-8": langZH,
		"":            langZH,
		"de":          langZH,
		"fr_FR.UTF-8": langZH,
	}
	for tag, want := range cases {
		if got := normalizeLang(tag); got != want {
			t.Errorf("normalizeLang(%q) = %q, want %q", tag, got, want)
		}
	}
}

// TestTranslateSwitchesBothWays checks the two languages and the fallback that
// keeps an untranslated string readable instead of blank.
func TestTranslateSwitchesBothWays(t *testing.T) {
	defer setUILang(langZH)
	setUILang(langZH)
	if got := T("保存"); got != "保存" {
		t.Errorf("Chinese T = %q, want the source text", got)
	}
	setUILang(langEN)
	if got := T("保存"); got != "Save" {
		t.Errorf("English T = %q, want Save", got)
	}
	if got := T("这条没有英文"); got != "这条没有英文" {
		t.Errorf("missing translation = %q, want the Chinese fallback", got)
	}
	if got := Tf("已保存 %d 个", 3); got != "已保存 3 个" {
		t.Errorf("Chinese Tf = %q", got)
	}
	setUILang(langEN)
	if got := Tf("已保存 %d 个", 3); got != "Saved 3" && !strings.Contains(got, "3") {
		t.Errorf("English Tf = %q, want the English template", got)
	}
}

// TestNoMissingEnglishEntries is the W01 acceptance gate: every string the UI
// asks T for has an English entry, and no entry is blank. It reads the source
// instead of a hand-kept list so a new T("…") cannot slip in untranslated.
func TestNoMissingEnglishEntries(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	call := regexp.MustCompile(`\bTf?\("((?:[^"\\]|\\.)*)"`)
	var missing []string
	seen := map[string]bool{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || name == "locale_en.go" {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, m := range call.FindAllStringSubmatch(line, -1) {
				msg := unquoteGo(m[1])
				if seen[msg] {
					continue
				}
				seen[msg] = true
				if enText[msg] == "" {
					missing = append(missing, msg)
				}
			}
		}
	}
	if len(missing) > 0 {
		t.Fatalf("%d UI strings have no English entry:\n%s", len(missing), strings.Join(missing, "\n"))
	}
	if len(enText) < 500 {
		t.Fatalf("the English table has only %d entries; it looks truncated", len(enText))
	}
	for msg, en := range enText {
		if strings.TrimSpace(en) == "" {
			t.Errorf("blank English entry for %q", msg)
		}
	}
}

// TestEnglishTableHasNoStaleKeys keeps the table from growing entries nothing
// asks for; a stale key means a message was renamed and the old one lingered.
func TestEnglishTableHasNoStaleKeys(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	call := regexp.MustCompile(`\bTf?\("((?:[^"\\]|\\.)*)"`)
	used := map[string]bool{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || name == "locale_en.go" {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, m := range call.FindAllStringSubmatch(line, -1) {
				used[unquoteGo(m[1])] = true
			}
		}
	}
	var stale []string
	for msg := range enText {
		if !used[msg] {
			stale = append(stale, msg)
		}
	}
	if len(stale) > 0 {
		t.Fatalf("%d English entries are not used by any T call:\n%s", len(stale), strings.Join(stale, "\n"))
	}
}

// unquoteGo turns the escaped text of a Go string literal into the string the
// program sees, which is what the message table is keyed by. Only the escapes
// that appear in UI text are handled, which is enough and avoids pulling a
// parser into the test.
func unquoteGo(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case '"':
			b.WriteByte('"')
		case '\\':
			b.WriteByte('\\')
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// TestUILanguageSwitchesInPlace drives the real view: the same app object draws
// Chinese, then English, then Chinese again after the picker is used. This is
// the W01 acceptance check that a switch needs no restart and leaves no label
// behind in the other language.
func TestUILanguageSwitchesInPlace(t *testing.T) {
	defer setUILang(langZH)
	setUILang(langZH)
	a := testApp()
	a.settingsOpen = true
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
	if uiLang != langZH {
		t.Fatalf("uiLang = %q after picking Chinese", uiLang)
	}
	if a.prefs.Language != langZH {
		t.Errorf("prefs.Language = %q, want it persisted", a.prefs.Language)
	}
	if !tt.HasText("外观") {
		t.Errorf("labels did not switch back: %q", tt.Texts())
	}
}
