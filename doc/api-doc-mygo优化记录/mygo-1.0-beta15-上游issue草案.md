# mygo 1.0 beta.15 上游 issue 草案合集

> 面向 `github.com/egoist/mygo`。每个 Issue 一节，正文为英文，可直接复制到 GitHub 的 New issue。
> 基线版本：`github.com/egoist/mygo v1.0.0-beta.15`（Linux X11 + Go 1.27.4；涉及平台差异的条目已注明）。
> 每节里的 `Title` 用于填标题，`Body` 整段复制即可；各节相互独立，不依赖上下文。
>
> **去重核实（2026-12-23）**：用 GitHub Search API 检索了 `repo:egoist/mygo` 的 issue 与 PR（关键词含 `Dialog MaxWidth`、`CodeBlockView`、`TitleBarHeight`、`TreeBase`、`Async`、`NewAsync`、`Reconcile table`、`DynamicOn`、`ScrollState Target`、`HideWindowButtons`、`MaximizeButton`、`fontconfig`、`gtk-icon-size` 等）。
> 结果：本文 7 节均未找到相同 issue/PR；另有 3 个原草案已被现有文档或已关闭 PR 覆盖，已移到文末「已排除」不再提交。
>
> 建议提交顺序：1、2、3（小而明确，容易直接修）→ 5、6（讨论/测试或 DX）→ 4、7（Feature/文档请求，低优先）。
>
> **beta.20 核查（2026-12-31）**：对照 `v1.0.0-beta.20` 发布说明与模块缓存源码，本篇 7 条**没有一条被 beta.20 解决**，全部保留（Issue 1 是更早的 beta.16 修的，标在表里，不归属本轮）：
>
> | Issue | 主题 | beta.20 结论 | 依据 |
> |---|---|---|---|
> | 1 Dialog `MaxWidth(560)` 夹住显式宽度 | 未变（**早于 beta.20：beta.16 的 #4431 已修**） | `docs/ui/dialog.md` 与 `ui/overlay.go` 的 560 上限已在 beta.16 处理；本轮无相关条目 |
> | 2 `markdown` `Options.Code` 钩子里读 `Code()`/`Open()` 告警 | 未涉及 | `ui/markdown/code.go:36-46` 仍是 `b.cs.text.Get()` / `b.cs.open.Get()`，没有快照接口；beta.20 的 #4845 只是把未跟踪读取的**归因位置**改到应用调用处，不消除钩子里的告警。本项目 `internal/mermaid/mermaid_render.go:29,33` 仍用 `ui.Untrack` 包住两次读取 |
> | 3 Linux `TitleBarHeight` 不缩放 GTK 图标 | 未涉及 | 本轮 Linux 相关是 GTK 4.6+ 支持（#4853/#4894）、Wayland 托盘菜单 token、`minimize_initially`、autostart 命名、web view clip，无窗口按钮图标尺寸 |
> | 4 `Async.Get()` 在组件体里静默返回零值 | 未涉及 | 发布说明无 `Async` 条目 |
> | 5 文本栈首次初始化缓存平台字体，测试顺序敏感 | 未涉及 | 发布说明的文本项只有 Pango 光栅化去分配（#4944/#4943）、文本排版回收（#5095/#5094），没有字体缓存重置钩子；本项目 `TestMain` 预热 `registerUIFont()` 的做法继续保留 |
> | 6 可编辑表格「持久行单元格 + 模型对账」缺官方范例 | 未涉及 | 本轮编辑器修复是完成列表、注释、破折号、换行等，无该模式文档或 helper |
> | 7 `HideWindowButtons` 自绘窗口控制缺响应式最大化状态 | 未涉及 | 本轮 `mygo_nowebview` 构建省略标题栏控件（#4261/#4260）与之无关；仍无 `Window.Maximized()` 读取 |

---

## Issue 1：Dialog 显式宽度被默认 MaxWidth(560) 夹住

**Title**

`Dialog: an explicit panel Width wider than 560 is silently clamped by dialogStyle's MaxWidth`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.15` (Go 1.27.4, Linux X11, native UI)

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

---

## Issue 2：markdown Code 钩子里读 Code()/Open() 触发开发模式“绑定外读信号”告警

**Title**

`markdown: reading CodeBlockView.Code()/Open() inside an Options.Code hook warns about reading a signal outside a binding`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.15` (Go 1.27.4, Linux X11, native UI)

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

---

## Issue 3：Linux 下 TitleBarHeight 只改窗口按钮槽位，不改图标大小

**Title**

`Linux: TitleBarHeight does not scale the GTK window-control icons, only their slot height`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.15` (Go 1.27.4, Linux X11, native UI)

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

---

## Issue 4：Async.Get() 在组件体里静默返回零值

**Title**

`ui.Async: Get() in a component body returns the zero value silently, making first-frame empty lists easy to write by mistake`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.15` (Go 1.27.4, Linux X11, native UI)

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

---

## Issue 5：文本栈首次初始化缓存平台字体配置，测试顺序会影响渲染

**Title**

`text: font initialization caches the first environment's platform fonts; no reset hook for tests`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.15` (Go 1.27.4, Linux X11, native UI)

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

---

## Issue 6：可编辑表格缺少官方的“持久行单元格 + 模型对账”模式

**Title**

`API/docs: how to build editable table rows with ui.For/ui.Table without per-frame NewSignal`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.15` (Go 1.27.4, Linux X11, native UI)

### Summary

Putting text inputs / checkboxes in `ui.For` or `ui.Table` rows is a common need, but the obvious bindings break in several situations:

- binding a `ui.TextInput(&row.Value)` style pointer into a slice element breaks after `append` moves the backing array or rows reorder;
- calling `ui.NewSignal` inside the `ui.For` items binding is rejected by the dev checker ("NewSignal in a binding");
- reconciling external model changes (JSON editor, undo/redo, URL ↔ params sync, bulk edit) requires replacing stale cell state while keeping surviving rows' focus.

We ended up with a pattern per table: a persistent per-row cell struct keyed by row UID (fallback: index), a model snapshot, a `gen` counter bumped when the model differs, a `ui.WatchFunc` on row-version signal that reconciles and bumps a `synced` signal, and pure `list()` passed to `ui.For` so same-key/same-gen rows are reused.

### Question / request

Is there an intended idiom for this that should be documented, or a planned helper (e.g. keyed row state / field cells on top of `ui.Store` / `ui.Reconcile`)? A worked example ("editable table rows with external model updates") in the docs would save a lot of bespoke code — happy to contribute ours as an example or a small reusable helper if you have a preferred shape.

---

---

## Issue 7：隐藏系统按钮后，自绘窗口控制缺少响应式最大化状态/标准组件

**Title**

`Feature: expose reactive maximized state (or a small WindowControls helper) for HideWindowButtons`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.15` (Go 1.27.4, Linux X11, native UI)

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

---

## 附：已核实不提交（避免重复）

- **TreeBase 键盘导航依赖 `Select`**：`docs/ui/tree.md` 的「Keyboard」一节已明确写着 “A tree choosing items (`Select`, `SelectMany`) is one stop of Tab. While focused: …”，相关 PR 是 #1155（引入 `TreeBase`）与 #1132（其前身需求）。这是文档化的设计；若仍想反馈，最多在 focus 无 `Select` 时加 dev 提示，不值得单开 issue。
- **`Dynamic` 与 `DynamicOn` 区分 / 整块重建**：`docs/ui/views.md:385`、`docs/ui/performance.md:43`、`docs/ui/README.md:83` 已有说明，`ui.DynamicOn` 在 PR #2811 引入，相关修复 #3466/#3119 已处理重建保焦点；不需要再提文档 issue。
- **`ScrollState` 的 `Target()` 与下一帧语义**：`docs/ui/scroll.md:229-249` 已写明 `X()/Y()` 读上一帧、`Target()` 读待落地滚动；`Target()` 由 PR #3372 加入并关闭了 #3368，相关还有 #3367。无需重复提交。

## 附：相关但不重复的已关闭条目（提交时可引用）

- Dialog / 宽度相关：PR #2835 仅顺带提到 `Dialog` 的 `MinWidth(280)` 在窄窗溢出，未处理 `MaxWidth(560)` 夹住显式 `Width`。
- markdown 开发模式告警：PR #3636 用 `ui.Untrack` 修了 render 插件里的同类告警，可说明这是同类问题在 `markdown.Options.Code` 公开钩子上的复现。
- Linux 标题栏按钮：已关闭 #2188（按钮区留白过宽）、#3026 / PR #3032（COSMIC 只显示关闭）、#4120（Xfce Wayland 无按钮）、PR #3715（Breeze hover），均与图标尺寸无关。
- 字体/测试顺序：已关闭 PR #2628（其他顺序依赖测试）、#1944（每个 Tester 重复注册字体）、#1902（Tester 文本系统不释放）、#1826（Tester 未用注册字体）、#4137 / #4390（Linux 文本 hint），均未覆盖“首次字体初始化缓存环境、测试需 TestMain 预热”。
- Async：PR #4078 加了 `Async.Err` / `AsyncSource.Stale`，PR #3788 支持缓存/订阅源，均未处理组件体里 `Get()` 静默返回零值。
- 自定义窗口按钮：PR #553 引入 `HideWindowButtons` / `MaximizeButton`，`docs/ui/windows.md:84` 已给出自绘步骤；当前没有反应式 `Window.Maximized()` 读取或标准控件 helper。
