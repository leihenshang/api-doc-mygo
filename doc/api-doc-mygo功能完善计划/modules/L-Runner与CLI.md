# L Runner 与 CLI

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 10 项：已完成 10 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| L01 | 批量选择/顺序执行/停止 | 已完成 | `[已有]` Runner 批量执行 | P1 / A05/G09 | 勾选、集合顺序、失败即停、停止 | 结果数与勾选数一致 | `TestRunnerStopsOnFailureAndJUnit`；`runner.go` |
| L02 | 提取规则 | 已完成 | `[已有]` 响应变量提取 | P1 / L01 | JSON 点路径、响应头、状态码 → 变量；供后续请求使用 | 后续请求可用提取值 | `TestRunnerExtractionFeedsNextRequest` |
| L03 | 断言规则 | 已完成 | `[已有]` 断言规则 | P1 / G10 | 复用请求 assert；逐条 Passed/Failed | 失败项准确 | `TestRunnerStopsOnFailureAndJUnit` |
| L04 | 重跑失败项 | 已完成 | `[已有]` 重跑失败项 | P1 / L01 | 只选失败 ReqID，走同一 Runner 路径 | 最终结果合并正确 | `startRunner(true)`；`view_runner.go` |
| L05 | JUnit 导出 | 已完成 | `[已有]` JUnit 导出 | P1 / L03 | testsuites/testcase/failure/error；界面保存 | CI 可解析 | `TestRunnerStopsOnFailureAndJUnit`；`junitXML` |
| L06 | Runner 面板 | 已完成 | `[已有]` Runner 面板 | P1 / L04 | 选择/进度/逐条结果/停止/重跑/JUnit | 长列表滚动；不卡 UI | `view_runner.go`；`go test ./...` |
| L07 | `apidocctl list` | 已完成 | `[已有]` `cmd/apidocctl list` | P2 / A04 | 扫描集合；过滤名称/URL；空结果退出 1 | 输出与集合一致 | `TestScanAndRunOne` |
| L08 | `apidocctl run` | 已完成 | `[已有]` `cmd/apidocctl run` | P2 / L01 | env/filter/retry/timeout/reporter（text/json/junit） | text/junit/json 可解析 | `TestScanAndRunOne`；`junit` |
| L09 | CLI 退出码/`--no-color` | 已完成 | `[已有]` 0/1/2 退出码 | P2 / L07 | 成功 0、断言/请求失败 1、参数/配置错误 2；`--no-color` 已接受 | 三码用例 | `cmd/apidocctl/main.go` |
| L10 | 图标资源（不单独做 `makeicon`） | 已完成 | `[已有]` `resources/wails-api.svg`、`icon.png`、`icon-dev.png` | P2 / A09 | 拷贝 Wails 官方 SVG/PNG；窗口/托盘用 `appIconPNG` 运行时栅格化；打包用 `resources/icon.png` | Windows/Linux 图标正确 | `wails-api.svg` 与 Wails favicon 一致；PNG 已拷贝；`go test ./...` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
