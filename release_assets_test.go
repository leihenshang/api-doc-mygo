// These gates check what the packages ship rather than what they run, so they
// live at the root with their inputs: go.mod, THIRD_PARTY_NOTICES.md,
// resources/ and build/. See structure_test.go for why they are not moved into
// a subdirectory, which would make every path climb back with "..".
package main

import (
	"go/parser"
	"go/token"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestThirdPartyNoticesCoverImports keeps the NOTICE honest. A dependency added
// without a license entry is a compliance bug that only shows up at release
// time, when nobody remembers which package needs which text; this fails at
// `go test` instead.
func TestThirdPartyNoticesCoverImports(t *testing.T) {
	notice, err := os.ReadFile("THIRD_PARTY_NOTICES.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(notice)
	for _, mod := range importedModules(t) {
		// The table writes modules in backticks; match the bare path so a
		// missing backtick does not hide a missing entry.
		if !strings.Contains(text, mod) {
			t.Errorf("THIRD_PARTY_NOTICES.md has no entry for %q; add it with its license and purpose", mod)
		}
	}
}

// importedModules lists the third-party module paths the production code
// imports, trimmed to the module root (github.com/a/b for any subpackage).
func importedModules(t *testing.T) []string {
	t.Helper()
	seen := map[string]bool{}
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "build", ".mygo", "testdata", "vendor", ".git", "doc":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if perr != nil {
			return perr
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if mod := moduleRoot(p); mod != "" {
				seen[mod] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(seen))
	for mod := range seen {
		out = append(out, mod)
	}
	sort.Strings(out)
	return out
}

// moduleRoot returns the module path for an import path, or "" for this module
// and the standard library.
func moduleRoot(importPath string) string {
	switch {
	case importPath == "" || importPath == "api-doc-mygo",
		strings.HasPrefix(importPath, "api-doc-mygo/"):
		return ""
	case strings.HasPrefix(importPath, "github.com/"):
		parts := strings.Split(importPath, "/")
		if len(parts) < 3 {
			return ""
		}
		return strings.Join(parts[:3], "/")
	case strings.HasPrefix(importPath, "golang.org/x/"):
		parts := strings.Split(importPath, "/")
		if len(parts) < 3 {
			return ""
		}
		return strings.Join(parts[:3], "/")
	case strings.HasPrefix(importPath, "gopkg.in/"):
		parts := strings.Split(importPath, "/")
		if len(parts) < 2 {
			return ""
		}
		return strings.Join(parts[:2], "/")
	case strings.HasPrefix(importPath, "go."):
		// go.digitalxero.dev/rpm style vanity paths.
		parts := strings.Split(importPath, "/")
		if len(parts) < 2 {
			return ""
		}
		return strings.Join(parts[:2], "/")
	}
	// A first path element with a dot is a domain, so the import is third
	// party; otherwise it is the standard library.
	if strings.Contains(strings.Split(importPath, "/")[0], ".") {
		parts := strings.Split(importPath, "/")
		if len(parts) >= 2 {
			return strings.Join(parts[:2], "/")
		}
	}
	return ""
}

// TestNoticeEntriesExistInGoMod is the other direction: a row for a module the
// project no longer depends on makes readers hunt for code that is not there.
func TestNoticeEntriesExistInGoMod(t *testing.T) {
	gomod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	notice, err := os.ReadFile("THIRD_PARTY_NOTICES.md")
	if err != nil {
		t.Fatal(err)
	}
	rowRE := regexp.MustCompile("\\| `([^`]+)` \\|")
	for _, m := range rowRE.FindAllStringSubmatch(string(notice), -1) {
		mod := m[1]
		if !strings.Contains(mod, "/") {
			continue // a resource row, not a module
		}
		if !strings.Contains(string(gomod), mod) {
			t.Errorf("THIRD_PARTY_NOTICES.md lists %q, which is not in go.mod", mod)
		}
	}
}

// TestAppIconIsUsable checks the icon the packagers pick up: it must exist, be
// a real PNG and be large enough that a 256px desktop icon is downscaled rather
// than upscaled (an upscaled icon is the blurry one users notice).
func TestAppIconIsUsable(t *testing.T) {
	// icon.png ships in the package and needs headroom for a 256px desktop
	// entry; icon-dev.png is only the development window icon.
	minSide := map[string]int{"resources/icon.png": 256, "resources/icon-dev.png": 128}
	for _, name := range []string{"resources/icon.png", "resources/icon-dev.png"} {
		f, err := os.Open(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil {
			t.Fatalf("%s is not a decodable PNG: %v", name, err)
		}
		if want := minSide[name]; cfg.Width < want || cfg.Height < want {
			t.Errorf("%s is %dx%d; want at least %dx%d so window and tray icons are downscaled",
				name, cfg.Width, cfg.Height, want, want)
		}
		if cfg.Width != cfg.Height {
			t.Errorf("%s is %dx%d; application icons must be square", name, cfg.Width, cfg.Height)
		}
	}
}

// TestBuildIconsMatchResources checks the generated icons in build/ when they
// are present: the packager copies resources/icon.png, and a stale copy would
// ship the old logo without any test noticing.
func TestBuildIconsMatchResources(t *testing.T) {
	want, err := os.ReadFile("resources/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	matches, _ := filepath.Glob("build/*/icon.png")
	if len(matches) == 0 {
		t.Skip("no build output to compare; run scripts/build-linux.sh first")
	}
	for _, path := range matches {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if len(got) != len(want) || string(got) != string(want) {
			t.Errorf("%s differs from resources/icon.png; rebuild so the packaged icon matches the source", path)
		}
	}
}
