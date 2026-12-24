# 环境变量弹窗图标与全界面输入框/图标排查修复报告

**日期**：2026-12-24
**工作流**：工作流 1 · 综合代码审查（含 UI 实测排查与修复验证）
**参与成员**：Cody（代码审查师）、Tessa（测试专家）；主理人 甄宇航 汇编
**代码仓库**：`/home/zq-deepin/my-project/api-doc-go/api-doc-mygo`（改动未提交）

---

## 📌 TL;DR（执行摘要，3-5 行）

- 整体结论：环境行垃圾桶已放大到与文字同大并垂直居中；全界面排查出的同类输入框与图标问题一并修复，两轮独立审查/实测通过，全量门禁全绿（889 个测试、race、`mygo vet`、static）。
- 严重度分布：🔴严重 3 项（已修 3） / 🟠高 2 项（已修 2） / 🟡中 3 项（已修 3） / 🟢低 2 项（已修 1、记录 1）。
- 阻塞 / 非阻塞：无阻塞项；已知限制 5 条记录在「待完善 / 已知局限」。
- 主要改动：`internal/app/dialogs_env.go`、`app_topbar.go`、`dialogs.go`、`dialogs_history.go`、`ui_controls.go`、`view_mock.go`、`view_runner.go`、`view_mcp.go`、`find_ui.go`、`view_request.go` 等 16 个源码文件 + 3 个未跟踪测试文件 + 全部主基线及 16 张设置分区基线重录。

---

## 🎯 核心结论卡片

| 项目 | 内容 |
|------|------|
| 整体评级 | 🟢 通过（可交付） |
| 阻塞项数量 | 0 |
| 关键行动项 | 4 条 |
| 建议下一步 | 复核 diff 后提交；按需排期 800×520 响应区高度重构与更高缩放/已知限制项 |

---

## 🔍 审查发现（按严重度排序）

| # | 严重度 | 类别 | 位置 | 问题描述 | 修复 | 状态 | 来源 |
|---|--------|------|------|---------|------|------|------|
| 1 | 🔴严重 | 弹窗布局 | `internal/app/dialogs.go:81-99`；`dialogs_history.go:20-30`；`view_mcp.go:713-727` | 所有弹窗外壳只设 `Width(720/960/900)`，未覆盖 MyGo `ui.Dialog` 默认 `MaxWidth(560)`，面板被夹到 560 布局单位：MCP/历史/导入导出等全变 616px，历史详情按钮越出卡片 70 DIP、详情文本宽被压到 51 DIP | 新增 `dialogPanelWidth`，四个外壳统一 `Width+MaxWidth` 并随 `Size()` 响应；历史左列 `historyListWidth=clamp(42%,≤392,面板-240,≥120)`；历史操作栏允许换行 | ✅ 已修 | Cody |
| 2 | 🔴严重 | 顶栏 | `internal/app/app_topbar.go:62-186,216-232` | 800×520 最小窗口下顶栏总宽超出：最小化仅剩 4.8 DIP，最大化/关闭完全掉出窗口（所有非模态主界面）；长集合/环境名、侧栏 360、150% 缩放下更严重 | 品牌块信号驱动：布局宽 <900 或侧栏品牌块 >1/3 时仅留 logo，<637 布局 DIP 隐藏品牌；胶囊文字按预算响应式 `MaxWidth`（默认名完整、长名才截断）；搜索框 `MinWidth(110)/Shrink(1)` 优先压缩；胶囊 `NoShrink` | ✅ 已修 | Tessa / Cody |
| 3 | 🔴严重 | 响应式 | `dialogs.go:44-57,88-99`；`dialogs_history.go:54-66`；`view_mock.go:181-193`；`view_runner.go:178-196` | 弹窗高度/表格上限只在打开时 `Peek()` 一次：1440→800 缩窗后历史高度 825 不缩、按钮被裁；Mock 设置页脚越出卡片 8 DIP；Runner 表格仍按宽窗计算，缩窗后「关闭 Runner」在卡片外/窗外 | `appModal`/`appModalAtCloseT`/`historyModal` `MaxHeight` 改 reactive；历史 bodyH/listW 改 reactive；Mock 路由列表/ Runner 表格 `MaxHeight` 改读 `Size().Get()` 信号；`historyBodyHeight(≤0)=560` 兜底 | ✅ 已修 | Cody / Tessa |
| 4 | 🟠高 | 图标 | `dialogs_env.go:290-291,309,664` | 环境行垃圾桶按钮贴行顶（中心比行中心高 5.5 DIP）；图标 13 号视觉偏小；全局变量行垃圾桶 12 号偏小 | 删除按钮加 `AlignSelf(Center)`；环境垃圾桶 13→14（墨迹 12×13 DIP ≈ 文字 11–13 DIP，偏差 ≤1.5 DIP）；全局变量垃圾桶 12→15 | ✅ 已修 | Tessa |
| 5 | 🟠高 | 图标 | `ui_controls.go:119`；`view_error_toast.go:81`；`app_tabs.go:556`；`view_tree.go:113` | 关闭叉 SVG 墨迹仅占 viewBox 一半：对话框关闭叉 12 号仅 6×6 DIP；标签关闭 11、错误 toast 12、树工具 13 号同类偏小 | 对话框关闭叉按按钮尺寸 `size*0.75`（24→18、28→21、20→15），toast 按钮 `size-5`，标签关闭 11→16（去 -2 margin），树图标 13→17 | ✅ 已修 | Cody |
| 6 | 🟡中 | 图标 | `app_topbar.go:117,170`；`app_tabs.go:570`；`view_overview.go:537`；`view_response_ui.go:172`；`view_sync_sidebar.go:157-159`；`export_scope.go:272`；`view_tree_native.go:317`；`view_request.go:373-389` | 折叠箭头 10/11 号只有约 3–5 DIP 高；请求工具条保存按钮 30.8 盒 Padding 4/图标 13、更多 30/图标 13，与响应工具条 28/图标 15 两套规格 | 折叠箭头统一 14；请求保存/更多统一 28×28、Padding 0、图标 15；同步折叠按钮 18→20 留余量 | ✅ 已修 | Cody |
| 7 | 🟡中 | 输入/控件 | `dialogs_settings_panes.go:39-55`；`ui_controls.go:62-71` | 外观「跟随系统/浅色/深色」放在半列栅格，800×520 默认缩放下首段被截成「跟随…」；125%/150% 更严重 | 外观移出栅格独立整行（语言/缩放仍并排），分段每段内边距 12→9；1.1/1.25/1.5 缩放下三段文字均完整 | ✅ 已修 | Tessa / Cody |
| 8 | 🟡中 | 输入框 | `find_ui.go:21-24` | 查找栏输入框直接用 raw `ui.TextInput`，高 33.4 DIP，比同行按钮/统一单行控件 30.8 高 2.6 DIP | 改用 `singleLineInputSignal`，高 30.8 与关闭按钮同高同中心 | ✅ 已修 | Tessa |
| 9 | 🟢低 | 输入框/布局 | `find_ui.go` / `app_workspace.go` | 800×520 下查找栏整体掉出窗口（响应区仅约 100 DIP：请求头占 252 DIP）；响应正文区高度为 0（既有结构限制，非本轮改动引入） | 未修，需重构窄窗响应区高度分配 | 📝 记录 | Tessa / Cody |
| 10 | 🟢低 | 布局/边界 | `dialogs_history.go`；`dialogs_env.go` | 历史弹窗 850→860 换档等既有几何差异；history 行高几何报告 106 vs 72（外层日头叠加统计，非 UI 错）；环境 850→860 值列 176.8→112.0 换档跳变 | 未修，记录 | 📝 记录 | Tessa / Cody |

---

## 🏗️ 架构影响评估

- 未改动共享 `appModal` 的设计宽 720 约定，仅补齐所有外壳的 `MaxWidth` 与响应式高度；`dialogPanelWidth` / `dialogMaxHeight` 成为统一宽度/高度夹紧 helper，`envPanelWidth` 复用同一逻辑。
- 顶栏新增单一宽度预算函数 `topbarChipTextMax()`，不新增状态字段；品牌块/胶囊宽度由现有 `Size()` 与 `sidebarWidthSignal()` 派生，无新建模型层或持久化变化。
- 图标尺寸全部走现有 Style 属性，不改图标 SVG 定义，所有无障碍 `Label` 与交互回调保持不变。

---

## 🧪 测试覆盖评估

- 新增 `internal/app/ui_shell_and_icon_test.go`（6 个测试函数 / 17 个子测试）：
  - 窗口按钮：800/900/990/1000、长集合名+长环境名、1000+侧栏 360、1440↔800 resize、150% 缩放、默认胶囊宽 800 与 1440 同 zoom 相等、150% 加宽胶囊宽度不倒退；并用 `UnclippedBounds` 校验裁切与 `assertTesterClean` 检查信号追踪。
  - 环境删除：compact/wide 垃圾桶中心与行中心 ≤1 DIP、按钮不小于设计 24×24。
  - 弹窗：历史 960/720/MCP 900 宽度不再被 560 夹紧；历史 resize 往返（UnclippedBounds ≤窗口）；1.25/1.5 缩放下三个操作按钮换行且都在卡片内；Runner 1440→800 后「关闭 Runner」在卡片与窗口内；Mock 设置 compact/wide/resize 页脚在卡片内。
  - 设置：1.1/1.25/1.5 缩放下外观三段宽度 ≥82 布局 DIP 且不越出对话框。
  - 查找：输入框高 ≈ `appControlHeight*zoom`，与关闭按钮中心对齐。
- 既有测试：`TestEnvDialogWidthIsNotClamped`、`TestEnvDialogFollowsResize`、`dialogs_env_delete_test.go`（含 Esc 确认残留、缺失环境、未选中删除、取消后保存、单环境禁用）、`TestGoldenScreens`、`TestSettingsSectionGolden`。
- 基线：全部主 golden（含 overview/request/response/history/mcp/mock/mock-settings/env/transfer/runner/trash/...）及 `settings-{appearance,network,local,about}-{compact,wide}-{light,dark}` 16 张已重录并复跑通过。
- 门禁：`FORCE=1 bash scripts/check.sh` 全绿（static ok / build ok / vet ok / test 全分片通过 / race 889 tests / mygo vet ok，约 78s）。
- 独立验证：Cody 两轮代码审查、Tessa 三轮实测（含 24 个 golden case × 800×520/1440×900 全屏越界扫描、像素墨迹量测、zoom 1.25/1.5 边界）。

---

## ✅ 行动清单（按优先级排序）

| # | 行动 | 负责角色 | 紧急度 | 预期完成 |
|---|------|---------|--------|---------|
| 1 | `git diff --stat` 复核后提交：16 个源码文件、3 个未跟踪测试文件（`ui_shell_and_icon_test.go`、`dialogs_env_layout_test.go`、`dialogs_env_delete_test.go`）、重录的 golden PNG | 开发负责人 | P0 | 本次提交 |
| 2 | 真机启动验证：`go tool mygo dev .`，重点看 800×520 顶栏窗口三键/胶囊名、环境行垃圾桶、150% 缩放设置外观分段与各弹窗缩放 | 测试/QA | P0 | 发版前 |
| 3 | 排期重构 800×520 响应区高度：请求头 252 DIP 导致查找栏掉出、响应正文高 0；同时解决 find 栏极端窗宽可用性 | 架构/前端 | P1 | 下个迭代 |
| 4 | 排期收尾剩余小项：共享 `confirmDialog` 用 `ui.Watch(confirmOpen)` 统一清 `confirmRun/confirmOK`；环境「至少保留一个环境」守卫下沉数据层；环境 850→860 换档阈值调优；175%/200% 超窄密度策略 | 工程保障/架构 | P2 | 后续排期 |

---

## ⚠️ 待完善 / 已知局限

- **800×520 查找栏整体不可见**：`findBar` 固定在响应区、未滚动；该窗高下请求头占 252 DIP、响应区仅约 100 DIP。输入框高度已修为 30.8 DIP（1440×900 实测可见对齐），但最小窗口需要重构响应区高度分配（与下一条同源）。
- **800×520 响应正文高度为 0**：既有垂直分栏/请求头高度问题，本轮未改动，避免影响请求编辑区布局。
- **850→860 换档跳变**：环境弹窗值列 176.8→112.0 DIP（左栏/变量名列同步换档，两侧均不溢出、≥110 设计下限）；属换档固有跳变，未调整阈值。
- **极端缩放**：150% + 800×520 已保证窗口三键可见（品牌整体隐藏）；175%/200% 下顶栏/设置分段在最小窗口仍属超密场景（未承诺），`150%` 下品牌隐藏时左侧留白为 0 的观感、200% 下设置「语言」半列截断记录为已知。
- **历史几何报告**：`HIST_GEOM_REPORT` 2 项（行高 106 为外层日头条叠加统计；URL 宽 84.7 的问题随 960 弹窗修复已消失）；`CTRLUI_GEOM_REPORT` 14 项均为扫描带误收/测试锚点过期，非本轮回归。
- **数据层**：`deleteEnvironmentForSync` 仍允许删空环境（既有行为，UI 层已禁用最后一个环境的删除按钮）；确认弹窗 `confirmRun` 在 Esc/点遮罩关闭后未统一清理（既有共享行为，当前所有入口打开前均重新赋值，无实际误删路径）。

---

## 📚 数据来源 & 成员产出索引

- Cody（代码审查师）审查报告：第一轮全界面 8 项确定问题 + 1 项疑似；第二轮 B1/B2/B3 复核；最终聚焦复核 PASS（仅 `appBrandHideWidth` 590→637 一项小修，已落实并加单调性断言）。
- Tessa（测试专家）实测报告：第一轮全 goldenCases×双尺寸全屏越界/输入框/图标实测（P0-1 窗口按钮、P0-2 查找栏、P1-1 垃圾桶对齐、P1-2 查找框高度）；第二轮回归（Mock 页脚、垃圾桶字号过冲 18→14）；最终回归（顶栏响应式/弹窗 resize/设置 1.5 缩放、默认胶囊名 117.7/85.7 完整、Runner resize PASS）。
- 主理人甄宇航（工程督导）汇编与代码修复落地：`internal/app/dialogs_env.go`、`app_topbar.go`、`dialogs.go`、`dialogs_history.go`、`ui_controls.go`、`view_mock.go`、`view_runner.go`、`view_mcp.go`、`find_ui.go`、`view_request.go`、`view_error_toast.go`、`app_tabs.go`、`view_tree.go`、`view_overview.go`、`view_response_ui.go`、`view_sync_sidebar.go`、`export_scope.go`、`view_tree_native.go`、`dialogs_settings_panes.go`、`locale_en.go`；测试 `ui_shell_and_icon_test.go`、`dialogs_env_layout_test.go`、`dialogs_env_delete_test.go`；基线 `testdata/golden/*` 与 `settings-*`。

---

> 本报告由工程保障团队 AI 协作生成，关键决策请由人类工程负责人复核。
