package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// One query finds the same URL in two different roots, and the hint shows the
// method, URL and root so the user can tell the hits apart before opening one.
func TestPaletteSearchesURLAcrossRoots(t *testing.T) {
	mk := func(name, dir string, url string) *collection {
		c := &collection{Name: name, Dir: dir, Envs: map[string]*environment{}}
		c.Requests = []*Request{{
			ID: "列表.yml", Name: "列表", Method: "GET", URL: url, Kind: "http", Root: dir,
		}}
		return c
	}
	a := newApp([]*collection{
		mk("团队 A", "/tmp/a", "https://api.example.com/users?team=a"),
		mk("团队 B", "/tmp/b", "https://api.example.com/users?team=b"),
		mk("无关", "/tmp/c", "https://other.example.com/health"),
	})
	a.paletteQuery = "api.example.com/users"
	cmds := a.paletteCommands()
	var hints []string
	for _, cmd := range cmds {
		if strings.HasPrefix(cmd.label, "打开：") {
			hints = append(hints, cmd.hint)
		}
	}
	if len(hints) != 2 {
		t.Fatalf("cross-root URL search = %v", hints)
	}
	joined := strings.Join(hints, "\n")
	if !strings.Contains(joined, "团队 A") || !strings.Contains(joined, "团队 B") {
		t.Errorf("root not shown in hints: %s", joined)
	}

	// A method query works too.
	a.paletteQuery = "get"
	if got := a.paletteCommands(); len(got) < 2 {
		t.Errorf("method search returned %d commands", len(got))
	}

	// Narrowing the query replaces the result set (latest query wins).
	a.paletteQuery = "team=b"
	cmds = a.paletteCommands()
	if len(cmds) != 1 || !strings.Contains(cmds[0].hint, "团队 B") {
		t.Errorf("narrowed search = %+v", cmds)
	}
}

func TestWatchIgnore(t *testing.T) {
	cases := map[string]bool{
		".git/config":        true,
		".sync.json":         true,
		"a/b.yml~":           true,
		".a.yml.swp":         true,
		"assets/logo.png":    true,
		".conflicts/x.yml":   true,
		"用户/列表.yml":          false,
		"opencollection.yml": false,
	}
	for rel, want := range cases {
		if got := watchIgnore(rel, false); got != want {
			t.Errorf("watchIgnore(%q) = %v, want %v", rel, got, want)
		}
	}
}

// Our own save also fires a watch event; the content hash already matches, so
// it must not reload. A real external edit does.
func TestExternalChangeIsNew(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: w\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reqPath := filepath.Join(dir, "列表.yml")
	body := "info:\n  name: 列表\n  type: http\n  seq: 1\nhttp:\n  method: GET\n  url: https://example.com/a\n"
	if err := os.WriteFile(reqPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Requests[0]

	// Same bytes: this is our own write coming back.
	if externalChangeIsNew(c, []string{r.ID}) {
		t.Error("unchanged file reported as an external change")
	}

	// A real edit from another program.
	if err := os.WriteFile(reqPath, []byte(strings.Replace(body, "example.com/a", "example.com/b", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if !externalChangeIsNew(c, []string{r.ID}) {
		t.Error("external edit not detected")
	}

	// A new file that the tree does not know about.
	if !externalChangeIsNew(c, []string{"新增.yml"}) {
		t.Error("new file not detected")
	}

	// Bookkeeping files are ignored even when they change.
	if externalChangeIsNew(c, []string{".sync.json"}) {
		t.Error("ignored file treated as a change")
	}
}

func TestCollectionByDir(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	if got := a.collectionByDir(c.Dir); got != c {
		t.Errorf("collectionByDir = %+v", got)
	}
	if got := a.collectionByDir("/nope"); got != nil {
		t.Errorf("unknown dir = %+v", got)
	}
}
