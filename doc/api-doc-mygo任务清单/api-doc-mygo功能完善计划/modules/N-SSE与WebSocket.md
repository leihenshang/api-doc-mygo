# N SSE / WebSocket

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 5 项：已完成 5 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| N01 | SSE 流 | 已完成 | `[已有]` SSE 解析/停止 | P2 / A05 | event/data/id 解析；逐条回调；取消 | 事件逐条到 UI | `TestParseSSEEvents`；`TestSSEAndWebSocketAgainstMock` |
| N02 | WebSocket | 已完成 | `[已有]` 连接/发送/接收/关闭 | P2 / A05 | x/net/websocket；握手后发送 BodyRaw；逐帧接收；停止关闭 | 收发/断开正确 | `TestSSEAndWebSocketAgainstMock` |
| N03 | 流事件视图 | 已完成 | `[已有]` 事件列表/统计/清空 | P2 / N01/N02 | 事件时间/名称/数据；滚动；停止；请求行折叠为单行 | 大量事件可滚动 | `TestStreamRequestPaneAndEvents`；`view_stream.go` |
| N04 | Mock SSE/WS | 已完成 | `[已有]` `/__mock/sse`、`/__mock/ws` | P2 / I/N | SSE tick 流（ms 参数）；WS echo；客户端可连 | 客户端可连 | `TestSSEAndWebSocketAgainstMock` |
| N05 | MCP 流限制 | 已完成 | `[已有]` 50 条/10s 截断 | P2 / O/N | MCP send_request 对 SSE/WS 收集上限并标记 truncated | 返回标注截断 | `TestMCPStreamLimit` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
