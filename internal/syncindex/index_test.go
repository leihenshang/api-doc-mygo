package syncindex

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"api-doc-mygo/internal/channel"
)

// 同步索引按通道分目录，两个通道不会挂载同一个 sqlite 库。
func TestOpenFollowsChannel(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("API_DOC_MYGO_CHANNEL", "release")
	channel.Detect("api-doc-mygo")
	idx, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := filepath.Dir(idx.Path()), filepath.Join(dir, "api-doc-mygo", "index"); got != want {
		t.Errorf("release index dir = %q, want %q", got, want)
	}
	_ = idx.Close()

	t.Setenv("API_DOC_MYGO_CHANNEL", "dev")
	channel.Detect("api-doc-mygo")
	t.Cleanup(func() {
		_ = os.Unsetenv("API_DOC_MYGO_CHANNEL")
		channel.Detect("api-doc-mygo")
	})
	dev, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dev.Close()
	if got, want := filepath.Dir(dev.Path()), filepath.Join(dir, "api-doc-mygo-dev", "index"); got != want {
		t.Errorf("dev index dir = %q, want %q", got, want)
	}
}

func TestRebuildLookupAndSearch(t *testing.T) {
	idx, err := OpenFile(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Close()

	const n = 1000
	entries := make([]Entry, 0, n)
	for i := 0; i < n; i++ {
		entries = append(entries, Entry{
			UID:  fmt.Sprintf("uid-%04d", i),
			Path: fmt.Sprintf("分组%d/请求-%04d.yml", i%10, i),
			Kind: "api",
			Hash: "h",
		})
	}
	got, err := idx.Rebuild(entries)
	if err != nil {
		t.Fatal(err)
	}
	if got != n {
		t.Fatalf("indexed %d, want %d", got, n)
	}
	if c, _ := idx.Count(); c != n {
		t.Fatalf("count = %d", c)
	}
	e, ok, err := idx.Get("uid-0500")
	if err != nil || !ok {
		t.Fatalf("get: ok=%v err=%v", ok, err)
	}
	if e.Path != "分组0/请求-0500.yml" {
		t.Errorf("path = %q", e.Path)
	}
	if _, ok, _ := idx.Get("missing"); ok {
		t.Error("missing uid resolved")
	}
	hits, err := idx.Search("请求-0999", 10)
	if err != nil || len(hits) != 1 || hits[0].UID != "uid-0999" {
		t.Fatalf("search = %+v err=%v", hits, err)
	}
	if err := idx.Delete("uid-0999"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := idx.Get("uid-0999"); ok {
		t.Error("deleted uid still resolves")
	}

	// Rebuild is destructive and idempotent: a second pass with fewer entries
	// must leave exactly those, not append.
	if _, err := idx.Rebuild(entries[:10]); err != nil {
		t.Fatal(err)
	}
	if c, _ := idx.Count(); c != 10 {
		t.Errorf("count after rebuild = %d", c)
	}
}

func TestPutUpserts(t *testing.T) {
	idx, err := OpenFile(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Close()
	if err := idx.Put(Entry{UID: "a", Path: "旧.yml", Kind: "api"}); err != nil {
		t.Fatal(err)
	}
	if err := idx.Put(Entry{UID: "a", Path: "新.yml", Kind: "api", Hash: "h2"}); err != nil {
		t.Fatal(err)
	}
	e, _, _ := idx.Get("a")
	if e.Path != "新.yml" || e.Hash != "h2" {
		t.Errorf("upsert = %+v", e)
	}
}

func TestNormalizePath(t *testing.T) {
	cases := map[string]string{"./a/b.yml": "a/b.yml", "/a/b/": "a/b", "a//b": "a//b"}
	for in, want := range cases {
		if got := NormalizePath(in); got != want {
			t.Errorf("NormalizePath(%q) = %q, want %q", in, got, want)
		}
	}
}

// The search columns make a URL or method query work without walking the tree:
// a 1000-entry index answers by SQL only.
func TestSearchAllMatchesURLAndMethod(t *testing.T) {
	idx, err := OpenFile(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Close()

	entries := make([]Entry, 0, 1000)
	for i := 0; i < 1000; i++ {
		entries = append(entries, Entry{
			UID:  fmt.Sprintf("u-%04d", i),
			Path: fmt.Sprintf("组%d/请求%04d.yml", i%20, i),
			Kind: "api", Name: fmt.Sprintf("请求 %04d", i),
			Method: "GET", URL: fmt.Sprintf("https://api.example.com/v1/items/%d", i),
		})
	}
	entries = append(entries, Entry{UID: "post-1", Path: "写/创建.yml", Kind: "api", Name: "创建", Method: "POST", URL: "https://api.example.com/v1/items"})
	if _, err := idx.Rebuild(entries); err != nil {
		t.Fatal(err)
	}

	hits, err := idx.SearchAll("/v1/items/777", 10)
	if err != nil || len(hits) != 1 || hits[0].UID != "u-0777" {
		t.Fatalf("url search = %+v err=%v", hits, err)
	}
	hits, err = idx.SearchAll("POST", 10)
	if err != nil || len(hits) != 1 || hits[0].UID != "post-1" {
		t.Fatalf("method search = %+v err=%v", hits, err)
	}
	hits, _ = idx.SearchAll("请求 0999", 10)
	if len(hits) != 1 || hits[0].Name != "请求 0999" {
		t.Errorf("name search = %+v", hits)
	}
	if hits, _ := idx.SearchAll("  ", 10); len(hits) != 0 {
		t.Errorf("blank query returned %+v", hits)
	}
}

// An index written before the search columns existed is migrated in place
// rather than forcing a rebuild of every root on first launch.
func TestOldIndexMigratesSearchColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	idx, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an old file: drop the new columns.
	for _, col := range []string{"name", "method", "url"} {
		if _, err := idx.db.Exec(`ALTER TABLE entries DROP COLUMN ` + col); err != nil {
			t.Fatalf("drop %s: %v", col, err)
		}
	}
	idx.Close()

	again, err := OpenFile(path)
	if err != nil {
		t.Fatalf("reopen old index: %v", err)
	}
	defer again.Close()
	if err := again.Put(Entry{UID: "a", Path: "a.yml", Kind: "api", Name: "A", URL: "https://x/a"}); err != nil {
		t.Fatalf("put after migration: %v", err)
	}
	if hits, _ := again.SearchAll("https://x/a", 5); len(hits) != 1 {
		t.Errorf("search after migration = %+v", hits)
	}
}
