package syncindex

import (
	"fmt"
	"path/filepath"
	"testing"
)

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
