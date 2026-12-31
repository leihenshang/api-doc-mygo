# mygo 性能与安全改进草案（仍在跟踪）

> 面向 `github.com/egoist/mygo`。仍在跟踪的 1 节（原 Issue 5），正文为英文，可直接复制到 GitHub 的 New issue。
> 基线版本：`github.com/egoist/mygo v1.0.0-beta.19`（Go 1.27.4，Windows 11 / Linux，native UI）。
> 原稿有 6 节，其中 5 节已在 `v1.0.0-beta.20` 修复并移到 `issue的历史/`（见下方 beta.20 核查表），本文件只保留未修的 Issue 5。
>
> **去重核实（2026-12-30）**：检索了 `repo:egoist/mygo` 的 issue 与 PR（关键词含 `SafeToOpen`、`OpenURL`、`FileImages`、`path traversal`、`DecodeBitmap`、`image bomb`、`DeepEqual`、`sameItem`、`LoadImage` 等）。当时 6 节均未找到相同报告；相关条目在各节「Relation」里列出。
>
> **beta.20 核查（2026-12-31）**：对照 `v1.0.0-beta.20` 发布说明与模块缓存源码（`go/pkg/mod/github.com/egoist/mygo@v1.0.0-beta.20`），6 节里 **5 节已在 beta.20 修复**，正文已移到 `issue的历史/`：
>
> | 原节 | 结论 | 依据（beta.20） | 归档文件 |
> |---|---|---|---|
> | Issue 1 `ui.Link`/`OpenURL` 协议校验 | 已修复 | `ui.Link`/`Context.OpenURL`/`OpenExternal` 统一走 `surface.OpenableURL`（#4981，issue #4972）；`ui/link.go:60` `e.openURL` 已加校验 | `issue的历史/issue4972-pr4981-Link与OpenURL协议校验.md` |
> | Issue 2 `FileImages` 越界 | 已修复 | 改用 `os.OpenRoot(dir)`（#4979，issue #4973）；`ui/markdown/image.go:396` | `issue的历史/issue4973-pr4979-FileImages路径越界.md` |
> | Issue 3 `DecodeBitmap` 像素上限 | 已修复 | `maxBitmapPixels = maxStreamPNGAllocation/4` + 各格式短头部检查（#4982，issue #4974）；`ui/bitmap.go:192-297` | `issue的历史/issue4974-pr4982-DecodeBitmap像素上限.md` |
> | Issue 4 `LoadImage` 并发/取消/缓存 | 已修复（**Breaking**） | 6 并发 + `ctx` + 128 MiB LRU + `ClearImages()`（#4983，issue #4975）；`ui/markdown/image.go:19-60,382` | `issue的历史/issue4975-pr4983-markdown图片并发取消与缓存.md` |
> | Issue 6 `netimage` SSRF | 已修复 | 默认客户端换 SSRF 防护实现（#4996，issue #4977）；`ui/netimage/client.go` | `issue的历史/issue4977-pr4996-netimage默认客户端SSRF.md` |
> | **Issue 5 `For`/`List`/`Table`/`Tree` 的 `reflect.DeepEqual` 回退** | **仍在跟踪** | beta.20 发布说明无对应条目；`ui/flow.go:546-567` 的 `sameItem` 仍是 `Equal` 方法 → `==` → `reflect.DeepEqual` 三段，仍没有 `EqualFunc` 选项 | 本篇 |
>
> 说明：本篇 6 条曾作为本项目提交的上游 issue 落地（#4972、#4973、#4974、#4975、#4977 与仍开放的其他条目一样，正文与 `doc/api-doc-mygo优化记录/` 里的草案一致）；本轮 5 条已在 beta.20 修复并归档，只剩 Issue 5 继续跟踪。

## 一、项目侧现状（按 beta.20 后的状态更新）

| # | 问题 | 类别 | beta.20 后应用侧状况 |
|---|---|---|---|
| 1 | `ui.Link` / `Context.OpenURL` 不校验协议 | 安全 | **已修复**（#4972）；本项目未用 `ui.Link`，`openExternal` 只开硬编码更新地址，无需改动 |
| 2 | `markdown.FileImages` 允许 `../` 和绝对路径读出目录 | 安全 | **已修复**（#4973）；本项目继续用自己的 `docAssetPath`（`doc_assets.go:47`），因为它还负责 `/doc-assets/<hash>` 映射 |
| 3 | `DecodeBitmap` / `DecodeBitmapScaled` 没有像素上限 | 安全 / 性能 | **已修复**（#4974）；`docImageLoader`（`doc_assets.go:110`）与 `icons.go` 的 `DecodeBitmapScaled` 自动受益，`maxDocAssetBytes` 仍保留 |
| 4 | `markdown` 的 `LoadImage` 无并发上限、无取消、缓存只增不减 | 性能 | **已修复**（#4975，Breaking）；`docImageLoader`/`mdEditor` 已改带 `ctx` 签名，并发/取消/淘汰由框架接管 |
| 5 | `For` / `List` / `Table` / `Tree` 对不可比较元素退回 `reflect.DeepEqual`，每帧按可见行比较 | 性能 | **仍在跟踪**：应用多处用 `ui.For` + 结构体切片，仍需各自实现 `Equal` 才能避开 |
| 6 | `ui/netimage` 默认用 `http.DefaultClient`，无 SSRF 与重定向校验 | 安全 | **已修复**（#4977）；本项目未使用 `netimage` |

---

## 仍在跟踪（原 Issue 5）：`For` / `List` / `Table` / `Tree` 对不可比较元素退回 `reflect.DeepEqual`，每帧按可见行比较

**Title**

`ui: non-comparable items fall back to reflect.DeepEqual on every update — a per-row EqualFunc or key-only compare would be faster`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

`sameItem` (`ui/flow.go:546-566`) decides how `ui.For`, `List`, `Table`, `Tree` and `GridView` tell whether an item under the same key changed. It uses the item's `Equal` method if it has one, then `==` if the type is comparable, and otherwise falls back to `reflect.DeepEqual` (`ui/flow.go:553-555`).

For a slice of structs holding slices (the common shape of app rows: `KV`, `historyItem`, `findViewRow`, `jsonListRow`, table rows with column slices), `Equal` is the only way out; otherwise every update runs `reflect.DeepEqual` over each visible row's struct, recursively walking slices and strings. In a 60-row view updated on each keystroke, that is 60 reflection walks per update, on the main thread, inside the frame.

The app in this repo had to write `findViewRow.Equal` (`find_view.go:32`) specifically to avoid the `reflect.DeepEqual` fallback on `ui.Span` slices, and `overviewRecentItem.Equal` (`view_overview.go:453`) for the recent list. Other lists (`ui.For` over `[]KV` in the request tables, etc.) rely on the fallback.

### Repro

```go
type row struct{ id int; cells []string }
rows := make([]row, 1000)
tt := ui.NewTester(func() {
	ui.For(rows, func(r row) int { return r.id }, func(r row) {
		ui.Text(strings.Join(r.cells, ","))
	})
}, 600, 400)
tt.Frame()
// every change to rows runs reflect.DeepEqual per visible row
```

### Actual

No hook to supply a cheap comparison besides defining an `Equal` method on the element type; `reflect.DeepEqual` is used silently.

### Expected

- an `EqualFunc` option on `For` / `List` / `Table` / `Tree` (e.g. `ui.For(rows, key, row).Equal(func(a, b row) bool { return a.id == b.id })`), or a documented `Equal` interface (already exists) plus a `ui.ForEqual` / option; and
- when items are pointers or have a key, an option to compare only by key (no value compare) for lists whose rows are rebuilt from a revision signal anyway.

### Workaround

Define `Equal` on the item type (works today, but easy to forget and impossible for third-party types). The app does this in two places.

### Relation to existing items

- #4418 / #4419 added the `Equal` method support for `For`/collections.
- #2806 / #2854 kept rows for items `==` can't compare.
- No item proposes an `EqualFunc` option or key-only comparison.

### Suggested fix

Add an `EqualFunc`/`Equal` option to `For`, `List`, `Table`, `Tree`; document the `reflect.DeepEqual` fallback cost in `docs/ui/views.md` (currently one line at `:326`) and suggest `Equal` on row types.

### beta.20 观察（2026-12-31）

- 发布说明无对应条目；`ui/flow.go:540-566` 的 `sameItem` 与 beta.19 相同（`itemEqualer[T]` → `t.Comparable()` → `reflect.DeepEqual`），`ui/flow.go:640` 的文档也只说「`Equal` method tells」。
- 其他集合类控件 beta.20 有布局/滚动的修复（#5030/#5029、#5017/#5015、#4988 等），与本条无关。
- 本项目继续用「给行类型补 `Equal`」的写法；新列表若要避开反射，仍需自行实现 `Equal`。
