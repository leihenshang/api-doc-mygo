# mygo issue 草案：Markdown 预览的滚动同步原语

> 用途：提交给 [egoist/mygo](https://github.com/egoist/mygo)。当前依赖版本 v0.11.1，下文提到的 API 都在该版本源码中核对过。
> 来源：api-doc-mygo 的 MD 编辑器需要「左源码、右预览」同步滚动（`internal/app/mdeditor.go`）。
> 现状：已用比例映射落地一版（滚动量按各自可滚动长度的比例换算），能跑，但块高差异大时漂移——本项目的文档里有大量 mermaid 图与代码块，长文档滚到中后段就会错位。精确同步卡在上游缺一个原语，故提出。
> 用法：`---` 以下为可直接粘贴的 issue 正文（英文，与上游仓库语言一致）。

---

**Title:** `ui/markdown`: give the preview a source position to follow (or let `Options.Anchor` align to `ScrollStart`)

## What I am building

A split Markdown editor, as Typora or VS Code's preview does: the left pane is `ui/editor` over the source, the right pane is `ui.Scroll` + `ui/markdown.View` over the same text. Editing the source re-renders the preview in the same frame, which already works.

What is missing is scroll sync. Both panes are individually scrollable and both expose their offset to the app:

- source: `editor.State.ScrollY()`, `SetScrollY(y)`, `ScrollTo(line)`, `LineTop(line)`, `ViewportHeight()`
- preview: `ui.Scroll(...).TrackScroll(&ui.ScrollState{})`, reading and writing `Y` / `MaxY`

So the plumbing is there. The problem is that the two offsets are not comparable: a line of Markdown is not a row of the rendering.

## What I do today, and where it drifts

I map the source's scroll progress onto the preview's:

```go
p := e.code.ScrollY() / (e.code.LineTop(e.lineCount()) - e.code.ViewportHeight())
e.previewScroll.Y = float32(p * float64(e.previewScroll.MaxY))
```

It follows the proportion idea that `SetScrollY`'s doc comment suggests for editors side by side. It holds for prose, but drifts as block heights diverge: ten lines of a `` ```mermaid `` fence become a few hundred DIPs, one long paragraph becomes a single block, a table or an image has no relationship to its source length at all. By the middle of a long document the heading at the top of the source is a screen away from the heading at the top of the preview.

I would like to align the two by *source position* instead of by proportion.

## What I tried with the current API

`markdown.Options.Anchor` + `AnchorBlock` look like the intended hook. `AnchorBlock` lets me resolve a name to a block index, so I can encode the source line in the name and ask the view to bring that block into view:

```go
opts := &markdown.Options{
	Anchor:        fmt.Sprintf("#L%d", topLine),
	AnchorVersion: version, // bumped when the source scrolls
	AnchorBlock: func(d *parser.Document, name string) int {
		// "L412" -> the block whose Start offset falls on line 412
	},
}
ui.Scroll(c).TrackScroll(&pv).Children(func() {
	markdown.View(c, src, opts)
})
```

It does scroll, but it cannot stay aligned, because the view calls `ScrollIntoView` without options, so the alignment is `ScrollNearest`:

- block below the viewport → scrolled until its *bottom* is at the viewport's bottom
- block already partly or fully visible → not scrolled at all

For "click a heading in a table of contents" that is exactly right. For following a scrolling source it means the preview stalls whenever the anchor block is on screen, and otherwise lines it up with whichever edge is nearer — not the one a follower wants. There is no way to ask for `ScrollStart`.

## The second gap: no block geometry

I considered computing the mapping myself — parse the source, take the block starting at the top visible line, and read that block's Y in the preview. But `markdown.View` builds its blocks internally and hands out no handle:

- `Element.Bounds()` / `LayoutBounds()` exist, but need the element handle, which the view does not return
- there is no lookup by key at runtime (`ui.Tester.AccessAll()` is a test facility only)
- `CodeBlockView` is reachable through `Options.CodeBlock`, but that is only code blocks

So the app cannot measure the rendered position of a given source line.

## Proposal

Pick whichever of these fits the design; the first is the smallest change that unblocks it.

### A. Let `Options.Anchor` choose its alignment (minimal)

Add one field, defaulting to today's behavior so nothing breaks:

```go
// AnchorAlign is where Anchor lines the block up: ScrollNearest when zero,
// as ScrollIntoView without options does; ScrollStart puts its top at the
// top of the container, which is what a preview following a source needs.
AnchorAlign ui.ScrollAlign
```

and pass it through at the three places that currently call `el.ScrollIntoView()` (`view.go`: the block loop, list items, footnote rows; a table row or cell resolves to its table block, so it already goes through the block loop):

```go
sv := []ui.ScrollIntoViewOptions{}
if st.o.AnchorAlign != ui.ScrollNearest {
	sv = append(sv, ui.ScrollIntoViewOptions{Block: st.o.AnchorAlign})
}
el.ScrollIntoView(sv...)
```

With that, the `#L<line>` trick above becomes an actual sync: bump `AnchorVersion` when the source's top block changes, and that block comes to the top of the preview. No new state, no API to learn.

### B. A position handle, symmetric with `ScrollState` (cleaner)

`ui.ScrollState` works because the container writes where it is and the app writes where it should be. The preview could have the same for source positions:

```go
// Position is where the view shows the source from: the source line at its
// top.
type Position struct {
	// Line is the source line (from 1) shown at the top of the view.
	Line int
	// LineVersion scrolls to Line again when it changes, for the same line
	// asked for twice, as Options.AnchorVersion does.
	LineVersion uint64
	// Align is where Line shows: ScrollStart, the top, unless set.
	Align ui.ScrollAlign
}

// TrackPosition keeps the source position the view shows at its top in *p:
// the view writes it as the user scrolls, and the app writes it to scroll the
// view there, as ScrollState does for an offset.
func (o *Options) TrackPosition(p *Position)
```

Why this is better than A: it also makes the reverse direction possible. To sync preview → source I need the source line the preview currently shows at its top, and `editor.State.ScrollTo(line)` already exists — the pair would be complete, and a two-way sync becomes an app-side loop instead of a one-way approximation. It also keeps the app out of `parser`, which today has to be imported and walked to answer "which block starts on line N".

### C. Expose block geometry (heaviest, most general)

`Options.OnBlock func(i int, el ui.Element)` or `(o *Options) BlockRect(i int) (ui.Rect, bool)`. Then the app owns the mapping. This is the most flexible and also the most surface to keep stable; I would only ask for it if A and B are unwelcome.

## Notes for whichever is chosen

- Writing the position must not fight the user: every write to `ScrollState.Y` stops the container's own inertia (`beginMove` / `haltSnap`), so a write while the pointer drags the preview's scrollbar, or while its inertia runs, should be skipped.
- A request for a line already at the top should be a no-op rather than a re-align, so a frame that changes nothing does not jitter.
- Soft wrap makes `LineTop` of a far line an estimate for a few frames (documented). If line positions come from the same layout, please give them the same caveat, or an alignment keyed to the line's row rather than the line.
- Please keep `ScrollNearest` the default: `Anchor` is also what a docs reader uses for `guide.md#install`, and jumping the heading to the very top there would be a regression.

## Environment

mygo v0.11.1, Go 1.27.4, Linux amd64 (the app also builds for Windows), native painting — no webview, no JS. The reproduction is a split view built from `ui/editor` + `ui.Scroll` + `ui/markdown.View`, which is ~40 lines; happy to send it as a test if that helps.
