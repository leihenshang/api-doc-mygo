# F 响应、断言与查找

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 14 项：已完成 14 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| F01 | 状态/耗时/大小/HTTP/连接 | 已完成 | `[已有]` HTTP/TLS/host:port | P0 / A05 | 补 HTTP 版本、TLS、host:port；头部显示连接行 | HTTPS/明文显示正确 | `TestResponseConnectionAndTruncation` |
| F02 | JSON 格式化/着色/折叠 | 已完成 | `[已有]` 格式化/着色/按层折叠 | P0 / — | 全部/1/2/3 层折叠；spans 按 body+depth 缓存 | 大 JSON 折叠不卡；明暗正确 | `internal/jsonview.ParseDepth`；`TestParseDepth` |
| F03 | 原始视图/1MB 截断 | 已完成 | `[已有]` 原始切换 + 1MB 提示 + 复制 | P0 / — | 截断标记；复制正文；原始不格式化 | 截断文案可见；原文一致 | `TestResponseConnectionAndTruncation` |
| F04 | 响应头/连接信息 | 已完成 | `[已有]` 头表 | P0 / F01 | 补连接信息行；长值省略+tooltip | 所有头原样显示 | `TestResponseConnectionAndTruncation` |
| F05 | XML 着色 | 已完成 | `[已有]` XML 着色/按层折叠 | P1 / F02 | XML token 着色；按深度折叠；复用折叠选择 | XML 可折叠/复制 | `internal/xmlview.ParseDepth`；`TestParseDepthCollapses` |
| F06 | 响应查找 | 已完成 | `[已有]` 计数/大小写/正则/上下条 | P1 / F02 | 命中计数、当前条、上下导航；纯文本高亮 | 查找结果可导航/高亮 | `TestFindMatches`；`findDialog` |
| F07 | 选区/复制 | 已完成 | `[已有]` 可选正文 + 复制按钮 | P1 / F03 | 正文 Selectable；复制全文（截断有提示） | 中文/换行复制正确 | `view_response.go`；`TestResponseConnectionAndTruncation` |
| F08 | 断言结果 | 已完成 | `[已有]` N/M + 5 条失败 + 脚本结果 | P0 / E11 | 断言 N/M、最多 5 条失败、后置脚本错误 | 与引擎一致 | `TestPreScriptAndJSAssertion` |
| F09 | 文件类响应 | 已完成 | `[已有]` 文件响应卡片 + 保存 | P1 / F01 | Content-Disposition/非文本 → 卡片；保存响应文件 | 保存内容一致 | `TestResponseFileDetection`；`saveResponse` |
| F10 | 响应示例 | 已完成 | `[已有]` 示例存/删/切换 + Mock 优先 | P1 / A04 | 示例落 `examples/`；Mock 命中时优先返回示例；跳过 Set-Cookie | 示例结构正确；Mock 优先 | `TestResponseExamplesRoundTrip`；`TestMockExampleTakesPriority` |
| F11 | 响应头/主体状态 | 已完成 | `[已有]` 每标签独立 Res | P0 / D10 | 响应保存在 tab.Res，不串标签 | 切 tab 不串 | `TestResponseStaysWithItsTab` |
| F12 | 请求/响应分栏 | 已完成 | `[已有]` 左右/上下分栏 | P0 / B11 | 拖动分栏、最小尺寸、方向持久化 | 两种方向都保存 | `split_test.go`；`toggleSplit` |
| F13 | 大响应/性能 | 已完成 | `[已有]` 1MB 限制 + 截断提示 | P0 / A06 | 读取上限；截断标记；UI 不冻结算 | 1MB 可滚动；无卡死 | `TestResponseConnectionAndTruncation`；`readResponseBody` |
| F14 | gRPC/流式响应 | 已完成 | `[已有]` gRPC/SSE/WS 响应 | P2 / M/N | 见 M/N | 对应域验收 | `TestGRPCRequestRoundTripAndPane`；`TestSSEAndWebSocketAgainstMock` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
