# mygo 上游 issue 草案：长文档的内存放大

> 面向 `github.com/egoist/mygo`。可直接贴到 issue，标题与正文按英文仓库习惯。
> 关联：`doc/内存占用分析与优化.md`（应用侧的取舍与已做的规避）。
>
> **核实记录（2026-12-08）**：初稿基于 v0.11.1，其 profile 点名的三个热点（`engine.lookState`、`context.pooled`、`viewState.paras`）在 1.0 已全部不存在，且「切小文档只回收 12%」在 1.0 上测不出来。本文已按 **1.0.0-beta.6 实测**重写：数字、profile、成因全部换过，诉求收敛为一条。
> 复现方式见文末「How the numbers were taken」。
>
> **beta.20 核查（2026-12-31）**：`v1.0.0-beta.20` 只有图片相关的改动（`markdown` 图片 6 并发/取消/128 MiB LRU 与 `ClearImages()`，#4983/#4975），**不涉及正文按视口虚拟化**；发布说明里与本条最接近的性能项是 `ui` 的样式表缩容、3 层以上共享层 intern、过期文本排版回收（#5095/#5094）与剪裁蒙版释放（#5086/#5085），都不改变「每个块都构建、构建后不回收」的根因。本草案继续保留（基线仍为 beta.6 实测），未归档。

## 标题

`markdown: build only the blocks near the viewport, for long documents`

## 正文

### Summary

Rendering a long document through `markdown.View` costs **about 850× the source in heap**:
a 200 KB Markdown file settles at **165.7 MB**. The cost grows linearly with the source
(25 KB → 21.6 MB, 50 KB → 42.5 MB, 100 KB → 83.2 MB, 200 KB → 165.7 MB), so a 1 MB document
would need most of a gigabyte.

Switching the same view to a 4 KB document releases 69% of it, but not the rest, and going back
to the long document costs 5.7% more than the first time. The single request is viewport
virtualization: build only the blocks near what the view shows.

### Environment

- Go 1.27.4, `github.com/egoist/mygo v1.0.0-beta.6`
- Windows amd64 and Linux behave the same; the numbers come from a headless `ui.NewTester`
  (two `runtime.GC()`, then `MemStats.HeapAlloc`), so no window or GPU is involved.

### Measurements

| Source | Heap above an empty tester | Ratio |
|---|---|---|
| 25 KB | 21.6 MB | 878× |
| 50 KB | 42.5 MB | 868× |
| 100 KB | 83.2 MB | 852× |
| 200 KB | **165.7 MB** | **847×** |

Switching documents in the same view:

| Step | Heap |
|---|---|
| 200 KB document | 165.8 MB |
| → 4 KB in the same view | 51.6 MB (69% released) |
| → 200 KB again | 175.2 MB (5.7% above the first time) |

### Profile (`inuse_space`, 200 KB document, top entries)

```
27.20 MB  16.4%  ui.(*engine).growNodes
27.02 MB  16.3%  ui.(*engine).x                    // per-node extension table
18.14 MB  11.0%  ui.(*textNode).compose.func1
 9.50 MB   5.7%  markdown.newRow                   // one per block
 8.10 MB   4.9%  ui.(*textNode).apply
 7.15 MB   4.3%  ui.(*styleTable).reserve
 7.00 MB   4.2%  reactive.NewSignal[float32]
 5.01 MB   3.0%  runtime.mallocgc
 5.00 MB   3.0%  markdown.(*viewState).rowOf
 4.36 MB   2.6%  slices.Grow[[]parser.Block]
 4.00 MB   2.4%  reactive.(*runtime).newLink
 3.00 MB   1.8%  markdown.(*viewState).highlight
```

### Root cause

1. **Every block is built, every frame the document changes.** `ui/markdown/view.go`'s `build`
   calls `st.blocks(c, st.root)` over the whole document with no visibility test; there is no
   `InView` check anywhere in `ui/markdown`. A block is a `markdown.newRow` plus its text
   nodes, and the node bookkeeping (`growNodes`, the per-node `ext` table, a reactive signal
   per row and per link) is what dominates. The parsed AST itself (`slices.Grow[[]parser.Block]`)
   is under 3% — the rendering, not the parsing, is the cost.
2. **What is built is kept.** The node chunks and the per-node tables grow with the elements
   ever built and are not returned to the OS while the view lives; a shorter document frees the
   rows but leaves 51.6 MB standing, and the next long document allocates past the first peak.

### Request: viewport virtualization

Build only the blocks within a margin of what the view shows, and the rest as they near it:

```go
// Opt in from markdown's own build loop; false keeps today's behavior.
markdown.Options{ Virtualize: true }
```

I would rather have this in `markdown` than in `ui`: a block's height is only known after it is
laid out, so a view that wants to skip blocks has to keep per-block heights and re-measure as
they come in — that is the view's own bookkeeping, and `markdown` already owns the block rows
(`viewState.rowOf`, `blockRow`). Anchor scrolling and `ScrollIntoView` would then need the
skipped blocks' heights, which the same cache provides.

Expected: with two screens of margin, a 1 MB document's peak heap stays under ~50 MB, and
scrolling to the end builds blocks as it goes rather than all at once.

### Notes

- `ui.InView` (`ui/inview.go`) is useful and I use it, but it answers "is this element on
  screen" **after** the element exists; it cannot skip building one. That is why this asks for
  a build-time decision rather than a query.
- If you would rather keep `markdown` whole and expose a general primitive instead, a
  layout-aware "build this subtree only when it nears the view" would serve the same end; I
  have no preference beyond not wanting to reimplement block measurement in the app.
- I am not asking for a pool-release API (`ui.Sweep` was in an earlier draft): 1.0's switch from
  200 KB to 4 KB already releases 69%, and the remainder is bounded by the node chunks the view
  keeps for its lifetime. If virtualization lands, the pool never grows to the long document's
  size in the first place.

### What we do on our side (context)

We keep response bodies as text until a flat view asks for colors, build the JSON tree first,
drop hidden tabs' derived views, and set `debug.SetMemoryLimit(2 GiB)`. That removed ~230 MB per
large response tab. None of it helps the Markdown numbers above, because the cost is inside
`ui` and `ui/markdown`.

### How the numbers were taken

```go
src := ui.NewSignal(genMarkdown(200 * 1024)) // headings, paragraphs, fences, tables, lists
var opts markdown.Options
tt := ui.NewTester(func() { markdown.View(src, &opts) }, 1100, 800)
tt.Frame()

runtime.GC(); runtime.GC()
var m runtime.MemStats
runtime.ReadMemStats(&m)
fmt.Println(m.HeapAlloc) // 165.7 MB above an empty tester (0.4 MB)

src.Set(genMarkdown(4 * 1024)) // the same view
tt.Frame()
// 51.6 MB: 69% released
```

`genMarkdown` and the profile are a single file; happy to send it as a test if that helps.
