# api-doc-mygo P0 优化实施报告

**日期**：2026-12-28
**场景**：优化实施（P0 两项：R1 流式发送独立队列、X1 `mcpTools` 拆分）
**参与成员**：调查员（R1）+ 产品评审员（X1）+ 质量门神（全量门禁，含跨平台编译）
**代码基线**：`api-doc-mygo` HEAD `cf17304`（`github.com/egoist/mygo v1.0.0-beta.17`，Go 1.27.4）

---

## 📌 TL;DR（执行摘要）

- 整体结论：🟢 通过——P0 两条全部完成，`FORCE=1 CROSS=1 bash scripts/check.sh` 全绿（EXIT=0，133s，含 linux/darwin/windows 交叉编译）。
- R1：新增独立 `streamJobs`（`jobs.New(4)`），SSE / WebSocket / gRPC 服务端流不再占用共享 `jobs.New(2)`，HTTP 与 unary gRPC 仍在共享队列；新增 3 条回归测试（全仓库 1212 个 Test 函数，`internal/app` 970）。
- X1：`mcp_tools.go` 793→178 行，`mcpTools` 764 行函数拆成 6 个按域文件；41 个工具、`mcpToolCount` 与输出顺序不变，33 个工具块逐块比对一致。
- 状态：待本次提交入库（上一轮 P1–P2 已在 `cf17304`）。

---

## 🎯 核心结论卡片

| 项目 | 内容 |
|------|------|
| Go / No-Go | 🟢 Go（P0 完成并通过全量门禁） |
| 完成度 | P0 2/2；累计 21/21（P0–P2） |
| 测试结果 | static ✅ / build ✅ / vet ✅ / test ✅ / race ✅（970 tests）/ mygo vet ✅ / cross-build ✅ |
| 本次改动 | 修改 3 个文件（`app.go`、`app_actions.go`、`mcp_tools.go`），新增 7 个文件（6 个 `mcp_tools_*.go` + `stream_queue_test.go`）及文档/报告更新 |
| 遗留 | 仅覆盖度建议（队列层测试未做真窗口端到端；R5 窗口化异步用例仍缺） |

---

## 1. 各成员核心结论

### 🔧 调查员（R1 流式发送独立队列）

- `app` 新增 `streamJobs *jobs.Queue`（`jobs.New(4)`）。`sendQueueFor(r)`：`sse`、`websocket`、以及 `grpc` 且 `GRPC.Stream` 为 `"server"`（大小写不敏感，与 `grpc_client.go` 判定一致）→ `streamJobs`；HTTP、unary gRPC、空 Kind、`GRPC` 未配置、nil 请求或 `streamJobs` 缺失 → `a.jobs` 回退。
- `send()` 在 `a.win != nil` 时改用该队列，headless 内联路径与 `win.Update` 逻辑不变；`shutdown()` 不等待流任务，其它 `a.jobs.Go` 调用方（watcher、sync_poll、sync_engine、view_sync、view_share）保持不变。
- 新增 `internal/app/stream_queue_test.go`：队列路由表、占满 `a.jobs` 两槽后流任务 1 秒内启动、三条流可并发；测试末尾释放并 `Wait`，无泄漏。`go test -race -run 'Queue|Send|Stream|SSE|WebSocket|GRPC|Periodic'` 通过。

### 🔍 产品评审员（X1 `mcpTools` 拆分）

- `mcp_tools.go` 793→178 行：只留常量、`mcpToolRegistrar`、`mcpToolDeps` 结构、共用 schema 片段、`read`/`write` 闭包、6 个组函数调用、`mcpExtraTools`、`mcpApplyMeta` 与 `sort.SliceStable(by Name)`。
- 新文件：`mcp_tools_read.go` 173、`mcp_tools_request.go` 192、`mcp_tools_folder.go` 67、`mcp_tools_send.go` 72、`mcp_tools_docs.go` 159、`mcp_tools_history.go` 64；33 个工具按域搬动，`mcp_tools_extra.go` 的 8 个工具不变，合计 41 = `mcpToolCount`。
- 纯搬动核对：把 HEAD 的 33 个工具块与新文件逐块比对（还原 `deps.` 前缀、空白归一）33/33 一致；`T("…")` 字面量随代码保留，i18n 静态检查通过；`go test ./internal/app -run 'MCP|mcp'` 与 i18n 测试通过。

### ✅ 质量门神（全量门禁）

- `FORCE=1 CROSS=1 bash scripts/check.sh` 退出码 0，总 133s：static 4s（gofmt / file size 900 / import direction / i18n 与文档检查）；build、vet、test、race、`go tool mygo vet .`、cross-build（linux/darwin/windows + vet）全过；`internal/app` race 970 tests / 6 shards 无竞态；全仓库 1212 个 Test 函数。
- 首轮全绿：无需修测试、无需改实现、未放宽任何断言；`gofmt -l`、`git diff --check` 干净；`git status` 仅预期文件。
- 独立核对：`sendQueueFor` 路由与 `a.win==nil` 内联路径正确；其余 `a.jobs.Go` 调用方未受影响；MCP 工具块 33/33 一致；六个新文件最大 192 行。

---

## 2. 实施结果

| 项 | 优先级 | 方向 | 结果 | 改动 / 验证 |
|---|--------|------|------|-------------|
| R1 流式发送独立队列 | P0 | 运行效率 | ✅ | `app.go`、`app_actions.go`、`stream_queue_test.go`；`streamJobs(4)` + `sendQueueFor`；3 条新测试通过 |
| X1 mcpTools 拆分 | P0 | 可扩展性 | ✅ | `mcp_tools.go` 178 行 + 6 个域文件（64–192 行）；41 工具/计数/排序不变；MCP 测试与 i18n 通过 |

---

## ✅ 行动清单

| # | 行动 | 负责方 | 紧急度 | 状态 |
|---|------|--------|--------|------|
| 1 | 提交本次 P0 代码与文档更新（在 `cf17304` 之上） | 主理人 | — | 本轮完成（见最终提交） |
| 2 | 后续可选：补 R1 的「真窗口两 SSE + 一普通请求」端到端用例 | 运行效率 | P2 | 未做（队列层已覆盖） |
| 3 | 后续可选：补 R5 的窗口化异步交互用例 | 运行效率 | P2 | 未做（上轮遗留） |
| 4 | 注意 `internal/mcp/mcp.go` 893/900 行接近上限 | 可扩展性 | P2 | 记录观察 |

---

## ⚠️ 待完善 / 已知局限

- R1 的回归验证在队列层完成，没有真实窗口的端到端用例（`streamJobs` 按设计不参与 `shutdown()` 等待）。
- `AGENTS.md` 文件地图的 MCP 行已改为 `mcp_tools*.go`；其它上一轮拆分的文件仍沿用域前缀命名，未逐一登记。
- 上一轮遗留未变：R5 窗口化异步用例缺失；i18n 静态门禁对表驱动标签的识别盲区（已用惰性 `T` 规避）。

---

## 📚 成员产出索引

- 调查员 R1 报告：`.tmp/gstack-impl/investigator-p0.md`
- 产品评审员 X1 报告：`.tmp/gstack-impl/product-reviewer-p0.md`
- 质量门神 QA 报告与日志：`.tmp/gstack-impl/qa-report-p0.md`、`.tmp/gstack-impl/qa-gate-p0.log`
- 项目文档（已更新为 P0–P2 全量）：`doc/api-doc-mygo优化记录/代码审核/20261227/三方向优化实施记录.md`

---

> 本报告由软件工坊 AI 协作生成，关键决策请由工程负责人复核。
