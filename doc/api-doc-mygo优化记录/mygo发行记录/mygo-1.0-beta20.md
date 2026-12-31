# mygo 1.0.0-beta.20 发行记录

> 上游仓库：`github.com/egoist/mygo`
> 标签：`v1.0.0-beta.20`；提交：`3d5e7e3`（GitHub Actions 发布，egoist 签名校验通过）
> 发布日期：2026-12-31（GitHub 页面显示 `31 Dec 15:49`）
> 上一版本：`v1.0.0-beta.19`
> 文件来源：[releases/tag/v1.0.0-beta.20](https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.20)；完整对比：`v1.0.0-beta.19...v1.0.0-beta.20`
> 抄录说明：2026-12-31 按官方发布说明抄录，**正文保留英文原文**（含 PR/issue 号），仅补中文小标题；`Contributors` 一节压缩为中文摘要（名单全文见原文页）；文末「与本项目有关」速查表是本项目补充的，不在原文里。未改写任何事实。

---

## Breaking

- **`LoadImage` and `FileImages` signatures (`ui/markdown`):** `Options.LoadImage` and the loader returned by `markdown.FileImages` changed from `func(string) (ui.ImageSource, error)` to `func(context.Context, string) (ui.ImageSource, error)` (#4983, #4975). The context is canceled when no mounted view still waits for the URL, when the document changes, or when `SetImage` replaces the URL; concurrent loads are capped to 6 workers per `Options`, loaded images stay in a 128 MiB LRU cache, and `Options.ClearImages()` clears cached entries.

## Features

### Linux (`internal/linux`)

- **GTK 4.6+ support:** support GTK 4.6 and later, enabling Ubuntu 22.04 LTS and Debian 12 (#4853, #4894)

### Terminal, Native UI, Markdown & Syntax (`plugins/terminal`, `ui`, `ui/markdown`, `ui/syntax`)

- **Terminal runtime keybinds & text input (`plugins/terminal`):** add `(*Terminal).SetKeybinds`, `Options.OnText`, and `(*Terminal).SyncInput` alongside a Linux IME focus fix (#4844)
- **Drawn menu testing API (`ui`):** let `Tester.Menu`, `ChooseMenuItem`, and `CloseMenu` drive drawn menus such as `PopoverMenuButton` in addition to system menus (#5063, #5054)
- **Markdown image cache control (`ui/markdown`):** add `(*Options).ClearImages` alongside bounded worker concurrency and 128 MiB LRU cache eviction (#4983, #4975)
- **Doubled string delimiters (`ui/syntax`):** add `StringRule.DoubleClose` for languages whose strings escape closing quotes by doubling them, such as C# verbatim strings (#5056, #5055)

## Fixes

### Security & Hardening (`ui`, `ui/markdown`, `ui/netimage`)

- Validate external URL schemes in `ui.Link`, `Context.OpenURL`, and `OpenExternal` (#4981, #4972)
- Confine `markdown.FileImages` reads to the target directory via `os.OpenRoot` (#4979, #4973)
- Cap `DecodeBitmap` and `DecodeBitmapScaled` dimensions and reject short headers (#4982, #4974)
- Guard the default `ui/netimage` HTTP client against SSRF and unsafe redirects (#4996, #4977), while keeping the default transport dialer unset in browsers so `Fetch` still works (#5024, #5023)

### Native UI, Raster, Shaders & SVG (`ui`, `internal/raster`, `internal/shaderir`, `internal/svg`)

- **Layout, lists & scrolling:** apply height bounds to `AspectRatio`'s and `Image`'s width (#3408); refresh cached node, style, and ext slices in fast layout paths (#5037); lay out a box again after a list's rows move nodes (#5030, #5029); keep `ScrollState`s bound by list rows during `scrollTracks.sync` (#5017, #5015); honor the current `RowHeight` for rows created while shown (#4988); scroll virtual lists on both axes during text selection (#4838); align inline control heights and center `TextInput` text at compact heights (#4970); let scroll pass through non-scrollable decorations in overlays (#4959, #4957)
- **Input, focus, menus & tooltips:** engage IME for the first character after moving focus by key (#4955, #4954); open keyboard menus for focused rows (#4960); return focus to the `SelectBase` trigger when closing options (#4990); show pending hover tooltips immediately on keyboard focus (#4989); click elements that shrink as they are pressed by a press at their edge (#5051); highlight no menu item when a menu is opened by a finger tap (#4938); place text handles and the edit menu where a posed page renders the text (#5042)
- **Rendering, themes, images & testing:** keep `InactiveAccent` contrast and intent across `Theme.WithAccent` (#5060, #5053); keep the layer of a page sliding away with a moving shape on it (#5088); decode lossy WebP images in their proper colors (#4934); preserve shadow pixels outside rounded casters in `internal/raster` (#4987); emit hardware `textureLod` linear sampling for `image*Sample` in `shaderir/glsl` (#4998); report untracked signal reads where the app made them rather than inside `ui/markdown` (#4845); report scrolled or clipped elements distinctly in `Tester.Click` (#5062)
- **SVG (`internal/svg`):** let `!important` declarations win the CSS cascade (#5080, #5079) and start in the gap when `stroke-dashoffset` ends a dash (#5076, #5075)

### Code Editor, Syntax, Markdown & Rich Text (`ui/editor`, `ui/syntax`, `ui/markdown`, `ui/richtext`)

- **Code editor (`ui/editor`):** update the completion list on backspace (#4843); pair Markdown fenced code blocks distinctly from inline backticks (#5090); keep the caret between an auto-closed pair on redo (#5071, #5070); stop subword left movement before the last capital of an acronym (#5084, #5083); don't continue a line comment marker inside a block comment or string (#5067, #5066); advance `Buffer.Version` when line endings change (#5065, #5064); preserve diff split drag deltas and avoid duplicate layout (#4947); leave the caret unchanged until a case change is applied (#4828, #4827); skip brackets in Lua and Zig strings outside the viewport (#4830, #4829); keep the final newline when sorting, reversing, or deduplicating all lines (#4822); keep the letter after an apostrophe lower case in Title Case (#4823); join blank lines without a stray space (#4824)
- **Syntax highlighting (`ui/syntax`):** keep `""` inside C# verbatim strings (#5056, #5055); treat `/` after `this` and `super` as division in JavaScript and TypeScript (#5061, #5059); read a CSS declaration before `}` as a property rather than a selector (#5058, #5057)
- **Markdown & rich text (`ui/markdown`, `ui/richtext`):** heal half-closed display math with a single trailing `$` (#5069, #5068); drop the whole closing delimiter of a math block after a tab (#4836, #4835); copy CRLF line breaks as a single hard break (#4834, #4833); allow dragging a selection past a block taller than the editor in `ui/richtext` (#5034)

### Desktop Platforms & GPU (macOS, Linux, Windows)

- **macOS (`internal/darwin`):** draw a window's new size during full-screen entry and exit (#4929), report title bar room as full-screen transitions begin (#4931), and stop holding full-screen transition frames as occluded (#5033)
- **Linux (`internal/linux`):** apply `ProvideXdgActivationToken` to tray menu clicks on Wayland (#5046, #5044); clear GTK's `minimize_initially` flag when hiding or re-showing windows (#5047, #5043); name autostart desktop entries after the program's desktop identity (#5041); show the web view clip before sizing it (#4993, #4992)
- **Windows (`internal/windows`, `gpu/d3d11`):** wait for async IME open on the first character after key focus (#4969, #4954), suppress queued `WM_CHAR` when deferred IME keys replay before it (#5038, #4954), and hold re-entrant `WM_CHAR` during IME key processing (#5050); render clipboard formats as `TYMED_HGLOBAL` instead of `TYMED_ISTREAM` (#4946, #4945) and initialize OLE on `TestClipboardOffersHGlobal`'s OS thread (#4951); stop advertising `NIF_SHOWTIP` on version 0 tray icons (#5022, #4995); keep acrylic menu labels visible when GDI preserves alpha (#4956); add dialog button mnemonics for accessibility (#4837); let `GetData` flush when waiting for the first frame in `gpu/d3d11` (#5072)

### Mobile & Web (iOS, Android, Browsers)

- **Mobile (`internal/mobile`, `plugins/backgroundaudio`, `plugins/permissionflow`):** adopt host transport when the backend is created before `Start` (#4999, #4295); dispatch `SurfaceFocus`/`SurfaceBlur` and harden Android IME refocus (#4991, #4986); emit raw `Touch` events for `Element.OnTouch` on iOS and Android (#5013, #5003); offer paste without reading the clipboard (#4941); expose scrollable containers, collection info, and long-press actions to TalkBack (#5002, #4575)
- **iOS:** keep content above a keyboard returning with the app (#4937); show `SetBarItems` buttons on pushed router pages (#4939); observe Reduce Transparency and Increase Contrast changes (#5014, #5004); ignore non-application scenes in lifecycle and presenter checks (#5027, #5005)
- **Android:** map `KEYCODE_NUMPAD_ENTER` to `Enter` without duplicate fallback (#5026, #5006); loop on short `AudioTrack` writes and fail on zero return (#5025, #5007); request `POST_NOTIFICATIONS` on Android 13+ in `plugins/backgroundaudio` (#5000, #4223); handle `BLUETOOTH_SCAN` and legacy location permissions in `plugins/permissionflow` (#5028, #5012)
- **Browsers (`internal/web`):** keep the window above the iPhone keyboard in Safari (#5016), support two-finger touchscreen pinch gestures (#5018), and persist `Preferences` in browsers (#4513)

### Terminal, Audio, Updater, i18n, Core, CLI & Docs

- **Terminal (`plugins/terminal`):** rebuild `libghostty-vt` with output crash fixes and Android artifacts (#4805, #4349), and preserve sub-row pull on click while throttling drag autoscroll (#4847, #4846)
- **Audio (`audio`):** ramp at the output sample rate, cap Web Audio at 96 kHz, and reconnect the iOS player on rate changes (#4819)
- **Updater (`plugins/updater`):** keep a trailing `#` in release note headings such as `"C#"` (#5074, #5073) and close code fences by matching length and fence character (#5082, #5081)
- **Internationalization (`i18n`):** show a currency's optional fraction digits only when needed for `.#` and `.##` (#5078, #5077); format a single quarter for a date range within one quarter (#4832, #4831); prefer a message in the reader's script before fallback scripts (#4826)
- **Core, documents, CLI & docs:** guard against a nil native window in `Window.loadPage` (#4985); serialize document recovery removal with backup and file I/O (#5045); recognize cached `go run` executables with a custom `GOCACHE` (#4821); follow pointers to local workspace and replaced modules in `keepstate` (#4936, #4932); sort `.deb` versions with build metadata after their release (#5021); have the Windows installer quit a tray app (#5031) and stop when an elevated instance is running (#5036); skip page-only scheme tests in `mygo_nowebview` builds (#4997); document `Tabs` wrapping, per-tab accessories, and underline overrides (#4968, #4963)

## Performance

- **Native UI & text memory (`ui`, `internal/text`):** shrink the style table capacity at rest, intern 3+ shared layers, and evict stale text layouts (#5095, #5094); release unused clip masks when scenes let them go (#5086, #5085)
- **Linux rendering & accessibility (`internal/text`, `internal/linux`):** eliminate per-glyph allocations in Linux Pango rasterization (#4944, #4943) and bound GTK sibling walks during accessibility tree updates (#4961, #4630)
- **Binary size (`mygo`):** omit page scheme serving and title bar controls in `mygo_nowebview` builds (#4261, #4260)

## Contributors

完整名单见原文页（共 31 位）。本期新贡献者（首次合并）：@MaLuns (#4947)、@not-lucky (#4985)、@l1shen (#4847)、@yxxbc (#4819)、@imateusdev (#5022)、@ahad-hossin (#5021)、@HePudding (#5086)。

---

## 与本项目有关（速查）

只列 `api-doc-mygo` 有直接关系或需要适配的条目，详见 `../mygo-1.0-beta20升级调整.md`。

| 条目 | 类型 | 与本项目的关系 |
|---|---|---|
| `LoadImage` / `FileImages` 改带 `context.Context`（#4983/#4975） | Breaking | 本项目 `mdEditor` 与请求文档预览的图片加载器需改签名 |
| `Options.ClearImages()` + 6 并发 + 128 MiB LRU（#4983/#4975） | Feature | 图片并发/取消/淘汰改由框架负责；关闭文档可清缓存 |
| `Tester.Menu`/`ChooseMenuItem`/`CloseMenu` 支持绘制菜单（#5063/#5054） | Feature | 删掉 `tester_compat_test.go` 的手写菜单辅助 |
| `ui.Link`/`OpenURL`/`OpenExternal` 协议校验（#4981/#4972） | Fix | 本项目未用 `ui.Link`；`javascript:` 等脚本协议不再打开 |
| `FileImages` 用 `os.OpenRoot` 限定目录（#4979/#4973） | Fix | 本项目用自带 `docAssetPath`，不受影响 |
| `DecodeBitmap`/`DecodeBitmapScaled` 尺寸上限（#4982/#4974） | Fix | 本项目 `docImageLoader` 直接受益 |
| `ui/netimage` 默认客户端 SSRF 防护（#4996/#4977） | Fix | 本项目未使用 `netimage` |
| 装饰覆盖层不再吞滚轮（#4959/#4957） | Fix | 窗口边框覆盖层可去掉 `.IgnoreInput(true)` |
| 控件默认高度对齐、`TextInput` 紧凑高度居中（#4970） | Fix | `ui_metrics.go` 的派生 padding / `appControlFrame` 变通可收敛 |
| `InactiveAccent` 在 `WithAccent` 下保持对比与意图（#5060/#5053） | Fix | 上游改为保留默认灰 + 尊重已清除/已匹配，本项目清空 `InactiveAccent` 的做法仍成立 |
| `Tester.Click` 区分「滚出视口/被裁剪」（#5062） | Fix | 报错更准确，但仍不会自动滚动到目标（issue 仍跟踪） |
| `Tabs` 换行、每页配件、下划线覆盖（#4968/#4963，文档同步） | Docs | `sectionTab` 自绘条可用原生 `ui.Tabs` 替换（本轮未强制） |
| GTK 4.6+（#4853/#4894）、macOS/Windows/iOS/Android/Web、终端、编辑器、语法、i18n 等 | Fix/Feature | 平台与模块本仓库未涉及，无适配项 |
