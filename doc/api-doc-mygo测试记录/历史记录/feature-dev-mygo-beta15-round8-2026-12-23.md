# mygo 1.0 beta.15 全部后续项收口交付报告

**日期**：2026-12-23
**场景**：全流程交付（实现 + 测试 + 门禁 + 真实窗口冒烟）
**参与成员**：gstack-investigator、gstack-qa-lead
**仓库/分支**：`api-doc-mygo` `dev-beta1.0`，提交 `b12a2ea`

---

## 📌 TL;DR

- 整体结论：🟢 通过，优化任务清单剩余项与最后 5 项后续工作全部完成并推送。
- 阻塞项数量：0。
- 统一门禁 `FORCE=1 bash scripts/check.sh` 全绿：847 个 `internal/app` 测试 + 其余包、race、`mygo vet`；`scripts/crossbuild.sh` 四平台构建与 vet 通过。

---

## 🎯 核心结论卡片

| 项目 | 内容 |
|------|------|
| Go / No-Go | 🟢 Go |
| 严重度分布 | 🔴 0 / 🟠 0 / 🟡 0 / 🟢 5 项后续全部完成 |
| 关键行动项 | 0 条必须项；1 条真实窗口正常关闭流程待有窗口管理器时人工复核 |
| 建议负责人 | 已提交推送，由工程负责人复核 |

---

## 1. 各成员核心结论

### 🔧 排障手（gstack-investigator · Task #14）
- **截图测试隔离**：根因是 `newApp` 首次 `registerUIFont()` 时 mygo 文本栈在临时 `XDG_CONFIG_HOME` 下初始化字体配置；新增 `TestMain` 在测试前预注册 UI 字体，`TestAutoSaveTimerRepeats|TestGoldenScreens` 等子集顺序全部稳定通过，未改基线掩盖。
- **设置页契约**：覆盖 `ui.Dialog` 默认 `MaxWidth(560)` 并按窗口夹紧高度，弹窗在 1120/1440/1280×720/800×520 下恢复 960 宽设计尺寸、底栏可见；`TestSettingsSpec` 关于页期望改为真实仓库地址；重录设置相关 20 张基线；几何/语义/视觉强制契约与一键验收全绿。
- **剩余 compat 清零**：`mdeditor` 模式/提示改信号，另存为集合/分组下拉改信号+局部修订重画，请求设置/同步探测间隔/冲突保留天数/随机长度改信号步进器；删除旧 `ui_compat` helper 与旧 `numberStepper`/`compactSegmented`，`ui_compat.go` 只保留 `appInput` 链式包装。
- 新增 `saveas_collection_test.go` 覆盖切换集合刷新分组并落盘、新建文档位置选择、请求设置步进器写入。

### ✅ 质量门神（gstack-qa-lead · Task #15）
- **分区域重建**：`uiRev` 拆为 `sidebarRev`/`tabBarRev`/`workspaceRev`，`uiBump()` 保留兜底，按影响收窄 11 处调用（树折叠、保存、标签重排等不重建工作区）；新增 `region_rebuild_test.go` 4 个焦点/展示用例。
- **`ui.Store` 试点**：Runner 的 `runnerRecords` 改为 `ui.Store[[]runnerRecord]`，批量装配/替换用 `ui.Reconcile`，运行态合并为 `ui.Signal[runnerRun]`；Runner 弹窗工具栏/汇总/失败明细/表格随 Store/Signal 实时刷新；新增 `runner_store_test.go` 3 个用例（单条追加局部增量、批量替换、运行停止状态切换）。
- **原生 `ui.Table`**：Runner 表由手写行循环改为 `ui.Table` 五列（选择/方法/请求/结果/耗时），保留可访问标签与选择/禁用/失败明细，重录 4 张 runner 基线。

---

## 2. 综合验证发现

| # | 严重度 | 类别 | 位置 | 问题 | 处理 | 来源 |
|---|--------|------|------|------|------|------|
| 1 | 🟢 | 测试隔离 | `testmain_test.go` | 子集顺序下截图字体差异 | `TestMain` 预注册字体 | gstack-investigator |
| 2 | 🟢 | 布局 | `dialogs_settings.go` | Dialog 默认 MaxWidth 560 导致弹窗窄、小屏底栏裁切 | 覆盖 MaxWidth 并按窗口夹紧高度 | gstack-investigator |
| 3 | 🟢 | 架构 | `app_state.go`/`app.go` | 单一 `uiRev` 让所有状态变化重建标签栏与工作区 | 三区版本信号 + 收窄调用点 | gstack-qa-lead |
| 4 | 🟡 | 真实窗口探针 | 裸 X11 会话 | 通过 `xdotool windowclose` 强制销毁窗口触发 GTK/EGL 断言（非正常关闭路径） | 记录为测试关闭方式限制；正常窗口关闭未验证 | 主理人复核 |

---

## ✅ 行动清单

| # | 行动 | 负责方 | 紧急度 | 状态 |
|---|------|--------|--------|------|
| 1 | 推送提交 `b12a2ea` 到 `dev-beta1.0` | 主理人 | — | 已完成 |
| 2 | 在带窗口管理器的真实桌面复核正常关闭流程（标题栏关闭按钮 / WM_DELETE_WINDOW） | 工程负责人 | 低 | 待确认 |
| 3 | 核心持久化模型（Request/Environment）仍不迁移 `ui.Store`；Cookie 表等小表仍手写 | 后续按需 | 低 | 已记录 |

---

## ⚠️ 待完善 / 已知局限

- 真实窗口冒烟在 Linux X11 下完成了启动、概览渲染、设置弹窗（960 宽横向布局、外观/网络分区、底栏按钮）截图检查；关闭时通过 `xdotool windowclose` 强制销毁窗口触发 GTK/EGL 断言，正常窗口关闭流程需在带窗口管理器的桌面复核。
- 跨平台只做构建与 vet（`scripts/crossbuild.sh` 四平台通过），未在 Windows/macOS 实机运行。
- 设置几何契约需在 960 宽下使用，因此重录了设置相关 20 张基线；runner 表改原生 `ui.Table` 后重录 4 张基线；其余截图未变。

---

## 📚 成员产出索引

- gstack-investigator：`testmain_test.go`、`dialogs_settings.go`、`dialogs_settings_spec_test.go`、`mdeditor.go`、`dialogs_collection.go`、`ui_compat.go`、`ui_controls.go`、`ui_stepper.go`、`view_request_settings.go`、`view_sync.go`、`view_tools_random.go`、`undo.go`、`saveas_collection_test.go`、设置相关 20 张 golden png
- gstack-qa-lead：`app.go`、`app_state.go`、`app_workspace.go`、`app_tabs.go`、`app_files.go`、`view_tree.go`、`view_tree_menu.go`、`view_overview.go`、`session.go`、`runner.go`、`view_runner.go`、`runner_test.go`、`golden_test.go`、`region_rebuild_test.go`、`runner_store_test.go`、runner 相关 4 张 golden png
- 文档：`doc/api-doc-mygo优化记录/mygo-1.0-beta15能力对比与优化.md`（第二、三、四、五、八、九节更新）、`doc/api-doc-mygo任务清单/日常调整/20261223.md`（十次调整）

---

> 本报告由软件工坊 AI 协作生成，关键决策请由工程负责人复核。
