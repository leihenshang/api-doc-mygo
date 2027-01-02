# 已归档：`markdown` 的 `LoadImage` 无并发上限、无取消、缓存只增不减（#4975）

> ## ✅ 已解决（v1.0.0-beta.20）——同时是**破坏性变更**
>
> - **解决版本**：`github.com/egoist/mygo v1.0.0-beta.20`（2026-12-31 发布，提交 `3d5e7e3`）
> - **上游 issue / PR**：#4975 / PR #4983 `fix(ui/markdown)!: bound LoadImage concurrency, cancel on unmount, and evict image cache`（Fixes #4975，2026-12-30 合并，2 个提交）
> - **归档日期**：2026-12-31
> - **解决方式**（对照 `ui/netimage` 与 `ui.NewAsync` 的设计）：
>   - **并发上限**：每个 `Options` 最多 6 个 `LoadImage` 并发（`imageLoadWorkers = 6`），其余 FIFO 排队；
>   - **签名带 `context.Context`**（**Breaking**）：`Options.LoadImage` 与 `markdown.FileImages` 返回的加载器由 `func(string) (ui.ImageSource, error)` 改为 `func(context.Context, string) (ui.ImageSource, error)`。最后一个引用该 URL 的已挂载视图卸载、文档改变、或 `SetImage` 替换该 URL 时，先摘掉排队项再取消在飞请求（卸载与整块移除走批量释放，让离场视图的排队图片根本不会启动）；被取消的加载结果不缓存，失败项在卸载时丢弃，重挂载会重试；
>   - **128 MiB LRU 缓存**：`LoadImage` 缓存按 `imageCacheLimit = 128 << 20` 做 LRU 淘汰（只淘汰无引用项），已挂载视图引用的图片与 `SetImage` 给的条目固定不被淘汰；
>   - **`Options.ClearImages()`**：清空缓存并取消排队/在飞的加载。
>   - 文档与迁移指南同步：`docs/ui/markdown.md`、`docs/ui/migration.md`（含中文版）。
> - **上游测试**：`ui/markdown/image_test.go` 覆盖并发上限（20 张图峰值 ≤ 6）、卸载与文档切换取消（排队项不启动、在飞 ctx 取消、重挂载重新加载）、多视图共享（仅最后一个卸载才取消）、`SetImage` 取消在飞并跳过排队、LRU 淘汰与固定项、失败项清理、`ClearImages`、`FileImages` 的取消上下文。
> - **项目侧后续处理**（本轮升级）：
>   - `internal/app/mdeditor.go` 的 `setImageLoader(fn func(string) (ui.ImageSource, error))` 与 `e.mdOpts.LoadImage`、`internal/app/doc_assets.go` 的 `docImageLoader` 改为带 `ctx context.Context` 的签名，并在读文件前后检查 `ctx.Err()`；`internal/app/view_request_respdoc.go:461` 的 `opts.LoadImage = docImageLoader(col, docPath)` 随之适配。
>   - 并发限流、取消与淘汰改由框架负责，应用侧不再自己加信号量（原本也没有）。关闭文档/页签时可调 `Options.ClearImages()` 立即释放图片缓存——**是否接入由排障手按本轮范围确认**。
> - **后续观察**：签名变化只会影响自定义加载器；直接用 `markdown.FileImages(dir)` 的调用点无需改动。

---

# 原 issue 草案（保留原文）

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
