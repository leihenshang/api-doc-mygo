# mygo 版本 UI 优化 · 总览

> 本目录是 `api-doc-mygo` **界面优化工作**的唯一入口：按模块归档每块界面的设计产物、实现规格与验收门禁，并在本页跟踪进度。
> 与同级的 [`api-doc-mygo功能完善计划/`](../api-doc-mygo功能完善计划/README.md) 分工：那边管**功能任务**（248 项），这边管**界面视觉与一致性**（设计→交付→验收）。

---

## 1. 目录结构

```
mygo版本ui优化/
├── README.md                          ← 本页：总览 + 进度 + 索引
├── UI设计到项目落地流程.md             ← 可复用的 7 阶段流程手册
├── 流程Skill化分析.md                  ← 流程能否沉淀为 skill 的分析与拆分方案
└── modules/                           ← 按界面模块归档
    ├── 01-设置页/                     ← 设置模块（视觉定稿 + 门禁 + 实现中）
    │   ├── settings-page.html         ← 定稿视觉基准（浏览器打开即最终外观）
    │   ├── 设置页-MyGo原生UI实现规格.md ← 主要依据：改什么/改哪里/用什么 API
    │   ├── 任务清单与验证说明.md        ← to-do（T0–T12）+ 验收标准
    │   └── verify-settings.sh         ← 一键验收脚本
    ├── 02-集合概览页/                 ← 集合概览模块（视觉定稿 + 规格 + 门禁，待实现）
    │   ├── collection-overview.html   ← 定稿视觉基准（右下角「修正对照 · 22 项」抽屉）
    │   ├── 集合概览页-MyGo原生UI实现规格.md ← 改什么/改哪里/用什么 API
    │   ├── 任务清单与验收说明.md        ← to-do（O0–O6）+ 差距基线与验收命令
    │   └── verify-overview.sh         ← 一键验收脚本
    ├── 03-环境管理/                   ← 环境管理（视觉定稿 + 规格 + 门禁，待实现）
    │   ├── environment-manager.html   ← 定稿视觉基准（左环境列表 + 右变量表格，可交互）
    │   ├── 环境管理-MyGo原生UI实现规格.md ← 改什么/改哪里/用什么 API
    │   ├── 任务清单与验收说明.md        ← to-do（E0–E6）+ 差距基线与验收命令
    │   └── verify-env.sh              ← 一键验收脚本
    ├── 04-请求详情/                   ← 请求详情页（已实现，契约 0/0/0）
    │   ├── request-detail.html        ← 定稿视觉基准（顶栏标签 + URL 行 + 10 分段 + 右侧响应）
    │   ├── 请求详情页-MyGo原生UI实现清单.md ← 差异表 + 尺寸 + 逐块改动 + 字段核对结论
    │   └── verify-request.sh          ← 一键验收脚本
    ├── 05-MCP设置/                    ← MCP 服务设置（已实现，契约 0/0/0）
    │   ├── mcp-settings.html          ← 定稿视觉基准（8 分组卡片 + 审计表）
    │   ├── MCP设置-MyGo原生UI实现规格.md ← 现状 5 子标签 → 单页 8 分组 + 字段映射
    │   └── verify-mcp.sh              ← 一键验收脚本
    ├── 06-请求历史/                   ← 请求历史弹窗（已实现，契约 0/0/0）
    └── 07-响应区重排/                 ← 响应区四分段与三张表（已实现，原型 + 规格）
        ├── history.html               ← 定稿视觉基准（960×720，可交互：切行/筛选/搜索）
        ├── 请求历史-MyGo原生UI实现规格.md ← 15 项差异 + 数据模型改动 + 逐块改动
        └── verify-history.sh          ← 一键验收脚本
```

> **测试文件说明**：一致性测试代码必须留在 `internal/app/`（Go 要求同包），不在本目录。
> 设置页是 `dialogs_settings_*_test.go`（`verify-settings.sh`），概览页是 `view_overview_{spec,geometry,visual}_test.go`（`verify-overview.sh`），
> 请求历史是 `dialogs_history_{spec,geometry,visual}_test.go`（`verify-history.sh`）。

---

## 2. 模块进度总表

| 模块 | 视觉定稿 | 实现规格 | 契约门禁 | native 实现 | 验收 | 状态 |
|---|---|---|---|---|---|---|
| [01-设置页](modules/01-设置页/) | ✅ | ✅ | ✅ 语义+几何+视觉+像素 | ✅ 四分区全部落地 | ✅ 0 项差距（16 张分区基线已生成） | **已验收** |
| [02-集合概览页](modules/02-集合概览页/) | ✅ | ✅ 已写（O0–O6） | ✅ 语义+几何+视觉 | ✅ 已实现（23/23 项） | ✅ 0/0/0 | **已验收** |
| [03-环境管理](modules/03-环境管理/) | ✅ | ✅ 已写（E0–E6） | ✅ 语义+几何+视觉 | ✅ 已实现（29/29 项） | ✅ 0/0/0 | **已验收** |
| [04-请求详情](modules/04-请求详情/) | ✅ | ✅ 已写（12 项差异） | ✅ 语义+几何+视觉 | ✅ 已实现 | ✅ 0/0/0 | **已验收** |
| [05-MCP 设置](modules/05-MCP设置/) | ✅ | ✅ 已写（7 项差异） | ✅ 语义+几何+视觉 | ✅ 已实现 | ✅ 0/0/0（三层强制门禁） | **已验收** |
| [06-请求历史](modules/06-请求历史/) | ✅ | ✅ 已写（15 项差异） | ✅ 语义+几何+视觉 | ✅ 已实现 | ✅ 0/0/0 | **已验收** |
| [07-响应区重排](modules/07-响应区重排/) | ✅ `response-redesign.html` | ✅ 已写 | ✅ 语义+几何+视觉（`verify-response.sh`） | ✅ 已实现 | ✅ 0/0/0 | **已验收** |

**视觉基线**：`testdata/golden/` 下 24 个界面 × 4 张（800×520 / 1440×900 × 明暗）+ 设置页
4 个分区 × 4 张，共 **112 张**。清单、判据、重建流程与踩过的坑见
[视觉基线清单](视觉基线清单.md)；改界面后先 `UPDATE_GOLDEN=1` 重建再逐张目检。

**图例**：✅ 完成 ｜ 🟡 部分完成 ｜ ⏳ 进行中/待办 ｜ ❌ 阻塞

**当前焦点**：设置页按当前实现收敛为**四个分区**（外观 / 网络 / 本地 / 关于）。
MCP 已移入状态栏独立面板，同步不再有全局页（属于每个集合：底栏总览 + 集合概览「同步设置」），
所以设计稿里的「同步」「MCP」两页是历史版本；契约测试、几何分组表、分区像素基线都已同步为四项。
`bash verify-settings.sh` 一键脚本 **exit=0 全绿**（`SETTINGS_ACCEPT=1` 输出「设置页验收通过」），
语义/几何/视觉三层 0 项差距，16 张分区基线（`settings-{appearance,network,local,about}-*`）已生成。
**集合概览页 / 环境管理**同样是 0/0/0：`verify-overview.sh` 与 `verify-env.sh` 均 exit=0，
此前「native 未实现 / 语义 24、46 项差距」的描述已过期。

---

## 3. 各模块详情

### 01-设置页

| 项 | 内容 |
|---|---|
| 范围 | 设置弹窗四分区：外观 / 网络 / 本地 / 关于（MCP 在独立面板；同步属于每个集合） |
| 主要改动 | 移除顶栏模式、外观删 2 项、分组结构重写、顶栏/底栏/导航简化、关于页改造；保留其余全部设置；MCP 与同步两页迁出设置窗 |
| 视觉基准 | `modules/01-设置页/settings-page.html`（定稿，26KB） |
| 实现规格 | `modules/01-设置页/设置页-MyGo原生UI实现规格.md`（408 行，含 API 映射与字段清单） |
| 任务清单 | `modules/01-设置页/任务清单与验证说明.md`（T0–T12 + 四层门禁验收） |
| 一键验收 | `modules/01-设置页/verify-settings.sh`（编译→测试→语义→几何→视觉→像素→汇总） |
| 契约测试 | `dialogs_settings_spec_test.go` / `dialogs_settings_geometry_test.go` / `dialogs_settings_visual_test.go` / `dialogs_settings_golden_test.go` / `dialogs_settings_acceptance_test.go`（在 `internal/app/`） |
| 当前差距 | **0 项**（语义/几何/容器/输入框高度/视觉全部归零，`SETTINGS_ACCEPT=1` 打印「设置页验收通过」） |
| blocker | 无。设计稿里的「同步」「MCP」两页已随功能调整下线；契约测试与 16 张分区基线（4 分区 × 2 尺寸 × 明暗）均已按四分区生成 |

### 02-集合概览页

| 项 | 内容 |
|---|---|
| 范围 | 概览页（固定最左标签）：面包屑/页头、4 张统计卡、常用操作、字段映射+同步两张信息卡、最近使用 |
| 主要改动 | H1 改为集合名+「集合概览」tag、删页头重复计数换「刚刚刷新」、小节「快捷动作」→「常用操作」加蓝竖条、删「打开集合」加「Mock 设置/同步设置」、两信息卡统一 helper、新增「最近使用」 |
| 视觉基准 | `modules/02-集合概览页/collection-overview.html`（定稿，含 22 项对照抽屉） |
| 实现规格 | `modules/02-集合概览页/集合概览页-MyGo原生UI实现规格.md`（差异表 + 容器尺寸 + 逐块清单 + 组件映射 + 代码骨架） |
| 任务清单 | `modules/02-集合概览页/任务清单与验收说明.md`（O0–O6 + 基线 + 验收命令 + 硬性约束） |
| 一键验收 | `modules/02-集合概览页/verify-overview.sh`（编译→基础测试→语义→几何→视觉） |
| 契约测试 | `view_overview_spec_test.go` / `view_overview_geometry_test.go` / `view_overview_visual_test.go`（在 `internal/app/`） |
| 当前差距 | **0 / 0 / 0**（`bash verify-overview.sh` exit=0；语义/几何/视觉三层全绿） |
| blocker | 无。23/23 项已落地，「最近使用」按 `tabs+history` 方案实现 |

### 03-环境管理

| 项 | 内容 |
|---|---|
| 范围 | 环境管理弹窗：左环境列表 + 右变量表格 |
| 主要改动 | 删「当前环境下拉 / 新建、重命名、删除三段式 / 变量录入三件套」，改左栏列表（行内删除 + 虚线新建）+ 右栏表格（表头带浅灰底）；弹窗 720→900（新增 `envModal`，不动共享 `appModal`） |
| 视觉基准 | `modules/03-环境管理/environment-manager.html`（900×442，可交互） |
| 实现规格 | `modules/03-环境管理/环境管理-MyGo原生UI实现规格.md`（差异表 + 容器尺寸 + 逐块改动 + 组件映射 + 骨架） |
| 任务清单 | `modules/03-环境管理/任务清单与验收说明.md`（E0–E6 + 基线 + 命令 + 6 条硬约束） |
| 一键验收 | `modules/03-环境管理/verify-env.sh`（编译→基础测试→语义→几何→视觉） |
| 契约测试 | `dialogs_env_spec_test.go` / `dialogs_env_geometry_test.go` / `dialogs_env_visual_test.go` |
| 当前差距 | **0 / 0 / 0**（`bash verify-env.sh` exit=0；语义/几何/视觉三层全绿） |
| blocker | 无。29/29 项已落地；上移/下移按规格放在 hover 次要区 |

**实现方入口**：

```bash
cd modules/01-设置页
bash verify-settings.sh
```

---

### 04-请求详情

| 项 | 内容 |
|---|---|
| 范围 | 请求详情页：概要行、URL 行、10 个分段（参数/请求体/请求头部/认证/响应字段/变量/脚本/断言/文档/请求设置）、右侧响应面板 |
| 主要改动 | 表格组件统一（外框+浅灰表头+34 行高+透明边框输入）；分段 tab 加下划线与圆点；请求体改「原文/字段表格」分段切换；**请求设置由弹窗改为第 10 个分段**；URL 行 ⋯ 菜单精简为 4 项、保存改末尾图标；响应字段复用已有 `RespDoc` |
| 视觉基准 | `modules/04-请求详情/request-detail.html`（1120×740，9 分段可交互） |
| 实现清单 | `modules/04-请求详情/请求详情页-MyGo原生UI实现清单.md`（差异表 + 尺寸 + 逐块勾选 + 字段核对结论 + 3 处取舍） |
| 契约测试 | `view_request_spec_test.go` / `view_request_geometry_test.go` / `view_request_visual_test.go`（基线 38/6/2） |
| 一键验收 | `modules/04-请求详情/verify-request.sh`（编译→基础测试→语义→几何→视觉） |
| blocker | `另存为` 移除后需另找入口（建议集合树右键）；`contentType` 编辑已定只留在「响应字段」分段，`responseTypeBar` 降级为只读 |

### 06-请求历史

| 项 | 内容 |
|---|---|
| 范围 | 请求历史弹窗：标题栏、筛选栏、左侧按日分组列表、右侧详情（请求信息/请求体/响应头/操作） |
| 主要改动 | 弹窗 720→**960**（新增 `historyModal`，不动共享 `appModal`）；删「共 N 条…」说明行改条数徽标；**删「显示全部根」Checkbox 改集合下拉**；列表改两行式 + 按日分组；详情拆四分区；请求体 JSON 美化 + 代码块；响应头两列对齐；操作贴底 |
| **数据模型改动** | `historyAllRoots bool` → **`historyRootFilter string`**（`""`=全部集合）；`historyInRoot` → `historyInScope`；新增 `historyScopes()` + `historyScopeLabels()`。**默认从「只看当前根」改为「全部集合」** |
| 视觉基准 | `modules/06-请求历史/history.html`（960×720，可交互：切行/下拉筛选/搜索过滤） |
| 实现规格 | `modules/06-请求历史/请求历史-MyGo原生UI实现规格.md`（15 项差异 + 尺寸 + 逐块改动 + 组件映射） |
| 契约测试 | `dialogs_history_{spec,geometry,visual}_test.go`（基线 0/0/0） |
| 一键验收 | `modules/06-请求历史/verify-history.sh`（6 步：编译→基础→语义→几何→视觉→控件高度） |
| 验收结果 | `bash verify-history.sh` **exit=0**；反向验证：去掉选中底色→视觉红（0.03<0.35）、行高改 60→几何红，均 exit=1 |
| 备注 | 收尾时把 i18n 两个门禁的扫描范围从 `internal/app/*.go` 扩到**整个模块**：store/send/model 也翻译自己的文案，旧范围把它们的 1368 个 key 当"不存在"、又把 95 个在用 key 误判成 stale。扩范围后 stale 从 95 → 3（已删），缺英文 0 |

## 4. 通用流程与复用

- **怎么做**：[UI设计到项目落地流程.md](UI设计到项目落地流程.md) — 7 阶段（盘点→评审→原型→交付→门禁→实现→归档）的目标/产出/质量门、环境约束、反模式清单、复用 checklist。
- **能否自动化沉淀**：[流程Skill化分析.md](流程Skill化分析.md) — 分析结论与拆分方案。
- **已落地的 skill**（项目级，仅本项目可用，路径 `api-doc-mygo/.workbuddy/skills/`，随仓库提交）：

  | Skill | 用途 | 对应阶段 |
  |---|---|---|
  | `ui-to-native-delivery` | 7 阶段编排主入口（v0.3.0：含缩放口径与复合控件字号） | 全程 |
  | `native-ui-contract-test` | 三层一致性测试生成（语义/几何/像素；v0.3.0：容器 DIP + 控件等高 + 高缩放小屏） | 阶段 4 |
  | `html-visual-mock` | 单文件 HTML 原型 + 浏览器验证 | 阶段 2 |

  三者均已通过 skill 官方结构校验（frontmatter 含 `agent_created: true`，references 引用路径全部有效），且**未写入系统目录** `~/.workbuddy/skills/`。
- **新增模块时**：在 `modules/` 下建 `NN-模块名/`，套用设置页的 4 文件结构，并在本页 §2 加一行进度。

---

## 4.1 跨模块约定：单行控件高度

MyGo 没有「控件高度」这个概念，三类录入控件的默认高各不相同（实测）：

| 控件 | 默认来源 | 默认高 |
|---|---|---|
| `TextInput` | `Padding(Space(1.5), Space(2.5))`，无 Height | 34.1 |
| `Select` | Button 样式 + chevron | 39.6 |
| `NumberInput` 的 −/+ | `Padding(Space(1), Space(2))` | 30.8 |

同一行并排就会参差。统一口径（`ui_metrics.go`）：

```go
appControlFrame   = 30.8  // Button/Select 设 Height(appControlHeight) 后的实测外框
appTextLineHeight = 19.8  // FontSize(12) 的单行行高
appControlPadY    = (appControlFrame - appTextLineHeight - 2) / 2  // 4.5
appTabHeight      = 34     // 传给 Height() 的值
appTabFrame       = 37.4   // ButtonBase 实际画出来的外框（34 + 内建 padding）
```

四条落地规则：

1. **单行输入框**一律 `singleLineInput(c, &v)`（`ui_controls.go`），它给对称 padding。
   **不要写 `.Height()`**：Height 是内容高语义，文字从 padding-top 起排，剩余空间全落到下方，
   实测墨迹偏 +4.2 DIP（框内看着贴底）。对称 padding 的写法是 +0.2。
2. **下拉** 用 `.Height(appControlHeight)`；**按钮**（保存/发送等）同样。
3. **数字步进**用 `a.numberStepper(...)`（`ui_stepper.go`），不要用 `ui.NumberInput`：
   后者内部三个子件各自排版，外部 `Height()` 压不到按钮。
4. **弹窗 footer / 面板工具行的按钮**用 `controlButton` / `controlPrimaryButton`（`ui_controls.go`），
   不要直接写 `ui.Button` / `ui.PrimaryButton`：两者默认分别是 **39.6** 和 **37.4**，并排时
   主按钮反而矮 2.2 DIP、低 1.1 DIP。
5. **分段标签**一律 `sectionTab(...)`，行高用 `Height(appTabHeight)`。`ui.Tabs` 的内部 padding
   把每个标签钉在 41.8 且无法压缩（设 Height 只会把外框压小、标签画到框外），所以响应面板
   也换成同一套自绘标签（37.4）。**窗口顶部的标签条同理**：行高用 `appTabFrame`（37.4），
   标签用 `Height(appTabHeight)`（34）。原来两者都写 38，标签实际画 41.8，比所在的行高 3.8 DIP、
   还盖住下一行；选中态的下划线要画在**标签本身**上，画在外层 `Row` 上会让该标签内容框缩 2 DIP、
   顶边比别的标签高 1.1。
6. **例外（刻意的小尺寸，不要统一）**：请求表格内的单元格输入框 `Height(26).Padding(2,8).FontSize(11.5)`、
   请求概要行 `softField`、多行 `ui.TextArea`、markdown 工具栏的图标按钮（`Padding(4,9).MinWidth(30)`）、
   欢迎页的英雄按钮（首屏唯一 CTA，刻意更大）。

**门禁**：`CTRLUI_GEOM_ENFORCE=1 go test . -run '^TestControlHeights$'`（默认 skip）。
检查 **7 个场景**（设置·本地 / 请求 URL 行 / 请求认证 / 另存为 / 打开集合 / 分享 / 响应工具栏+分段）
里控件的高度、同行基线、**文字墨迹是否居中**，以及分段标签的高度与顶边齐平。
已接入全部 5 个模块的 `verify-*.sh` 第 6 步，跑模块脚本即会带上。

**为什么单独测「居中」**：`ui.TextInput(...).Height(appControlHeight)` 的外框**凑巧也是 30.8**，
与正确写法高度完全一样，只有墨迹位置不同（+4.2 vs +0.2）。只测高度抓不到这种回退。

**两个 MyGo 的坑（都会让"看起来对"的写法坏掉）**：

- `ButtonBase` 的 `Height()` 是**内容高**，外框 = 请求值 + ~3.4。所以 `Height(34)` 画出 37.4，
  写死 34 的行高会溢出 3.4 DIP。凡是要对齐，断言比外框、代码传请求值（见 `appTabHeight/appTabFrame`）。
- 给自定义 tab 加 `.Selected(true)` 会把选中项画成**实心 accent 块**（文字被盖住）；加 `.Selectable()`
  会让 MyGo 把它当列表项，点击报 `"is not the input target"` 且永不触发。选中态只靠下划线表达。

**约定下沉位置**（改口径要同步改这几处，否则会重新出现不一致）：

| 位置 | 内容 |
|---|---|
| `ui_metrics.go` | `appControlFrame/appTextLineHeight/appControlPadY` 常量与推导 |
| `ui_controls.go` / `ui_stepper.go` | `singleLineInput` / `numberStepper` / `controlButton` / `sectionTab` 实现 |
| `api-doc-mygo/AGENTS.md` 硬规则 21 | 给 AI 的项目级约束 |
| `.workbuddy/skills/ui-to-native-delivery`（本仓库内） | 规格模板 P0-0「控件高度口径」+ 规则 10/11 |
| `.workbuddy/skills/native-ui-contract-test`（本仓库内） | 规则 14/15/16 + `assertion-patterns.md` §3c |
| `.workbuddy/skills/html-visual-mock`（本仓库内） | 原型侧规则 6/7/8（轮廓、等高、分段溢出复验） |

---

## 4.2 弹窗：宽度分三档，空态也要有出口

过去所有弹窗都是 720（外框 792），单字段的另存为、重命名也占这么宽，右边整片空白，看起来像没做完。
现在按内容分三档（`dialogs.go`）：

```go
appDialogNarrow = 440  // 一个字段、一句提问：另存为 / 新建文档 / 新建分组 / 重命名 / 确认 / 查找 / 占位
appDialogMedium = 600  // 一行表单或短列表：分享 / 导入导出 / 同步 / 关于 / 快捷键
appDialogWide   = 720  // 表格与多列列表：字段映射 / Mock / Runner / 回收站 / 命令面板
```

`appModalAt(c, &open, appDialogMedium, body)`；不写宽度就是 720。

**空态必须有 footer**。同步、回收站、文档生成这三个弹窗原来在「未打开集合 / 没有目录 / 没选请求」的
分支里直接 `return`，把 footer 一起跳过了 —— a11y 树里一个按钮都没有，只能按 Esc 或点遮罩关闭。
现在把 footer 抽成 `closeRow()` 闭包，空态分支也调用它；文案（「内置示例集合没有目录」）照旧。

**次要动作不要放主按钮位**。查找弹窗原来把「完成」（关闭）做成满宽蓝色主按钮，而真正有用的
「上一处/下一处」是描边小按钮。现在整行右对齐：`上一处 下一处 … 关闭`，退出是普通按钮。

---

## 4.3 列表优先做成表格（Runner）

Runner 原来是「左边 380 宽的请求列表 + 右边结果列」，没跑过时右半张卡片全空，同一个请求名还写两遍。
现在是一张表：表头（全选 / 方法 / 请求 / 结果 / 耗时）+ 每行同一组列 + 失败原因缩进在行下方。
列宽 `24 / 52 / grow / 150 / 64`，行高 34，表格带 1px 外框、表头浅底。

两个细节：

- **勾选框命中区**：`ui.Checkbox` 带文字标签时是 24.2 高，**空标签只有 16**。表格里用列宽 24 时
  加 `.Padding(4)` 把命中区抬到 24，视觉仍是 16 的小方块。
- **未运行的行显示 `—`**，而不是整列空着；状态与断言数在同一格（`200 · 3/3`），失败时 `422 · 1/3` 红色。

---

## 5. 维护约定

1. 本页是 UI 优化工作的**唯一进度入口**，状态以这里为准。
2. `modules/` 每个模块自包含：视觉基准 + 规格 + 任务 + 验收脚本，四件套齐全才算「视觉与交付就绪」。
3. 契约测试代码放 `internal/app/`，由脚本调用；文档目录只放规格与脚本。
4. 视觉方案改动先进独立变体截图对比，定稿后才更新模块的 `settings-page.html`。
5. 像素基线生成前必须先过语义+几何门禁并人工看 PNG，防止把错误布局锁死。

---

## 6. 变更记录

| 日期 | 变更 |
|---|---|
| 2026-12-04 | 建立总览；设置页产物从平铺目录重组为 `modules/01-设置页/`；新增流程手册与 skill 化分析；修正所有路径引用并验证一键脚本可用 |
| 2026-12-04 | 将 skill 化分析的结论落地为 3 个项目级 skill（`ui-to-native-delivery` / `native-ui-contract-test` / `html-visual-mock`），写入 `.workbuddy/skills/` 并通过官方校验 |
| 2026-12-04 | 新增 `modules/02-集合概览页/collection-overview.html`（16 项逐条修正对照 + 交互原型） |
| 2026-12-04 | 02 模块补齐 native 四件套：实现规格（O0–O6）、三层契约测试（基线 24/6/4）、`verify-overview.sh`；HTML 对照清单扩到 22 项 |
| 2026-12-04 | 新增 03-环境管理原型：把「新建/重命名/删除 + 变量输入行」的垂直流改为「左环境列表 + 右变量表格」，用 MyGo token 着色 |
| 2026-12-04 | 03 模块补齐 native 四件套：实现规格（E0–E6）、三层契约测试（基线 46/4/4，反向验证可归零）、`verify-env.sh` |
| 2026-12-04 | 新增 04-请求详情原型：顶栏标签 + URL 行（变量高亮）+ 9 分段（参数/请求体/请求头部/认证/响应字段/变量/脚本/断言/文档）+ 右侧响应空态，与 `view_request.go` 的 Section 0..8 一一对应 |
| 2026-12-04 | 04 补实现清单：11 项差异 + 表格/分段尺寸 + ⋯ 菜单精简为 4 项 + 字段核对结论（响应字段复用 `RespDoc`，勿新增） |
| 2026-12-04 | 新增 05-MCP 设置原型：参考 wails 版 `SettingsDialog.vue` 的 MCP 分区（服务/工具组/交互授权/授权清单/工作区/鉴权/示例/审计），用 MyGo token 重绘 |
| 2026-12-04 | 05-MCP 设置落地：5 子标签弹窗改为单页分组卡片；语义/几何/视觉三层门禁 `MCPUI_*_ENFORCE=1` 全绿 |
| 2026-12-04 | 05 补实现规格 + 三层契约（34/0/2）+ `verify-mcp.sh`：5 子标签改单页 8 分组，工具组/集合白名单由逗号文本改勾选，字段全部复用 `prefs.MCP*` |
| 2026-12-04 | 新增 06-请求历史：视觉定稿（960×720）+ 实现规格（15 项差异）+ 三层契约 + native 实现；「显示全部根」改集合下拉，数据模型 `historyAllRoots` → `historyRootFilter` |
| 2026-12-04 | 补录「容器级尺寸」到规格/任务/测试/skill；实现方两轮改造后 49+9 项归零，补 1280×720 小屏场景与输入框等高断言，skill 升 v0.3.0 |
| 2026-12-05 | 同步与 Mock 同构：底栏总览（每集合开关+绑定状态）、概览为详细设置、移除全局设置里的同步页、暂停时禁用执行与树徽标改「同步已暂停」 |
| 2026-12-05 | 底栏 Mock 改为总览：已启用/未启用分组 + 每行开关与请求数；同名集合标签带目录区分 |
| 2026-12-05 | Mock 分层：底栏只留开关，集合级设置（路由预览 + 规则编辑）进概览「Mock 设置」；修清除规则不落盘的 bug |
| 2026-12-05 | 集合树测试：排序三态/筛选递归匹配/展开状态/搜索自动展开（修 bug）/新建文档/重命名/删除到回收站/Ctrl 多选批量删除 |
| 2026-12-05 | 界面操作实测 API：参数/请求体/表单/请求头/认证/响应字段/非 200/断言共 10 条；修参数重复发送与断言提示文案 |
| 2026-12-05 | send 包基础请求测试：方法/参数/请求头/四种请求体/多部分上传/认证/变量/超时/重定向/TLS，响应解析/二进制/截断/连接失败/断言语法（29 条，覆盖率 44.2%） |
| 2026-12-05 | 参数表与地址栏改为双向自动跟随，移除「URL → 参数 / 参数 → URL」两个按钮 |
| 2026-12-05 | MCP 多集合：同名报歧义、逐集合只读（config 持久化）、写校验移到包装器、list_collections 带 writable |
| 2026-12-05 | 历史记录 URL 与参数：单发记实际 URL + 参数表（封顶 200 项/64KB），批量记拼接地址；详情新增请求参数表与批量地址列 |
| 2026-12-05 | 历史记录补来源：谁/方式/操作/汇总；单发一条、批量一条汇总（逐条明细进正文）；MCP 的 list/get_history 一并返回 |
| 2026-12-05 | MCP 端到端实测（建请求/建文档/发送/保存响应）+ 参数表单自动写回 URL（原先需手动点按钮） |
| 2026-12-05 | MCP 契约测试（40 工具形状/空参数/写开关/授权/JSON-RPC 派发）+ 传输与审计测试；修 send_request/run_collection 绕过写开关 |
| 2026-12-05 | 体检修：Runner/palette 在 520 高下底栏越出卡片、对比框过高、查找条与弹窗重复；Runner 基线补断言数据 |
| 2026-12-05 | 下拉选中项改用框架勾选（原「● 」前缀）；底栏/顶栏与行内删除图标换成贴义的垃圾桶/Cookie/服务器/插头/分栏 |
| 2026-12-05 | B 扩到 22 屏 88 张（新增 fieldmap/share/transfer/mock/cookiejar），补《视觉基线清单》；C 落地：Runner 断言汇总、历史「对比上一条」行级 diff、查找范围（正文/响应头/全部） |
| 2026-12-05 | 07 补三层契约 + `verify-response.sh`；02/03 清单各 23/29 项回填、README 状态表转「已验收」；golden 从 8 屏扩到 17 屏（新增 env/runner/trash/docgen/find/bulk/about/palette/shortcuts），并因此抓到环境弹窗 900 宽在 800 窗口被裁 |
| 2026-12-05 | 收尾三批：命令面板半行/参数表启用列头/批量编辑占位；历史逐条断言 + Cookie 入口归一；命中行淡底、窄窗 45/55、关于弹窗按钮合并 |
| 2026-12-05 | 07 响应区重排落地：四分段（正文/响应头/Cookie/断言）、状态行 pill+图标、工具行 7→3、响应头/Cookie/断言三张同款表格、正文行号；`Result.Assertions` 记录逐条断言 |
| 2026-12-05 | 打开集合改为直接调系统目录选择器（删掉中间的目录输入弹窗，菜单里重复的「新建集合…」一并去掉）；顶部品牌标题 20→16；历史的方法徽标与详情徽标改 Row 居中 |
| 2026-12-06 | 按当前实现同步设置页说明：设置窗只剩四分区（外观/网络/本地/关于），MCP 在独立面板、同步在集合概览；契约测试/几何分组/分区基线全部改为四项 |
| 2026-12-06 | golden 重建：24 屏 × 4 + 设置页 4 分区 × 4 = 112 张；`cookiejar` 改为固定 Cookie 夹具（原来读开发者真实 `cookies.json`，基线会随人变） |
| 2026-12-06 | 修正 01–05 验收脚本：`go test .` 在按领域拆包后是 no-op，改 `./internal/app`；`~/.vfox-env.sh` 改为存在才加载；七个脚本重跑全部 exit=0 |
| 2026-12-06 | 界面改用内置 HarmonyOS Sans SC 子集（不再依赖系统字体），112 张基线整批重拍并抽查；历史详情滚动区加上高度上限，长内容不再画到状态栏上 |
| 2026-12-06 | 项目 README 更新功能清单与「已知限制」（同步/导入导出/分享/树拖拽多选等旧限制已不成立）；视觉基线清单从 22 屏改为 24 屏 + 设置 4 分区 |
