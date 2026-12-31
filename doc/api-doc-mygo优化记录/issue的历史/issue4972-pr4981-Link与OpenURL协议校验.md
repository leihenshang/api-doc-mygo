# 已归档：`ui.Link` / `Context.OpenURL` 不校验协议（#4972）

> ## ✅ 已解决（v1.0.0-beta.20）
>
> - **解决版本**：`github.com/egoist/mygo v1.0.0-beta.20`（2026-12-31 发布，提交 `3d5e7e3`）
> - **上游 issue / PR**：#4972（本项目提交，正文即下方原文）/ PR #4981 `fix(ui,shell): validate external URL schemes in Link, OpenURL and OpenExternal`（2026-12-30 合并）
> - **归档日期**：2026-12-31
> - **解决方式**（与当初建议**不同**，注意）：没有把 `ui.Link`/`Context.OpenURL` 改成默认套 `SafeToOpen`，而是在 `ui.Link`、`Context.OpenURL`、`Context.OpenURLThen`、`Shell.OpenExternal` 统一用共享的 `surface.OpenableURL` 校验：
>   - 要求合法的 RFC 3986 scheme（至少两个 ASCII 字符 `[A-Za-z][A-Za-z0-9+.-]+:`）且主体非空白，因此拒绝无 scheme 的程序名（`"calc"`）、非路由器路径（`"/details"`）、UNC（`\\host\x.exe`）与 Windows 盘符路径（`C:\Windows\win.ini`）；
>   - 拒绝 ASCII 控制字符（`< 0x20`、`0x7f`）与脚本/内联协议（`javascript:`、`vbscript:`、`data:`）；
>   - **保留已注册的自定义 scheme**（`mailto:`、`tel:`、`vscode://`、`file://` 等）可用，与 SwiftUI/GTK/Electron/Flutter 等桌面框架一致，不再像草案建议那样一律降到 http/https/mailto。
>   - `ui.SafeToOpen` 另外收紧了空白主体（如 `"https:"`、`"mailto: "`），并把「不可信内容先查 `SafeToOpen`」写进了 `ui.Link`、`Context.OpenURL`、`Context.OpenURLThen`、`Shell.OpenExternal` 的 GoDoc 与 `docs/ui/{link,input}.md`。
> - **上游测试**：`internal/surface/url_test.go` `TestOpenableURL`、`ui/inputmore_test.go` `TestOpenURLValidation`、`shell_test.go` `TestOpenExternalValidation`、`ui/services_test.go` 新增 `TestSafeToOpen` 用例。
> - **项目侧后续处理**：无需改动。本项目不使用 `ui.Link`，`openExternal` 只用于硬编码的更新地址；`ui.SafeToOpen` 的用法不变。行为变化仅影响以后新增的链接入口。
> - **后续观察**：若将来用 `ui.Link` 展示用户内容里的链接，仍需自己先过 `ui.SafeToOpen`（上游把这一步留给了应用，协议校验只是兜底）。

---

# 原 issue 草案（保留原文）

## Issue 1：`ui.Link` 与 `Context.OpenURL` 不校验协议，任意 scheme 交给系统打开

**Title**

`ui.Link and Context.OpenURL open any scheme (calc, javascript:, file:) — SafeToOpen is not applied`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

`ui.SafeToOpen` (`ui/services.go:67`) exists specifically because "an http, https or mailto address. Other schemes and paths open files and run programs (on Windows, "calc" and \\host\x.exe run), and javascript: runs script in a browser. Markdown views and the rich text editor open only these" (`ui/services.go:61-66`).

But the two public entry points that open links do not apply it:

- `ui.Link(label, url)` (`ui/link.go:31`) calls `e.openURL(url)` for any non-empty `url` that is not a router path (`ui/link.go:44-49`). It is documented as "opens url in the browser", but `url` can be any string.
- `Context.OpenURL(url)` (`ui/hooks.go:408`) forwards straight to `windowHost.openURL` → `conn.OpenURL` → `Shell.OpenExternal` (`ui/link.go:58-68`), no check at all.

So `ui.Link("x", "calc")` runs a program on Windows, `javascript:` is handed to the default browser, and `file:` opens a local file. Markdown (`ui/markdown/view.go:1424`) and RichText (`ui/richtext/input.go:161`) are safe only because they call `ui.SafeToOpen` themselves; any app using `ui.Link` with a URL from user content (a note, a pasted document, an API response) gets the unsafe behaviour.

### Repro

```go
tt := ui.NewTester(func() {
	ui.Column().Children(func() {
		ui.Link("calc", "calc")
		ui.Link("js", "javascript:alert(1)")
		ui.Link("file", "file:///C:/Windows/win.ini")
	})
}, 300, 100)
tt.Frame()
tt.Click("calc"); tt.Click("js"); tt.Click("file")
fmt.Println(tt.OpenedURLs())
// [calc javascript:alert(1) file:///C:/Windows/win.ini]
```

### Actual

All three are passed to `Shell.OpenExternal`. On Windows `calc` launches Calculator; `file:` opens the file; `javascript:` is sent to the browser.

### Expected

`ui.Link` and `Context.OpenURL` should default to `ui.SafeToOpen(url)` (http/https/mailto), or at least `ui.Link` should, matching the documented intent of `SafeToOpen` ("Markdown views and the rich text editor open only these"). An app that really wants a custom scheme can pass an explicit opt-in (e.g. `ui.LinkOpenUnsafe(url)` or a `Context.OpenURL` flag).

### Workaround

Apps must call `ui.SafeToOpen(url)` themselves before `ui.Link` or `Context.OpenURL`, or use `OnClick` with their own check. The app in question does not use `ui.Link` at all; its `openExternal` is only called with a hard-coded update URL (`update.go:200`).

### Relation to existing items

- #4081 / #4128 added `OnLink` fallback for markdown anchors, not scheme validation.
- #4594 / #4593 fixed HTML anchors in markdown; unrelated.
- #2715 / #2714 fixed `file:` URL decoding in video/mobile, not link opening.
- #4156 hardened `netproxy` glob matching, not URL opening.

### Suggested fix

Apply `SafeToOpen` inside `Link` and `Context.OpenURL` (or inside `windowHost.openURL` as the last line of defence, with an explicit unsafe variant for apps that need it). Add a test like the repro asserting `OpenedURLs()` is empty for `calc`, `javascript:` and `file:`.
