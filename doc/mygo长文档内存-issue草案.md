# mygo 上游 issue 草案：长文档的内存放大

> 面向 `github.com/egoist/mygo`。可直接贴到 issue，标题与正文按英文仓库习惯，数据与复现来自本机实测。
> 关联：`doc/内存占用分析与优化.md`（应用侧的取舍与已做的规避）。

## 标题

`markdown: viewport virtualization, and a way to release engine pools, for long documents`

## 正文

### Summary

Rendering a long Markdown document through `markdown.View` costs about **230 MB of heap for a
200 KB source** (≈25× the parsed AST, and ~2 KB of engine state per element), and the memory is
**not returned when the view switches to a short document** — only 12% is recovered. Two things
are needed upstream:

1. **Viewport virtualization** for `markdown`: build only the blocks near the viewport.
2. **A way to release idle engine pools** (`states`, `free`, node chunks, paragraph caches).

Our app (`api-doc-go`) opens several Markdown documents and request tabs; the process settles at
~300 MB on Windows and does not come down after the big documents are closed.

### Environment

- Go 1.27.4, `github.com/egoist/mygo v0.11.1`
- Linux and Windows behave the same; numbers below are from a headless `ui.NewTester`
  (`runtime.GC()` twice, then `runtime.MemStats.HeapAlloc`), so no window or GPU is involved.

### Reproduction

```go
src := genMarkdown(200 * 1024) // headings, paragraphs, code fences, tables, lists
tt := ui.NewTester(func(c *ui.Context) {
    markdown.View(c, src, &markdown.Options{})
}, 1100, 800)
tt.Frame()

runtime.GC(); runtime.GC()
var m runtime.MemStats
runtime.ReadMemStats(&m)
fmt.Println(m.HeapAlloc) // ≈ 228 MB above an empty window (0.3 MB)
```

Switching to a short document in the same view keeps most of it:

```go
src = genMarkdown(4 * 1024)
tt.Frame()
runtime.GC(); runtime.GC()
runtime.ReadMemStats(&m)
fmt.Println(m.HeapAlloc) // ≈ 201 MB — 27 MB of 228 MB released
```

### Measurements

| Case | Heap after `Frame()` |
|---|---|
| Empty window | 0.3 MB |
| `parser.Document` alone, 200 KB | 5.3 MB (25.8× the source) |
| `parser.Document` alone, 3 MB | 80.6 MB (25.6×) |
| `markdown.View`, 200 KB | **228.2 MB** — 1009 blocks → **43,578 elements** |
| Same view, then a 4 KB document | **201.5 MB** (12% released) |

### Profile (`inuse_space`, 200 KB document)

```
96.22 MB  43%  ui.(*engine).lookState     // one *state per element, ~2.2 KB each
74.50 MB  33%  ui.(*context).pooled       // node pool, chunkSize = 32, grows only
11.51 MB   5%  ui.newEditor               // text layout inside code blocks
 7.57 MB   3%  markdown.(*viewState).para // paragraph cache, append-only
 4.91 MB   2%  parser blocks (slices.Grow)
 4.52 MB   2%  markdown.(*viewState).highlight
```

### Root cause

1. `ui/markdown/view.go`'s `build` walks **every** block and builds an element for each; there is
   no `InView` / viewport check anywhere in the file. Around 43 elements per block (a paragraph
   with three inline spans is three elements, a table one per cell).
2. `engine.lookState` keeps a `*state` per element id for the element's lifetime, and
   `context.pooled` keeps a `node`; both grow with the number of elements ever built in one frame,
   and neither shrinks. A 4 KB document afterwards reuses the same ids and only prunes some states;
   the map and the chunks stay.
3. `viewState.paras` only appends (`for len(st.paras) < st.doc.Len()`), so a shorter document keeps
   the previous document's capacity.

### Requests

**1. Markdown viewport virtualization** (the big win)

```go
// Either opt-in from markdown's own build loop…
markdown.Options{ Virtualize: true }   // default false, so nothing changes

// …or a general primitive we can use in our own long lists:
ok := ui.InView(c, ui.InViewMargin{Screens: 2}) // should this subtree be built this frame?
```

Expected: with 2 screens of margin, a 1 MB document's peak heap stays under ~50 MB, and scrolling
to the end does not re-parse the whole source.

**2. Releasing idle engine pools**

```go
// Sweep drops the room the engine keeps for elements no frame built: pruned
// states, free states, unused node chunks. The next frame may allocate again,
// which is the trade; call it when a view shrinks or a tab closes.
ui.Sweep()
```

Expected: after switching 200 KB → 4 KB, heap returns to within 20% of the small document's steady
state.

### What we can do without upstream (for context)

We already changed our side: response bodies keep only their text until a flat view asks for
colors (`jsonview`), the JSON tree is built first, hidden tabs drop their derived views, and the
process sets `debug.SetMemoryLimit(2 GiB)`. That removed ~230 MB per large response tab. None of it
helps the Markdown numbers above, because the cost is inside `ui` and `ui/markdown`.

### Non-requests

`ui.Span` is ~90 bytes, which matters for large colored bodies — we worked around it by building
only the current theme's spans on demand. No API change needed on your side for us to move on.
