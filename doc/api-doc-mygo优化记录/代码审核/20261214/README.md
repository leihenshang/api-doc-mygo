# 20261214 模块代码审查

按模块归档的审查报告。每份的第一节「核实与修复结果」是最终状态，
正文里的每节标题都标了「（已修）/（未改）」。

| 报告 | 审查对象 | 状态 |
|---|---|---|
| [集合树代码审查](集合树代码审查.md) | `internal/app/view_tree*.go`、`internal/store/collection*.go` | 17 项已修；M4 待真窗口复核 |
| [MCP模块代码审查](MCP模块代码审查.md) | `internal/mcp/`、`internal/app/mcp_*.go`、`view_mcp.go` | 22 项已修；P1、O1 按设计取舍未改 |
| [请求与发送代码审查](请求与发送代码审查.md) | `internal/send/`、`internal/fields/`、`internal/app/view_request*.go` 等 | 18 项已修；O4 未改；O1 部分修；M6 是不兼容变更 |
| [环境变量代码审查](环境变量代码审查.md) | `internal/store`、`internal/app` 的环境变量与全局变量 | 12 项已修；P1/P2 附实测依据未改 |
| [全局设置代码审查](全局设置代码审查.md) | `internal/settings`、设置弹窗、`clientOptions` | 12 项已修；P1 附实测依据未改 |
| [导入导出代码审查](导入导出代码审查.md) | `internal/store/import*.go`、`export*.go`、`internal/app/view_transfer.go`、`codegen.go` | 未修（待排期） |
| [历史回收站与标签页代码审查](历史回收站与标签页代码审查.md) | `internal/app/history.go`、`dialogs_history.go`、`view_trash.go`、`view_cookies.go`、`app_tabs.go`、`internal/send/cookies.go`、`internal/store/collection_trash.go` | 未修（待排期） |
| [Mock服务代码审查](Mock服务代码审查.md) | `internal/app/mock.go`、`view_mock.go`、`app_actions.go` 的 `toggleMock` | 未修（待排期） |
| [打开集合与全局搜索代码审查](打开集合与全局搜索代码审查.md) | `internal/app/app_files.go`、`app_palette.go`、`dialogs_palette.go`、`find.go`、`lifecycle.go` | 未修（待排期） |

## 约定

- 报告只记录「核实过的问题」，每条都标明是「实测」还是「推断」。
- 修复完成后在报告里补「核实与修复结果」表，不改动原有结论。
- 行为变更（如请求与发送的 M6）必须在第 0 节显式写出，因为它会影响下游。
