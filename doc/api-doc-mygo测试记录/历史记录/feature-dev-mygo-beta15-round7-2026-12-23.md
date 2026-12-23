# mygo 1.0 beta.15 任务清单实施交付报告

**日期**：2026-12-23
**场景**：全流程交付（实现 + 测试 + 门禁）
**参与成员**：gstack-investigator、gstack-qa-lead
**仓库/分支**：`api-doc-mygo` `dev-beta1.0`，提交 `f813aba`

---

## 📌 TL;DR

- 整体结论：🟢 通过，优化任务清单的全部待办项已实施或给出评估结论并勾选完成。
- 阻塞项数量：0。
- 统一门禁 `FORCE=1 bash scripts/check.sh` 全绿：837 个 `internal/app` 测试 + 其余包、race、`mygo vet` 全部通过。

---

## 🎯 核心结论卡片

| 项目 | 内容 |
|------|------|
| Go / No-Go | 🟢 Go |
| 严重度分布 | 🔴 0 / 🟠 0 / 🟡 0 / 🟢 清单全部项完成 |
| 关键行动项 | 0 条必须项；1 条已知测试隔离观察项 |
| 建议负责人 | 已提交推送，由工程负责人复核 |

---

## 1. 各成员核心结论

### 🔧 排障手（gstack-investigator · Task #12 表单/表格/状态样式）
- `fieldTable` 悬停与删除按钮改用 `OnHover` 信号；响应字段表、断言表、body 字段表迁移到持久单元格信号（`form_cells.go` 的通用 `rowCellSet` 与三套行单元格），支持编辑、增删、必填勾选、外部变化对账与行 keyed 复用。
- 撤销/重做替换请求后调用 `touchRows` 与 `syncTabForms`，表格与表单字段即时跟随。
- 环境「环境名」改为环境持久信号；gRPC、MCP、Mock、scope 脚本与认证、请求页、同步、导入导出、代码生成、工具、对话框等控件改为持久表单信号或直接绑定；`ui_compat.go` 仅剩 `mdeditor` 与 `dialogs_collection` 的 4 处上下文相关调用，原因写入 `ui_compat.go` 头注释与任务清单。
- 审计 `a.prefs` 写入入口：现有 `uiBridge` 镜像与各 setter 已覆盖，无需额外改动。
- 新增 `form_cells_test.go` 5 个用例。

### ✅ 质量门神（gstack-qa-lead · Task #13 局部重建/周期任务/评估与测试）
- 拆分 `sidebarKey`（`uiRev+syncRev`）与 `workspaceKey`（仅 `uiRev`），同步状态变化不再重建标签栏与请求/文档工作区；概览「同步」卡片改为局部订阅 `syncRev`。新增 `TestSyncStateDoesNotRebuildWorkspace`、`TestOverviewSyncCardFollowsSyncRev`。
- 审计同步侧栏、Mock、MCP、树与概览的重建方式，无每帧扫描或整面板版本重建；记录结论。
- 新增集合树大树虚拟化用例 `TestTreeVirtualizesLargeCollection`（400+400 请求，可见行 ≤60）。
- 抽取 `periodic.go` 的 `periodicLoop` 统一同步轮询与自动保存的窗口定时循环；新增 `TestPeriodicRearmDoesNotStackTimers`、`TestPeriodicLoopsStopOnWindowClose`（关闭窗口后定时器清零、在途探测结果不写回、不自动保存，`-race` 通过）。
- 完成滚动检查与全部评估项结论（原生表格、百分比视口布局、`OnLink`、输入法、`ui.Store`/`Reconcile`、其它 Async 候选、静态列表），并勾选任务清单全部条目。

---

## 2. 综合验证发现

| # | 严重度 | 类别 | 位置 | 问题 | 处理 | 来源 |
|---|--------|------|------|------|------|------|
| 1 | 🟢 | 重建范围 | `app.go`/`app_state.go` | `syncRev` 变化会重建标签栏与整个工作区 | `workspaceKey` 仅依赖 `uiRev`，概览同步卡片局部订阅 `syncRev` | gstack-qa-lead |
| 2 | 🟢 | 状态样式 | `view_request_panes.go` | `fieldTable` 悬停与删除按钮是构建期布尔 | 改 `OnHover` 信号 + `IgnoreInput/LiveOpacity` | gstack-investigator |
| 3 | 🟢 | 表格/表单 | 多处视图 | 大量 `ui_compat` 局部信号双向写入 | 持久单元格/表单信号层，仅余 4 处上下文相关调用 | gstack-investigator |
| 4 | 🟡 | 测试隔离观察 | `TestGoldenScreens` | 子集顺序运行 `-run 'TestAutoSaveTimerRepeats\|TestGoldenScreens'` 会出现 6 张历史/MCP/docgen 基线 2.1%~6.8% 差异（全量测试与完整门禁通过，HEAD 基线同样复现，属既有顺序隔离现象） | 未改基线，记录待后续单独处理 | 主理人复核 |

---

## ✅ 行动清单

| # | 行动 | 负责方 | 紧急度 | 状态 |
|---|------|--------|--------|------|
| 1 | 推送提交 `f813aba` 到 `dev-beta1.0` | 主理人 | — | 已完成 |
| 2 | 后续单独修复 `TestGoldenScreens` 子集顺序运行的隔离问题（不与业务代码耦合） | 后续迭代 | 低 | 待定 |
| 3 | 后续如需继续优化，可把 `mdeditor`/`dialogs_collection` 4 处兼容调用与旧 `numberStepper` 迁到信号（需设计模式/选项重建） | 后续迭代 | 低 | 待定 |

---

## ⚠️ 待完善 / 已知局限

- 旧 `numberStepper` 与 `compactSegmented` 仍在请求设置、随机工具、编辑模式等少量页面使用；`mdeditor` 与 `dialogs_collection` 保留 4 处 `ui_compat` 调用（原因已写明）。
- `ui.Table`、百分比视口布局、`OnLink`、输入法、`ui.Store`/`Reconcile` 经评估保持现状，结论已写入任务清单。
- 子集顺序运行 `TestGoldenScreens` 的既有测试隔离现象未在本次改动中处理；完整门禁与全量测试已通过。

---

## 📚 成员产出索引

- gstack-investigator：`form_cells.go`、`form_cells_test.go`、`table_cells.go`、`view_request_table.go`、`view_request_panes.go`、`view_request_respdoc.go`、`view_request.go`、`scope_state.go`、`view_grpc.go`、`view_mcp.go`、`view_mock.go`、`dialogs_env.go`、`undo.go`、`model.go`、其余表单页面与 `ui_compat.go`
- gstack-qa-lead：`periodic.go`、`sync_poll.go`、`app.go`、`app_state.go`、`undo.go`、`view_overview.go`、`workspace_rebuild_test.go`、`tree_scale_test.go`、`periodic_close_test.go`
- 文档：`doc/api-doc-mygo优化记录/mygo-1.0-beta15能力对比与优化.md`（全部条目已勾选并附评估结论）、`doc/api-doc-mygo任务清单/日常调整/20261223.md`（九次调整）

---

> 本报告由软件工坊 AI 协作生成，关键决策请由工程负责人复核。
