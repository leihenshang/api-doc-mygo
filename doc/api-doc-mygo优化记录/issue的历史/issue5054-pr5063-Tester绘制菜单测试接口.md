# 已归档：`Tester` 只能看系统菜单，绘制菜单没有测试接口（#5054）

> ## ✅ 已解决（v1.0.0-beta.20）
>
> - **解决版本**：`github.com/egoist/mygo v1.0.0-beta.20`（2026-12-31 发布，提交 `3d5e7e3`）
> - **上游 issue / PR**：#5054（本项目提交，正文即下方原文）/ PR #5063 `feat/…: Tester.Menu, ChooseMenuItem and CloseMenu drive drawn menus too`（2026-12-31 合并）
> - **归档日期**：2026-12-31
> - **解决方式**：按草案的第一种方案做，不新增 `DrawnMenu`/`ChooseDrawnMenuItem`：
>   - `tt.Menu()` 返回**当前显示**的菜单项标签——系统菜单或窗口内绘制的菜单皆可，分隔符仍为 `"-"`，无菜单时为 `nil`；判定走 `Tester.drawnMenu()`（`menuOpen` 触发器上的 `dm.l.open`）；
>   - `tt.ChooseMenuItem(path...)` 同样两种呈现都支持（按路径穿过子菜单，选中后关闭菜单）；
>   - `tt.CloseMenu()` 两种都能关闭；
>   - 新增 `tt.SystemMenu() *platform.Menu` 只返回系统菜单（原来 `Menu()` 的语义），因此「只想要系统菜单」的调用方有落点；`tt.SetSystemMenus(bool)` 依然控制窗口是否用系统菜单；
>   - 文档同步（`docs/ui/testing.md`、`docs/ui/menu-button.md`）。
> - **上游测试**：PR #5063 内含系统菜单与绘制菜单两套 `Menu`/`ChooseMenuItem`/`CloseMenu` 用例（含子菜单路径）；`ui/tester.go` 现由 `drawnMenu()` 统一取当前绘制的菜单。
> - **项目侧后续处理**（本轮升级）：
>   - `internal/app/tester_compat_test.go` 的手写菜单辅助收薄为委托原生：`menuLabels` → `return tt.Menu()`、`chooseMenuItem` → `return tt.ChooseMenuItem(label)`、`closeMenu` → `tt.CloseMenu()`、`menuOpen` → `len(tt.Menu()) > 0`（原先还要自己走 `AccessAll()` 抓 `RoleMenu`/`RoleMenuItem`、按坐标点行、按 Escape 关）；
>   - `menuRows` 保留，但只给少数读菜单几何的测试用（图标列墨迹、禁用行），`menuRow` 去掉了不再需要的 `y`/`bot` 字段；
>   - 原先 20+ 处经 `chooseMenuItem`/`closeMenu` 的测试会自动转到原生 `tt.ChooseMenuItem`/`tt.CloseMenu`，不再依赖坐标点击。
> - **后续观察**：`tt.Menu()` 的语义变了（从「系统菜单」变成「当前菜单」）；需要严格区分时用 `tt.SystemMenu()`。

---

# 原 issue 草案（保留原文）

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
