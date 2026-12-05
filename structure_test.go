package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// sourceLineLimit is the cap of doc/代码结构规范.md §3. It exists because two
// files had grown past 2000 lines before the 2026-12 restructure, and nothing
// stopped them: the gate is the only thing that keeps a view from absorbing its
// neighbours again.
const sourceLineLimit = 900

// sourceLineLimitExempt are data tables, not code: a locale file is one line per
// string and splitting it would only make a translation harder to find.
var sourceLineLimitExempt = map[string]bool{"locale_en.go": true}

func TestSourceFileSize(t *testing.T) {
	for _, dir := range []string{"internal/app", "internal/model", "internal/store", "internal/send", "internal/i18n"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			if sourceLineLimitExempt[name] {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Count(string(data), "\n")
			if lines > sourceLineLimit {
				t.Errorf("%s/%s: %d lines, over the %d-line cap — split it by responsibility "+
					"(see doc/代码结构规范.md §3)", dir, name, lines, sourceLineLimit)
			}
		}
	}
}

// TestRootIsEntryOnly keeps top-level Go code small: implementation lives in
// internal/<domain>, while the root package only wires the executable.
func TestRootIsEntryOnly(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") {
			continue
		}
		if name == "main.go" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		t.Errorf("root implementation file %s; move it under internal/<domain>", name)
	}
}

// TestInternalDoesNotImportRoot holds the dependency direction of
// doc/代码结构规范.md §4: internal packages must stay usable without the window,
// so they may not reach back into the main package.
func TestInternalDoesNotImportRoot(t *testing.T) {
	err := filepath.WalkDir("internal", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			if p == "api-doc-mygo" {
				t.Errorf("%s imports the main package; move the shared code into internal instead", path)
			}
			if strings.HasPrefix(path, "internal/model/") || strings.HasPrefix(path, "internal/store/") ||
				strings.HasPrefix(path, "internal/send/") || strings.HasPrefix(path, "internal/i18n/") {
				if p == "api-doc-mygo/internal/app" {
					t.Errorf("%s imports internal/app; the domain layer must stay UI-free", path)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
