# mygo 性能与安全改进草案

> 面向 `github.com/egoist/mygo`。每个 Issue 一节，正文为英文，可直接复制到 GitHub 的 New issue。
> 基线版本：`github.com/egoist/mygo v1.0.0-beta.19`（Go 1.27.4，Windows 11 / Linux，native UI）。
>
> **去重核实（2026-12-30）**：检索了 `repo:egoist/mygo` 的 issue 与 PR（关键词含 `SafeToOpen`、`OpenURL`、`FileImages`、`path traversal`、`DecodeBitmap`、`image bomb`、`DeepEqual`、`sameItem`、`LoadImage` 等）。以下 6 节均未找到相同报告；相关条目在各节「Relation」里列出。
>
> 说明：这些是分析 `api-doc-mygo` 时顺带发现的框架层问题，应用侧目前没有直接触发或已自行规避（见每节 Workaround）。

## 一、项目侧现状

| # | 问题 | 类别 | 应用侧是否受影响 |
|---|---|---|---|
| 1 | `ui.Link` / `Context.OpenURL` 不校验协议，`calc`、`javascript:`、`file:` 都会交给系统 | 安全 | 应用未使用 `ui.Link`；Markdown/RichText 走了 `SafeToOpen`，不受影响 |
| 2 | `markdown.FileImages` 允许 `../` 和绝对路径读出目录 | 安全 | 应用不用 `FileImages`，自己写了 `docAssetPath` 做边界检查（`doc_assets.go:41-84`） |
| 3 | `DecodeBitmap` / `DecodeBitmapScaled` 对 JPEG 等没有像素上限，597 字节的 JPEG 可分配约 93 MB | 安全 / 性能 | 应用 `docImageLoader` 调 `ui.DecodeBitmap`（`doc_assets.go:109`），导入/同步来的图片会触发 |
| 4 | `markdown` 的 `LoadImage` 每张图起一个 goroutine，无并发上限、无取消，`images` 缓存只增不减 | 性能 | 应用自己实现 `docImageLoader` 但同样无并发控制；预览关闭时未取消 |
| 5 | `For` / `List` / `Table` / `Tree` 对不可比较元素退回 `reflect.DeepEqual`，每帧按可见行比较 | 性能 | 应用多处用 `ui.For` + 结构体切片，需各自实现 `Equal` 才能避开 |
| 6 | `ui/netimage` 默认用 `http.DefaultClient`，没有 scheme 限制、回环/内网地址拦截和重定向校验 | 安全 | 应用未使用 `netimage`，但作为框架能力值得补 |

---

## Issue 1：`ui.Link` 与 `Context.OpenURL` 不校验协议，任意 scheme 交给系统打开

**Title**

`ui.Link and Context.OpenURL open any scheme (calc, javascript:, file:) — SafeToOpen is not applied`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

`ui.SafeToOpen` (`ui/services.go:67`) exists specifically because "an http, https or mailto address. Other schemes and paths open files and run programs (on Windows, "calc" and \\host\x.exe run), and javascript: runs script in a browser. Markdown views and the rich text editor open only these" (`ui/services.go:61-66`).

But the two public entry points that open links do not apply it:

- `ui.Link(label, url)` (`ui/link.go:31`) calls `e.openURL(url)` for any non-empty `url` that is not a router path (`ui/link.go:44-49`). It is documented as "opens url in the browser", but `url` can be any string.
- `Context.OpenURL(url)` (`ui/hooks.go:408`) forwards straight to `windowHost.openURL` → `conn.OpenURL` → `Shell.OpenExternal` (`ui/link.go:58-68`), no check at all.

So `ui.Link("x", "calc")` runs a program on Windows, `javascript:` is handed to the default browser, and `file:` opens a local file. Markdown (`ui/markdown/view.go:1424`) and RichText (`ui/richtext/input.go:161`) are safe only because they call `ui.SafeToOpen` themselves; any app using `ui.Link` with a URL from user content (a note, a pasted document, an API response) gets the unsafe behaviour.

### Repro

```go
tt := ui.NewTester(func() {
	ui.Column().Children(func() {
		ui.Link("calc", "calc")
		ui.Link("js", "javascript:alert(1)")
		ui.Link("file", "file:///C:/Windows/win.ini")
	})
}, 300, 100)
tt.Frame()
tt.Click("calc"); tt.Click("js"); tt.Click("file")
fmt.Println(tt.OpenedURLs())
// [calc javascript:alert(1) file:///C:/Windows/win.ini]
```

### Actual

All three are passed to `Shell.OpenExternal`. On Windows `calc` launches Calculator; `file:` opens the file; `javascript:` is sent to the browser.

### Expected

`ui.Link` and `Context.OpenURL` should default to `ui.SafeToOpen(url)` (http/https/mailto), or at least `ui.Link` should, matching the documented intent of `SafeToOpen` ("Markdown views and the rich text editor open only these"). An app that really wants a custom scheme can pass an explicit opt-in (e.g. `ui.LinkOpenUnsafe(url)` or a `Context.OpenURL` flag).

### Workaround

Apps must call `ui.SafeToOpen(url)` themselves before `ui.Link` or `Context.OpenURL`, or use `OnClick` with their own check. The app in question does not use `ui.Link` at all; its `openExternal` is only called with a hard-coded update URL (`update.go:200`).

### Relation to existing items

- #4081 / #4128 added `OnLink` fallback for markdown anchors, not scheme validation.
- #4594 / #4593 fixed HTML anchors in markdown; unrelated.
- #2715 / #2714 fixed `file:` URL decoding in video/mobile, not link opening.
- #4156 hardened `netproxy` glob matching, not URL opening.

### Suggested fix

Apply `SafeToOpen` inside `Link` and `Context.OpenURL` (or inside `windowHost.openURL` as the last line of defence, with an explicit unsafe variant for apps that need it). Add a test like the repro asserting `OpenedURLs()` is empty for `calc`, `javascript:` and `file:`.

---

## Issue 2：`markdown.FileImages` 允许相对路径和绝对路径读出目录

**Title**

`markdown.FileImages: "../" and absolute paths load files outside the document directory`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

`markdown.FileImages(dir)` (`ui/markdown/image.go:89`) is the documented loader for a document's local images (`docs/ui/markdown.md:355`). It only rejects URLs with `://` or `data:`:

```go
if strings.Contains(url, "://") || strings.HasPrefix(url, "data:") {
	return nil, os.ErrNotExist
}
path := strings.TrimPrefix(url, "file:")
if !filepath.IsAbs(path) {
	path = filepath.Join(dir, filepath.FromSlash(path))
}
data, err := os.ReadFile(path)
```

`filepath.Join(dir, "../secret.png")` resolves to the parent of `dir`, and an absolute path (`/etc/passwd`, `C:\...\secret.png`) or `file:C:\...\secret.png` is read as-is. A Markdown document opened from an untrusted source (an imported collection, a shared file, an AI reply) can therefore make the app read and decode any readable image file on disk — including its existence being revealed through the alt-text fallback vs. rendered image.

The app in this repo had to write its own resolver (`docAssetPath`, `doc_assets.go:41-84`) that rejects `/`, `\`, `..` escapes via `filepath.Clean` + prefix check, because it renders documents from imported/synced collections.

### Repro

```go
dir := t.TempDir()
os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
// write a valid PNG to filepath.Join(dir, "secret.png")
load := markdown.FileImages(filepath.Join(dir, "docs"))
for _, ref := range []string{"../secret.png", secret, "file:" + secret} {
	src, err := load(ref)
	fmt.Println(ref, src != nil, err)
}
// ../secret.png true <nil>
// <abs path>   true <nil>
// file:<abs>   true <nil>
```

### Actual

All three load the file outside `dir`.

### Expected

`FileImages(dir)` should confine reads to `dir`: reject `..` traversal, absolute paths, and `file:` with an absolute path (or only accept paths that resolve inside `dir` after `filepath.Clean` + prefix check). Symlinks escaping `dir` should be handled the same way.

### Workaround

Implement your own loader with a boundary check (as `doc_assets.go` does) or pre-filter image destinations. `FileImages` is only a convenience, but it is the one the docs recommend, so apps following the docs are exposed.

### Relation to existing items

No issue/PR mentions `FileImages` or path traversal in it.

### Suggested fix

In `FileImages`, clean and join the path, then check `filepath.Rel(dir, path)` does not start with `..` and is not absolute; reject absolute refs (or only allow those under `dir`). Add tests for `../`, absolute, `file:` and symlink escape.

---

## Issue 3：`DecodeBitmap` / `DecodeBitmapScaled` 对 JPEG 等没有像素上限，小文件可占上百 MB

**Title**

`ui.DecodeBitmapScaled: JPEG/GIF/WebP have no pixel limit — a 597-byte JPEG allocates ~93 MB`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

PNG has a decompression guard (`pngTooShort`, `ui/bitmap.go:211-235`) that refuses a PNG whose header claims more pixels than its bytes could inflate to, and the streaming PNG decoder caps allocation at 256 MiB (`ui/bitmap_png.go:19`). `NewGIFDecoder` also refuses a logical screen over 64 Mi pixels (`ui/gif.go:40-42`).

`DecodeBitmap` (`ui/image.go:74`) and `DecodeBitmapScaled` (`ui/bitmap.go:68`) call `image.Decode(bytes.NewReader(data))` for anything that is not a short PNG (`ui/bitmap.go:75`). For JPEG the stdlib decoder reads the SOF dimensions and allocates the full image (`image/jpeg` `image.NewRGBA` from header dimensions) before scanning data; for GIF first-frame decode, WebP and BMP (`x/image`) the same pattern applies.

Measured: a 597-byte JPEG whose SOF says 8000×8000 allocates **~93 MB** in `ui.DecodeBitmapScaled` before failing with "missing 0xff00 sequence". A 16k×16k claim (a few hundred bytes) would ask for hundreds of MB. `ui/netimage` already guards this in its own `safeDecode` (`ui/netimage/netimage.go:468-476`: `maxPixels = 64 << 20` checked via `image.DecodeConfig`), so the framework knows the risk; the public `ui.DecodeBitmap`/`DecodeBitmapScaled` and `markdown.FileImages` do not apply it.

This matters for apps that decode images from untrusted input: imported/synced collections (`doc_assets.go:109` calls `ui.DecodeBitmap`), pasted images, markdown previews, `FileImages`.

### Repro

```go
// Start from a valid tiny JPEG, patch its SOF0 height/width to 8000x8000.
sof := ... // 597 bytes
runtime.GC()
var m1, m2 runtime.MemStats
runtime.ReadMemStats(&m1)
_, err := ui.DecodeBitmapScaled(sof, 64)
runtime.ReadMemStats(&m2)
fmt.Println(err, (int64(m2.HeapAlloc)-int64(m1.HeapAlloc))/1024, "KB")
// invalid JPEG format: missing 0xff00 sequence 93774 KB
```

### Actual

~93 MB allocated for a 597-byte file, before any error.

### Expected

`DecodeBitmap` / `DecodeBitmapScaled` should check `image.DecodeConfig` dimensions (e.g. a configurable or fixed pixel cap like `netimage`'s `maxPixels`, or a cap on `DecodeBitmapScaled`'s `maxSide` scaled dimensions) before calling `image.Decode`, and return an error instead of allocating. A pixel budget for `DecodeBitmap` (no `maxSide`) is also needed.

### Workaround

Call `image.DecodeConfig` and reject large dimensions before `ui.DecodeBitmap`; or use `ui/netimage`'s `safeDecode` pattern (recover panic + `DecodeConfig` + `maxPixels`). The app's `docImageLoader` does neither today; it relies on `maxDocAssetBytes = 10 << 20` on the compressed file size, which does not bound decoded pixels.

### Relation to existing items

- #3665 / #3666 capped APNG/thumbnail fallback by PNG header claims.
- #4555 / #2750 / #2732 optimised decoding (stream JPEG/PNG) but did not add a dimension cap.
- #868 added `DecodeImage`; no cap mentioned.
- `ui/netimage` has its own `maxPixels`; public `ui` decoders do not.

### Suggested fix

Before `image.Decode` in `DecodeBitmap`/`DecodeBitmapScaled`, run `image.DecodeConfig` and reject when `w*h` exceeds a limit (e.g. 64 Mi pixels, matching `netimage.maxPixels`), or when a scaled decode would need more than `maxSide`-bounded output. Add a test with the patched JPEG above asserting an error and a small heap delta.

---

## Issue 4：`markdown` 的 `LoadImage` 每张图起一个 goroutine，无并发上限、无取消，缓存只增不减

**Title**

`ui/markdown: LoadImage spawns one goroutine per image with no concurrency limit or cancellation, and the image cache never shrinks`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

`markdown.Options.LoadImage` loads images on a background goroutine, one per distinct URL:

```go
if !loaded && !e.set && o.LoadImage != nil {
	load := o.LoadImage
	go func() {
		src, _ := load(url)
		...
	}()
}
```

(`ui/markdown/image.go:179-192`). There is:

- **no concurrency cap**: a document with 200 image URLs starts 200 goroutines at once, each doing file reads or network fetches;
- **no cancellation**: `LoadImage` takes no `context.Context`; when the document changes or the view is unmounted, in-flight loads still run and their results are stored in `o.images`;
- **no eviction**: `Options.images` is a `sync.Map` (`ui/markdown/view.go:180`) that only deletes an entry when a view is removed while `!done` (`image.go:169-176`) or `SetImage(url, nil)` is called. Every loaded image stays in the cache for the lifetime of the `Options` (often the app's lifetime), holding its decoded bitmap.

The app in this repo works around part of this by using `docAssetPath` + `ui.DecodeBitmap` (unscaled) via its own `docImageLoader`, but that loader is also called without a limit on concurrent goroutines by `markdown`; the app cannot cancel loads or bound decoded pixels.

### Repro

```go
var running atomic.Int32
opts := &markdown.Options{LoadImage: func(url string) (ui.ImageSource, error) {
	running.Add(1)
	time.Sleep(200 * time.Millisecond)
	return nil, errors.New("x")
}}
// markdown with 100 distinct image URLs:
// 100 goroutines run at once; none can be cancelled by the app.
```

### Actual

One goroutine per URL, all started immediately, no context, results cached forever.

### Expected

- a small worker pool (e.g. 4–6, matching `ui/netimage`'s `workers = 6`) or a concurrency option on `Options`;
- `LoadImage` with a context (`func(ctx context.Context, url string) (ui.ImageSource, error)` or an option to cancel), cancelled when the view goes or the URL is no longer referenced;
- a way to evict loaded images (`Options.SetImage(url, nil)` exists, but the view has no hook to call it when a document closes; a cache bound or `Options.ClearImages()` would help).

### Workaround

Apps that decode large images themselves must add their own semaphore and size cap inside `LoadImage`, and call `SetImage(url, nil)` when closing a document. `ui/netimage` is a separate bounded implementation; `markdown.FileImages` and custom loaders are not.

### Relation to existing items

- #2555 / #4623 added `SetImage` for pre-populated images; no concurrency or eviction.
- `ui/netimage` has `workers = 6` and memory/disk limits (`ui/netimage/netimage.go:217-226`), showing the intended bounds for image loading.

### Suggested fix

Add a concurrency limit and cancellation to `markdown.Options`'s image loading (or document that `LoadImage` must be bounded), and a cache bound or eviction hook. Add a test with many URLs asserting at most N loads run at once and that unmounting cancels pending loads.

---

## Issue 5：`For` / `List` / `Table` / `Tree` 对不可比较元素退回 `reflect.DeepEqual`，每帧按可见行比较

**Title**

`ui: non-comparable items fall back to reflect.DeepEqual on every update — a per-row EqualFunc or key-only compare would be faster`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

`sameItem` (`ui/flow.go:546-566`) decides how `ui.For`, `List`, `Table`, `Tree` and `GridView` tell whether an item under the same key changed. It uses the item's `Equal` method if it has one, then `==` if the type is comparable, and otherwise falls back to `reflect.DeepEqual` (`ui/flow.go:553-555`).

For a slice of structs holding slices (the common shape of app rows: `KV`, `historyItem`, `findViewRow`, `jsonListRow`, table rows with column slices), `Equal` is the only way out; otherwise every update runs `reflect.DeepEqual` over each visible row's struct, recursively walking slices and strings. In a 60-row view updated on each keystroke, that is 60 reflection walks per update, on the main thread, inside the frame.

The app in this repo had to write `findViewRow.Equal` (`find_view.go:32`) specifically to avoid the `reflect.DeepEqual` fallback on `ui.Span` slices, and `overviewRecentItem.Equal` (`view_overview.go:453`) for the recent list. Other lists (`ui.For` over `[]KV` in the request tables, etc.) rely on the fallback.

### Repro

```go
type row struct{ id int; cells []string }
rows := make([]row, 1000)
tt := ui.NewTester(func() {
	ui.For(rows, func(r row) int { return r.id }, func(r row) {
		ui.Text(strings.Join(r.cells, ","))
	})
}, 600, 400)
tt.Frame()
// every change to rows runs reflect.DeepEqual per visible row
```

### Actual

No hook to supply a cheap comparison besides defining an `Equal` method on the element type; `reflect.DeepEqual` is used silently.

### Expected

- an `EqualFunc` option on `For` / `List` / `Table` / `Tree` (e.g. `ui.For(rows, key, row).Equal(func(a, b row) bool { return a.id == b.id })`), or a documented `Equal` interface (already exists) plus a `ui.ForEqual` / option; and
- when items are pointers or have a key, an option to compare only by key (no value compare) for lists whose rows are rebuilt from a revision signal anyway.

### Workaround

Define `Equal` on the item type (works today, but easy to forget and impossible for third-party types). The app does this in two places.

### Relation to existing items

- #4418 / #4419 added the `Equal` method support for `For`/collections.
- #2806 / #2854 kept rows for items `==` can't compare.
- No item proposes an `EqualFunc` option or key-only comparison.

### Suggested fix

Add an `EqualFunc`/`Equal` option to `For`, `List`, `Table`, `Tree`; document the `reflect.DeepEqual` fallback cost in `docs/ui/views.md` (currently one line at `:326`) and suggest `Equal` on row types.

---

## Issue 6：`ui/netimage` 默认不限制 URL 协议、回环/内网地址与重定向

**Title**

`ui/netimage: default client fetches any URL including loopback and follows redirects without checks`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

`netimage` downloads pictures from URLs and caches them. Its `fetch` (`ui/netimage/netimage.go:623-700`) uses `m.client`, defaulting to `http.DefaultClient` (`:643`), with a 60 s context timeout (`:645`), a 64 MiB byte cap (`:687`) and a 64 Mi pixel cap (`:474`). It does not:

- restrict the scheme (only http/https are possible via `http.Client`, but `SetClient` allows anything and `data:`/custom schemes fail late);
- block loopback/private/link-local addresses (SSRF) — `http://127.0.0.1:...`, `http://[::1]`, `http://169.254.169.254/latest/meta-data/...` are fetched;
- disable or validate redirects (`http.DefaultClient` follows up to 10 redirects, including to loopback from a public URL);
- pin the resolved IP (DNS rebinding).

`netimage` is often given image URLs from untrusted content (a note, a chat message, a feed). An app that passes such a URL lets the content make the app fetch internal services.

### Repro

```go
// In a test with an httptest server on 127.0.0.1:
srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	// image bytes
}))
netimage.Image(srv.URL + "/pic.png") // fetched: loopback is not blocked
```

### Actual

Loopback and private addresses are fetched like any public URL; redirects are followed blindly.

### Expected

Default to a safe client for `netimage` (block loopback/private/link-local/multicast addresses after DNS resolution, disable cross-host redirects or re-validate each hop, optionally pin the validated IP), or document that apps passing untrusted URLs must call `SetClient` with a guarded client. A `netimage.Options` hook to check the URL/host before fetching would also help.

### Workaround

Call `netimage.SetClient` with a custom `http.Client` whose `Transport` rejects non-public IPs and whose `CheckRedirect` validates each hop. The app in this repo does not use `netimage` (it loads images from local files only), so it is not exposed today.

### Relation to existing items

- `netproxy` (#4156) normalises loopback and scheme checks for proxy config, not for `netimage` fetches.
- `ui/markdown` `LoadImage` is caller-supplied; `netimage` is the framework's own fetcher.

### Suggested fix

Add a default guarded transport (SSRF protection as above) and/or a `netimage.Options.ValidateURL func(*url.URL) error` hook, and document the trust boundary in `docs/ui/image.md`. Add a test asserting a loopback URL is refused by default.

---
