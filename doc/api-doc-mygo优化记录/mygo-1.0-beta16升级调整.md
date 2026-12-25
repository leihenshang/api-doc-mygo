# mygo 1.0 beta.16 升级调整

> 日期：2026-12-25
> 基线：`github.com/egoist/mygo v1.0.0-beta.15`
> 现用版本：`github.com/egoist/mygo v1.0.0-beta.16`
> 范围：`api-doc-mygo` 的依赖、界面实现与测试

`go.mod` 已改为 `v1.0.0-beta.16`。`go build ./...`、`go vet ./...`、`go tool mygo vet .` 全部通过；`-short` 测试与升级前的失败集合一致（12 个既有失败，见文末）。

## 一、破坏性变更与对照结论

| 变更 | 内容 | 本项目情况 |
|---|---|---|
| `NumberInput` / `DecimalInput` 返回值 | 由 `Element` 改为 `*NumberInputElement` | 未直接调用这两个控件，无编译影响 |
| `SplitElement.Label` | 返回 `*SplitElement` 以便链式调用 | 只有一处 `Split(...).Label(...)` 作语句结尾，无影响 |
| `Terminal.ScreenRowPrompt` / `VT`（源码中另有的导出方法变化） | 签名变化 | 未使用 `ui.Terminal` |

## 二、beta.16 修掉的上游问题

升级前提交给上游的 issue 草案里，第 1 条（`Dialog` 显式宽度被默认 `MaxWidth(560)` 夹住）已在 #4431 修复：应用给的 `Width` 会取代控件自带的 `MaxWidth`，按内容确定的尺寸（`MaxContent`、`Fit`）仍受 560 限制。因此本项目原本为了绕开它而写的 `Width + MaxWidth` 双写可以收掉：

- `internal/app/dialogs.go`：`appModal`、`appModalAtCloseT` 只留 `Width`，`dialogPanelWidth` 的注释改为说明宽度来自调用方。
- `internal/app/dialogs_env.go`：`envModal` 去掉 `MaxWidth`，只留 `Width` 与 `MaxHeight`。
- `internal/app/dialogs_history.go`：`historyModal` 去掉 `MaxWidth`。
- `internal/app/dialogs_settings.go`：`settingsDialog` 去掉 `MaxWidth`，保留 `Width` 与 `MinWidth`（窗口窄于 280 时仍能继续收）。
- `internal/app/view_mcp.go`：`mcpModal` 去掉 `MaxWidth`。

其他与本项目相关的修复（不改代码即受益）：

- 数字输入刚低于零时显示 `0` 而不是 `-0`（#4466）。
- 提示文字与元素名称相同时不再重复朗读（#4434）：集合树“行名不再有同名 tooltip”的既有断言仍然成立。
- 弹出层滚到选中项、虚拟化弹出层高亮与选项对齐（#4447、#4449、#4448）：长下拉更稳。
- `TesterOptions.FontRendering`（#4403）、`AccessInfo.ID` / `ParentID`（#4399）、`DynamicOnFunc`（#4077）等新增能力，本项目的测试暂未用到。

## 三、升级后需要遵守的新约束

`mygo skills get maintenance` 在 beta.16 里把线程规则从“不要在 goroutine 里写信号”收紧为“不要在 goroutine 里读或写信号”。本项目核对结果：

- 发送、同步探测、分享拉取、文件监听的 goroutine 都在主线程先取好参数，结果经 `Window.Update` 或 `c.Post` 回主线程，没有在 goroutine 里读信号。
- `go tool mygo vet .` 无输出，`mygo vet` 的新检查也通过。

## 四、beta.16 能力带来的三项优化

- [x] 用 `NumberInput` 替代自研步进器：`ui_stepper.go` 改为 `ui.NumberInput`，通过 `Input()`、`Decrease()`、`Increase()` 给输入框与两个按钮分别设样式，输入框 12 字号 + 对称 padding、按钮 `Height(appControlHeight)`；实测三者高 30.8、基线一致、文字居中，设置页几何/语义/视觉契约与控件高度门禁全绿。`stateKey` 文本缓冲参数随自研版本一并移除（`NumberInput` 自带文本信号，重建时保留输入），`formStateKey` 同步删除。硬规则第 10 条、设置页规格与 UI 基线文档里“不要用 `ui.NumberInput`”的旧说法已改为新口径。
- [x] 给 `overviewRecentItem` 与 `findViewRow` 补 `Equal`：前者之前因 `open` 是函数字段，`reflect.DeepEqual` 每次判不等、同内容重建也会造新行；补 `Equal`（只比外观字段）后同内容不重建。`overviewRecent` 的打开标签改为按 `Tab.Seq`（新增 `activateTabSeq`），标签重排后不会用到过期下标。`findViewRow` 的 `Equal` 先比行文本、再逐个比 span 字段，替代整行反射。新增 `overview_recent_equal_test.go` 三个用例。

## 五、FontRendering 评估结论

`TesterOptions.FontRendering` 只作用于 Linux（Pango）的文本栈。Windows 上实测三种设置（默认 / gray+slight / 加 HintMetrics）对同一截图给出完全相同的像素结果（设置页宽窗 10.85% 差），对基线没有影响。截图基线本身在 Linux 录制（`goldenToleranceFor` 给 Windows 18% 容差吸收平台字体差异），因此本项目在 Windows 开发机上无法用该选项缩小差异，也不改动它；Linux 上的基线一致性维持现有做法。

## 六、验证

- 升级前后各跑一次 `bash scripts/test-all.sh -short`，失败用例完全一致：12 个既有失败（字段表、JSON 树、响应字段分段、历史几何行高、同步 E2E 缺测试数据等），与本次升级无关。
- 弹窗相关契约测试通过：`TestDialogShellsKeepDesignWidthAndClampToWindow`、`TestEnvDialogWidthIsNotClamped`、`TestSettingsGeometry`、`TestSettingsSpec`、`TestSettingsVisual`（强制模式）。
- 设置页几何/语义/视觉契约与 `TestSettingsSectionGolden` 通过；`TestControlHeights` 与改造前同为 14 项既有失败、设置页无新增。
- 截图基线：`TestGoldenScreens/(settings|request)-` 通过；改造前后同一设置页基线的像素差几乎不变（10.84% → 10.85%）。
- `go build ./...`、`go vet ./...`、`go tool mygo vet .` 通过；`bash scripts/static.sh` 通过。
- 依赖文件：`go.mod` 只改 mygo 版本；`go.sum` 由 `go mod tidy` 收掉两行旧版本校验和。
