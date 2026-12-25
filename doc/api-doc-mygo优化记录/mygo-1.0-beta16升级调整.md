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

## 四、仍可继续的优化项

- [ ] 用 `NumberInput` 替代自研步进器：beta.16 新增 `Input()`、`Decrease()`、`Increase()` 子部件，能像自研版本一样给内部输入框和两个按钮设样式。需要同时改 11 处调用点（设置页 6、请求设置 2、同步 2、随机工具 1）、`ui_stepper.go` 的文本缓冲逻辑与设置页几何/视觉契约测试（当前契约按“输入框 30.8 高、± 按钮同高”断言），并重录设置页截图基线。
- [ ] `ui.For` 条目若含函数字段（如 `overviewRecent.open`），`reflect.DeepEqual` 对非 nil 函数永远返回 false，行会重建。beta.16 支持条目类型自带 `Equal` 方法，可按需补上以省掉重建；当前列表最多 5 行，收益有限。
- [ ] 测试里可评估 `TesterOptions.FontRendering` 让 Linux 截图渲染与 Windows 基线更接近；当前容忍度已能覆盖平台差异。

## 五、验证

- 升级前后各跑一次 `bash scripts/test-all.sh -short`，失败用例完全一致：12 个既有失败（字段表、JSON 树、响应字段分段、历史几何行高、同步 E2E 缺测试数据等），与本次升级无关。
- 弹窗相关契约测试通过：`TestDialogShellsKeepDesignWidthAndClampToWindow`、`TestEnvDialogWidthIsNotClamped`、`TestSettingsGeometry`、`TestSettingsSpec`、`TestSettingsVisual`（强制模式）。
- 截图基线：`TestGoldenScreens/(settings|request)-` 通过。
- 依赖文件：`go.mod` 只改 mygo 版本；`go.sum` 由 `go mod tidy` 收掉两行旧版本校验和。
