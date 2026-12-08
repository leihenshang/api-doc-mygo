# O MCP

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 9 项：已完成 9 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| O01 | MCP 服务（基础 30 工具） | 已完成 | `[已有]` HTTP JSON-RPC MCP 服务 | P2 / A04/A05/G09 | initialize/tools/list/tools/call；**42 个工具**（W17/W21 扩到 40，M06 增 `upsert_request`/`import_requests`，`mcpToolCount=42`）；多集合与逐集合只读 | 工具清单 42 | `TestMCPToolRegistryAndCRUD`；`TestMCPServerStartsWithRegisteredTools`（断言 `mcpToolCount`）；`TestMCPToolContractShape` |
| O02 | 只读/工具组权限 | 已完成 | `[已有]` 只读/工具组/白名单 | P2 / O01 | ReadOnly 隐藏写工具；MCPGroups/MCPAllow 过滤 | 只读不暴露写 | `TestReadOnlyGroupsAndAllowTools` |
| O03 | 集合白名单/可写/Origin | 已完成 | `[已有]` 集合白名单/可写/Origin | P2 / O01 | MCPRoots 过滤；writable 开关；Origin 拒绝 | 未授权根不可见 | `TestMCPWhitelistHidesUnapprovedRoot`；`TestAuthOriginAndToolsList` |
| O04 | Token/配置 JSON | 已完成 | `[已有]` Token 与客户端配置 | P2 / O03 | 生成/编辑/复制 Bearer；复制 mcpServers JSON；mcp.json 0600 | 客户端可连 | `TestMCPTokenAndConfirmation`；`TestMCPExportAndConfigJSON` |
| O05 | 写操作确认 | 已完成 | `[已有]` 写操作确认 | P2 / O01 | 工具名+参数弹窗；60 秒自动拒绝；拒绝不调用 handler | 允许落盘/拒绝不落 | `TestWriteConfirmationAndAudit`；`mcpConfirmDialog` |
| O06 | 审计 | 已完成 | `[已有]` 审计 | P2 / O01 | JSONL 500 条；嵌套参数打码；面板最近记录/导出/清空 | 打开面板载最近记录 | `TestWriteConfirmationAndAudit`；`TestMCPPanelFiveSectionsAndAudit` |
| O07 | 写后刷新 | 已完成 | `[已有]` 写后刷新 | P2 / O01 | 重扫集合；干净标签回填新请求对象 | 外部写后 UI 更新 | `TestMCPToolRegistryAndCRUD`；`refreshTabsAfterMCP` |
| O08 | MCP 面板五节 | 已完成 | `[已有]` 五节面板 | P2 / O04 | 服务/权限/集合/客户端/审计；启动停止、字段编辑 | 所有字段可编辑 | `TestMCPPanelFiveSectionsAndAudit`；`TestMCPPanelRendersAndCloses` |
| O09 | send/run 工具 | 已完成 | `[已有]` send/run 工具 | P2 / L/N | send_request/run_collection；缺失变量点名；响应摘要 | 变量缺失点名 | `TestMCPSendRequestAndMissingVariable`；`TestMCPRunCollectionSequential` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
