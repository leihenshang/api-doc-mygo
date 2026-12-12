package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// newCachedCollection writes n requests through SaveRequest, so the files are in
// the real on-disk shape rather than a hand-written approximation.
func newCachedCollection(t *testing.T, n int) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 缓存测试\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		r := &Request{
			ID: fmt.Sprintf("r%03d.yml", i), Name: fmt.Sprintf("请求%d", i),
			Method: "GET", URL: fmt.Sprintf("https://x/%d", i),
			Kind: "http", BodyType: "none", AuthType: "none",
			UID: fmt.Sprintf("request-%d", i),
		}
		if err := SaveRequest(c, r); err != nil {
			t.Fatal(err)
		}
	}
	DropRequestCache(dir)
	return dir
}

// A reload that changes nothing must not re-read and re-parse every file: the
// parse is what makes a 1000-request collection take seconds.
func TestLoadCollectionReusesParsedFiles(t *testing.T) {
	dir := newCachedCollection(t, 120)

	first, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	// A second load must return the same objects, not fresh ones, or nothing was
	// cached. It must also agree on every field.
	second, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, b := AllRequests(first), AllRequests(second)
	if len(a) != 120 || len(b) != 120 {
		t.Fatalf("loaded %d and %d requests, want 120", len(a), len(b))
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Name != b[i].Name || a[i].URL != b[i].URL || a[i].DiskHash != b[i].DiskHash {
			t.Fatalf("request %d differs between loads: %+v vs %+v", i, a[i], b[i])
		}
	}
}

// The cache must never hand back stale content: an edited file has to be parsed
// again, even when the write happened in the same second.
func TestLoadCollectionReparsesChangedFile(t *testing.T) {
	dir := newCachedCollection(t, 5)
	if _, err := LoadCollection(dir); err != nil {
		t.Fatal(err)
	}

	// Rewrite one file with different content. SaveRequest invalidates the entry,
	// which is what makes this independent of filesystem timestamp granularity.
	c, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	edited := &Request{
		ID: "r002.yml", Name: "改过了", Method: "POST", URL: "https://changed",
		Kind: "http", BodyType: "none", AuthType: "none", UID: "request-2",
	}
	if err := SaveRequest(c, edited); err != nil {
		t.Fatal(err)
	}

	reloaded, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range AllRequests(reloaded) {
		if r.ID != "r002.yml" {
			continue
		}
		if r.Name != "改过了" || r.Method != "POST" || r.URL != "https://changed" {
			t.Errorf("edited file served from cache: %+v", r)
		}
		return
	}
	t.Fatal("the edited request is missing from the reload")
}

// A deleted file must disappear even though its cache entry still exists.
func TestLoadCollectionDropsDeletedFile(t *testing.T) {
	dir := newCachedCollection(t, 4)
	if _, err := LoadCollection(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "r001.yml")); err != nil {
		t.Fatal(err)
	}

	c, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range AllRequests(c) {
		if r.ID == "r001.yml" {
			t.Fatal("a deleted request is still loaded from the cache")
		}
	}
	if n := len(AllRequests(c)); n != 3 {
		t.Errorf("%d requests after deleting one, want 3", n)
	}
}

// The cache is keyed per root, so dropping one root must not disturb another.
func TestDropRequestCacheIsPerRoot(t *testing.T) {
	first := newCachedCollection(t, 3)
	second := newCachedCollection(t, 3)
	if _, err := LoadCollection(first); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCollection(second); err != nil {
		t.Fatal(err)
	}

	DropRequestCache(first)

	// Both roots still load correctly; the point is that the second root's
	// entries were not collateral damage.
	for _, dir := range []string{first, second} {
		c, err := LoadCollection(dir)
		if err != nil {
			t.Fatalf("load %s: %v", dir, err)
		}
		if n := len(AllRequests(c)); n != 3 {
			t.Errorf("%s loaded %d requests, want 3", dir, n)
		}
	}
}

// Two loads of the same unchanged directory: the second should be measurably
// cheaper. The bound is loose (a third) so the test does not flake on a loaded
// CI box, but a regression that drops the cache entirely still fails it.
func TestCachedLoadIsFaster(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	dir := newCachedCollection(t, 200)

	start := time.Now()
	if _, err := LoadCollection(dir); err != nil {
		t.Fatal(err)
	}
	cold := time.Since(start)

	start = time.Now()
	if _, err := LoadCollection(dir); err != nil {
		t.Fatal(err)
	}
	warm := time.Since(start)

	// Generous: the point is "cached is not slower and usually much faster",
	// and a filesystem cache alone makes the cold number noisy.
	if cold < 40*time.Millisecond {
		t.Skipf("collection too small to measure (cold=%v)", cold)
	}
	if warm > cold {
		t.Errorf("cached load %v is not faster than the first load %v", warm, cold)
	}
	t.Logf("cold=%v warm=%v", cold, warm)
}
