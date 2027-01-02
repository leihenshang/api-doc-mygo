# mygo 上游 issue 草案：托盘右键菜单与图标的间距

> 面向 `github.com/egoist/mygo`。正文为英文，可直接复制到 GitHub 的 New issue。
> 基线版本：`github.com/egoist/mygo v1.0.0-beta.17`（Windows 11 / Linux deepin，Go 1.27.4）。
>
> **去重核实（2026-12-29）**：检索 `repo:egoist/mygo` 的 issue 与 PR 后，确认尚无「开放托盘菜单间距配置」的请求。
> 直接相关的是 #1169（要求 Win11 托盘菜单对齐系统样式）与 #1178（已合并，引入 12 DIP 间距）；
> 其余 #2489（Linux 菜单原地更新）、#2226（Windows 菜单 DPI）、#4377（菜单关闭通知）涉及别的方面。
> 这份草案保留 12 DIP 默认值，只求可配置，不是要求回退 #1178。
>
> **beta.20 核查（2026-12-31）**：`v1.0.0-beta.20` 的托盘/菜单相关修复是 Windows 的 acrylic 菜单标签可见性（#4956）、v0 托盘图标不再声明 `NIF_SHOWTIP`（#5022/#4995）、Linux Wayland 托盘菜单点击带 `ProvideXdgActivationToken`（#5046/#5044），**都不涉及托盘菜单与图标间距**，`TrayOptions` 也没有新增 `MenuGap` 类字段（`internal/windows/tray.go` 的 `trayMenuGap` 仍为常量）。本草案继续保留，未归档。

## 标题

`Tray: allow configuring the gap between the tray icon and its right-click menu`

## 正文

### Environment

- `github.com/egoist/mygo v1.0.0-beta.17`, Go 1.27.4
- Windows 11 (fluent taskbar menus) and Linux (StatusNotifierItem / deepin panel)

### Summary

On Windows 11, a tray icon's right-click menu opens 12 DIPs away from the taskbar because
`trayMenuGap` is a hardcoded constant in `internal/windows/tray.go:391`, passed into
`trayMenuAt` from `menuPlacement` (`internal/windows/tray.go:437`). `TrayOptions`
(`modules.go:1042`) has no field to adjust it, and `Tray.PopUpMenu` uses the same
`menuPlacement`, so an app cannot place its menu closer to (or flush against) the icon.

The 12-DIP gap matches Windows 11's own WinUI notification-area menus, which is a reasonable
default, but apps with small or short tray menus may want the menu anchored right above the
icon instead.

On Linux there is no app-side control at all: `internal/linux/tray.go:695` leaves
`PopUpMenu` empty because StatusNotifierItem panels render the `com.canonical.dbusmenu`
themselves and the spec has no way to request a popup position.

### Repro

```go
tray, err := mygo.NewTray(mygo.TrayOptions{
	ID:   "example",
	Icon: png,
	Menu: mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Show window", Click: func(*mygo.MenuItem, *mygo.Window) {}},
		{Role: mygo.RoleQuit},
	}),
})
```

On Windows 11, right-click the icon. The menu's bottom edge sits 12 DIPs (scaled by the
monitor DPI) above the taskbar, regardless of `TrayOptions`, `Tray.SetMenu`, or
`Tray.PopUpMenu`.

### Relation to #1169 / #1178

PR #1178 (merged 2026-11-05, fixes #1169) intentionally moved Windows 11 tray menus from
the pointer to 12 DIPs above the taskbar, taking the metric from WinUI's
`MenuFlyout_themeresources.xaml` and the IME tray menu measured in #1169 (bottom 12–13 DIPs
above the taskbar). That default is right for apps that want to match the system's own
menus, and this request does not ask to change it.

What is missing is a way for an app whose menu is short or sparse to keep it closer to the
tray icon. Searching issues and PRs found no request to make that gap configurable; #2489,
#2226 and #4377 address other tray behaviors.

### Expected

An optional field on `TrayOptions`, for example:

```go
type TrayOptions struct {
	// MenuGap is the distance in DIPs between the taskbar and the icon's
	// menu on Windows 11. Zero places the menu adjacent to the taskbar;
	// negative keeps the default (12 DIPs, matching WinUI menus).
	MenuGap int
}
```

`menuPlacement` would then pass `toPx(gap, dpi)` to `trayMenuAt` instead of the fixed
`trayMenuGap`, keeping 12 DIPs as the default when `MenuGap` is unset. On Windows 10 or
for icons in the overflow area, placement still falls back to the pointer as today.

### Workaround

- Windows 11: none in app code; `PopUpMenu` calls the same `menuPlacement`.
- Linux: leave `TrayOptions.ToolTip` empty when the panel draws `ToolTip` as a bubble
  beneath the menu (deepin draws it overlapping the menu's last item); this removes the
  extra bubble but not the panel's own popup offset.

### Related Linux note

`internal/linux/tray.go:498` always exports the `ToolTip` property as a `(icon, pixmap,
text, description)` tuple. On deepin's dock, a non-empty `ToolTip` is shown as a rounded
bubble right under the context menu, covering its bottom row. Panels differ in how they
render it (some show it on hover next to the icon, stacked under the menu on right-click),
so no app-side change other than clearing the tooltip avoids the overlap reliably. If mygo
has a recommendation for tray tooltips on StatusNotifierItem panels, documenting it would
help too.
