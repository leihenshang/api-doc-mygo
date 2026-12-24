# 环境变量面板「新建环境」输入框的 ESC 两级取消与 x 取消按钮

**日期**：2026-12-24
**工作流**：工作流 1 · 综合代码审查（含交互缺陷修复与验证）
**参与成员**：Tessa（测试专家）产出回归测试；Cody（代码审查师）独立审查；主理人 甄宇航 实现与汇编
**代码仓库**：`d:\project\zq\api-doc-go\api-doc-mygo`（改动未提交）

---

## 📌 TL;DR（执行摘要，3-5 行）

- 整体结论：已实现「环境变量」弹窗左侧「+ 新建环境」内联输入框的 ESC 两级取消与尾部 x 取消按钮；审查师提出的 3 项合并前建议（Esc 连发守卫、清空顺序、焦点恢复）已全部落实，8 条回归测试通过，环境弹窗语义/几何/视觉契约与截图基线全绿。
- 严重度分布：🔴严重 1 项（原缺陷，已修） / 🟠高 0 项 / 🟡中 0 项 / 🟢低 0 项。
- 阻塞 / 非阻塞：无阻塞；全量测试有 3 项既有失败（mcp/about 截图基线在容忍度边缘、同步 e2e 缺测试数据、拉取重试断言），改动前同样失败，与本次无关。
- 主要改动：`internal/app/dialogs_env.go`、`internal/app/app.go`、`internal/i18n/locale_en.go`；新增测试 `internal/app/dialogs_env_new_test.go`。

---

## 🎯 核心结论卡片

| 项目 | 内容 |
|------|------|
| 整体评级 | 🟢 通过（可交付） |
| 阻塞项数量 | 0 |
| 关键行动项 | 3 条 |
| 建议下一步 | 复核 diff 后提交；补跑一次全量门禁；按需补空名/重名回车用例 |

---

## 🐞 原缺陷与修复

| # | 严重度 | 类别 | 位置 | 问题描述 | 修复 | 状态 |
|---|--------|------|------|---------|------|------|
| 1 | 🔴严重 | 交互 | `internal/app/dialogs_env.go` | 「+ 新建环境」展开为内联输入框后，按 Esc 走 `ui.Dialog` 的 layer dismiss 直接把整个环境弹窗关掉；尾部也无取消操作，不想新建时只能整窗关闭 | Esc 改为弹窗层统一处理（见下），尾部加 `iconbuttonGhost(iconClose, T("取消新建环境"), T("取消输入"))`，新增 `envCancelNew()`；新增焦点恢复 `envNewFocusWanted` | ✅ 已修 |

### 两级取消的行为契约

- **Esc，输入框打开**：只收起输入框，「+ 新建环境」按钮回来，弹窗保持打开，`EnvOrder` 不变。
- **Esc，输入框未打开**：保持原有行为，关闭环境弹窗。
- **Esc 按住不放**：第一次按下只取消输入框，键盘连发事件不再穿透去关弹窗（`ui.Current().ShortcutRepeated()` 守卫）；松开后再次按下才关弹窗。
- **焦点在弹窗内别处**（如右侧「环境名」）：Esc 同样先取消输入框，不关弹窗。
- **尾部 x**：点击取消输入，弹窗保持打开、不创建环境。
- **回车**：照旧创建环境（回归用例覆盖）。
- **取消后的焦点**：回到变回来的「+ 新建环境」按钮，键盘操作位置不丢。
- **再次打开**：输入框为空（取消时清空 `envNewName`；打开顺序改为「先清后开」）。

### 实现要点（`internal/app/dialogs_env.go`）

- Esc 处理上移到 `envModal`（弹窗层，整个弹窗期间始终存在），而不是挂在 `ui.Show` 的输入分支上：挂在分支上时，第一次按下后分支即随 `envNewOpen` 关闭而销毁，守卫失效，按住 Esc 的连发仍会关掉弹窗（已实测复现）。
- 判断顺序：`ShortcutRepeated()` → 输入框开着则仅取消（重复事件直接返回）；输入框关着则仅在非重复时 `open.Set(false)`。
- 输入行加 `s.Height(envRowHeight)`、`s.Padding(0, 6)`，输入框补 `s.MinWidth(0)`，使 x 的右边缘与环境行删除叉对齐（296.3），两个分支切换不跳动。
- 焦点恢复用普通字段 `envNewFocusWanted` + `AutoFocus()` / `AfterFrame(b.Focus())`，而非 `FocusBind` 信号：弹窗会因语言切换整体重建而输入框分支不变，`FocusBind` 同值重复绑定会 panic（实测触发 `ui: FocusBind value bound twice to one signal`）。

---

## 🧪 测试覆盖评估（Tessa 产出，8 个用例）

`internal/app/dialogs_env_new_test.go`，每个用例末尾 `assertTesterClean`：

| 用例 | 覆盖点 |
|------|--------|
| `TestEnvNewEscCancelsFieldFirst` | Esc 先取消输入框、弹窗仍在；第二次 Esc 才关弹窗 |
| `TestEnvNewEscDiscardsTypedText` | 输入 qa 后 Esc：丢字、不建环境、重开为空 |
| `TestEnvNewCrossCancelsField` | 尾部 x 存在且在输入框右侧；点击后取消、不关弹窗、不建环境 |
| `TestEnvNewEscClosesDialogWhenFieldClosed` | 输入框未打开时 Esc 仍关弹窗（原有行为） |
| `TestEnvNewEscCancelsFieldWithFocusElsewhere` | 焦点移到「环境名」后 Esc 仍只取消输入 |
| `TestEnvNewEnterCreatesEnvironment` | 回车创建环境回归 |
| `TestEnvNewEscRepeatDoesNotCloseDialog` | Esc 连发（KeyPress → KeyRepeat ×2）不关弹窗；松开后新按下才关 |
| `TestEnvNewCancelRestoresButtonFocus` | 取消后焦点回到「+ 新建环境」按钮（含 Space 反证） |

- 基线复现：回退实现后 `-run TestEnvNew`，4 个用例按预期失败（Esc 关掉整个弹窗、尾部无取消按钮）；恢复实现后 8/8 通过。
- 既有契约：`ENVUI_SPEC_ENFORCE=1`、`ENVUI_GEOM_ENFORCE=1`、`ENVUI_VISUAL_ENFORCE=1` 下 `TestEnvSpec`、`TestEnvGeometry`、`TestEnvVisual` 通过；`TestGoldenScreens/env-*` 四张基线通过；`TestUILanguageSwitchesInPlace` 通过。
- 门禁：`gofmt` 干净、`go build ./...` 通过、`go tool mygo vet .` 无告警、`go test ./internal/i18n` 通过（新增「取消新建环境」「取消输入」两条英文词条）。
- 布局量测：1180×800 与 800×520 下，输入框+x 的右边缘与环境行删除叉右边缘一致（296.3 / 188.1），未引入溢出。

---

## 🔍 独立审查结论（Cody）

结论 **Approve（附条件）**：方案正确、生命周期对、i18n 与无障碍命名沿用既有约定。提出的处理项均已落实：

| # | 问题 | 严重度 | 处理 |
|---|------|--------|------|
| 1 | Esc 自动连发会让两级取消一步到底 | 中 | ✅ 已修（守卫移到弹窗层，实测按住不关弹窗） |
| 2 | 打开顺序 `Set(true)` 再清名依赖重建时序 | 低 | ✅ 已修（先清后开） |
| 3 | 取消后焦点无归处，Tab 落到标题栏关闭叉 | 中 | ✅ 已修（焦点回到按钮） |
| 4 | 输入行无内边距，x 比环境行删除叉外凸 6.5 DIP、两分支高差 4.4 DIP | 可维护性 | ✅ 已修（加 Padding/Height 对齐） |
| 5 | `s.Grow(1)` 缺 `s.MinWidth(0)` | 可维护性 | ✅ 已补 |
| 6 | 其余关闭点只 `Set(false)` 不清名，留陈旧新建名 | 可维护性 | 📝 记录（本轮未改：打开时已先清空，行为上无残留；后续可收口为 `envNewClose()`） |
| 7 | Tooltip「取消」与底栏「取消」同名（读屏冗余，无测试歧义） | 无障碍 | ✅ 已改为「取消输入」 |

---

## ✅ 行动清单

| # | 行动 | 负责角色 | 紧急度 | 预期完成 |
|---|------|---------|--------|---------|
| 1 | 复核 `git diff`（`dialogs_env.go`、`app.go`、`locale_en.go`、`dialogs_env_new_test.go`）后提交 | 开发负责人 | P0 | 本次 |
| 2 | 补跑一次 `FORCE=1 bash scripts/check.sh` 全量门禁（含 race、截图基线） | 开发负责人 | P0 | 提交前 |
| 3 | 按需补两条边界用例：空名回车、重名回车（Tessa 已记录为未覆盖） | 测试 | P2 | 后续 |

---

## ⚠️ 待完善 / 已知局限

- **未覆盖的边界**：输入框为空回车（应由 `createEnvironment` 报「环境名不能为空」并留在弹窗）、输入已存在名回车（应报已存在）——本轮未加断言。
- **窄窗 / 高缩放**：800×520 的布局已实测，但未写成断言；175%/200% 缩放未测。
- **陈旧新建名**：`envDelete`、`envSave`、footer 取消等关闭点只 `Set(false)` 不清 `envNewName`（打开时已先清空，无可见残留；审查建议后续收口）。
- **全量测试既有失败**：`TestGoldenScreens/mcp-*`、`about-compact-dark`（像素差 18.3%–18.7%，容忍度 18%）、`TestSyncE2EDualDeviceScaffold`（缺 `.doc/ui_reference/demo-collection`）、`TestPullPerItemWriteFailureRetries`。改动前后一致。

---

## 📚 数据来源 & 成员产出索引

- Tessa（测试专家）：`internal/app/dialogs_env_new_test.go`（8 个用例、辅助函数 `envNewOpenField`/`envNewFieldShown`/`envNewButtonShown`/`envNewDialogShown`/`envNewOrder`）。
- Cody（代码审查师）：独立审查报告 7 项发现（1 中高连发、1 中焦点、1 低清空顺序、4 项可维护/无障碍），结论 Approve。
- 主理人甄宇航：`internal/app/dialogs_env.go`（弹窗层 Esc 守卫、x 按钮、`envCancelNew`、`envNewFocusWanted`）、`internal/app/app.go`（`envNewFocusWanted` 字段）、`internal/i18n/locale_en.go`（两条词条）；实测探针验证连发、焦点、布局。

---

> 本报告由工程保障团队 AI 协作生成，关键决策请由人类工程负责人复核。
