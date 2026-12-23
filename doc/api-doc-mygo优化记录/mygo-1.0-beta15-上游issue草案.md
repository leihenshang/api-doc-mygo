# mygo 1.0 beta.15 上游 issue 草案合集

> 面向 `github.com/egoist/mygo`。每个 Issue 一节，正文为英文，可直接复制到 GitHub 的 New issue。
> 基线版本：`github.com/egoist/mygo v1.0.0-beta.15`（Linux X11 + Go 1.27.4；涉及平台差异的条目已注明）。
> 每节里的 `Title` 用于填标题，`Body` 整段复制即可；各节相互独立，不依赖上下文。
> 建议顺序：先提 1、2、3（小而明确，容易直接修），4、5 次之，6–10 适合作为讨论或文档/API 请求。

---

## Issue 1：Dialog 显式宽度被默认 MaxWidth(560) 夹住

**Title**

`Dialog: an explicit panel Width wider than 560 is silently clamped by dialogStyle's MaxWidth`

**Body**

### Summary

`ui.Dialog`'s panel style sets `MaxWidth(560)` in `dialogStyle()` (`ui/overlay.go:156`). Passing a wider `Width` to the panel is silently clamped to 560 (times zoom), with no warning. A large settings dialog has to pass a matching `MaxWidth` to escape it.

### Repro

```go
open := ui.NewSignal(true)
tt := ui.NewTester(func() {
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(style.Width(960), style.Height(760))
		ui.Text("settings")
	})
}, 1120, 760)
tt.Frame()
```

### Actual

The panel renders about 616 DIP wide (560 × 1.1 zoom), not 960. Tests that measure the dialog geometry fail.

### Expected

An explicit `Width` should win over the panel's default maximum, or the default `MaxWidth` should not exist.

### Workaround

The panel has to repeat the width as a maximum:

```go
panel.Style(style.Width(frame(960)), style.MaxWidth(frame(960)))
```

### Suggested fix

Drop the default `MaxWidth(560)` from `dialogStyle()`, or lift/override the maximum in `Width` when the caller sets a larger width. Either way, document the default cap if it stays.

---

## Issue 2：markdown Code 钩子里读 Code()/Open() 触发开发模式“绑定外读信号”告警

**Title**

`markdown: reading CodeBlockView.Code()/Open() inside an Options.Code hook warns about reading a signal outside a binding`

**Body**

### Summary

`markdown.CodeBlockView.Code()` and `Open()` are documented as public API for code-block hooks, but calling them while building a custom block (the normal place for an `Options.Code` hook) logs the dev-mode diagnostic:

```
mygo: .../ui/markdown/code.go:38 reads a signal outside any binding: it reads it once, as the component is made, and never again
mygo: .../ui/markdown/code.go:43 reads a signal outside any binding: ...
```

### Repro

```go
opts := &markdown.Options{
	Code: map[string]func(*markdown.CodeBlockView){
		"mermaid": func(b *markdown.CodeBlockView) {
			if b.Open() { // line 43
				markdown.DefaultCodeBlock(b)
				return
			}
			src := b.Code() // line 38
			renderDiagram(src)
		},
	},
}
```

Running under `go tool mygo dev` prints the two warnings above for every mermaid block.

### Expected

Reading `Open()`/`Code()` in an `Options.Code` hook should either not trigger the diagnostic (the hook is a one-shot factory, not a persistent binding), or a snapshot/peek getter should exist for this use.

### Workaround

Wrap both reads in `ui.Untrack`:

```go
if ui.Untrack(func() bool { return b.Open() }) { ... }
src := ui.Untrack(func() string { return b.Code() })
```

That silences the warning and is correct for a static hook, but every hook author has to discover it.

### Suggested fix

- Add peek-based getters (e.g. `b.CodeSnapshot()` / `b.IsOpenSnapshot()`), or
- allow the dev checker to treat `Options.Code` hook contexts as deliberate one-shot reads, or
- document the `ui.Untrack` requirement in the `Options.Code` docs.

---

## Issue 3：Linux 下 TitleBarHeight 只改窗口按钮槽位，不改图标大小

**Title**

`Linux: TitleBarHeight does not scale the GTK window-control icons, only their slot height`

**Body**

### Summary

With `TitleBarStyle: mygo.TitleBarHidden` and a custom `TitleBarHeight` (e.g. 52), the Linux GTK header bar grows the buttons' hit/slot area only; the minimize/maximize/close glyphs stay at the GTK theme size (about 8 px in the default Adwaita setup). The buttons read smaller than the app's own top-bar icons even though they share the same band and row height.

### Repro

1. Launch a hidden-title-bar window on Linux with `TitleBarHeight: 52` and a 52-DIP toolbar below.
2. Compare the system window controls with 14-DIP icons in the app toolbar.

### Actual

The system buttons' slot is ~52 px tall, their glyph stays ~8 px.

### Expected

The GTK window controls scale with `TitleBarHeight` (or there is an explicit option for their icon size), so hidden-title-bar apps using the desktop's own buttons get a consistent band without hiding the buttons.

### Workaround

Two options, both app-side:

- `HideWindowButtons: true` and draw the three controls yourself (what we ended up doing to match our line-icon style), or
- apply `mygo.Theme.SetGTKCSS` targeting `windowcontrols button` / `windowcontrols button > image` with a fixed `min-width/min-height` and `-gtk-icon-size`. This is Linux-only and requires guessing a pixel size that looks right against the app icons.

### Suggested fix

In the Linux titlebar implementation, derive the window-control CSS from `TitleBarHeight` (or add `WindowOptions.TitleBarButtonSize`), so apps that want to keep the system buttons do not have to hide them or hand-write GTK CSS.

---

## Issue 4：TreeBase 键盘导航依赖显式 Select，未绑定时左右键静默无效

**Title**

`TreeBase: arrow-key navigation silently does nothing unless a Select signal is attached`

**Body**

### Summary

`ui.TreeBase`'s keyboard handler exits early while the tree has no selection (`ui/tree.go` `keyDown`: `if l.ch.sel == nil { return }`). A tree built with `Expanded`, labels and rows but without a `Select` signal receives focus, responds to the pointer, and then silently ignores `Left`/`Right`/`Up`/`Down` in the keyboard. There is no warning or docs hint at the call site.

### Repro

```go
open := ui.NewSet[string]()
ui.TreeBase(...).Expanded(open).Items(...).Label("Requests")
// focus the tree, press Right / Down: nothing happens
```

### Expected

Either keyboard navigation works with a default internal cursor, or building/focusing a tree without `Select` produces a dev-mode hint.

### Workaround

Pass a selection signal and keep it across rebuilds:

```go
ui.TreeBase(...).Select(a.treeSelSignal()).Label("Requests")
```

We also had to watch the expanded set (`ui.WatchFunc(func() []string { return set.Keys() }, ...)`) to mirror keyboard expand/collapse back into our own `treeOpen` map.

### Suggested fix

- Make `TreeBase` keep an internal selection when `Select` is not called, or
- document the `Select` requirement next to keyboard navigation and emit a dev hint when a focused tree has no selection signal.

---

## Issue 5：Async.Get() 在组件体里静默返回零值

**Title**

`ui.Async: Get() in a component body returns the zero value silently, making first-frame empty lists easy to write by mistake`

**Body**

### Summary

`ui.Async.Get()` is documented to behave like `Peek()` outside a binding and return the zero value before the first result. But a component body (the function passed to `ui.View`, `ui.Dynamic`, etc.) is also outside a reactive binding while building, so this compiles, runs and renders an empty list until some unrelated signal happens to rebuild the block:

```go
func (a *app) projectPicker() {
	projects := ui.NewAsync(key, fetch)
	// body runs once; this reads the zero value and never re-runs
	list := projects.Get()
	ui.Text(fmt.Sprint(len(list))) // renders 0 instead of the fetched projects
}
```

The correct code has to read the value inside `ui.Dynamic`, `ui.Show`, or an element binding, but nothing at the call site flags the wrong version.

### Expected

A dev-mode diagnostic (same family as the signal-read checker) when `Async.Get()` is called directly in a component body, or an `Async` API whose body read is an obvious "not ready" state instead of the zero value.

### Workaround

Read it inside a tracked block and draw loading/error states explicitly:

```go
ui.Errored(projects, func(err error, reset func()) {
	ui.Text("failed: " + err.Error()) // retry button calls reset
}, func() {
	ui.Loading(projects, func() {
		ui.Text("loading…")
	}, func() {
		ui.Dynamic(func() {
			for _, p := range projects.Get() { ... }
		})
	})
})
```

### Note

The `Async` + `RefreshCoalesced` combination itself works well for a project picker (retry, refetch on key change, coalesced refresh clicks); the issue is only the silent misuse in the initial render path.

---

## Issue 6：文本栈首次初始化缓存平台字体配置，测试顺序会影响渲染

**Title**

`text: font initialization caches the first environment's platform fonts; no reset hook for tests`

**Body**

### Summary

In a single test binary, the first time the text stack initialises it reads the platform's font configuration (on Linux, `XDG_CONFIG_HOME` / fontconfig) and keeps that result for the rest of the process. Tests that temporarily point `XDG_CONFIG_HOME` at a temp dir and create a window/app first leave the text stack initialised against an empty font config, so later screenshot tests render slightly different fallback metrics and fail pixel baselines — while the full suite passes because an earlier test happened to initialise in the real environment.

### Symptom

- `go test ./internal/app -run 'TestAutoSaveTimerRepeats|TestGoldenScreens' -count=1` fails several golden screenshots (2–7% pixels).
- `go test ./internal/app -count=1` (same tree, same order of the golden test) passes.
- Reordering tests or adding a `TestMain` that registers the app font before `m.Run()` makes both pass.

### Workaround

```go
func TestMain(m *testing.M) {
	registerUIFont() // first call happens in the real environment
	os.Exit(m.Run())
}
```

This works but is non-obvious, and only fixes it if the app has a single one-time `RegisterFont` call to hang it on.

### Suggested fix

- Provide a test-only hook to reset/invalidate the text font cache, or
- decouple `RegisterFont` from platform font discovery, or
- document this initialization order requirement for test suites that alter font-related environment variables.

---

## Issue 7：可编辑表格缺少官方的“持久行单元格 + 模型对账”模式

**Title**

`API/docs: how to build editable table rows with ui.For/ui.Table without per-frame NewSignal`

**Body**

### Summary

Putting text inputs / checkboxes in `ui.For` or `ui.Table` rows is a common need, but the obvious bindings break in several situations:

- binding a `ui.TextInput(&row.Value)` style pointer into a slice element breaks after `append` moves the backing array or rows reorder;
- calling `ui.NewSignal` inside the `ui.For` items binding is rejected by the dev checker ("NewSignal in a binding");
- reconciling external model changes (JSON editor, undo/redo, URL ↔ params sync, bulk edit) requires replacing stale cell state while keeping surviving rows' focus.

We ended up with a pattern per table: a persistent per-row cell struct keyed by row UID (fallback: index), a model snapshot, a `gen` counter bumped when the model differs, a `ui.WatchFunc` on row-version signal that reconciles and bumps a `synced` signal, and pure `list()` passed to `ui.For` so same-key/same-gen rows are reused.

### Question / request

Is there an intended idiom for this that should be documented, or a planned helper (e.g. keyed row state / field cells on top of `ui.Store` / `ui.Reconcile`)? A worked example ("editable table rows with external model updates") in the docs would save a lot of bespoke code — happy to contribute ours as an example or a small reusable helper if you have a preferred shape.

---

## Issue 8：Dynamic 与 DynamicOn 的区别容易误用（整块重建导致丢焦点/点击）

**Title**

`ui.Dynamic tracks every signal read in its subtree; docs/examples should point to DynamicOn for keyed rebuilds`

**Body**

### Summary

`ui.Dynamic` tracks all signals read while building its subtree, so reading any unrelated state signal causes the whole subtree to be rebuilt on every change. In a retained UI that is a real interaction bug: rebuilding a panel on a hover/hover-state or per-frame state signal drops the press/click that caused the rebuild (we hit "click does nothing" after migrating old immediate-mode code).

`ui.DynamicOn(key, fn)` exists and fixes it, but it is not obvious from the `Dynamic` docs, and nothing in the dev checker warns about a `Dynamic` whose body reads broad app-level state.

### Request

- Add a short "Dynamic vs DynamicOn" section in the docs (with the panel-rebuild/click-loss example), and
- consider a dev hint when a `Dynamic` subtree reads signals that are not part of its key (or at least an example of moving hover/scroll state out of `Dynamic` into `DynamicOn`).

We are happy to turn our before/after into a docs example or test if useful.

---

## Issue 9：ScrollState 的下一帧生效语义（ScrollTo/Y/Target）值得在文档里写得更显眼

**Title**

`ScrollState docs: ScrollTo applies next frame and Y() returns the previous frame; Target() deserves a worked example`

**Body**

### Summary

The new `ScrollState.Target()` fixed the usual "pending scroll" problem, but the timing semantics still catch people out:

- `ScrollTo` takes effect on the next frame, not in the same frame;
- `Y()` during build returns the previous frame's value, so comparing it right after a scroll request is misleading;
- pending scrolls have to be checked with `Target()` (we hit this in find-hit jumps, Markdown split-pane sync and jump-to-top checks).

### Request

Clarify in the `ScrollState` docs (or as a short example in `docs/ui/motion.md`/`scroll` section):

- when `ScrollTo` lands relative to `Frame`/build,
- what `Y()`/`X()` return during a build after a pending scroll,
- the recommended pattern for "scroll once, then clear a flag" using `Target()`.

A tiny `TestScrollToFrameTiming` example in the repo docs would probably be enough.

---

## Issue 10：隐藏系统按钮后，自绘窗口控制缺少响应式最大化状态/标准组件

**Title**

`Feature: expose reactive maximized state (or a small WindowControls helper) for HideWindowButtons`

**Body**

### Summary

`WindowOptions.HideWindowButtons` + `ui.Element.DragWindow()` work well for custom title bars, but an app that draws its own minimize/maximize/close controls has to wire the state itself:

- register `OnMaximize` / `OnUnmaximize` callbacks to swap the maximize/restore glyph;
- remember to call `.MaximizeButton()` on the maximize control for Windows 11 snap layouts;
- handle `mygo.CurrentWindow() == nil` in tests/headless contexts;
- avoid re-drawing the button subtree on every maximize event (use a signal + `DynamicOn`).

### Request

A small standard path — e.g. a `Window.Maximized()` reader/signal (or `TitleBar`/`Window` exposing it) plus a documented snippet (or `ui.WindowControls` helper) covering minimize/maximize/restore/close, labels for accessibility, and the Windows `MaximizeButton` hook. Not asking for pixel-styled buttons; even a headless-testable state reader would remove the per-app boilerplate.

### What we do now (for reference)

- `ui.Signal[bool]` updated in `Window.OnMaximize`/`OnUnmaximize`;
- three buttons built with the same helper as the toolbar icons, calling `CurrentWindow().Minimize()`, `ToggleMaximize()`, `Close()`;
- `DynamicOn(maximized.Get, ...)` swaps the maximize/restore icon and sets `.MaximizeButton()`;
- tests click the buttons with no window (no-op) and assert labels change when the signal flips.
