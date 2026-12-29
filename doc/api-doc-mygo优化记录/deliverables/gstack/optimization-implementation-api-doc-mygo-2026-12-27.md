# api-doc-mygo 三方向优化实施报告（P1–P2）

**日期**：2026-12-27
**场景**：优化实施（按优先级完成 P1–P2 共 19 项并全量验证）
**参与成员**：安全官（S1–S7）+ 调查员（R2–R7）+ 产品评审员（X2–X7）+ 质量门神（全量门禁）
**代码基线**：`api-doc-mygo` HEAD `99e018e`（`github.com/egoist/mygo v1.0.0-beta.17`，Go 1.27.4）
**范围说明**：按任务要求实施 P1–P2；P0 两条（R1 共享后台队列、X1 `mcpTools` 拆分）未动。
**改动状态**：工作区未提交（54 个已跟踪文件修改 + 新增 10 个拆分/清单源码文件与 11 个测试文件）。

---

## 📌 TL;DR（执行摘要）

- 整体结论：🟢 通过——19 项全部完成，`FORCE=1 bash scripts/check.sh` 全绿（退出码 0，96 秒）。
- P1 10 项 + P2 9 项：安全（Cookie 域/路径、文档图片越界、MCP 令牌、流式上限、诊断脱敏、通道隔离、重定向降级）；运行效率（编辑器每帧复制、历史读写、导入导出后台化、查找缓存、同步索引后台化）；可扩展性（设置表单去重、类型清单单一真源、贴线文件拆分、历史字段对称、导出表驱动、mermaid/随机工具整理）。
- 测试：全量门禁 static 4s + build/vet/test/race/mygo vet 92s 通过；`internal/app` race 967 个用例 6 分片、全仓库 1204 个 Test 函数通过；QA 额外定时复跑无 flake。
- 遗留：P0 两条未做；R5 缺窗口化异步专门用例；未跑三平台交叉编译。

---

## 🎯 核心结论卡片

| 项目 | 内容 |
|------|------|
| Go / No-Go | 🟢 Go（P1–P2 已实施并通过全量门禁） |
| 完成度 | P1 10/10，P2 9/9；P0 0/2（按要求未做） |
| 测试结果 | static ✅ / build ✅ / vet ✅ / test ✅ / race ✅ / mygo vet ✅（96s） |
| 改动规模 | 54 文件修改，+1457/−2541；新增 10 个源码文件、11 个测试文件 |
| 遗留风险 | R5 异步用例缺口；i18n 表驱动标签扫描盲区；未跑 --cross |

---

## 1. 各成员核心结论

### 🛡️ 安全官（S1–S7）

- S1–S3（P1）：Cookie 入库按 RFC 6265 做域匹配、路径按段比较并处理 IP 域；`docAssetPath` 统一 `redact.Under` 并校验 64 位 hash；MCP 令牌改 `crypto/rand` 32 字节、失败不落可预测值，`authorized` 空令牌拒绝，`startMCP` 补错并拒绝启动。
- S4–S7（P2）：SSE/WebSocket 正文受 `MaxResponseBytes` 限制并置 `Truncated`，UI 流式事件封顶 2000 条；诊断包行感知脱敏并覆盖 YAML 冲突副本（复用 MCP `SensitiveName`）；`secretbox`/`syncing`/`syncindex` 四处改走 `channel.AppDir()` 隔离 dev/release；重定向统一阻断 https→http 降级，保留默认 10 跳与 `MaxRedirects`/不跟随语义。
- 测试：新增 cookies 4 条、MCP 令牌/拒绝 2 条、SSE/流事件 2 条、诊断脱敏 1 条、通道路径 3 条、重定向 3 条；2 条既有 MCP 用例改显式令牌（断言未削减）。

### 🔧 调查员（R2–R7、X6、R5 竞争善后）

- R2/R3：`jsonHighlight` 用 `Buffer.Version()` 跳帧、`mdeditor` 的 `lineCount` 用 `Buffer.LineCount()`、`blockAtLine` 用版本缓存；`mdeditor.go` 889→610 行并拆出 `mdeditor_source.go`/`mdeditor_scroll.go`。
- R4/R5：历史正文 256KiB 截断+后台队列（保序、退出等待、`bufio.Reader` 跳超长行）；导入导出移入独立 `transferJobs` 后台执行、对话框留主线程、headless 内联；后台导入用集合浅拷贝避免 `ImportInsomnia` 写活集合的竞争。
- R6/R7/X6：查找缓存小写正文与匹配结果、三个调用点共用；`refreshIndex` 移入后台 sync run 并给 `syncIndexes` 加锁；导出 6 种格式收成一张表、未知格式报错。

### 🔍 产品评审员（X2–X5、X7）

- X2：`seedSettingsForm` 复用 `syncSettingsForm`，删约 40 行重复，补镜像不回写测试。
- X3：类型清单收拢到 `internal/model`（`Methods`/`BodyTypes`/`AuthTypes`/`MCPAuthTypes`/`AuthLocations`/`Kinds`），store 校验、界面下拉、MCP enum 共用；MCP 鉴权类型保持有意收窄，新增跨包联动测试。
- X4：`app_tabs`、`dialogs_history`、`view_sync`、`sync_payload_apply` 四个贴线文件纯搬动拆分（最大文件降到 492 行；`startSync`/`refreshIndex` 落在 `view_sync_actions.go`）。
- X5/X7：`historyEntry.result()` 抽出读侧映射 + 反射驱动 30 字段往返测试（做过变异验证）；`layoutFlowchart` 565 行拆四段（8 张图输出逐字节一致）；随机工具改 `randomKindTable` 一项一行。

### ✅ 质量门神（全量门禁）

- `FORCE=1 bash scripts/check.sh` 退出码 0：static（gofmt / file size 900 / import direction / i18n 与文档检查）4s；Go 组 92s（build、vet、test、race、`go tool mygo vet .`）全过；1204 个 Test 函数，`internal/app` race 967 个用例 6 分片无竞态。
- 唯一失败并修复：X7 表驱动后 6 条随机类型词条被 `TestEnglishTableHasNoStaleKeys` 误报（运行时仍通过 `T(k.label)` 在用）；改为惰性 `func() string { return T("…") }` 并加强英文标签断言，未删词条、未改动 i18n 门禁。
- 额外：`gofmt -l` 干净、`git diff --check` 干净；`-race -count=2` 定向复跑无 flake。

---

## 2. 实施结果总表（19 项）

| 项 | 优先级 | 方向 | 结果 | 主要改动 / 验证 |
|---|--------|------|------|-----------------|
| S1 Cookie 域/路径校验 | P1 | 安全 | ✅ | `internal/send/cookies.go`；4 条新测试 |
| S2 文档图片路径越界 | P1 | 安全 | ✅ | `internal/app/doc_assets.go`；越界用例 |
| S3 MCP 令牌随机/空令牌拒绝 | P1 | 安全 | ✅ | `mcp_server.go`、`mcp.go`；2 条新测试 + 2 条旧用例补令牌 |
| S4 流式响应/事件上限 | P2 | 安全 | ✅ | `stream_client.go`、`app_actions.go`、`view_stream.go`；2 条新测试 |
| S5 诊断包脱敏 | P2 | 安全 | ✅ | `sync_diag.go`、`mcp.go` 导出 `SensitiveName`；YAML/JSON 测试 |
| S6 通道隔离 | P2 | 安全 | ✅ | `secretbox`/`syncing`/`syncindex` 4 处；3 条通道路径测试 |
| S7 重定向降级拦截 | P2 | 安全 | ✅ | `httpclient.go`、`client_send.go`；3 条新测试 |
| R2 JSON 编辑器版本缓存 | P1 | 效率 | ✅ | `jsonhighlight.go`；0 分配测试 |
| R3 MD 分屏 + mdeditor 拆分 | P1 | 效率 | ✅ | `mdeditor.go` 610 + `mdeditor_source.go` 132 + `mdeditor_scroll.go` 170；版本缓存测试 |
| R4 历史截断/后台写/读取容错 | P1 | 效率 | ✅ | `history.go`、`app.go`、`native_experiment.go`；截断与 5MB 行测试 |
| R5 导入导出移出主线程 | P1 | 效率 | ✅ | `view_transfer.go`、`app.go`；`transferJobs` + 集合浅拷贝；首轮无专门异步用例 |
| R6 查找缓存 | P2 | 效率 | ✅ | `find.go`、`find_ui.go`、`view_response.go`、`app_state.go`、`model.go`；缓存命中测试 |
| R7 同步索引后台化 | P2 | 效率 | ✅ | `view_sync_actions.go`、`sync_index.go`、`app.go`；后台建索引测试 |
| X2 设置表单 seed/sync 去重 | P1 | 扩展性 | ✅ | `settings_form.go` 310→286；镜像不回写测试 |
| X3 类型清单单一真源 | P1 | 扩展性 | ✅ | `model/request_types.go` + `validate.go`/`view_request.go`/`mcp_tools.go`/`view_request_panes.go`/`view_stream.go`/`scope_state.go`；model/store/app 联动测试 |
| X4 贴线文件拆分 | P1 | 扩展性 | ✅ | 新增 10 个拆分文件；`app_tabs` 405、`dialogs_history` 410、`view_sync` 492、`sync_payload_apply` 354、`mdeditor` 610 |
| X5 history 字段对称 | P2 | 扩展性 | ✅ | `history.go` 抽 `result()`；反射 30 字段往返测试 |
| X6 导出格式表驱动 | P2 | 扩展性 | ✅ | `view_transfer.go`（707 行）`exportFormats` 表；2 条新测试 |
| X7 mermaid/随机工具整理 | P2 | 扩展性 | ✅ | `mermaid_layout.go` 四段函数；`tools_random.go` 表驱动 + 测试（QA 修正 i18n 写法） |

---

## ✅ 行动清单（剩余与约定）

| # | 行动 | 负责方 | 紧急度 | 状态 |
|---|------|--------|--------|------|
| 1 | 剩余 P0：R1 共享后台队列被 SSE/WebSocket 占满；X1 `mcpTools` 764 行拆分（`mcp_tools.go` 793/900、`mcp.go` 893/900） | 运行效率 / 可扩展性 | P0 | 未做（本次范围外） |
| 2 | 给 R5 的窗口化异步路径补 `ui.NewTester` 用例（进行中文案 → 完成结果） | 运行效率 | P1 | 建议后续补 |
| 3 | i18n 门禁 `tCalls()` 只认字面量 `T("…")`；表驱动标签的统一写法/门禁改进 | 可扩展性 | P2 | 本次用惰性 `T` 规避 |
| 4 | 提交前跑 `CROSS=1 bash scripts/check.sh`（三平台编译/vet） | QA / 发布 | P1 | 未跑 |
| 5 | 确认并提交本次改动（当前 78 项未提交：54 修改 + 新增文件/文档 + `deliverables/`） | 工程负责人 | — | 待你确认 |

---

## ⚠️ 待完善 / 已知局限

- 本次改动**未提交**，`deliverables/` 与 `doc/.../20261227/` 分析文档仍在工作区；`P0` 两条未实施。
- R5 后台化在 headless 测试中走内联路径，尚无「有窗口时异步交互」的专门测试；性能收益目前由代码路径与 race 检查保证。
- `--cross` 未执行：S2/S6 涉及路径处理与平台差异，提交前建议在 CI 上确认三平台。
- 未新增 golden 截图变化（全量测试含截图基线通过）。

---

## 📚 成员产出索引

- 安全官实施报告：`.tmp/gstack-impl/security-officer-wave1.md`、`.tmp/gstack-impl/security-officer-wave2.md`
- 调查员实施报告：`.tmp/gstack-impl/investigator-wave1.md`、`.tmp/gstack-impl/investigator-wave2.md`
- 产品评审员实施报告：`.tmp/gstack-impl/product-reviewer-wave1.md`、`.tmp/gstack-impl/product-reviewer-wave2.md`
- 质量门神门禁报告与日志：`.tmp/gstack-impl/qa-report.md`、`.tmp/gstack-impl/qa-gate.log`
- 项目文档（详细实施记录）：`doc/api-doc-mygo优化记录/代码审核/20261227/三方向优化实施记录.md`
- 原任务清单：`doc/api-doc-mygo优化记录/代码审核/20261227/三方向优化任务清单.md`

---

> 本报告由软件工坊 AI 协作生成，关键决策请由工程负责人复核。
