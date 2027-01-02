# 已归档：`Tabs` 不能换行、不能带角标、下划线写死（#4963）

> ## ✅ 已解决（v1.0.0-beta.20）——能力本已可用，本轮补文档与回归测试
>
> - **解决版本**：`github.com/egoist/mygo v1.0.0-beta.20`（2026-12-31 发布，提交 `3d5e7e3`）
> - **上游 issue / PR**：#4963（本项目提交，正文即下方原文，PR #4968 合并后关闭）/ PR #4968 `docs(ui): document Tabs wrapping, per-tab accessories, and underline overrides`
> - **归档日期**：2026-12-31
> - **上游答复与解决方式**：维护者核对后指出三条诉求在 `ui.Tabs` / `ui.TabsBase` 上**本来就能做**，只是 `docs/ui/tabs.md` 没写（只提了 `s.Overflow(s.ScrollX)`）：
>   - **换行**：`s.Wrap(true)` 直接写在 `ui.Tabs` 上（`TabsBase` 写在 `tabs.List` 上）即可，每行保持页签高度，选中页签的下划线画在它所在行；在 `Column` 里（会把子元素拉伸到自身宽度）`tabs.Style(s.Wrap(true))` 就够，在 `Row` 里还要给宽度或 `s.Grow(1), s.MinWidth(0), s.NoShrink(false)`，否则不会换行；
>   - **每页配件**：`Element.Children` 追加在已有子元素之后，而每个页签本来就是水平居中的盒子且带显式无障碍 `Label`，所以 `tabs.Choice(i).Style(s.Gap(4)).Children(func() { … })` 能把圆点或计数放在标签旁边，不替换标签、不改无障碍名称；
>   - **高度与自定义下划线**：在 `tabs` 上设 `s.Height(34)`（配合各 `Choice(i)` 的 `s.Padding(0, 10)`）即可把整条页签栏定为 34 DIP，下划线落在 34 DIP 底边；`tabs.Choice(i).Draw(nil)` 清掉内置的 2 DIP 内缩下划线后，可用 `s.Checked(s.BorderWidth(0, 0, 2, 0), s.BorderColor(…))`（配 `s.Radius(0)`）或自定义 `Draw` 换成齐边下划线、胶囊等；要完全自定义外观则用 `ui.TabsBase(selected)`，它已经带 `RoleTabList`/`RoleTab`、`Checked`、点击与方向键/Home/End 导航，应用只负责样式与子元素；
>   - 导航优势保留：`sectionTab` 自绘版每个页签是独立 Tab 停靠点、没有页签间方向键导航；换成原生 `Tabs` 可拿回方向键导航。
> - **上游测试**：`ui/tabs_test.go` `TestTabsWrapBadgeAndUnderline`（10 个页签在 360 DIP 的 `Column` 里换两行、点击换行页签、`KeyRight` 跟随、换行页签的选中下划线像素与未选中不同；`Choice(1).Children` 追加圆点与计数、`s.Height(34)` 定栏高且不改无障碍名；`Choice(i).Draw(nil)` 清下划线；`Draw(nil)` + `Checked(BorderWidth(0,0,2,0))` 换齐边下划线）。
> - **项目侧后续处理**：**本轮不强制迁移**，记录为可选。
>   - 现用 `internal/app/ui_controls.go` 的 `sectionTab` 与 `view_request.go` 的 `requestSectionTabs`/`requestSectionRows`/`requestSectionTabWidth` 仍按自绘实现，功能等价、已有测试与基线保护；
>   - 若后续迁移：`sectionTab` → `ui.Tabs(...).Style(s.Wrap(true))` + `Choice(i).Children`（圆点/计数）+ `Choice(i).Draw(nil)` 与 `s.Checked(s.BorderWidth(0,0,2,0), s.BorderColor(Accent))`（齐边下划线），可删掉 `requestSectionRows`/`requestSectionTabWidth` 的自行测宽换行逻辑，并需重录受影响的页签栏基线。
> - **后续观察**：无。上游没有新增 API（`Tabs` 返回值仍是 `*ChoiceElement`，`s.Wrap(true)` 与 `Choice(i).Draw(nil)` 已是公开能力）。

---

# 原 issue 草案（保留原文）

## Issue 2：Tabs 做不了分区条（不能换行、不能带角标、下划线样式写死）

**Title**

`ui.Tabs: no wrapping, no per-tab badge/count, and the checked underline is hard-coded`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

The app's request page has ten section tabs (参数 / 请求体 / 请求头部 / 认证 / 响应字段 / 变量 / 脚本 / 断言 / 文档 / 设置), the response pane three (正文 / 响应头 / Cookie / 断言), MCP its own. They are drawn by a hand-written `sectionTab` (a `ui.ButtonBase` with `Role(RoleTab)` and a bottom border) instead of `ui.Tabs`, for three reasons:

1. **Height and padding**: `ui.Tabs`'s tab style is `Padding(8, 12)` (`ui/tabs.go:18`), pinning a tab at about 34.67 DIP. `Choice(i).Style(s.Height(...), s.Padding(...))` changes the tab's inner box, but the list row keeps its own size and the built-in underline is painted at the tab's box bottom, not the 34-DIP band the design asks for.
2. **The checked underline is fixed**: `Tabs` paints the chosen tab with `tab.Draw(...)` at `r.Y+r.H-2`, a 2 DIP accent bar inset 6 DIP each side (`ui/tabs.go:66-80`). An app that wants a flush underline, another thickness, or a pill/text-only selected state cannot restyle it. `TabsBase` allows a custom look but then the app owns the tab's geometry, children, hover/checked styling and roles.
3. **No wrapping, no per-tab accessories**: the row is one horizontal line (`tabList` at `ui/tabs.go:17`). In the narrow split layout (request pane 390–605 DIP wide) the ten tabs do not fit; the app measures each label and packs rows itself (`view_request.go:144` `requestSectionTabs`, `:179` `requestSectionRows`, `:212` `requestSectionTabWidth`). There is no way to put a small count (response sections' `3`/`12`) or a content dot inside a tab without replacing the tab's children and restyling it.

`ui.TabsBase` fixes the look but not the layout: `List` accepts `s.Wrap(true)` and wraps its tabs (verified: 10 tabs in a 260 DIP row wrap to 70 DIP high), and `Tab()` takes children, but then every tab's height, padding, underline border, dot and count are the app's; the built-in `Tabs` is bypassed. The app ends up implementing tab geometry, underline, dot, count and wrapping itself.

### Repro

```go
tab := ui.NewSignal(0)
ui.Tabs(tab, "参数", "请求体", "请求头部", "认证", "响应字段",
	"变量", "脚本", "断言", "文档", "设置").
	Style(s.Width(360))
```

### Actual

One horizontal line clipped at the pane's width (or tabs shrink); no wrapping, no per-tab count/dot, and the underline is always the built-in 2 DIP bar.

### Expected

On `ui.Tabs` / `TabsBase`:

- a wrapping row (e.g. `Tabs(...).Wrap(true)`, or `s.Wrap(true)` honoured by the tab layout), each line keeping the tab height and the underline on the chosen tab;
- per-tab accessory content (the tab already takes children through `TabsBase`; a `Tabs` overload or `Choice(i).Children(...)` for a dot/count without replacing the label would do);
- the chosen underline as a styleable part (`s.Checked(s.BorderWidth(0,0,2,0), s.BorderColor(...))` or a `TabUnderline` style), or clear documentation that `TabsBase` is the supported way to get a custom underline.

### Workaround

`sectionTab` (`internal/app/ui_controls.go:166`) is a `ButtonBase` with `Role(RoleTab)`, `s.When(selected, s.BorderWidth(0,0,2,0), s.BorderColor(Accent))`, a 5 DIP dot and a count `Text`; `requestSectionTabs` computes row breaks by measuring labels with `c.ShapeText` plus 10% headroom (`requestSectionTabWidth`). It works but loses `ui.Tabs`'s arrow-key navigation between tabs (each tab is a Tab stop instead).

### Relation to #4850 / #3424

- #4850 (component-level style overrides) would let an app restyle tab padding and checked state through the theme; it would not add wrapping or per-tab content.
- #3424 centred `TabsBase`/`SegmentedBase` choices across the row; it did not touch wrapping, the underline or accessories.
- `TabsBase`'s `Reorder`/`OnClose`/`CloseButton` are for the window's tab strip and orthogonal here.

### Suggested fix

Add wrapping and per-tab children to `Tabs`, make the checked underline stylable, or document `TabsBase` + `s.Wrap(true)` as the supported wrapping section bar. Add a test with ten tabs in a 360-DIP row wrapping to two lines and the chosen tab still underlined.
