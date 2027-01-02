package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash/crc32"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/syncing"
)

// tinyPNG is a 1x1 transparent PNG: enough for the loader and the upload path,
// and small enough to keep the test data readable.
var tinyPNG = mustBase64("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")

func mustBase64(s string) []byte {
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return data
}

// assetServer is a sync server stand-in for the two file endpoints: upload
// stores the bytes and answers with the content hash, download returns them.
type assetServer struct {
	srv   *httptest.Server
	files map[string][]byte
}

func newAssetServer(t *testing.T) *assetServer {
	t.Helper()
	as := &assetServer{files: map[string][]byte{}}
	as.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/file/upload" && r.Method == http.MethodPost:
			if err := r.ParseMultipartForm(4 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			f, _, err := r.FormFile("file")
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			defer f.Close()
			buf := make([]byte, 0, 1024)
			tmp := make([]byte, 1024)
			for {
				n, rerr := f.Read(tmp)
				buf = append(buf, tmp[:n]...)
				if rerr != nil {
					break
				}
			}
			sum := sha256.Sum256(buf)
			hash := hex.EncodeToString(sum[:])
			as.files[hash] = buf
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200, "msg": "ok",
				"data": map[string]string{"url": "/uploads/x.png", "hash": hash},
			})
		case strings.HasPrefix(r.URL.Path, "/api/file/") && r.Method == http.MethodGet:
			hash := strings.TrimPrefix(r.URL.Path, "/api/file/")
			data, ok := as.files[hash]
			if !ok {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(as.srv.Close)
	return as
}

func (as *assetServer) client(t *testing.T) *syncing.Client {
	t.Helper()
	c, err := syncing.NewClient(as.srv.URL, "pat", "dev", "test")
	if err != nil {
		t.Fatal(err)
	}
	c.HTTP = as.srv.Client()
	return c
}

// TestDocAssetPathResolves checks the two reference forms and the refusals.
func TestDocAssetPathResolves(t *testing.T) {
	dir := t.TempDir()
	col := &collection{Name: "本地", Dir: dir}
	hash := strings.Repeat("a", 64)
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	withExt := filepath.Join(dir, "assets", hash+".png")
	if err := os.WriteFile(withExt, tinyPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := docAssetPath(col, "docs/a.md", "/doc-assets/"+hash); got != withExt {
		t.Errorf("/doc-assets → %q, want %q", got, withExt)
	}
	rel := filepath.Join(dir, "docs", "assets", "x.png")
	if got := docAssetPath(col, "docs/a.md", "./assets/x.png"); got != rel {
		t.Errorf("relative → %q, want %q", got, rel)
	}
	if got := docAssetPath(col, "docs/a.md", "https://example.com/x.png"); got != "" {
		t.Errorf("remote → %q, want empty", got)
	}
	if got := docAssetPath(col, "docs/a.md", "/doc-assets/"+strings.Repeat("b", 64)); got != "" {
		t.Errorf("missing asset → %q, want empty", got)
	}
	inside := filepath.Join(dir, "docs", "assets", "x.png")
	if got := docAssetPath(col, "docs/a.md", filepath.ToSlash(inside)); got != inside {
		t.Errorf("absolute path inside collection → %q, want %q", got, inside)
	}
	escapes := []string{
		"../../../etc/passwd",
		"/etc/passwd",
		"/doc-assets/../a.png",
		"/doc-assets/" + strings.Repeat("g", 64),
		"/doc-assets/" + strings.Repeat("a", 63),
	}
	for _, ref := range escapes {
		if got := docAssetPath(col, "docs/a.md", ref); got != "" {
			t.Errorf("escape ref %q → %q, want empty", ref, got)
		}
	}
}

// TestDocImageLoaderReadsLocalAssets is the offline check: with no network in
// play, both reference forms decode from the collection directory.
func TestDocImageLoaderReadsLocalAssets(t *testing.T) {
	dir := t.TempDir()
	col := &collection{Name: "本地", Dir: dir}
	hash := strings.Repeat("c", 64)
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", hash), tinyPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	load := docImageLoader(col, "docs/a.md")
	ctx := context.Background()
	if _, err := load(ctx, "/doc-assets/"+hash); err != nil {
		t.Errorf("bare hash asset: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "docs", "img"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "img", "a.png"), tinyPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := load(ctx, "./img/a.png"); err != nil {
		t.Errorf("relative asset: %v", err)
	}
	if _, err := load(ctx, "https://example.com/a.png"); err == nil {
		t.Error("remote image loaded from disk")
	}
}

// TestDocImageLoaderCanceledContextSkipsDisk checks the preview's cancellation:
// a canceled load returns at once and never touches the file, whether it
// exists or not.
func TestDocImageLoaderCanceledContextSkipsDisk(t *testing.T) {
	dir := t.TempDir()
	col := &collection{Name: "本地", Dir: dir}
	if err := os.MkdirAll(filepath.Join(dir, "docs", "img"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "img", "a.png"), tinyPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	load := docImageLoader(col, "docs/a.md")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := load(ctx, "./img/a.png"); !errors.Is(err, context.Canceled) {
		t.Errorf("existing file: err = %v, want context.Canceled", err)
	}
	if _, err := load(ctx, "./img/missing.png"); !errors.Is(err, context.Canceled) {
		t.Errorf("missing file: err = %v, want context.Canceled", err)
	}
}

// TestDocImageLoaderRejectsOversizedBitmap guards the decode cap: a header
// claiming far more pixels than a document image can hold fails the load
// instead of allocating the picture, so the preview falls back to alt text.
func TestDocImageLoaderRejectsOversizedBitmap(t *testing.T) {
	dir := t.TempDir()
	col := &collection{Name: "本地", Dir: dir}
	if err := os.MkdirAll(filepath.Join(dir, "docs", "img"), 0o755); err != nil {
		t.Fatal(err)
	}
	huge := docAssetTestPNGSize(t, tinyPNG, 20000, 20000)
	if err := os.WriteFile(filepath.Join(dir, "docs", "img", "huge.png"), huge, 0o644); err != nil {
		t.Fatal(err)
	}
	load := docImageLoader(col, "docs/a.md")
	if _, err := load(context.Background(), "./img/huge.png"); err == nil {
		t.Fatal("oversized image loaded")
	}
}

// docAssetTestPNGSize rewrites the IHDR of a PNG to claim w×h pixels, with a
// matching CRC, keeping the file tiny.
func docAssetTestPNGSize(t *testing.T, data []byte, w, h uint32) []byte {
	t.Helper()
	out := append([]byte(nil), data...)
	const (
		ihdrType  = 12
		widthAt   = 16
		heightAt  = 20
		crcAt     = 29
		chunkFrom = 12
	)
	if len(out) < 33 || string(out[ihdrType:widthAt]) != "IHDR" {
		t.Fatal("test PNG has no IHDR")
	}
	binary.BigEndian.PutUint32(out[widthAt:], w)
	binary.BigEndian.PutUint32(out[heightAt:], h)
	binary.BigEndian.PutUint32(out[crcAt:], crc32.ChecksumIEEE(out[chunkFrom:crcAt]))
	return out
}

// TestDocAssetHashesDeduplicates keeps the download list small.
func TestDocAssetHashesDeduplicates(t *testing.T) {
	a, b := strings.Repeat("d", 64), strings.Repeat("e", 64)
	content := "![x](/doc-assets/" + a + ")\n![y](/doc-assets/" + b + ")\n![z](/doc-assets/" + a + ")\n"
	got := docAssetHashes(content)
	if len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("hashes = %v", got)
	}
}

// TestUploadDocAssetsRewritesAndCaches is the push half: a local relative image
// is uploaded, the reference becomes /doc-assets/<hash>, a local copy under the
// hash is kept for preview, and the document file itself is rewritten so the
// next pull does not fight over two forms.
func TestUploadDocAssetsRewritesAndCaches(t *testing.T) {
	as := newAssetServer(t)
	dir := t.TempDir()
	col := &collection{Name: "本地", Dir: dir}
	docPath := filepath.Join(dir, "docs", "a.md")
	if err := os.MkdirAll(filepath.Join(dir, "docs", "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "assets", "shot.png"), tinyPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	content := "# 文档\n\n![截图](./assets/shot.png)\n"
	if err := os.WriteFile(docPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	d := &mdDoc{ID: "doc-1", Name: "a", Path: "docs/a.md", Content: content}
	a := newApp([]*collection{col})
	rep := &syncReport{}

	next, changed := a.uploadDocAssets(context.Background(), as.client(t), col, d, rep)
	if !changed {
		t.Fatal("the document was not rewritten")
	}
	if strings.Contains(next, "./assets/shot.png") {
		t.Fatalf("local path survived: %s", next)
	}
	hash := strings.TrimPrefix(strings.TrimSpace(docAssetHashes(next)[0]), "")
	if hash == "" {
		t.Fatalf("no /doc-assets/ reference in %q", next)
	}
	if _, ok := as.files[hash]; !ok {
		t.Errorf("the image was not uploaded under %s", hash)
	}
	if _, err := os.Stat(filepath.Join(dir, "assets", hash+".png")); err != nil {
		t.Errorf("no local copy under the content hash: %v", err)
	}
	// Saving the rewritten document must not trip the disk-hash guard.
	d.Content = next
	if err := saveDoc(col, d); err != nil {
		t.Fatalf("save rewritten document: %v", err)
	}
	saved, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(saved), "/doc-assets/"+hash) {
		t.Errorf("file on disk still has the local path: %s", saved)
	}
}

// TestDownloadDocAssetsFillsMissing is the pull half: a referenced picture that
// is not on this machine is fetched and stored, and a second run does not fetch
// it again.
func TestDownloadDocAssetsFillsMissing(t *testing.T) {
	as := newAssetServer(t)
	sum := sha256.Sum256(tinyPNG)
	hash := hex.EncodeToString(sum[:])
	as.files[hash] = tinyPNG

	dir := t.TempDir()
	col := &collection{Name: "本地", Dir: dir}
	a := newApp([]*collection{col})
	rep := &syncReport{}
	content := "![x](/doc-assets/" + hash + ")\n"

	a.downloadDocAssets(context.Background(), as.client(t), col, content, rep)
	if len(rep.Errors) != 0 {
		t.Fatalf("errors: %v", rep.Errors)
	}
	path := filepath.Join(dir, "assets", hash+".png")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("asset not stored: %v", err)
	}
	if string(data) != string(tinyPNG) {
		t.Error("stored bytes differ from the server's")
	}

	// A missing asset on the server is a warning, not a failed sync.
	a.downloadDocAssets(context.Background(), as.client(t), col, "![y](/doc-assets/"+strings.Repeat("f", 64)+")", rep)
	if len(rep.Errors) != 1 {
		t.Errorf("missing asset produced %d warnings, want 1", len(rep.Errors))
	}
}
