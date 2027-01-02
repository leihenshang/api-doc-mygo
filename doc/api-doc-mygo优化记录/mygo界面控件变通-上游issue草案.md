# 项目里的变通实现与 mygo 上游 issue 草案（仍在跟踪）

> 面向 `github.com/egoist/mygo`。每个 Issue 一节，正文为英文，可直接复制到 GitHub 的 New issue。
> 基线版本：`github.com/egoist/mygo v1.0.0-beta.19`（Go 1.27.4，Windows 11 / Linux，native UI）。
>
> **去重核实（2026-12-30）**：检索了 `repo:egoist/mygo` 的 issue 与 PR（关键词含 `control height`、`TextInput height`、`Tabs wrap/underline/badge`、`FindBar regex/case/scope`、`command.Palette group`、`Toast persistent/selectable/multiple actions`、`horizontal wheel` 等）。以下 6 节均未找到相同请求；相关的已有条目在各节「Relation」里列出并说明为何不覆盖。
>
> **beta.20 核查（2026-12-31）**：本篇 6 条已作为上游 issue 提交。对照 `v1.0.0-beta.20` 发布说明与模块缓存源码：
>
> | 原 Issue | 上游 issue | 结论 | 处理 |
> |---|---|---|---|
> | 1 内置控件没有统一高度 | #4962 | **布局问题已修**（PR #4970）；`Theme.ControlHeight` token 上游留作 post-1.0，issue 仍开放 | 归档 → `issue的历史/issue4962-pr4970-控件统一高度.md` |
> | 2 `Tabs` 分区条（换行/角标/下划线） | #4963 | 已解决（PR #4968：能力本已可用，本轮补文档与回归测试，issue 关闭） | 归档 → `issue的历史/issue4963-pr4968-Tabs换行配件与下划线.md` |
> | **3 Toast 常驻错误卡片** | 未提交/未修 | beta.20 无对应条目 | 保留在本篇 |
> | **4 FindBar/TextHighlight 查找选项** | 未提交/未修 | beta.20 无对应条目 | 保留在本篇 |
> | **5 命令面板分组与每组限额** | 未提交/未修 | beta.20 无对应条目（`ui/command` 无变化） | 保留在本篇 |
> | **6 横向 ScrollView 不吃竖向滚轮** | 未提交/未修 | beta.20 无对应条目 | 保留在本篇 |
>
> 提交顺序（更新）：3（Toast 错误卡片）→ 4（FindBar 查找选项）→ 5（命令面板分组）→ 6（横向滚轮，特性请求，低优先）。

## 一、项目里在变通的地方

| # | 应用里的变通位置 | 本可以用的原生能力 | 缺什么 / beta.20 后状态 |
|---|---|---|---|
| 1 | `ui_metrics.go` 的 `appControlHeight`/`appControlFrame`/`appControlPadY`，`ui_controls.go` 的 `singleLineInputSignal`、`controlButton`、`compactSegmentedSignal` | `ui.Button` / `ui.TextInput` / `ui.Select` / `ui.Segmented` / `ui.Tabs` | **beta.20 已收敛**（#4962/#4970）：单行输入改 `Height(appControlHeight)`（5 处），`appControlPadY` 只剩请求 URL 行的自绘 editor；仍缺 `Theme.ControlHeight` token（post-1.0）。见 `issue的历史/issue4962-pr4970-控件统一高度.md` |
| 2 | `ui_controls.go` 的 `sectionTab`，`view_request.go` 的 `requestSectionTabs`/`requestSectionRows`/`requestSectionTabWidth` | `ui.Tabs` / `ui.TabsBase` + `ui.TabPanels` | **beta.20 已解决**（#4963/#4968）：`s.Wrap(true)` 换行、`Choice(i).Children` 挂角标/圆点、`Choice(i).Draw(nil)` + `s.Checked(BorderWidth(0,0,2,0))` 换齐边下划线，均可直接在 `ui.Tabs` 上做；见 `issue的历史/issue4963-pr4968-Tabs换行配件与下划线.md` |
| 3 | `view_error_toast.go` 的 `errToastStack` 与手写卡片 | `ui.Toast` / `c.AddToast` + `ui.ToastViewportBase` | 操作按钮必关、只有一个操作位、描述不可选 |
| 4 | `find_ui.go` 的 `findBar` + `find.go` 的 `findMatches` | `ui.FindBar` + `ui.TextHighlight` | 只有字面匹配，正则/大小写/搜索范围要自己写 |
| 5 | `dialogs_palette.go` 的分组与限额，`app_palette.go` 的过滤 | `ui/command.Palette` | 没有分组标题与每组限额 |
| 6 | `app_tabs_bar.go` 用 `OnScroll` 把竖向滚轮改成横向滚动 | `ui.ScrollView` 横向 `Overflow(ScrollX)` | 横向容器不认普通竖向滚轮 |

## 二、能直接用原生 API 改的（不提交 issue）

这几处属于应用内写法过时，mygo 已经提供原生能力，记在这里供后续内部迁移：

| 现状 | 可以换成 | 说明 |
|---|---|---|
| `dialogs_settings.go:252` 的 `settingsGrid`（注释写「mygo has no CSS grid」，用两个 `Grow(1)` 的 Column 拼两列） | `s.Columns(s.Repeat(2, s.Fr(1)))` | beta.19 的 `style.Columns` 已支持；实测两列排布正常 |
| `view_tree.go:86` 的 `treeSearch`（`TextInput` + 自画的 `Show` 清空按钮） | `ui.SearchField(a.filterSignal())` | 原生放大镜、清空按钮和 Escape 清空；标签与占位文字仍可用 `Label`/`Placeholder` 覆盖 |
| `dialogs_palette.go` 的整个命令面板（`TextInput` + `OnTextKey` + `ScrollView` + `ButtonBase` 行） | `ui/command.Palette` + `command.State` | 但缺分组标题与每组限额，见 Issue 5；分组需求满足前可先用原生版本或保留现状 |
| `dialogs_history_diff.go:55` 的 `historyDiffDialog`（`diff.go` 手写 LCS + `ui.Spans`） | `editor.DiffView`（`editor.DiffState{Old, New}`） | 冲突页 `view_conflict.go:138` 已在用；历史对比可直接迁到原生 diff |
| `app_topbar.go:355` 的 `kbdChip`（自己画快捷键小方块） | `ui.ShortcutText(mods, key)` | beta.19 已有 `ui.ShortcutText`，与菜单/命令面板显示一致 |
| `view_tree_tags.go:52`、`view_response_ui.go:112`、`view_overview.go:135`、`lifecycle.go:37`、`view_mcp.go:272,320` 的多种自绘胶囊（`statusPill`/`overviewTag`/`lifecycleBadge`/`mcpPill`/`mcpBadge`） | `ui.Badge(text).Style(s.TextColor(...), s.Background(...))` | 应用已多处使用 `ui.Badge`（如 `view_mock.go`、`view_share.go`）；可逐步统一，但各自尺寸/圆角是设计稿定值，迁移时需重录基线 |
| `ui_controls.go:115`、`119` 的 `dialogCloseButton`/`dialogCloseButtonSized` 与 `view_error_toast.go` 的 `errToastIconButton` | 目前无原生图标按钮控件 | 三个函数只是 `ButtonBase` + `Icon` 的封装，不算绕行；若上游提供 `ui.IconButton` 再迁 |
| `sectionTab` + `requestSectionTabs`/`requestSectionRows`/`requestSectionTabWidth`（原 Issue 2） | `ui.Tabs(...).Style(s.Wrap(true))` + `Choice(i).Children` + `Choice(i).Draw(nil)` | **beta.20 可迁**（#4963/#4968）：换行、角标、下划线覆盖都是公开能力，且能拿回页签间方向键导航；本轮未迁，见下 |

> 说明：上表只列已核实能替换或明确「暂无原生」的；未列入的 `Split`、`Table`、`List`、`TreeBase`、`Tree`、`Dialog`、`Popover` 等均已在用原生能力。

### 内部迁移结果（2026-12-30）

- **已改用原生能力**：
  - `settingsGrid` 改为 CSS 网格 `s.Columns(s.Repeat(2, s.Fr(1)))`，调用方拆成按行传入的单元格。
  - 集合树搜索框改用 `ui.SearchField`（原生放大镜、清空按钮与 Escape 清空，`Label`/`Placeholder` 保持原中文提示）。
  - 顶栏快捷键提示改用 `ui.ShortcutText(primaryMod(), ui.KeyK)`，移除自绘 `kbdChip`。
  - 历史响应对比改用 `editor.DiffView`（统一差异视图、经典 +/- 指示、全部行展开、外层滚动区自适应高度），统计改用 `DiffState.Stats()`；删除只给该弹窗用的 `diffRows`/`diffStats`，`diff.go` 保留给同步对比与基线使用。
  - 自绘文本胶囊改用 `ui.Badge`：`statusPill`、`overviewTag`、`lifecycleBadge`、`mcpPill`、`syncBadgeChip`，按原设计尺寸/圆角/配色覆盖样式。
- **暂保留自绘**：
  - 命令面板：原生 `ui/command.Palette` 仍没有分组标题与每组限额（Issue 5），迁移会丢掉现有的命令/请求/文档分组与配额，待上游支持后再迁。
  - `mcpBadge`：胶囊内是「状态圆点 + 文案」两段，单文本 `ui.Badge` 无法保留圆点，暂保留。
  - `dialogCloseButton`/`dialogCloseButtonSized`/`errToastIconButton`：上游暂无原生图标按钮控件。
- **测试与基线**：`internal/app` 全量测试（除既有缺夹具的 `TestSyncE2EDualDeviceScaffold`）通过；`internal/i18n`、`store`、`send`、`model` 通过；`static`、`go vet`、`go tool mygo vet .` 通过；新增历史对比原生 DiffView 测试；重建并人工查看受影响的 92 张黄金截图基线。

### 内部迁移结果（2026-12-31，beta.20 升级）

- **已收掉的变通（上游本轮修好）**：
  - 窗口边框覆盖层去掉 `.IgnoreInput(true)`（#4957/#4959），1px 边框与满窗铺法不变，滚轮改由上游穿过。
  - Tester 菜单辅助收薄：`tester_compat_test.go` 的 `menuOpen`/`menuLabels`/`chooseMenuItem`/`closeMenu` 改为直接委托 `tt.Menu()`/`tt.ChooseMenuItem()`/`tt.CloseMenu()`（#5054/#5063，绘制菜单也认）；`menuRows` 只留给读菜单几何（图标列墨迹、禁用行）的少数测试。
  - 控件高度口径收敛（#4962/#4970）：beta.20 的 `inputStyle` 去掉了 `MinHeight(28)`，旧的对称 padding 写法实测从 28.00 掉到 26.16 DIP（同行 `Button`/`Select` 28.00，差 1.84）。5 处单行输入改为 `Height(appControlHeight) + Padding(0, appControlPadX)`：`ui_controls.go` `singleLineInputSignal`、`form_cells.go` `formCells.input`、`dialogs_env.go` `envCellField`、`view_sync.go` `syncProjectManualRow`、`ui_stepper.go` `numberStepperSignalAt` 的 `Input()`；实测 28.00、墨迹中心偏 0.5 DIP。`appControlFrame = 30.8` 不动，`appControlPadY`/`appTextLineHeight` **只保留给请求 URL 行的自绘 `ui/editor` Box**（editor 不是 TextInput，写 Height 会偏 -5.6 DIP）。`ui_metrics.go`/`ui_controls.go`/`ui_controls_test.go`/`view_request.go` 注释同步。黄金截图收敛前默认门禁 14 张失败 → 收敛后 92 张全过，**未重录任何基线**（108 张基线有 ≤1.81% 容差内字形步进漂移）。
- **仍待收敛**：
  - `sectionTab` + `requestSectionTabs` 系列：`ui.Tabs` 现在具备换行、角标与下划线覆盖（#4963/#4968），可整体迁移并拿回方向键导航；本轮未改。

## 三、需要上游改的 4 个 issue 草案（仍在跟踪）

> 原有 6 条中，Issue 1（控件统一高度）与 Issue 2（`Tabs` 分区条）已被 `v1.0.0-beta.20` 解决，正文移到 `issue的历史/`：
> - `issue的历史/issue4962-pr4970-控件统一高度.md`
> - `issue的历史/issue4963-pr4968-Tabs换行配件与下划线.md`
>
> 下面保留仍未被上游处理的 4 条，编号沿用原稿（3/4/5/6），避免与已归档条目混淆。

---

## Issue 3：Toast 不能当常驻错误卡片（操作按钮必关、只有一个操作位、描述不可选）

**Title**

`ui.Toast: no persistent actionable error — an action dismisses the toast, there is one action slot, and the description is not selectable`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

The app shows system-level failures (open/export/save/sync errors) as a stack of cards in the lower-left corner, built by hand in `view_error_toast.go`. Each card has:

- a danger bar, a bold "操作失败" title, and the full error text **selectable** (drag / double-click / Cmd+C) with a tooltip;
- a **copy** button putting the error on the clipboard;
- a **close** button; dismissing one leaves the others;
- no timeout: the error stays until the user closes it (up to three at once).

`ui.Toast` cannot express that:

- `c.AddToast(ui.Toast{...})` with `Timeout: -1` stays until closed, but **any action button closes the toast**: `ActionButton()` runs `ts.close(en)` before `OnAction` (`ui/toast.go:224-235`). A "Copy" action therefore dismisses the error it just copied. Verified: clicking the action closes the toast.
- There is only one `Action` field (`Toast.Action` / `OnAction`, `ui/toast.go:25-28`), so Copy and Close need `ToastViewportBase` and the app draws the whole card itself; `CloseButton()` exists only in `ToastParts`.
- `Description` is rendered as a plain `Text` (`ui/toast.go:278-281`), not selectable. Long sync/export errors need drag-select and copy, which is why the app's card uses `.Selectable()` and a tooltip.
- The theme's default toast row is a single inverse-colored pill (`ui/toast.go:269-300`, `MaxWidth(480)`), not a multi-line error card.

So the app keeps a parallel toast implementation (own slice, mutex, revision signal, overlay, card, buttons) duplicating the toast layer's timers, hover pause, Escape and stack of three.

### Repro

```go
c := ui.Current()
c.AddToast(ui.Toast{
	ID: "export-1", Title: "操作失败", Description: longError,
	Type: "error", Timeout: -1,
	Action: "复制", OnAction: func() { c.Clipboard().SetText(longError) },
})
```

Click 复制: the toast closes and the error is gone while the user still wants it on screen.

### Expected

- An action that does **not** close the toast (`Toast.KeepOnAction bool`, or `Actions []ToastAction` with a `Close bool`), so Copy and Close coexist; or multiple actions.
- `Description` selectable (at least when `Type == "error"`, or a `Selectable bool`), and a close button in the theme's default row when `Timeout < 0`.
- If the toast stays a single-line pill, document `ToastViewportBase` as the way to build a persistent multi-action error card.

### Workaround

`view_error_toast.go` keeps its own `errToast` slice (`app_state.go:512-562`, limit 3), renders with `ui.Overlay` and `ui.ButtonBase` copy/close icons, and does not use `ui.Toast` at all. It works but duplicates the toast layer's timer/hover/Escape/stack logic and keeps its own `DynamicOn` revision signal.

### Suggested fix

Add `KeepOnAction bool` (or `Actions []ToastAction`) to `ui.Toast`, make `Description` selectable when `Type == "error"` (or a `Selectable` field), and expose `CloseButton()` in the theme's default row when `Timeout < 0`. Add a test: a `Timeout: -1` error toast with a copy action stays after the click and closes on the close button.

### Relation to existing toast items

- #2295 fixed `ToastAction` when `OnAction` adds a toast with the same ID.
- #3249 / #3101 added `ToastViewport` for placement.
- #54 added `ToastAction` and hover pause.
None covers a persistent error card with a non-dismissing action and selectable description.

### beta.20 观察（2026-12-31）

发布说明未提及 `ui.Toast`（本轮 UI 修复集中在布局/列表/滚动、输入与焦点、渲染与主题、测试接口），无对应条目，保留。

---

## Issue 4：FindBar / TextHighlight 只有字面匹配，正则、大小写与搜索范围都得自己写

**Title**

`ui.FindBar and ui.TextHighlight: no regex, case-sensitive or scope options — apps reimplement find`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

`ui.FindBar(open, query, matches, current)` (`ui/findbar.go:93`) and `ui.TextHighlight{Terms, Current}` (`ui/texthighlight.go:28`) are literal and case-insensitive only:

- `TextHighlight.Terms` is documented as "what the texts are searched for, case-insensitively" (`ui/texthighlight.go:29-33`). `"foo|bar"` matches nothing; `"FOO"` matches `foo` (verified: count 0 for `foo|bar`, count 2 for both `foo` and `FOO`).
- `FindBar` takes a `matches func() int` callback, so the app can count itself, but the bar has no options UI and no options type; an app must build its own field, count, previous/next, close and checkboxes.
- The app's response find needs: case-sensitive toggle, regular expression, and a scope picker (正文 / 响应头 / 全部). It also marks matches in a virtualized line list (`ui.List`) while the body may be 400 KB; `ui.TextHighlight` works on the texts an element shows, not the app's own virtualized find view.

So `internal/app/find_ui.go` (`findBar`) and `find.go` (`findMatches` / `findMatchesLower`) implement their own bar, regex (`(?i)` prefix when not case-sensitive), literal search, match cache and a custom `findVirtualView` on `ui.List`. The editor's own find already has `CaseSensitive`, `WholeWord`, `Regexp` (`ui/editor/find.go:134`), so the capability exists in the framework, just not in the generic `FindBar`/`TextHighlight`.

### Repro

```go
query := ui.NewSignal("foo|bar")
h := &ui.TextHighlight{Terms: func() []string { return []string{query.Get()} }}
tt := ui.NewTester(func() {
	ui.Column().HighlightText(h).Children(func() { ui.Text("foo bar") })
}, 300, 100)
tt.Frame(); tt.Frame()
fmt.Println(h.Count()) // 0: the regex is taken literally
```

### Actual

0 matches; the app cannot enable regex or case-sensitive matching through `FindBar`/`TextHighlight`.

### Expected

On `FindBar`/`TextHighlight` (one of):

- an options struct (e.g. `FindOptions{CaseSensitive, Regex, WholeWord}` or a `FindBarOptions` with checkboxes the bar shows), matching what `ui/editor` already has;
- a way to drive highlighting over a virtualized list or an app-supplied match set (a highlight hook or passing match ranges), or clear documentation that `TextHighlight` is for non-virtualized texts only and the editor's find options are the reference.

### Workaround

`find_ui.go` draws the strip with `ui.Row`/`ui.TextInput`/`ui.SelectNamed`/`ui.Checkbox`; `find.go` compiles `regexp` and does literal `strings.Index` with a cached lowercase copy; `find_view.go` renders a `ui.List` of lines and paints match ranges with `ui.Spans`. It works and is tested (`TestFindMatches`, `TestInFindBarOpensAndNavigates`), but duplicates the bar's layout, keyboard handling (Enter / Shift+Enter / Escape) and count text.

### Relation to #3565 / #4872

- #3565 added `TextHighlight` (non-invasive marking) and #4872 made `FindBar` return `*FindBarElement` with `Focus`; neither added search options.
- `ui/editor`'s find has `CaseSensitive`, `WholeWord`, `Regexp` (`ui/editor/find.go:134`), so the options model is established.

### Suggested fix

Add an options type to `FindBar`/`TextHighlight` (case-sensitive, regex, whole word) and render the toggles in the bar; or expose the editor's find-options UI as a reusable part. Add a test that `TextHighlight` with `Regex` marks `foo|bar` in `"foo bar"` and `CaseSensitive` makes `FOO` miss `foo`.

### beta.20 观察（2026-12-31）

发布说明未提及 `FindBar`/`TextHighlight` 的查找选项（本轮 `ui/editor` 的查找相关只有编辑器的补全、注释、破折号等修复），无对应条目，保留。

---

## Issue 5：命令面板没有分组标题与每组限额

**Title**

`ui/command.Palette: no sections or per-group limits — commands and resources cannot be grouped`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

`ui/command.Palette` (`ui/command/command.go:67`) renders one flat, score-sorted `ui.List` of `Item{ID, Title, Detail, Keywords, Shortcut, Disabled}` (`:25-29`). There is no section/group field and no way to cap how many items a kind may take.

The app's command palette mixes two kinds in one list:

- **commands** (新建请求 / 打开集合 / 设置 …), capped at 6;
- **resources** (requests and docs of every open collection, `打开：…` / `打开文档：…`), filling the rest to a total of 12, with an overflow hint (`共 N 条，显示前 12 条`).

They are drawn with group headers (命令 / 请求 / 文档) in `dialogs_palette.go` and filtered in `app_palette.go:56` (`paletteCommands`), because `command.Palette` would put a matching request above a command (both score by subsequence) and has no headers or quotas. `Detail` and `Shortcut` are already supported by `command.Item`; the gap is grouping and limits.

### Repro

```go
pal := command.NewState()
command.Palette(pal, items, func(id string) {})
```

### Actual

All matches in one list sorted by fuzzy score; a request named like the query can outrank "新建请求"; no section headers; no way to keep at most N commands and N resources.

### Expected

- a `Group` / `Section` field on `command.Item` (or a section builder) with an optional per-group max and header title, rendered as a header row in the list; or
- a `command.Palette` option to render grouped results and cap each group.

Ranking within a group can stay fuzzy; the app needs the group order and per-group cap.

### Workaround

`dialogs_palette.go` builds its own dialog (`appModalAt`), `TextInput` with `OnTextKey` for Up/Down/Enter, a `ScrollView` with header `Text`s and `ButtonBase` rows, and a footer with the overflow hint. It loses `command.Palette`'s virtual list, fuzzy ranking, keyboard focus/active-descendant handling and dialog accessibility, and manages the selected index and list rebuild itself.

### Suggested fix

Add an optional `Group string` (and `GroupMax int`) to `command.Item`, sort by group order then score, and render a header row per group; add a test with two groups where a low-scoring command still appears in its group's cap.

### beta.20 观察（2026-12-31）

发布说明无 `ui/command` 相关条目，保留。

---

## Issue 6：横向 ScrollView 不响应普通竖向滚轮

**Title**

`ui.ScrollView: a vertical wheel does not scroll a horizontal-only container`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

A container with `s.Overflow(s.ScrollX)` and `s.Direction(s.Horizontal)` ignores a plain mouse wheel: `engine.scroll` (`ui/input.go:1806`) only scrolls an axis the wheel's delta has (`can` at the end of `scroll`), so a `dy` of 120 on a `ScrollX`-only view finds `sy == false` and does nothing. Shift+wheel and touchpad horizontal deltas work; a regular wheel does not.

The app's tab strip works around it by mapping `DY` to `tabScroll.ScrollTo` in `OnScroll` (`app_tabs_bar.go:33`):

```go
OnScroll(func(ev ui.ScrollEvent) bool {
	if ev.Mods&ui.Shift != 0 || ev.DX != 0 || ev.DY == 0 {
		return false
	}
	a.tabScroll.ScrollTo(a.tabScroll.X()+ev.DY, a.tabScroll.Y())
	return true
})
```

It works but is app code for a common browser behaviour (vertical wheel scrolls a horizontal strip), and every horizontal strip in an app has to repeat it.

### Repro

```go
tt := ui.NewTester(func() {
	ui.ScrollView().Style(s.Width(300), s.Height(80), s.Direction(s.Horizontal), s.Overflow(s.ScrollX)).Children(func() {
		ui.Box().Style(s.Width(1000), s.Height(40), s.NoShrink(true))
	})
}, 300, 100)
tt.Frame()
tt.Wheel(ui.Point{X: 100, Y: 40}, 0, 120, false, 0)
tt.Frame()
// content stays at X=0
```

### Actual

Content stays at `X = 0`; Shift+wheel scrolls it.

### Expected

Either:

- a plain vertical wheel scrolls a horizontal-only scroll container sideways (as browsers do on a horizontal overflow strip); or
- a documented option/helper (e.g. `s.WheelVerticalScrollsX(true)`) so apps do not each write the `OnScroll` mapping.

### Relation to existing items

- #2382 / #3077 fixed Shift+wheel and Linux GDK deltas for horizontal scrolling.
- No issue asks for a plain vertical wheel to scroll a horizontal-only container; the app's tab strip mapping is app-side today.

### Suggested fix

In `engine.scroll`, when a container scrolls only sideways (`sx && !sy`) and `dx == 0`, map `dy` onto `dx` (or add an explicit opt-in style attribute so views with both axes are unaffected). Add a test like the repro.

### beta.20 观察（2026-12-31）

- 相关但**不覆盖**本条：`#4959/#4957` 只让滚动穿过**不滚动的纯装饰**，`#4838` 让虚拟列表在文本选择时两轴滚动，`#5017/#5015` 修 `scrollTracks.sync` 的 `ScrollState` 绑定，都不是「竖向滚轮驱动横向容器」。
- 无对应条目，保留；`app_tabs_bar.go` 的 `OnScroll` 映射继续保留。
