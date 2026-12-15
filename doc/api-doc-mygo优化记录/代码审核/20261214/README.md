# 20261214 模块代码审查

按模块归档的审查报告。每份的第一节「核实与修复结果」是最终状态，
正文里的每节标题都标了「（已修）/（未改）」。

| 报告 | 审查对象 | 状态 |
|---|---|---|
| [集合树代码审查](集合树代码审查.md) | `internal/app/view_tree*.go`、`internal/store/collection*.go` | 18 项已修（M4 也已修） |
| [MCP模块代码审查](MCP模块代码审查.md) | `internal/mcp/`、`internal/app/mcp_*.go`、`view_mcp.go` | 22 项已修；P1、O1 按设计取舍未改 |
| [请求与发送代码审查](请求与发送代码审查.md) | `internal/send/`、`internal/fields/`、`internal/app/view_request*.go` 等 | 18 项已修；O4 未改；O1 部分修；M6 是不兼容变更 |
| [环境变量代码审查](环境变量代码审查.md) | `internal/store`、`internal/app` 的环境变量与全局变量 | 12 项已修；P1/P2 附实测依据未改 |
| [全局设置代码审查](全局设置代码审查.md) | `internal/settings`、设置弹窗、`clientOptions` | 12 项已修；P1 附实测依据未改 |
| [导入导出代码审查](导入导出代码审查.md) | `internal/store` 的导入导出、`codegen.go` | 15 项已修，另修 1 项审查未列出的文档丢失 |
| [历史回收站与标签页代码审查](历史回收站与标签页代码审查.md) | `app_tabs.go`、`history.go`、回收站与 Cookie 面板 | 12 项已修；P1 附实测依据未改 |
| [打开集合与全局搜索代码审查](打开集合与全局搜索代码审查.md) | `app_files.go`、`app_palette.go`、`dialogs_palette.go`、`find.go` | 8 项已修；M2 属功能增强、M3/P1 附实测依据未改 |
| [Mock服务代码审查](Mock服务代码审查.md) | `mock.go`、`view_mock.go`、`toggleMock` 与地址配置 | 13 项已修；P1/O2 未改 |
| [gRPC与WebSocket代码审查](gRPC与WebSocket代码审查.md) | `internal/grpcx`、`stream_client.go`、`grpc_client.go`、`view_grpc.go` | 15 项已修；P1 未改 |
| [其余模块代码审查](其余模块代码审查.md) | `runner.go`、`share.go`、`update.go`、导出、`apidocctl` 等 | 11 项已修 + 1 项加固；M3 原结论有误，P2/O1-O3 非缺陷 |
| [其余模块代码审查](其余模块代码审查.md) | Runner、只读分享、检查更新、导出、监听/草稿/撤销、`cmd/apidocctl` | 未修（待排期） |

## 约定

- 报告只记录「核实过的问题」，每条都标明是「实测」还是「推断」。
- 修复完成后在报告里补「核实与修复结果」表，不改动原有结论。
- 行为变更（如请求与发送的 M6）必须在第 0 节显式写出，因为它会影响下游。
