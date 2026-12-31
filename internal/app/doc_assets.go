// 文档资源离线映射（W26）：文档正文里的图片有两种写法——桌面客户端写的
// `/doc-assets/<sha256>`，以及本机粘贴产生的相对路径 `./assets/x.png`。
// 两者都要能预览，而且断网也要能看，所以图片一律从集合目录读，不经过网络；
// 同步时只负责把缺的文件补下来、把本地图片传上去并改写引用。
package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"api-doc-mygo/internal/redact"
	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
)

// docAssetURLPrefix is the reference form the desktop client stores in a
// document. The server never serves it; the app resolves it to a local file.
const docAssetURLPrefix = "/doc-assets/"

// docAssetHash is the bare content hash of a /doc-assets/ reference. Only this
// exact shape may be joined onto the assets directory, so ".." never gets in.
var docAssetHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// maxDocAssetBytes caps one asset in either direction. A document image is a
// screenshot; anything near this limit is not one.
const maxDocAssetBytes = 10 << 20

// docAssetImageExts are tried when a `/doc-assets/<hash>` reference has to be
// resolved to a file: this build keeps the extension, the desktop client stores
// the bare hash.
var docAssetImageExts = []string{"", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp"}

// docAssetHashPattern matches the content-addressed references.
var docAssetHashPattern = regexp.MustCompile(`/doc-assets/([0-9a-f]{64})`)

// markdownImagePattern finds ![alt](src) with an optional title.
var markdownImagePattern = regexp.MustCompile(`!\[([^\]]*)\]\(\s*([^)\s]+)(\s+"[^"]*")?\s*\)`)

// docAssetPath resolves a reference in a document to a file in the collection.
// It returns "" for addresses that are not local (http, data URLs), which the
// caller treats as "not ours to load".
func docAssetPath(col *collection, docPath, ref string) string {
	if col == nil || col.Dir == "" {
		return ""
	}
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.Contains(ref, "://") || strings.HasPrefix(ref, "data:") {
		return ""
	}
	ref = strings.TrimPrefix(ref, "file:")
	if strings.HasPrefix(ref, docAssetURLPrefix) {
		hash := strings.TrimPrefix(ref, docAssetURLPrefix)
		hash = strings.TrimSpace(strings.SplitN(hash, "?", 2)[0])
		if !docAssetHash.MatchString(hash) {
			return ""
		}
		for _, ext := range docAssetImageExts {
			path := filepath.Join(col.Dir, "assets", hash+ext)
			if st, err := os.Stat(path); err == nil && !st.IsDir() {
				return path
			}
		}
		return ""
	}
	// A root-relative reference other than /doc-assets/ is not a collection
	// path. On Windows "/assets/x.png" or "\etc\passwd" has no volume and would
	// silently be joined under the collection, so reject both there. POSIX
	// keeps root paths absolute; redact.Under below rejects anything outside the
	// collection, so an in-collection absolute path still resolves.
	if strings.HasPrefix(ref, "\\") || (filepath.Separator != '/' && strings.HasPrefix(ref, "/")) {
		return ""
	}
	ref = strings.SplitN(ref, "?", 2)[0]
	path := filepath.FromSlash(ref)
	if !filepath.IsAbs(path) {
		base := col.Dir
		if docPath != "" {
			base = filepath.Join(col.Dir, filepath.Dir(filepath.FromSlash(docPath)))
		}
		path = filepath.Join(base, path)
	}
	// 文档来自导入、克隆或同步，引用不能借这里读到集合目录外的文件。
	path = filepath.Clean(path)
	if !redact.Under(path, filepath.Clean(col.Dir)) {
		return ""
	}
	return path
}

// docImageLoader is the markdown preview's image source. Returning an error for
// a missing file is expected: the preview draws its alt text instead. The
// preview cancels ctx when the view goes away or the document changes; the
// file is not touched then.
func docImageLoader(col *collection, docPath string) func(context.Context, string) (ui.ImageSource, error) {
	return func(ctx context.Context, ref string) (ui.ImageSource, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		path := docAssetPath(col, docPath, ref)
		if path == "" {
			return nil, os.ErrNotExist
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(filepath.Ext(path), ".svg") {
			return ui.ParseSVG(data)
		}
		return ui.DecodeBitmap(data)
	}
}

// docAssetHashes lists the distinct `/doc-assets/<hash>` references of a
// document, in first-seen order.
func docAssetHashes(content string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range docAssetHashPattern.FindAllStringSubmatch(content, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

// downloadDocAssets fetches the assets a pulled document references but this
// machine does not have yet. Failures are warnings: a document with one missing
// picture is still worth showing, and the next sync retries.
func (a *app) downloadDocAssets(ctx context.Context, cl *syncing.Client, col *collection, content string, rep *syncReport) {
	hashes := docAssetHashes(content)
	if len(hashes) == 0 {
		return
	}
	dir := filepath.Join(col.Dir, "assets")
	for _, hash := range hashes {
		if _, err := os.Stat(filepath.Join(dir, hash)); err == nil {
			continue
		}
		data, ext, err := cl.DownloadAsset(ctx, hash)
		if err != nil {
			if rep != nil {
				rep.Errors = append(rep.Errors, Tf("下载图片 %s 失败：%v", hash[:8], err))
			}
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			if rep != nil {
				rep.Errors = append(rep.Errors, err.Error())
			}
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, hash+ext), data, 0o644); err != nil && rep != nil {
			rep.Errors = append(rep.Errors, err.Error())
		}
	}
}

// syncDocAssetsForPull downloads the assets of every document of a root after a
// pull. It runs once per run rather than per document so a document that did not
// change still gets a picture it was missing.
func (a *app) syncDocAssetsForPull(ctx context.Context, cl *syncing.Client, col *collection, rep *syncReport) {
	// The document content lives in the collection tree the UI reads: snapshot
	// it on the window's thread, then download the files off it.
	var contents []string
	a.onMain(func() {
		for _, d := range allDocs(col) {
			if strings.TrimSpace(d.Content) == "" {
				continue
			}
			contents = append(contents, d.Content)
		}
	})
	for _, content := range contents {
		a.downloadDocAssets(ctx, cl, col, content, rep)
	}
}

// uploadDocAssets rewrites a document for pushing: every local image is uploaded
// once, stored under its content hash, and the reference becomes
// `/doc-assets/<hash>`. The local file is rewritten too, so the next pull sees
// identical content instead of flip-flopping between two forms.
//
// It returns the content to push; an unchanged document comes back unchanged.
func (a *app) uploadDocAssets(ctx context.Context, cl *syncing.Client, col *collection, d *mdDoc, rep *syncReport) (string, bool) {
	content := d.Content
	if strings.TrimSpace(content) == "" {
		return content, false
	}
	changed := false
	// Replace from the end so earlier match offsets stay valid.
	matches := markdownImagePattern.FindAllStringSubmatchIndex(content, -1)
	for i := len(matches) - 1; i >= 0; i-- {
		m := matches[i]
		src := content[m[4]:m[5]]
		if strings.HasPrefix(src, docAssetURLPrefix) || strings.Contains(src, "://") || strings.HasPrefix(src, "data:") {
			continue
		}
		path := docAssetPath(col, d.Path, src)
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			if rep != nil {
				rep.Errors = append(rep.Errors, Tf("读取图片 %s 失败：%v", src, err))
			}
			continue
		}
		if len(data) > maxDocAssetBytes {
			if rep != nil {
				rep.Errors = append(rep.Errors, Tf("图片 %s 超过 %s，未上传", src, "10 MB"))
			}
			continue
		}
		url, hash, err := cl.UploadAsset(data, filepath.Base(path))
		if err != nil || hash == "" {
			if rep != nil && err != nil {
				rep.Errors = append(rep.Errors, Tf("上传图片 %s 失败：%v", src, err))
			}
			continue
		}
		_ = url
		// Keep a local copy under the content hash so the preview and the next
		// offline session can resolve the new reference.
		ext := strings.ToLower(filepath.Ext(path))
		assetDir := filepath.Join(col.Dir, "assets")
		if err := os.MkdirAll(assetDir, 0o755); err == nil {
			_ = os.WriteFile(filepath.Join(assetDir, hash+ext), data, 0o644)
		}
		content = content[:m[4]] + docAssetURLPrefix + hash + content[m[5]:]
		changed = true
	}
	if !changed {
		return content, false
	}
	return content, true
}

// syncDocAssetsForPush uploads the images of every document before the push, so
// the payloads carry `/doc-assets/<hash>` instead of machine-local paths.
func (a *app) syncDocAssetsForPush(ctx context.Context, cl *syncing.Client, col *collection, rep *syncReport) {
	type docAssetJob struct {
		doc     *mdDoc
		name    string
		path    string
		content string
	}
	var jobs []docAssetJob
	a.onMain(func() {
		for _, d := range allDocs(col) {
			if strings.TrimSpace(d.Content) == "" {
				continue
			}
			jobs = append(jobs, docAssetJob{doc: d, name: d.Name, path: d.Path, content: d.Content})
		}
	})
	for _, j := range jobs {
		// Upload off the window's thread against a shadow doc, then write the
		// rewritten content back on it: the live tree is the UI's to read.
		shadow := &mdDoc{Path: j.path, Content: j.content}
		next, changed := a.uploadDocAssets(ctx, cl, col, shadow, rep)
		if !changed {
			continue
		}
		var saveErr error
		a.onMain(func() {
			j.doc.Content = next
			saveErr = saveDoc(col, j.doc)
		})
		if saveErr != nil && rep != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s：%v", j.name, saveErr))
		}
	}
}
