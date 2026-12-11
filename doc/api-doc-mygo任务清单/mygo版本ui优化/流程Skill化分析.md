# 流程 Skill 化分析

> 问题：本次「UI 图 → 项目落地」流程能否总结为 skill？
> 结论先行：**可以，但不宜做成一个大 skill；应按「可自动化程度」拆成 1 个主 skill + 2 个可选子 skill，另有一部分必须留在人/文档层，不应 skill 化。**
> 本文给出判断依据、拆分方案与可落地骨架。生成日期：2026-12-04。

---

## 1. 先回答问题：什么样的流程值得做 skill

Skill 的本质是「把一段反复出现、方法稳定、产出可预测的工作封装成可复用指令」。据此设三条判据：

| 判据 | 满足时适合 skill 化 | 不满足时的表现 |
|---|---|---|
| **重复性** | 同类任务会再次发生 | 一次性、只此一回 |
| **方法稳定** | 步骤与判断准则可写死 | 每次靠灵感/审美，没有固定套路 |
| **产出可预测** | 输出格式/验收标准明确 | 结果主观、无法判定好坏 |

用这三条逐段审视本次流程的 7 个阶段：

| 阶段 | 重复性 | 方法稳定 | 产出可预测 | 结论 |
|---|---|---|---|---|
| 0 现状盘点（源码核对字段） | 高 | 高（查 Label/Placeholder/locale） | 高（字段对照表） | ✅ **强候选** |
| 1 UI/UX 评审（P0–P3 分级） | 高 | 中（分级准则可写，但依赖设计判断） | 中（问题清单结构固定，内容靠经验） | ✅ 适合（定准则+清单模板） |
| 2 可视化方案（HTML 迭代） | 中 | 低（审美迭代、多轮取舍） | 低（方案因人而异） | ⚠️ 部分（只固化「验证方法」，不固化「设计过程」） |
| 3 跨栈交付（规格三件套） | 高 | 高（章节结构、API 核对法） | 高（规格 MD + 任务清单 + 脚本） | ✅ **强候选** |
| 4 一致性门禁（三层测试） | 高 | 高（相对断言、三模式、防误报规则） | 高（测试文件 + 差距清单） | ✅ **强候选** |
| 5 实现落地 | 高 | 中（清单驱动，但代码改动因需求而异） | 中 | ⚠️ 交给通用编程 skill 即可 |
| 6 归档跟踪 | 高 | 高（目录结构、进度表） | 高 | ✅ 可并入主 skill |

**总结论**：阶段 0/3/4/6 方法稳定、产出可预测，是 skill 化的核心；阶段 1 适合固化「准则+模板」；阶段 2 的设计_iteration_本质是人的审美决策，强行 skill 化只会得到千篇一律的模板，**只应固化其中的客观验证部分**（溢出检查、截图对比）。

---

## 2. 推荐拆分方案：1 主 + 2 辅 + 1 明确不做

### 🟦 主 skill：`ui-to-native-delivery`（UI 设计到 native 落地的交付编排）

**定位**：编排整个流程的主入口，用户说「把这张设计图/这个界面改进落到项目里」时触发。它不是替人做审美决策，而是**保证流程不漏步、每步产出到位**。

- **触发词**：设计图落地、界面重设计、按图实现 UI、UI 优化交付、把截图改成原生界面
- **输入**：截图 / 视觉稿 / 改进诉求 + 目标项目
- **输出**：三件套交付包 + 一致性门禁 + 模块归档
- **核心流程**（写进 SKILL.md 正文）：阶段 0→1→2→3→4→6 的 checklist，阶段 5 转交编程 skill
- **必须内置的硬规则**（来自本次踩坑）：
  1. 无标签控件先查源码，不猜
  2. 视觉稿与实现分离，禁止移植 CSS
  3. 设计要变成断言，不靠人眼
  4. 门禁默认 skip、显式开关启用
  5. 像素基线最后生成，之前先过语义+几何门禁
- **references/** 挂载：
  - `@references/phase0-field-audit.md` — 源码字段核对法（查 Label/Placeholder/locale 的具体命令与坑）
  - `@references/phase1-review-rubric.md` — P0–P3 分级准则 + 问题清单模板
  - `@references/phase3-delivery-template.md` — 规格三件套的章节结构与给 AI 的 prompt 模板
  - `@references/phase6-archive-structure.md` — 模块目录 + 总览进度表模板

### 🟩 子 skill A：`native-ui-contract-test`（设计一致性测试生成）

**定位**：独立的测试生成器，可单独调用。用户说「给这个界面写一致性测试 / 防止 UI 回退 / 怎么自动验证界面符合设计」时触发。

- **为什么独立**：这套三层测试（语义/几何/像素）与具体 UI 无关，任何 native UI（MyGo / Qt / Flutter 桌面）都能套用，复用价值最高的就是它。
- **输入**：字段清单 + 视觉 token + 目标框架的 UI 测试能力
- **输出**：语义契约 + 几何契约 + 像素基线 + 一键验收脚本
- **核心知识**（本次实证）：
  - 几何断言用**相对关系**（比例/聚类/对齐/区域占比），不用绝对 px
  - 报告模式必须**零误报**才启用（区分「真实差距」与「spec 写错」）
  - 三模式：默认 skip / REPORT 报告 / ENFORCE 门禁
  - 测试自身也要防误报（不依赖动态文案定位控件）
- **references/**：
  - `@references/mygo-tester-api.md` — MyGo `ui.Tester` 的 `Texts/Find/Access/Click/SetLocale` 与 Role 枚举（本次探测所得）
  - `@references/assertion-patterns.md` — 相对断言的写法与阈值选择

### 🟨 子 skill B：`html-visual-mock`（可视化原型与验证）

**定位**：单文件 HTML 原型 + 浏览器自动化验证。用户说「做个界面原型我看看 / 生成可视化方案」时触发。

- **为什么独立**：原型制作是高频独立需求，不一定要走完整落地流程。
- **核心知识**：自包含 HTML（内联 CSS/JS）、结构模板、Playwright 溢出检查（遍历分区比 `scrollHeight/clientHeight`）、变体对比不动画主文件
- **边界**：**明确声明不负责审美设计本身**，只保证原型结构完整、可验证、可交付

### ⬜ 明确不做 skill 的部分

| 环节 | 为什么不做 |
|---|---|
| 具体的视觉设计（配色/间距/字号的最终取舍） | 依赖审美与用户偏好，方法不稳定；本次经 5+ 轮用户反馈才定稿，无法固化为规则 |
| 具体业务代码改动（T1–T12 的执行） | 因需求而异，交给通用编程 skill（如 `dev-god`）+ 本交付包即可 |
| 字段名的事实核对结果本身 | 这是项目数据，不是方法；应留在规格文档，不进 skill |

---

## 3. 三者关系与调用时序

```mermaid
flowchart LR
    U[用户:把这张图落地] --> MAIN[主 skill<br/>ui-to-native-delivery]
    MAIN -->|阶段2 需要原型| MOCK[子 skill B<br/>html-visual-mock]
    MAIN -->|阶段4 需要测试| TEST[子 skill A<br/>native-ui-contract-test]
    MAIN -->|阶段5 实现| CODE[通用编程 skill<br/>dev-god 等]
    MOCK -->|HTML 视觉基准| MAIN
    TEST -->|门禁 + 差距清单| MAIN
    CODE -->|改完的代码| MAIN
    MAIN -->|三件套 + 归档| OUT[交付完成]

    style MAIN fill:#e8f0fe,stroke:#2563eb
    style TEST fill:#fef3e2,stroke:#d97706
    style MOCK fill:#fef3e2,stroke:#d97706
```

主 skill 负责编排与「不漏步」，两个子 skill 提供专项能力，实现环节转交通用编程 skill。这样拆分的好处：
- 单独想「写一致性测试」时不用加载整个主流程；
- 三层测试的领域知识（最值钱的部分）能独立复用与迭代；
- 主 skill 保持轻量，只做流程控制。

---

## 4. 落地建议（如果要真正创建）

**优先级**：先做子 skill A（`native-ui-contract-test`），再做主 skill，最后做子 skill B。理由：A 的知识最稳定、复用价值最高、产出最可验证。

**创建方式**：用户级 skill 放 `~/.workbuddy/skills/<name>/SKILL.md`，结构为：

```
~/.workbuddy/skills/native-ui-contract-test/
├── SKILL.md                          # frontmatter + 核心流程
└── references/
    ├── mygo-tester-api.md
    └── assertion-patterns.md
```

**SKILL.md frontmatter 示例**（遵循本机 skill 规范）：

```yaml
---
name: native-ui-contract-test
description: 为 native UI 生成设计一致性测试（语义契约/几何契约/像素基线/一键验收），把视觉规格变成可执行断言，防止实现回退。当用户要求自动验证界面符合设计、防止 UI 回退、生成 UI 一致性测试时触发。
version: 0.1.0
---
```

**编写要点**（来自 skill-creator 规范）：
1. `description` 写清「做什么 + 何时触发」，触发词要覆盖用户可能的说法；
2. 正文只放「每次都要用」的核心流程，细节拆到 `references/` 按需加载；
3. 把本次的硬规则（零误报、相对断言、基线顺序）写成**强制步骤**，不是建议；
4. 准备 2–3 个测试 prompt 验证触发准确性与产出质量，例如：
   - 「给设置页写一致性测试，防止以后改回单列布局」
   - 「怎么自动检查界面是否还符合设计稿」
   - 「把这个 UI 改动落到 mygo 项目里」

**需要的确认**：创建 skill 会写入用户级 `~/.workbuddy/skills/`，影响所有项目。建议先确认：
- 是否只做子 skill A，还是三个一起做？
- 是否限定本项目专用（放项目级 `.workbuddy/skills/`），还是通用（用户级）？

---

## 5. 一句话回答

> **能总结为 skill，而且值得做**——但要做成「1 个编排主 skill + 2 个专项子 skill」，把最稳定的三层测试知识单独沉淀；视觉审美那部分不要 skill 化，只固化它的客观验证方法。建议从 `native-ui-contract-test` 开始。

---

## 6. 落地状态（2026-12-04 已执行）

三个 skill 已按上述方案创建，采用**项目级**而非用户级（用户要求「放项目中，不放系统目录」）：

```
api-doc-mygo/skills/             ← 仓库根、随 git 提交；原 .workbuddy/skills/ 已迁出并保留
├── ui-to-native-delivery/          # 主 skill（7 阶段编排）
│   ├── SKILL.md
│   └── references/  (4 个：phase0 / phase1 / phase3 / phase6)
├── native-ui-contract-test/        # 子 skill A（三层一致性测试，最高优先级）
│   ├── SKILL.md
│   └── references/  (2 个：mygo-tester-api / assertion-patterns)
└── html-visual-mock/               # 子 skill B（HTML 原型 + 浏览器验证）
    └── SKILL.md
```

- 作用域：项目级 skill，随仓库共享，仅本项目会话可触发；**未写入**用户级 `~/.workbuddy/skills/`。
- 2026-12-11：三个 skill 从被 gitignore 的 `.workbuddy/skills/` 迁到仓库根 `skills/`；
  `.workbuddy/` 按用户要求保留在历史里，不再清理。上文 §4 的 `~/.workbuddy/skills/` 是当时讨论的用户级备选方案，不是当前落点。
- frontmatter 均含 `name` / `description` / `agent_created: true` / `version`。
- 三个 skill 均通过官方 `quick_validate.py` 校验（`Skill is valid!`）；所有 references 引用路径可达。
- 本文 §4 的「需要的确认」问题已由用户答复：三个一起做 + 放项目级。
- 调用关系：主 skill 在阶段 2 引 `html-visual-mock`、阶段 4 引 `native-ui-contract-test`；二者也可独立触发。
