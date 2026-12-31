# mygo 上游 issue 草案：Tester 点击滚动容器里的屏外元素 / 自定义主色后的失焦灰 / 绘制的菜单测试接口

> 面向 `github.com/egoist/mygo`。三个 Issue 各一节，正文为英文，可直接复制到 GitHub 的 New issue。
> 基线版本：`github.com/egoist/mygo v1.0.0-beta.19`（Go 1.27.4，Windows 11，native UI）；同时核对了 `origin/main`（2026-12-31），三处均仍存在。
>
> **去重核实（2026-12-31）**：检索了 `repo:egoist/mygo` 的 issue 与 PR（关键词含 `Tester Click scroll`、`scroll into view`、`offscreen click`、`Menu ChooseMenuItem`、`drawn menu`、`WithAccent InactiveAccent`、`inactive accent`、`HoldModifiers` 等）并核对了仓库提交历史：
> - Issue 1 相关但不重复：#4138（AccessInfo.Bounds 被滚动裁成 0，已由 #4142 的 `UnclippedBounds` 解决）、#3112（屏外盒子尺寸不更新）、#4362（无障碍命中把滚动外行返回）。没有「`tt.Click` 不会先把滚动容器滚到目标」的报告。
> - Issue 2 相关但不重复：#1022 / #1633 / #2908（失焦变灰与 `WithAccent` 的引入）、#3205（drag copy 用错主题，已修）、#4700（失焦不画焦点环）。没有「`WithAccent` 换了主色却仍沿用默认灰色 `InactiveAccent`」的报告。
> - Issue 3 相关但不重复：#3127 / #3128（drawn menu 跟随 build 读取的信号）、#3798（`PopoverMenuOpen`）、#2937 / #2996（drawn menu 的 muted 文本）。没有「drawn menu 在 Tester 里只能靠 `AccessAll`+坐标点击，`tt.Menu`/`tt.ChooseMenuItem`/`tt.CloseMenu` 只认系统菜单」的报告。

---

## Issue 1：`tt.Click` 不滚动到屏外元素，滚动容器里的按钮点不到

**Title**

`ui.Tester: Click fails for a control below the fold of a ScrollView — it does not scroll the target into view first`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11, native UI)

### Summary

`Tester.Click(s)` looks the element up (`Find`) and clicks the center of its
**shown** box. When the element sits below the fold of a `ScrollView` (or
`List` / any scrolling container), `shownBox` clips its box, so the center is
outside the window (or `W`/`H` is 0), `clickTarget` fails `reachable`
(`ui/tester.go:648`) and `Click` returns:

```
ui: no element labeled "Deep action" takes a click at its middle: another or a scroll bar covers it, it has no size, or it is outside the window
```

The element is found by `tt.HasText`, `tt.Find` reports its laid-out `Y` (past
the window), and `tt.Scroll` + a second `tt.Click` works — but a test that
wants to click a row of a dialog's scrollable list, or an action at the bottom
of a `ScrollView`, has to hand-write the scroll step for every call site. A
user scrolling with the wheel and then clicking is the normal path; `Tester`
should be able to do the same or offer a one-call way to do it.

In our app the sync dialog's conflict card is a `ScrollView` (`MaxHeight(240)`)
inside a 600-wide dialog: the row expands and its `用我的` / `用服务端` actions
end up below the fold, so the UI test had to fall back to a direct action call
(`TestMultiUser_ConflictPanelButtonsWork`). The same shape appears in many
tests of a `List` inside a dialog.

### Repro

```go
tt := ui.NewTester(func() {
	ui.ScrollView().Style(s.Width(300), s.Height(200)).Children(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			for i := 0; i < 40; i++ {
				ui.Text("row").Style(s.FontSize(11))
			}
			ui.Button("Deep action").OnClick(func() { clicked = true })
		})
	})
}, 320, 220)
tt.Frame()
fmt.Println(tt.HasText("Deep action")) // true
r, _ := tt.Find("Deep action")
fmt.Println(r) // {X:0 Y:745.2344 W:300 H:32.62} — below the 220-DIP window
fmt.Println(tt.Click("Deep action")) // error: ... another or a scroll bar covers it ... outside the window
tt.Scroll(ui.Point{X: 150, Y: 100}, 0, 1000)
tt.Frame()
fmt.Println(tt.Click("Deep action")) // nil, clicked=true
```

### Actual

`tt.Click("Deep action")` fails until the test scrolls the container itself.
The error message says another element or a scroll bar covers it, which is
misleading: nothing covers it, it is simply scrolled out of view.

### Expected

One of:

- `tt.Click` scrolls the element's scroll ancestors enough to bring its center
  into view (as `Element.ScrollIntoView` does) and then clicks, the way a user
  does before clicking; or
- a documented helper such as `tt.Reveal(s)` / `tt.ClickIntoView(s)` that
  performs the same and returns the element's rect, with `tt.Click`'s error
  naming "off-screen: scroll it into view first" when it refuses; or
- at minimum the error message distinguishes "scrolled out of view" from
  "covered", and `docs/ui/testing.md` documents the scroll-then-click pattern.

### Workaround

Call `tt.Scroll` on the container (or `el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})`)
and `tt.Frame()` before `tt.Click`. In an app test, the centered scroll is
found from the element's laid-out `Y` (scroll down by `r.Y`), which means
looking at `Find`'s rect and guessing a point inside the container.

### Relation to existing items

- #4138 (AccessInfo.Bounds clipped to 0 for elements under a fold) was solved by
  doing not clip the bounds: `AccessInfo.UnclippedBounds` (#4142). That gives
  the laid-out box, but says nothing about clicking.
- #3112 / #4362 concern layout of out-of-view boxes and accessibility hit
  testing, not `Tester.Click`.
- `tt.ClickAt(p)` requires a point in the window, so it cannot be used for an
  element whose shown center is below it.

### Suggested fix

In `clickTarget` (or `Click`), when `reachable(r)` is false and the element has
a scrollable ancestor, scroll that ancestor towards the element (the same path
`Element.ScrollIntoView` takes) and re-read `shownBox`; then proceed with the
normal hit test. Add a test based on the repro asserting `tt.Click("Deep action")`
succeeds without an explicit `tt.Scroll`.

---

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

---

## Issue 3：Tester 只能看系统菜单，绘制的菜单要靠 `AccessAll` 加坐标点击

**Title**

`ui.Tester: Menu, ChooseMenuItem and CloseMenu only see system menus — a drawn PopoverMenuButton menu has no direct test API`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11, native UI)

### Summary

`Tester.Menu()` returns the labels of the **system's** menu showing (`t.h.menu`,
`ui/tester.go:916`), and `ChooseMenuItem(path...)`/`CloseMenu()` act on that
system menu only. A `PopoverMenuButton` / `PopoverMenu` always draws its menu in
the window (`docs/ui/menu-button.md`: "always draw in the window"), and the
docs tell tests to find items by text with `tt.HasText` and choose them with
`tt.Click`. That works for a simple menu, but:

- `tt.Menu()` returns nil while a drawn menu shows, so a test that lists items
  through `Menu()` sees "no menu", and `tt.ChooseMenuItem` fails with
  `ui: no menu shows` even though the menu is open.
- To read a drawn menu's items and geometry (and to choose an item reliably
  when labels repeat or an item is below a scroll), a test has to walk
  `tt.AccessAll()`, filter `RoleMenuItem` / `RoleMenu` by bounds, sort by
  `Bounds.Y` and click the row's `Bounds.Center()` with `tt.ClickAt`. Choosing a
  nested item means knowing which `RoleMenu` panel contains it.
- `tt.CloseMenu()` only closes the system menu; a drawn menu has to be closed
  with `tt.Key(0, ui.KeyEscape)` and a frame.
- The drawn menu has no "denied" style signal like `tt.Menu()`'s nil; a test
  cannot tell from `Tester` that a menu is open without inspecting the access
  tree (there is `c.PopoverMenuOpen()` for the view, not the tester).

Our app's request `⋯` menu is a `PopoverMenuButton` with five icon items
(`编辑记录`, `导入 CURL`, `导出 CURL`, `代码生成`, `格式化 URL`). The tests
needed a compatibility helper (`internal/app/tester_compat_test.go`):
`menuRows`/`menuLabels` read `tt.AccessAll()`, `chooseMenuItem` clicks the row
rect by coordinates, `closeMenu` presses Escape; 20+ tests go through it.
Every app with a drawn menu repeats this, and the documented API ("items are
elements, use `tt.Click`") does not cover listing, nested submenus or closing.

### Repro

```go
var chosen string
tt := ui.NewTester(func() {
	ui.Button("More").PopoverMenuButton(func(m *ui.Menu) {
		m.Item("Edit").OnClick(func() { chosen = "edit" })
		m.Item("Copy").OnClick(func() { chosen = "copy" })
	})
}, 300, 200)
tt.Frame()
tt.Click("More")
tt.Frame()
fmt.Println(tt.Menu())               // nil — the drawn menu is not a system menu
fmt.Println(tt.ChooseMenuItem("Edit")) // ui: no menu shows
tt.Click("Edit")
tt.Frame()
fmt.Println(chosen) // "edit" — the text label works, with no list/close API
```

### Actual

`tt.Menu()` is nil and `tt.ChooseMenuItem` reports no menu while a drawn menu
is showing. A drawn menu can only be inspected via `tt.AccessAll()` and
operated via `tt.HasText`/`tt.Click` (or coordinates), and closed via
`tt.Key(ui.KeyEscape)`.

### Expected

One of:

- `tt.Menu()` / `tt.ChooseMenuItem` / `tt.CloseMenu` handle **the menu showing**,
  whichever presentation it is: return the drawn menu's item labels (with
  subtrees for submenus), choose by path through its `Menu` items, and close
  it; or
- new tester methods for drawn menus, e.g. `tt.DrawnMenu()` returning labels
  (and `tt.DrawnMenuItems()` with rects/disabled/checked state) plus a
  `tt.ChooseDrawnMenuItem(path...)`, so tests do not hand-roll access-tree
  scraping; and `tt.CloseMenu()` closes it;
- at minimum the docs say explicitly that `tt.Menu()` is system-only and show a
  supported way to list/choose/close a drawn menu (including submenus).

### Workaround

Walk `tt.AccessAll()` for `RoleMenu`/`RoleMenuItem` (and `RoleMenuItemCheckBox` /
`RoleMenuItemRadio`), take the panel rect of the `RoleMenu`, sort items by
`Bounds.Y`, and `tt.ClickAt(item.Bounds.Center())`; close with
`tt.Key(0, ui.KeyEscape); tt.Frame()`. The helper in
`internal/app/tester_compat_test.go` does this (`menuRows`, `menuLabels`,
`chooseMenuItem`, `closeMenu`).

### Relation to existing items

- #3127 / #3128: a drawn menu follows the signals its build reads, so content
  fields filter items — about rebuilding, not the test API.
- #3798 added `PopoverMenuOpen` for views, not for the `Tester`.
- #2937 / #2996: drawn menu muted text on pale highlight; UI look, not tests.
- #3071 / #3072 / #3203: menu triggers in Toolbar overflow and SplitButton's
  arrow taking a MenuBase — layout/API for menus, not the Tester.
- `docs/ui/testing.md` describes `tt.Menu` as "the labels of the items of the
  system's menu showing" and `docs/ui/menu-button.md` says for drawn menus items
  are found with `tt.HasText` and chosen with `tt.Click`; the gap is that the
  other two operations (list, close, submenu path) have no tester API.

### Suggested fix

Expose the drawn menu's items to `Tester` (from the open `drawnMenu` / access
tree) and let `Menu`/`ChooseMenuItem`/`CloseMenu` work on both presentations, or
add the drawn-menu methods above. Add a test like the repro asserting
`tt.Menu()` lists `["Edit","Copy"]` and `tt.ChooseMenuItem("Edit")` sets
`chosen`, and that `tt.CloseMenu()` hides the drawn menu.
