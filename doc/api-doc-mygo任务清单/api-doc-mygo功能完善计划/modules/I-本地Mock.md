# I 本地 Mock

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 7 项：已完成 7 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| I01 | 按集合生成路由 | 已完成 | `[已有]` 集合动态路由 | P1 / A04 | 扫描集合请求；方法/路径；刷新集合同步 | 新增请求自动出现在路由 | `TestDynamicMockRoutesAndFields` |
| I02 | 响应体合成 | 已完成 | `[已有]` 字段表合成 | P1 / I01/E07 | 字段名/类型/示例生成 JSON；无字段返回 mock 标记 | 字段/类型/示例正确 | `TestDynamicMockRoutesAndFields` |
| I03 | 单请求桩规则 | 已完成 | `[已有]` 请求级 mock 规则 | P1 / I01 | 请求 YAML `mock.status/delayMs/body/headers`；规则优先于示例和字段表 | 规则优先；延迟生效 | `TestMockRuleLoadSaveAndServe` |
| I04 | 路由清单/X-Mock | 已完成 | `[已有]` 路由清单/X-Mock | P1 / I01 | `/__mock/routes` 合并内置与动态；响应头 `X-Mock` | 列表/头正确 | `TestDynamicMockRoutesAndFields` |
| I05 | 按根开关/端口 | 已完成 | `[已有]` 按根开关/监听地址 | P1 / A03 | 每根启用开关；地址输入；只生成启用根的路由 | 只启用的根出路由 | `TestMockDisabledRootExcluded`；`mockEnabledCollections` |
| I06 | Mock 面板 | 已完成 | `[已有]` Mock 面板 | P1 / I05 | 集合开关、路由数、地址、启停、固定端点说明 | 面板操作即时生效 | `view_mock.go`；`go test ./...` |
| I07 | SSE/WS Mock | 已完成 | `[已有]` SSE/WS Mock | P2 / N/I | `/__mock/sse` 事件流；`/__mock/ws` 回显；可停止 | 客户端可连；可停止 | `TestMockSSE`；`TestMockWebSocket` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
