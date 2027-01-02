# mygo 上游 issue 草案：Tester 点击滚动容器里的屏外元素（仍在跟踪）

> 面向 `github.com/egoist/mygo`。正文为英文，可直接复制到 GitHub 的 New issue。
> 基线版本：`github.com/egoist/mygo v1.0.0-beta.19`（Go 1.27.4，Windows 11，native UI）；同时核对了 `origin/main`（2026-12-31），当时三处均仍存在。
> 原稿有 3 节，其中 2 节（主色失焦、绘制菜单）已被 `v1.0.0-beta.20` 解决并移到 `issue的历史/`，本文件**只保留仍在跟踪的 1 节**（`tt.Click` 不滚动屏外元素）；文首去重核实的三段记录保留当时的原貌。
>
> **去重核实（2026-12-31）**：检索了 `repo:egoist/mygo` 的 issue 与 PR（关键词含 `Tester Click scroll`、`scroll into view`、`offscreen click`、`Menu ChooseMenuItem`、`drawn menu`、`WithAccent InactiveAccent`、`inactive accent`、`HoldModifiers` 等）并核对了仓库提交历史：
> - Issue 1 相关但不重复：#4138（AccessInfo.Bounds 被滚动裁成 0，已由 #4142 的 `UnclippedBounds` 解决）、#3112（屏外盒子尺寸不更新）、#4362（无障碍命中把滚动外行返回）。没有「`tt.Click` 不会先把滚动容器滚到目标」的报告。
> - Issue 2 相关但不重复：#1022 / #1633 / #2908（失焦变灰与 `WithAccent` 的引入）、#3205（drag copy 用错主题，已修）、#4700（失焦不画焦点环）。没有「`WithAccent` 换了主色却仍沿用默认灰色 `InactiveAccent`」的报告。
> - Issue 3 相关但不重复：#3127 / #3128（drawn menu 跟随 build 读取的信号）、#3798（`PopoverMenuOpen`）、#2937 / #2996（drawn menu 的 muted 文本）。没有「drawn menu 在 Tester 里只能靠 `AccessAll`+坐标点击，`tt.Menu`/`tt.ChooseMenuItem`/`tt.CloseMenu` 只认系统菜单」的报告。
>
> **beta.20 核查（2026-12-31）**：本篇三条已作为上游 issue 提交。对照 `v1.0.0-beta.20` 发布说明与模块缓存源码：
>
> | 原 Issue | 上游 issue | 结论 | 处理 |
> |---|---|---|---|
> | 2 主色失焦 `InactiveAccent` | #5053 | 已解决（PR #5060，2026-12-31） | 归档 → `issue的历史/issue5053-pr5060-主色失焦InactiveAccent.md` |
> | 3 绘制菜单的 Tester 接口 | #5054 | 已解决（PR #5063，2026-12-31） | 归档 → `issue的历史/issue5054-pr5063-Tester绘制菜单测试接口.md` |
> | **1 `tt.Click` 不滚动屏外元素** | #5052 | **未解决**：PR #5062 只改进报错文案，且明确不做自动滚动 | 保留在本篇，见文末「beta.20 观察」 |

---

## 仍在跟踪：`tt.Click` 不滚动到屏外元素，滚动容器里的按钮点不到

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

### beta.20 观察（2026-12-31）：只改了报错，**明确不做自动滚动**

- 上游 issue：#5052（与本篇 Issue 1 同题，本项目提交）；PR #5062 `fix(ui): report scrolled or clipped elements distinctly in Tester.Click`（2026-12-31 合并）。
- 维护者答复：`Tester.Click` / `Tester.RightClick` **有意不自动滚动**（与 Flutter `WidgetTester.tap` 一致，0.11 与 1.0 都有 `TestClickRejectsClippedOrCoveredElement/scrolled` 守着），目的是让测试发现屏外控件，而不是悄悄改动滚动状态。因此不提供 `tt.Reveal` / `tt.ClickIntoView`。
- 需要修改的部分已落地：
  - `ui/tester.go` 新增 `clickMiss` 位标记（`missEmpty`/`missScrolled`/`missClipped`/`missOutside`/`missScrollbar`/`missCovered`），`clickTarget`/`rightClickTarget` 记录每个候选被拒的原因；
  - 报错文案改为精确分类：`it is scrolled out of view (scroll it into view first)`、`it is clipped out of view`、`a scroll bar covers it`、`another element covers it or it ignores input`、`it has no size`、`it is outside the window`，多项用 `, or ` 连接；
  - `Tester.Click` / `RightClick` 的 GoDoc 与 `docs/ui/testing.md` 写明「命名点击不会自动滚动」并给出 scroll-then-click 写法（`tt.Scroll` 或 `Element.ScrollIntoView` + `tt.Frame()`）；
  - 上游测试 `TestClickErrorReportsSpecificCause` 覆盖本 Repro 与「窗口内滚动」「横向滚动」「横向裁剪套在竖向滚动里」「`Overflow(Clip)`」「`ClipInset`」「零尺寸」「窗口外」「滚动条遮挡」「元素遮挡」等情形。
- 本项目影响：`tt.Click` 的语法与行为不变，现有「先 `tt.Scroll`/`ScrollIntoView` 再 Click」的测试不需要改；错误文案变了，若有测试断言旧文案需同步（本项目现有测试按行为断言，未依赖旧文案）。仍希望上游提供 `tt.Reveal` 类便捷方法的诉求保留在本篇。
