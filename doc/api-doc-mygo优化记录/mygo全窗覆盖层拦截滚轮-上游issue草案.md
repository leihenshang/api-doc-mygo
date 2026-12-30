# mygo 上游 issue 草案：全窗装饰覆盖层默认吞掉滚轮

> 面向 `github.com/egoist/mygo`。正文为英文，可直接复制到 GitHub 的 New issue。
> 基线版本：`github.com/egoist/mygo v1.0.0-beta.19`（Windows 11 / Go 1.27.4，native UI）。
>
> **去重核实（2026-12-30）**：检索 `repo:egoist/mygo` 的 issue 与 PR 后，未发现「铺满整窗的装饰覆盖层需要 `PassThrough`/`IgnoreInput` 才能让滚轮穿透」的报告。
> 相关但不重复：#927（引入 `IgnoreInput`，并测了滚轮穿透）、#1091（tooltip 用 `IgnoreInput` 让出滚轮）、
> #824（`HandleInput` 未接滚轮，已关闭）、#935（diff 分隔条挡住滚轮，局部修）。

## 标题

`ui.Overlay: a full-window decoration box swallows the wheel unless PassThrough/IgnoreInput is set`

## 正文

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11, native UI)

### Summary

A plain `ui.Box` laid out over the whole window in `ui.Overlay` — used only as
decoration, with no click handler and no scroll container — takes every mouse-wheel
event over the window. Scroll views underneath no longer scroll, and their scroll bars
do not move either. Clicks pass through the box fine.

`ui.Overlay`'s doc says the pointer goes through the overlay where its children do not
cover. Here the child covers the whole window, so this may be the documented behavior
for clicks; for the wheel it is surprising, because the box takes no clicks and no
scroll handler, yet `engine.scroll` starts from `deepHit` (`ui/layer.go:661`), which
calls `hitAny` (`ui/input.go:1918`) on the layer and returns the box as the scroll
target. The box and its ancestors have no scroll container, so the event is lost
instead of reaching the scroll view under the overlay.

In our app this was a 1px window outline drawn as an `ui.Overlay` box (`Position
Absolute`, `Left/Top/Right/Bottom(0)`) so a borderless window has a visible edge on
X11. It made the Markdown preview, the collection tree and the request panes unable
to scroll with the wheel anywhere in the window, while clicks and dragging still
worked.

### Repro

```go
var content ui.Element
tt := ui.NewTester(func() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			content = ui.Box().Style(style.Height(2000), style.NoShrink(true))
		})
		ui.Overlay(func() {
			ui.Box().Style(
				style.Position(style.Absolute),
				style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			)
		})
	})
}, 400, 300)
tt.Frame()
tt.Frame()
before := content.Bounds().Y
tt.Wheel(ui.Point{X: 200, Y: 150}, 0, 120, false, 0)
tt.Frame()
tt.Frame()
fmt.Println(before, content.Bounds().Y)
```

### Actual

`content.Bounds().Y` stays `0`; the wheel is lost.

### Expected

The wheel reaches the scroll view under the decoration box, as a click already does.
Two ways to get there today: `.PassThrough(true)` or `.IgnoreInput(true)` on the box.
Both work, but neither is the default, and `IgnoreInput` additionally hides the box
from assistive technology. A decoration layer that takes no click, no focus and no
scroll handler could default to letting the wheel through, or the wheel path could
skip non-scrollable nodes that take no scroll handler and continue to the next layer
or the window root.

### Related notes

- `PassThrough(true)` does work for the wheel once set: `hitAny` ends with
  `takesAt` (`ui/input.go:1982`), which reports false for a pass-through node, so the
  search continues to the window root. Without it, the plain box is returned.
- `IgnoreInput(true)` also works, because `hitAny` returns 0 on `ignore`
  (`ui/input.go:1925`), but it hides the element from assistive technology and drops
  hover/cursor as well.
- Modal layers are expected to block input behind them; this is a non-modal,
  non-interactive `ui.Overlay` layer with `layerFill` and no `layerModal`.

### Suggested fix

One of:

- In `deepHit` (or `scroll`), when the hit node takes no scroll handler and no
  ancestor up to the layer root is a scroll container, continue to the next layer or
  the window root instead of returning that node.
- Or document prominently on `ui.Overlay` that a full-window decoration child must set
  `PassThrough(true)` to keep the wheel reaching the window below, with the repro as
  an example.
- Or add a layer-level opt-out for the wheel (like `layerNoInput` for the pointer).

Whichever way it goes, a test with the repro above should show the wheel reaching the
scroll view under a full-window `ui.Overlay` box.

### Workaround

Set `.IgnoreInput(true)` (or `.PassThrough(true)`) on the decoration box:

```go
ui.Overlay(func() {
	ui.Box().Label("window border").IgnoreInput(true).Style(
		style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
		style.BorderWidth(1), style.BorderColor(style.Palette.BorderStrong),
	)
})
```

This works on v1.0.0-beta.19 and keeps the border painted.
