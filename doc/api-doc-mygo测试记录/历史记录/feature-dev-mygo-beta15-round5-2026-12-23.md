# mygo 1.0 beta.15 第五轮：设置页与同步轮询改造交付报告

**日期**：2026-12-23
**场景**：全流程交付（实现 + 测试 + 门禁）
**参与成员**：gstack-investigator、gstack-qa-lead
**仓库/分支**：`api-doc-mygo` `dev-beta1.0`，提交 `f1b5cbc`

---

## 📌 TL;DR

- 整体结论：🟢 通过，设置页信号化与同步轮询定时合并全部落地并推送。
- 阻塞项数量：0。
- 完整门禁 `FORCE=1 bash scripts/check.sh` 全绿：818 个 `internal/app` 测试 + 其余包、race、`mygo vet` 全部通过。

---

## 🎯 核心结论卡片

| 项目 | 内容 |
|------|------|
| Go / No-Go | 🟢 Go |
| 严重度分布 | 🔴 0 / 🟠 0 / 🟡 1（已修）/ 🟢 2 项完成 |
| 关键行动项 | 0 条必须项，1 条后续可选项 |
| 建议负责人 | 已提交推送，由工程负责人复核 |

---

## 1. 各成员核心结论

### 🔧 排障手（gstack-investigator · Task #8 设置页）
- 新增 `settings_form.go`：每个控件一个信号，`openSettings` 播种、`restoreSettings` 回滚后重新播种，`uiBridge` 在对话框打开期间同步外部写入。
- 外观/网络/本地三页全部改为直接绑定信号（复选框/开关/文本框/下拉/分段/步进器），去掉 `ui_compat` 的局部信号与构建时比较应用，缩放、主题、Markdown 默认模式副作用移到事件处理；新增信号版步进器与 PDF 字体状态信号绑定。
- 新增 `settings_form_test.go` 5 个用例，覆盖写回、未保存回滚、保存保持、外部状态同步、语言切换；既有设置验收/几何/视觉/golden 测试保持通过。

### ✅ 质量门神（gstack-qa-lead · Task #9 同步轮询）
- 修复 1.0 保留式界面下轮询只在启动执行一次的问题：`startSyncPoll` 用窗口 `c.After` 定时循环，按最早到期时间与 15 秒心跳唤醒，真实窗口由 `main.go` 开启，测试默认关闭。
- 新增可注入时钟 `syncNow`；`setSyncPollMinutes` 用同一时钟重算并立即重挂唤醒，间隔改短立即生效。
- 同一时刻只跑一批探测：输入在主线程快照、网络在 goroutine、结果经窗口上下文 `Post` 回主线程；在途期间到期的集合合并成一个待跑批次，落地后最多补跑一批。
- 轮询代码拆到 `sync_poll.go`，新增 `sync_poll_test.go` 3 个用例（全部使用 Tester 虚拟时钟，无固定 sleep）。

---

## 2. 综合验证发现

| # | 严重度 | 类别 | 位置 | 问题 | 处理 | 来源 |
|---|--------|------|------|------|------|------|
| 1 | 🟡 | 结构检查 | `sync_engine.go` | 轮询代码加入后超过 900 行门禁上限 | 拆分轮询调度与探测代码到 `sync_poll.go`，`sync_engine.go` 保留引擎主体（509 行） | 主理人复核 |
| 2 | 🟢 | 行为缺陷 | `app.go` / `sync_engine.go` | `autoSyncTick` 只在 `view()` 构建时调用一次，保留式界面下不再周期轮询 | 改用窗口定时器循环并按到期时间唤醒 | gstack-qa-lead |
| 3 | 🟢 | 潜在问题 | `sync_engine.go` | 多轮探测并发会重复请求并互相覆盖结果 | 在途批次 + 单 pending 合并 | gstack-qa-lead |

---

## ✅ 行动清单

| # | 行动 | 负责方 | 紧急度 | 状态 |
|---|------|--------|--------|------|
| 1 | 推送提交 `f1b5cbc` 到 `dev-beta1.0` | 主理人 | — | 已完成 |
| 2 | 后续可处理 `autoSaveTick` 同样只在构建时调用一次的问题（已记入优化文档第八节） | 后续迭代 | 低 | 待定 |
| 3 | 请求参数表格字段仍使用 `ui_compat` 封装（已记入优化文档第八节） | 后续迭代 | 低 | 待定 |

---

## ⚠️ 待完善 / 已知局限

- `autoSaveTick` 与同步轮询存在同类问题：只在 `view()` 构建时调用一次，自动保存不会周期运行；本轮只改同步轮询，已在优化文档记录。
- 请求参数表格字段与环境变量单元格仍以普通模型字段/行内局部信号为主，留待后续模型信号化时统一收敛。
- 设置页截图基线未重录（结构与静止外观保持一致）。

---

## 📚 成员产出索引

- gstack-investigator：`settings_form.go`、`settings_form_test.go`、`dialogs_settings_panes.go`、`ui_controls.go`、`ui_stepper.go`、`settings_draft.go`、`app_actions.go`、`app_state.go`、`app_topbar.go`、`ui_compat.go` 及 7 处测试夹具打开方式
- gstack-qa-lead：`sync_poll.go`、`sync_engine.go`、`app.go`（轮询字段与接线）、`main.go`、`sync_poll_test.go`
- 文档：`doc/api-doc-mygo优化记录/mygo-1.0-beta15能力对比与优化.md`（第二、六、七、八、九节）、`doc/api-doc-mygo任务清单/日常调整/20261223.md`（六次调整）

---

> 本报告由软件工坊 AI 协作生成，关键决策请由工程负责人复核。
