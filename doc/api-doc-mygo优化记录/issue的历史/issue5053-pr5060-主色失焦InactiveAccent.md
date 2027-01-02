# 已归档：`Theme.WithAccent` 后失焦仍用默认灰 `InactiveAccent`（#5053）

> ## ✅ 已解决（v1.0.0-beta.20）——上游按「保留默认灰 + 补文档」定案
>
> - **解决版本**：`github.com/egoist/mygo v1.0.0-beta.20`（2026-12-31 发布，提交 `3d5e7e3`）
> - **上游 issue / PR**：#5053（本项目提交，正文即下方原文）/ PR #5060 `fix(ui): keep InactiveAccent contrast and intent across Theme.WithAccent`（2026-12-31 合并）
> - **归档日期**：2026-12-31
> - **解决方式**：上游**没有**让 `WithAccent` 从新主色推导 `InactiveAccent`。维护者明确：`WithAccent` 保留中性灰 `#71717a` 是**有意为之**（对齐 AppKit/SwiftUI：任何系统或品牌主色在非活动窗口都会变中性灰），`WithPreferences` 也经 `WithAccent` 跟随桌面主色；要保留品牌主色，**清空 `t.InactiveAccent = s.Color{}` 就是正确做法**。
>   - 同时在排查中修了两个真 bug（PR #5060）：
>     1. 浅主色（如黄色，`AccentText` 为深色）在非活动窗口褪成 `#71717a` 却仍用深色文字，对比度 3.67:1 < 4.5:1；
>     2. 在 `WithAccent` 之前设了 `t.InactiveAccent = t.Accent` 的，会留着旧主色，且非活动时丢掉 hover/pressed 的派生色。
>   - 文档补齐：`WithAccent` 的 GoDoc（现在写明「`InactiveAccent` 保持主题原值；清除为零值可在所有窗口保留主色；原先等于 `Accent` 的会跟随新主色」）、`docs/ui/styling.md`、`docs/ui/windows.md`。
>   - 源码行为（`ui/theme.go` `setAccent`）：`keepInactive := t.InactiveAccent.IsSet() && t.InactiveAccent == t.Accent`，命中则 `t.InactiveAccent = a`。
> - **上游测试**：`ui/preferences_test.go` `TestThemeWithAccent` —— 默认跟随主题时 `InactiveAccent` 仍等于基线（灰）；**已清空**的 `InactiveAccent` 在 `WithAccent` 后保持未设置；**已设为 `Accent`** 的 `InactiveAccent` 在 `WithAccent` 后跟随新主色 `pink`。
> - **项目侧后续处理**：**行为保持现状，不改**。`internal/app/font.go` 的 `applyUIFont` 在 `WithAccent(appAccent)` 之后 `light.InactiveAccent = style.Color{}` / `dark.InactiveAccent = style.Color{}`，正与上游文档推荐的做法一致；`internal/app/status_bar_accent_test.go` 的现有断言仍然成立（失焦时主色不变灰）。本轮只补了 `applyUIFont` 的注释，说明 `WithAccent` 保留主题原 `InactiveAccent`、在其后清空仍生效。
> - **后续观察**：上游把「保留默认灰」定位为长期设计，本项目的清空写法不是绕行，而是官方路径；无需为它跟踪上游。

---

# 原 issue 草案（保留原文）

## Issue 2：`Theme.WithAccent` 换了主色，失焦时仍沿用默认灰色 `InactiveAccent`

**Title**

`ui.Theme.WithAccent replaces Accent but leaves InactiveAccent #71717a — a brand accent turns gray in an unfocused window`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11, native UI)

### Summary

`Theme.WithAccent(a)` (`ui/theme.go:291`) derives `AccentHover`,
`AccentPressed`, `Selection`, `Focus` and `AccentText` from `a`, but does not
touch `InactiveAccent`, which stays whatever the base theme had — the gray
`#71717a` of `LightTheme()` / `DarkTheme()` (`ui/theme.go:217,247`).

`InactiveAccent` is documented (`ui/theme.go:43-47`) as "what the accent fades
to in a window not drawn active ... The zero color keeps the accent", and
`drawnTheme`/`dimmed` (`ui/windowstate.go:84,118`) falls back to it whenever a
window loses keyboard focus. So an app with a brand accent
(`ui.LightTheme().WithAccent(ui.Hex("#0078d4"))`, or the Windows blue
`#0078d4`) gets its primary buttons and selected rows drawn gray `#71717a`
the moment the window is behind another window:

```
light.InactiveAccent  = {113 113 122}  (unchanged from LightTheme)
active   -> paints Accent {0 120 212}  (blue)
inactive -> paints InactiveAccent {113 113 122}  (gray)
```

The release notes of v0.8.0 say the inactive look is native-like and suggest
`Theme.InactiveAccent = Theme.Accent` to keep the accent, so an app that wants
the brand color in every window has to discover and clear/override
`InactiveAccent` itself after `WithAccent`:

```go
light := ui.LightTheme().WithAccent(appAccent)
dark := ui.DarkTheme().WithAccent(appAccent)
light.InactiveAccent = style.Color{}
dark.InactiveAccent = style.Color{}
```

Our app does exactly that (`applyUIFont` in `internal/app/font.go`), because
MyGo's default theme would otherwise take the desktop's accent and turn the
MCP status dot and the 发送 primary button gray whenever the window is not
focused.

### Repro

```go
acc := ui.LightTheme().WithAccent(s.Hex("#0078d4"))
fmt.Println(acc.Accent, acc.InactiveAccent) // {0 120 212} {113 113 122}

var inside ui.Element
tt := ui.NewTester(func() {
	ui.Current().SetTheme(acc)
	ui.Themed(acc).Children(func() {
		inside = ui.Box().Style(s.Width(20), s.Height(20), s.Background(s.Palette.Accent))
	})
}, 100, 60)
tt.SetWindowActive(false)
tt.Frame()
tt.Frame()
r, g, b, _ := tt.Image().RGBAAt(int(inside.Bounds().X+10), int(inside.Bounds().Y+10)).RGBA() // {113,113,122,255}
```

### Actual

`WithAccent` keeps the base theme's `InactiveAccent` (`#71717a`, neutral
gray). An unfocused window draws the app's brand accent as that gray.

### Expected

One of:

- `WithAccent(a)` also derives `InactiveAccent` from `a` (a desaturated /
  mixed shade of the new accent, e.g. `a.Mix(t.Background, 0.35)` or a muted
  variant of `a`), so the inactive accent is related to the accent the theme
  actually uses; or
- `InactiveAccent` is left unset (zero) when `WithAccent` sets a custom accent,
  so the accent is kept unless the caller sets `InactiveAccent` explicitly; or
- `WithAccent` is documented to keep the base `InactiveAccent` and the docs
  show `t.InactiveAccent = t.Accent` / clearing it for a fixed brand accent,
  with a test asserting the inactive paint.

Whichever way, `p.Theme()` in an inactive window should not silently fall back
to a gray that was paired with a different accent.

### Workaround

After `WithAccent`, clear or override `InactiveAccent`:

```go
light := ui.LightTheme().WithAccent(appAccent)
dark := ui.DarkTheme().WithAccent(appAccent)
light.InactiveAccent = style.Color{}
dark.InactiveAccent = style.Color{}
```

Setting `light.InactiveAccent = light.Accent` keeps the accent as it
documented for v0.8.0 (`Theme.InactiveAccent = Theme.Accent`); clearing it
(the zero color) makes `drawnTheme` return the active theme unchanged.

### Relation to existing items

- #1022 introduced the inactive-window look and `InactiveAccent`.
- #1633 added `Theme.WithAccent`; `ui/preferences_test.go` checks only
  `Accent`/`AccentHover`/`AccentPressed`/`Selection`/`Focus`/`AccentText`, not
  `InactiveAccent`.
- #2908 made inactive primary buttons fade as before 1.0; #4700 draws an
  inactive window without focus ring or caret.
- #3205 was a `ui.Themed` drag copy taking the window's theme by mistake —
  unrelated to `WithAccent`.

### Suggested fix

In `Theme.setAccent` (`ui/theme.go:300`), set `InactiveAccent` to a shade of
`a` (keeping a theme that explicitly set `InactiveAccent` is not possible to
distinguish from the base default, so deriving it is simplest), or stop
carrying the base `InactiveAccent` through `WithAccent` and document it. Add a
test like the repro that paints an inactive window with a custom-accent theme
and asserts the pixels are not `#71717a`.
