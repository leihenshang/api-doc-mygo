# mygo 1.0 beta.15 第六轮：表格单元格信号化与自动保存定时循环交付报告

**日期**：2026-12-23
**场景**：全流程交付（实现 + 测试 + 门禁）
**参与成员**：gstack-investigator、gstack-qa-lead
**仓库/分支**：`api-doc-mygo` `dev-beta1.0`，提交 `1c090ce`

---

## 📌 TL;DR

- 整体结论：🟢 通过，优化文档第八节三项全部完成并推送。
- 阻塞项数量：0。
- 完整门禁 `FORCE=1 bash scripts/check.sh` 全绿：827 个 `internal/app` 测试 + 其余包、race、`mygo vet` 全部通过。

---

## 🎯 核心结论卡片

| 项目 | 内容 |
|------|------|
| Go / No-Go | 🟢 Go |
| 严重度分布 | 🔴 0 / 🟠 0 / 🟡 0 / 🟢 3 项完成 |
| 关键行动项 | 0 条必须项，3 条后续可选项（已记入文档第九节） |
| 建议负责人 | 已提交推送，由工程负责人复核 |

---

## 1. 各成员核心结论

### 🔧 排障手（gstack-investigator · Task #10 表格与环境变量单元格）
- 新增 `table_cells.go`：请求参数/请求头/变量/表单/响应头/stream/gRPC metadata 与内联 scope 表的单元格改为持久信号状态（按 UID 或位置键管理行，快照判断外部变更），行改 `ui.For` keyed 复用，输入按行键在事件回调中查当前行写回，切片扩容/重排后不会写错行。
- 表格主体在组件体与 `ui.WatchFunc`（监听行版本）中重新对账，外部模型变化（URL↔参数同步、批量编辑、测试直写）会重建受影响行；批量编辑补 `touchRows`，内联 scope 表新增独立行版本信号。
- 环境变量单元格不再每行新建局部信号，改为应用级按环境归属的持久信号（`envCells`，清理已删除环境），敏感值掩码切换直接跟随行信号。
- 新增 `table_cells_test.go` 6 个交互测试，覆盖写回、扩容后编辑、重排/删除、表单文件勾选、批量编辑、环境敏感值与外部修改。

### ✅ 质量门神（gstack-qa-lead · Task #11 自动保存定时循环）
- `autoSaveTick` 改为窗口 `c.After` 定时循环（1 秒心跳），`AutoSaveSec`/`NoAutoSave` 每轮实时读取；保存文件与写草稿行为、状态文案保持原样，真实窗口由 `main.go` 开启，测试默认关闭。
- 新增可注入时钟 `autoSaveNowFn` 与 `autoSaveTickAt(now)`，`autoSaveTick()` 保留原签名供既有测试直接调用。
- 新增 `auto_save_poll_test.go` 3 个虚拟时钟用例，验证定时循环重复保存、关闭自动保存后的草稿定时写入，以及关闭开关时不触发。

---

## 2. 综合验证发现

| # | 严重度 | 类别 | 位置 | 问题 | 处理 | 来源 |
|---|--------|------|------|------|------|------|
| 1 | 🟢 | 行为缺陷 | `undo.go` / `app.go` | `autoSaveTick` 只在视图构建时调用一次，保留式界面下不再自动保存/写草稿 | 改为窗口定时器循环 | gstack-qa-lead |
| 2 | 🟢 | 交互缺陷 | `view_request_table.go` | 表格单元格每次构建新建局部信号、行无 key、扩容后指针写回有风险 | 持久信号 + `ui.For` keyed + 按行键写回 | gstack-investigator |
| 3 | 🟢 | 交互缺陷 | `dialogs_env.go` | 环境变量单元格每行局部信号，敏感值掩码等待整面板刷新 | 应用级持久信号，掩码/字段跟随行信号即时切换 | gstack-investigator |

---

## ✅ 行动清单

| # | 行动 | 负责方 | 紧急度 | 状态 |
|---|------|--------|--------|------|
| 1 | 推送提交 `1c090ce` 到 `dev-beta1.0` | 主理人 | — | 已完成 |
| 2 | 后续可将响应字段表/断言表、gRPC/MCP/Mock/scope 等页面迁移到持久信号 | 后续迭代 | 低 | 已记入文档第九节 |
| 3 | 后续可在撤销/重做替换请求对象后补行版本通知，让表格即时跟随 | 后续迭代 | 低 | 已记入文档第九节 |

---

## ⚠️ 待完善 / 已知局限

- 响应字段表、断言表、body 字段表仍使用 `kvFieldFill`/`kvField` 兼容封装；gRPC、MCP、Mock、scope 脚本与认证页面仍有 `ui_compat.go` 控件。
- 环境「环境名」输入仍用 `singleLineInput` 兼容封装。
- 撤销/重做替换 `t.Req` 后沿用原行为，不会主动 `touchRows`，表格等待下次重建或行版本变化才跟随。

---

## 📚 成员产出索引

- gstack-investigator：`table_cells.go`、`table_cells_test.go`、`view_request_table.go`、`dialogs_env.go`、`model.go`、`scope_state.go`、`view_request_bulk.go`、`app.go`（`envCells` 字段）
- gstack-qa-lead：`undo.go`、`app.go`（自动保存字段与接线）、`main.go`、`auto_save_poll_test.go`
- 文档：`doc/api-doc-mygo优化记录/mygo-1.0-beta15能力对比与优化.md`（第二、七、八、九、十节）、`doc/api-doc-mygo任务清单/日常调整/20261223.md`（七次调整）

---

> 本报告由软件工坊 AI 协作生成，关键决策请由工程负责人复核。
