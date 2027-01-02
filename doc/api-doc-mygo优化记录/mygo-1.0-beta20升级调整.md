# mygo 1.0 beta.20 升级调整

> 日期：2026-12-31（beta.20 于 2026-12-31 发布，提交 `3d5e7e3`）
> 基线：`github.com/egoist/mygo v1.0.0-beta.19`
> 现用版本：`github.com/egoist/mygo v1.0.0-beta.20`
> 范围：`api-doc-mygo` 的依赖、Markdown/文档预览的图片加载、窗口边框覆盖层、Tester 菜单测试辅助，以及本轮 issue 核查与归档
> 配套：[发行记录](mygo发行记录/mygo-1.0-beta20.md) · [issue 历史与索引](issue的历史/README.md)

`go.mod` 的 `github.com/egoist/mygo` 改为 `v1.0.0-beta.20`，`go.sum` 同步更新。构建、静态检查与测试结论见第六节（主理人实跑：`go build`/`go vet`/`mygo vet`/`static`/`crossbuild` 通过，`scripts/test-all.sh` 与 `scripts/race.sh` 仅剩既有失败；默认门禁 92 张黄金零改动全过，108 张基线中有 98 张存在 1–2px 字形步进漂移，最大 1.81%，仍在 2% 容差内）。

## 一、破坏性变更与对照结论

| 变更 | 内容 | 本项目情况 |
|---|---|---|
| `markdown.Options.LoadImage` 签名 | `func(string) (ui.ImageSource, error)` → `func(context.Context, string) (ui.ImageSource, error)`（#4983 / #4975） | **已适配**：`internal/app/doc_assets.go` 的 `docImageLoader`、`internal/app/mdeditor.go` 的 `loadImage` 字段与 `setImageLoader` 改为带 `ctx`；读文件前检查 `ctx.Err()`。调用点 `view_request_respdoc.go:461` 的 `opts.LoadImage = docImageLoader(col, docPath)` 逻辑不变 |
| `markdown.FileImages` 返回的加载器签名 | 同上（直接用 `markdown.FileImages(dir)` 的调用点无需改） | 本项目不用 `FileImages`（用自己的 `docAssetPath`），无影响 |

其余 beta.20 变更均为新增能力或修复，没有破坏性条目。`ui.Tabs`/`ui.Link`/`ui.netimage`/`ui.Terminal`/`ui/command.Palette`/`ui.FindBar`/`ui.Toast`/`ui.TextHighlight` 本项目均未直接使用（响应区查找条、分区条、命令面板、错误卡片是自绘），因此这些 API 的行为变化不影响编译。

## 二、采用的新能力与直接受益的修复

- **图片加载的并发、取消与缓存改由框架负责**（#4983 / #4975）：6 并发、最后一个引用视图卸载或文档切换即取消、失败项卸载即丢、128 MiB LRU，外加 `(*Options).ClearImages()`。落地方式：
  - `mdEditor.mdOpts` 由值改为 `*markdown.Options`，改由 `mermaidOptionsForDocs()` 取**独立** `Options`——图片缓存归各自的视图所有，文档之间不再共用同一份缓存（原先 `e.mdOpts = *mermaid.Options()` 是复制值）；
  - `setImageLoader`（文档打开/切换集合时换 loader）与 `reload`（同步刷新、历史恢复后重建视图）都会调用 `e.mdOpts.ClearImages()`：旧 loader 载入的图片与还在排队的加载一起清掉，重建后的视图重新请求，避免同一引用在新文档里显示旧图。
- **`DecodeBitmap` 有了尺寸上限与短头部检查**（#4982 / #4974）：`docImageLoader` 与 `icons.go` 的 `DecodeBitmapScaled` 自动受益，导入/同步来的 PNG/JPEG/GIF/BMP/WebP 伪造头部不再能申请上百 MB。`maxDocAssetBytes = 10 << 20` 仍保留（管压缩后大小，与像素上限互补）。新增 `TestDocImageLoaderRejectsOversizedBitmap`（把 PNG 的 IHDR 改成 20000×20000）守住它。
- **装饰覆盖层不再吞滚轮**（#4959 / #4957）：`internal/app/app.go` 的窗口边框覆盖层去掉 `.IgnoreInput(true)`，1px 边框、`Position(Absolute)` 满窗铺法与最大化收起逻辑不变。`TestWindowedFrameOutlinePassesWheel` 改造后直接断言：覆盖层找得到、尺寸等于整窗、不带 `IgnoreInput` 也能滚。
- **Tester 的 `Menu` / `ChooseMenuItem` / `CloseMenu` 同时支持系统菜单与绘制菜单**（#5063 / #5054）：`internal/app/tester_compat_test.go` 的菜单辅助收薄——`menuOpen` 改为 `len(tt.Menu()) > 0`，`menuLabels`/`chooseMenuItem`/`closeMenu` 直接委托 `tt.Menu()`/`tt.ChooseMenuItem()`/`tt.CloseMenu()`；`menuRows` 保留，但只给少数读菜单几何（图标列墨迹、禁用行）的测试。
- **`Tester.Click` 报错分类**（#5062）：报错现在区分「滚出视口（`scroll it into view first`）」「被裁剪」「滚动条遮挡」「元素遮挡」「无尺寸」「窗口外」。点击语义不变（仍不自动滚动），现有「先滚再点」的测试不用改。
- **控件高度口径收敛（单行输入改写 `Height`）**（#4962 / #4970）：beta.20 的 `inputStyle` 去掉了 `MinHeight(28)`（属 #4970「服从 <28 DIP 的显式高度」），旧「对称 padding 撑高」写法不再被兜底——实测从 beta.19 的 28.00 DIP 掉到 26.16 DIP，同行 `Button`/`Select`（`Height(28)`）仍是 28.00，差 1.84 DIP。改法：5 处单行输入统一 `Height(appControlHeight) + Padding(0, appControlPadX)`（`singleLineInputSignal`、`formCells.input`、`envCellField`、`syncProjectManualRow`、`numberStepperSignalAt` 的 `Input()`），实测 28.00、墨迹中心偏 0.5 DIP（容差 ±2.5），占位符与光标跟随。`appControlFrame = 30.8` 不动（默认 zoom 下 `Height(28)` 的外框），`appControlPadY`/`appTextLineHeight` **只保留给请求 URL 行的自绘 `ui/editor` Box**（editor 不是 `TextInput`，写 `Height` 会偏 -5.6 DIP）。收敛前默认门禁 `TestGoldenScreens` 14 张失败，收敛后 92 张全过、未重录任何基线。与 beta.19 逐像素对照：108 张基线中 98 张有 1–2px 字形步进漂移，最大 1.81%（2% 容差，最紧的 welcome-compact 只剩 0.19pp 余量）；没有必须重录的布局变化，但并非零像素差异。相关注释（`ui_metrics.go`、`ui_controls.go`、`ui_controls_test.go`、`view_request.go`）与项目口径文档（硬规则第 10 条、`ui设计/01` §3.3、`ui设计/02` §5.1、`mygo版本ui优化/README.md`、两个 skills）已同步。
- **`InactiveAccent` 的对比度与意图**（#5060 / #5053）：本项目 `applyUIFont` 清空 `InactiveAccent` 的做法被上游文档确认为正确路径，**行为不改**；`internal/app/font.go` 的注释补充说明「`WithAccent` 保留主题原 `InactiveAccent`，在其后清空仍生效」。
- **`Tabs` 的换行、每页配件、下划线覆盖**（#4968 / #4963）：能力本已可用，本轮补了文档与回归测试；项目侧 `sectionTab` 自绘条**本轮不迁**，记为可选迁移项（见 `issue的历史/issue4963-pr4968-Tabs换行配件与下划线.md`）。
- **`ui.Link`/`Context.OpenURL`/`OpenExternal` 协议校验**（#4981 / #4972）：本项目未用 `ui.Link`，`openExternal` 只开硬编码的更新地址；`ui.SafeToOpen` 仍是对不可信内容的正确调用，无需改动。
- **`markdown.FileImages` 限定目录**（#4979 / #4973）、**`netimage` 默认客户端 SSRF 防护**（#4996 / #4977）：本项目不用这两个入口（`docAssetPath` 继续保留，它还要做 `/doc-assets/<hash>` 映射），无改动。

## 三、issue 核查与处理

核查方法：逐条比对 `v1.0.0-beta.20` 官方发布说明与模块缓存源码 `go/pkg/mod/github.com/egoist/mygo@v1.0.0-beta.20`（含 `*_test.go` 里标注的 issue 号），并回查上游 issue/PR 页确认解决方式。**已修复的 10 篇移到 `issue的历史/`，未修复的留在原草案。**

### 3.1 已归档（`issue的历史/`）

| 原草案 | 原 Issue | 上游 issue / PR | 结论 | 归档文件 | 项目侧处理 |
|---|---|---|---|---|---|
| `mygo全窗覆盖层拦截滚轮-上游issue草案.md`（整篇移走，原位置已删） | 唯一 | #4957 / PR #4959 | 已修复 | `issue4957-pr4959-全窗装饰覆盖层拦截滚轮.md` | 窗口边框去掉 `.IgnoreInput(true)` |
| `mygo性能与安全改进-上游issue草案.md` | 1 | #4972 / PR #4981 | 已修复（保留自定义 scheme，不套 `SafeToOpen`） | `issue4972-pr4981-Link与OpenURL协议校验.md` | 无需改动 |
| 同上 | 2 | #4973 / PR #4979 | 已修复（`os.OpenRoot`） | `issue4973-pr4979-FileImages路径越界.md` | 无需改动 |
| 同上 | 3 | #4974 / PR #4982 | 已修复（64 Mi 像素 + 短头部） | `issue4974-pr4982-DecodeBitmap像素上限.md` | 自动受益，新增超限用例 |
| 同上 | 4 | #4975 / PR #4983 | 已修复（6 并发 + ctx + 128 MiB LRU + `ClearImages`） | `issue4975-pr4983-markdown图片并发取消与缓存.md` | **破坏性**：签名加 `ctx`；`setImageLoader`/`reload` 清缓存 |
| 同上 | 6 | #4977 / PR #4996 | 已修复（默认客户端 SSRF 防护） | `issue4977-pr4996-netimage默认客户端SSRF.md` | 无需改动 |
| `mygo-Tester滚动点击与主色失焦与绘制菜单-上游issue草案.md` | 2 | #5053 / PR #5060 | 已解决（保留默认灰是设计；修浅色主色对比度与 `InactiveAccent=Accent` 跟随，补文档） | `issue5053-pr5060-主色失焦InactiveAccent.md` | 保持现状：继续清空 `InactiveAccent` |
| 同上 | 3 | #5054 / PR #5063 | 已解决（`Menu`/`ChooseMenuItem`/`CloseMenu` 覆盖绘制菜单，新增 `SystemMenu`） | `issue5054-pr5063-Tester绘制菜单测试接口.md` | 测试辅助收薄，走原生 |
| `mygo界面控件变通-上游issue草案.md` | 1 | #4962 / PR #4970 | 布局已修；`Theme.ControlHeight` 留 post-1.0（issue 仍开放） | `issue4962-pr4970-控件统一高度.md` | **本轮已收敛**：5 处单行输入改 `Height(appControlHeight)+Padding(0,8)`，`appControlPadY` 只留 URL 行；默认 92 张黄金全过、未重录（108 张基线有 ≤1.81% 容差内字形漂移） |
| 同上 | 2 | #4963 / PR #4968 | 已解决（能力本已可用，补文档与回归测试） | `issue4963-pr4968-Tabs换行配件与下划线.md` | `sectionTab` 可选迁移，**本轮未改** |

### 3.2 仍在跟踪（留在原草案）

| 草案 | Issue | 未修依据 |
|---|---|---|
| `mygo性能与安全改进-上游issue草案.md` | 原 Issue 5：`For`/`List`/`Table`/`Tree` 的 `reflect.DeepEqual` 回退 | `ui/flow.go:546-567` 的 `sameItem` 未变，仍无 `EqualFunc` |
| `mygo-Tester滚动点击与主色失焦与绘制菜单-上游issue草案.md` | Issue 1：`tt.Click` 不滚动屏外元素（上游 issue #5052） | PR #5062 只改报错文案，且明确不做自动滚动（与 Flutter 一致），只文档化 scroll-then-click |
| `mygo界面控件变通-上游issue草案.md` | 原 Issue 3 Toast 常驻错误卡片、4 FindBar 查找选项、5 命令面板分组与限额、6 横向 ScrollView 不吃竖向滚轮 | beta.20 发布说明与源码均无对应改动 |
| `mygo长文档内存-issue草案.md` | 长文档按视口虚拟化 | beta.20 只有图片缓存/并发；样式表缩容、文本排版回收（#5095）不改变「每块都构建、构建后不回收」 |
| `mygo托盘菜单间距-上游issue草案.md` | `TrayOptions.MenuGap` | `internal/windows/tray.go:393` 仍是 `const trayMenuGap = 12`，`TrayOptions` 无对应字段 |
| `mygo-1.0-beta15-上游issue草案.md` | 7 条全部 | beta.20 未涉及（Issue 1 是 beta.16 的 #4431 修的，不归属本轮）；详见该文件头部的核查表 |

## 四、本轮代码改动清单（排障手 `gstack-investigator`）

只列与本轮升级直接相关的改动；以最终提交为准。

| 文件 | 改动 |
|---|---|
| `internal/app/doc_assets.go` | `docImageLoader` 返回 `func(context.Context, string) (ui.ImageSource, error)`，读盘前检查 `ctx.Err()` |
| `internal/app/mdeditor.go` | `mdOpts` 由 `markdown.Options` 改为 `*markdown.Options`（`mermaidOptionsForDocs()` 取独立实例）；`loadImage`/`setImageLoader` 签名加 `ctx`；`setImageLoader` 与 `reload` 调 `ClearImages()`；`markdown.View(..., e.mdOpts)` 传指针 |
| `internal/app/mermaid_options.go` | `mermaidOptionsForDocs` 注释改为「图片缓存归各自视图」 |
| `internal/app/view_request_respdoc.go` | 注释同步（`requestDocsOptions` 每请求一份 `Options`，图片缓存不共享） |
| `internal/app/app.go` | 窗口边框覆盖层去掉 `.IgnoreInput(true)`，注释指向 #4957 |
| `internal/app/font.go` | 仅注释：说明 `WithAccent` 保留主题原 `InactiveAccent`，在其后清空仍生效（#5053/#5060），清空行为不变 |
| `internal/app/tester_compat_test.go` | 手写菜单辅助改为**薄封装委托**（不是删除）：`menuOpen` → `len(tt.Menu()) > 0`、`menuLabels` → `tt.Menu()`、`chooseMenuItem` → `tt.ChooseMenuItem(label)`、`closeMenu` → `tt.CloseMenu()`；`menuRow` 去掉 `y`/`bot`；`menuRows` 保留给读菜单几何（图标列墨迹、禁用行）的少数测试 |
| `internal/app/ui_controls.go` | `singleLineInputSignal` 改 `Height(appControlHeight) + Padding(0, appControlPadX)`；「Why padding and not Height」段与 `controlButton` 关于 PrimaryButton 37.4/39.6 的旧注释同步为 beta.20 口径 |
| `internal/app/form_cells.go` | `formCells.input` 同上改法（注释同步） |
| `internal/app/dialogs_env.go` | `envCellField` 的 `TextInput` 同上改法（保留 1.5 边框与背景覆盖） |
| `internal/app/view_sync.go` | `syncProjectManualRow` 的 `TextInput` 同上改法 |
| `internal/app/ui_stepper.go` | `numberStepperSignalAt` 的 `Input()` 同上改法（两个步进按钮仍 `Height(appControlHeight)`） |
| `internal/app/ui_metrics.go` | **仅注释**：说明 beta.20 起 `Height(appControlHeight)` 外框+居中、`appControlFrame = 30.8` 是默认 zoom 下的外框、`appControlPadY` 只剩请求 URL 行的自绘 editor 用；常量值未改 |
| `internal/app/ui_controls_test.go` | 顶部注释改为 beta.20 口径（`#4962/#4970`） |
| `internal/app/view_request.go` | 仅注释：URL 行 Box 仍靠对称 padding，因为内嵌的是自绘 editor 而非 `TextInput` |
| `internal/app/doc_assets_test.go` | 新增 `TestDocImageLoaderCanceledContextSkipsDisk`、`TestDocImageLoaderRejectsOversizedBitmap`（含 `docAssetTestPNGSize` 改写 IHDR 的辅助），现有 loader 测试改传 `ctx` |
| `internal/app/markdown_matrix_e2e_test.go` | `TestMDMatrix_PreviewImageLoader` 改传 `ctx` |
| `internal/app/native_experiment_test.go` | `TestWindowedFrameOutlinePassesWheel` 断言覆盖层存在、等于整窗尺寸（1280×820）且不再依赖 `IgnoreInput` |
| `scripts/check.sh` | 门禁脚本：`file_hash` 跳过工作区已删除的跟踪文件（归档移动文档后不再因 `git hash-object` 静默退出 128）；失败步骤日志缺失时不再中断后续步骤汇报 |

**未改但值得留意**：`sectionTab`/`requestSectionTabs`（`ui.Tabs` 的 `s.Height`/`s.Wrap(true)`/`Choice(i).Children`/`Choice(i).Draw(nil)` 现已具备，可迁原生并拿回方向键导航，本轮未迁）、`app_tabs_bar.go` 的 `OnScroll` 横向映射（原 Issue 6 未修）、`doc/api-doc-mygo任务清单/mygo版本ui优化/modules/01-设置页/设置页-MyGo原生UI实现规格.md`（旧口径的模块规格，按 beta.20 口径读，见其顶部说明）。

## 五、其余更新说明的核对

- **Linux GTK 4.6+**（#4853 / #4894）：平台能力，Debian 12 / Ubuntu 22.04 受益，无业务代码改动。
- **`plugins/terminal` 按键与文本输入**（#4844）、**`ui/syntax.StringRule.DoubleClose`**（#5056 / #5055）：本项目未用终端，语法规则由编辑器自带，无适配。
- **`ui/editor` / `ui/syntax` / `ui/richtext` / `ui/markdown` 的十余项修复**（补全、注释、破折号、CRLF 复制、半闭合公式等）：编辑器与 Markdown 组件内部修复，本项目按新版本运行即受益，未改调用代码。
- **macOS / Windows / iOS / Android / Web / Audio / Updater / i18n 条目**：本项目桌面（Windows/Linux）之上，除 Windows/Linux 平台修复（IME 焦点、托盘、剪贴板格式、对话框助记键、`WM_CHAR` 重入等）自动受益外无业务改动；更新器与本项目自研更新检查无关。
- **`Tabs` 文档**（#4968 / #4963）：见第三节，选定为可选迁移。
- **性能项**（样式表缩容、共享层 intern、过期文本排版回收 #5095/#5094；剪裁蒙版释放 #5086/#5085；Linux Pango 光栅化 #4944/#4943；GTK 无障碍树 #4961）：框架内部，内存与文本排版受益，无需改代码。

## 六、验证（主理人实跑，2026-12-31）

### 6.1 构建与静态检查

- `go build ./...`：通过。
- `go vet ./...`：无输出。
- `go tool mygo vet .`：无输出。
- `bash scripts/static.sh`：`static ok`。
- `bash scripts/crossbuild.sh`：linux / darwin（arm64、amd64）/ windows 全部 build + vet ok。
- `go tool mygo migrate-ui .`：仍是既有的 14 个文件、21 条旧式提示，没有 beta.20 新增的 API 破坏；未执行 `-write`。

### 6.2 测试

- 定向（一次跑完）：
  `go test ./internal/app -run 'TestDocImage|TestDocAsset|TestMDMatrix|TestRequestDocs|TestWindowedFrameOutline|TestStatusDot|Test.*Menu|TestGoldenScreens' -count=1`
  **通过**。其中默认门禁 `TestGoldenScreens` **92 张零改动全过**（没有重录任何基线；控件口径收敛前那 14 张失败在收敛后自行消失，收敛后差异 0–0.92%）。与 beta.19 逐像素对照：108 张基线（92 张主界面 + 16 张设置分区）中 98 张有 1–2px 字形步进漂移，最大 1.81%（容差 2%，最紧的 welcome-compact 余量 0.19pp），没有布局改动。
- 设置页 16 张分区基线需 `SETTINGS_GOLDEN=1` 才跑，默认门禁不覆盖；其中 10 张在 beta.19 上同样失败（旧基线未随顶栏 52→46 更新，2.77%–4.25%），不是本轮引入，本轮不重录。
- `go test ./internal/app -run 'TestLoadTest' -count=1`：通过。
- 全仓库 `bash scripts/test-all.sh`：**其他包全部通过**；`internal/app` 只有 `TestSyncE2EDualDeviceScaffold` 失败——
  `sync_e2e_dual_test.go:503 copy demo collection: lstat ../../.doc/ui_reference/demo-collection: no such file or directory`，
  这是既有的缺夹具（该目录被 gitignore），**与本次升级无关**。
- 竞态 `bash scripts/race.sh`：只有 `TestSyncE2EDualDeviceScaffold`（同上，既有夹具缺失）与既有
  `TestConcurrentCollectionSyncsInParallel`（`sync_binding_actions.go` / `status_bar.go` 的既有竞态）失败，
  均为既有问题、**非本次升级引入**。

### 6.3 说明

- 全量门禁 `FORCE=1 CROSS=1 bash scripts/check.sh` 复跑：static / build / vet / mygo vet / cross-build 通过；test 仅 `TestSyncE2EDualDeviceScaffold`，race 仅该条与 `TestConcurrentCollectionSyncsRunInParallel`，与上面的既有失败一致。
- 升级前基线：beta.19 的验证记录见 `mygo-1.0-beta19升级调整.md` 第五节（当时 `go test ./... -count=1` 除既有的
  `TestSyncE2EDualDeviceScaffold` 外全部通过）；beta.16 记录曾列出 12 个既有失败，本轮按实际结果记录，未沿用旧数字。
- 本节是自动化门禁的结论；桌面实机肉眼核对（X11 无边框窗口描边观感、长文档滚轮、`⋯` 菜单在 Windows/Linux 的实际表现）
  不在本节范围内，如需另由 QA 测试记录承载。
