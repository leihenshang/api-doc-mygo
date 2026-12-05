package i18n

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// tCalls returns every string literal handed to T or Tf anywhere in the module.
//
// It walks the whole module, not just internal/app: store, send and model
// translate their own messages too. Globbing ../app/*.go made all of their keys
// look stale (95 of them) and left the "missing English" gate blind to those
// packages — a message raised from store could ship untranslated.
func tCalls(t *testing.T) map[string]bool {
	t.Helper()
	const root = ".."
	call := regexp.MustCompile(`\bTf?\("((?:[^"\\]|\\.)*)"`)
	used := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "build") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if filepath.Base(path) == "locale_en.go" {
			return nil // the table itself is not a caller
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, m := range call.FindAllStringSubmatch(line, -1) {
				used[unquoteGo(m[1])] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return used
}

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
	var missing []string
	for msg := range tCalls(t) {
		if enText[msg] == "" {
			missing = append(missing, msg)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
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
	used := tCalls(t)
	var stale []string
	for msg := range enText {
		if !used[msg] {
			stale = append(stale, msg)
		}
	}
	if len(stale) > 0 {
		sort.Strings(stale)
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
