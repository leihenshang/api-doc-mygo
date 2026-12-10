# Mermaid 渲染方案

> 适用对象：维护 `internal/mermaid`（解析 + 布局 + 绘制）的人。
> 背景：mygo 用原生 Painter 自绘 Mermaid 图（不引入 JS 运行时或浏览器内核），当前观感与官方 mermaid.js 有差距。本文档记录差距分析、对齐路线与实施状态。

## 1. 现状与约束

- 架构：`mermaid.go`（解析）→ `mermaid_layout.go` / `mermaid_group_layout.go` / `mermaid_sequence_layout.go`（布局）→ `mermaid_render.go`（绘制）。文档页签与请求「文档」分段预览共用 `Options()`。
- 支持子集：flowchart/graph（TD/TB/LR/RL/BT）、sequenceDiagram、pie。风格指令（`style`/`classDef`）解析时忽略。
- 布局是简化版 Sugiyama：最长路径分层 + 单次前后向中值扫描 + 短分支拉后（对齐汇合点）+ LR 轨道制 + 扇出边车道错开。
- 约束：**不引入 JS 运行时 / 浏览器内核**（包注释明示）；Go 生态无成熟渲染器；ELK（官方 v12 默认）为 Java 系内核，移植代价远超收益。

## 2. 候选路线评估

| 路线 | 结论 |
|---|---|
| A. chromedp / 内嵌浏览器跑 mermaid.js | 效果 100% 官方，但违反无内核约束，体积/启动/稳定性代价大。**否决** |
| B. wazero + QuickJS 跑 JS 引擎 | mermaid.js 重度依赖 DOM/SVG API，纯 JS 引擎跑不起来。**否决** |
| C. Go 现成 mermaid 渲染库 | 无成熟纯 Go 实现（同类项目本质是 headless 浏览器封装）。**否决** |
| D. 离线预编译 SVG（mermaid-cli/kroki 生成，运行时解析 SVG 用 `ui.Path` 重绘） | 最贴近官方的折中，但引入外部工具链依赖与「源码改了要重新生成」的同步问题。**远期可选** |
| E. 原生手绘持续逼近官方 | 保持现有架构，分「皮肤层」（颜色/排版/形状细节）与「布局层」（dagre 级算法）两步走。**采用** |

## 3. 路线一：皮肤层对齐官方（已实施）

目标：用官方 default 主题的公开配色与排版参数做一套「mermaid 主题皮肤」，浅色/暗色各一份，绘制函数不再直接使用应用主题令牌。

### 3.1 官方 default 主题参数（浅色）

| 变量 | 值 | 用途 |
|---|---|---|
| primaryColor | `#ECECFF` | 节点填充（矩形/圆角/菱形/圆形） |
| primaryBorderColor | `#9370DB` | 节点边框 |
| primaryTextColor | `#333333` | 节点文字 |
| lineColor | `#333333` | 连线与箭头 |
| clusterBkg | `#ffffde` | subgraph 背景洗染 |
| clusterBorder | `#aaaa33` | subgraph 边框 |
| edgeLabelBackground | `#e8e8e8` | 边标签 chip 背景 |
| noteBkgColor | `#fff5ad` | sequence Note 背景（已有 Warning 色近似，不改） |

### 3.2 暗色（官方 dark 主题近似值）

节点填充 `#B7B7FF` 偏亮紫在暗背景上刺眼，取官方 dark 主题实际观感近似：填充 `#58586e`、边框 `#9370DB`、文字 `#e8e8f0`、连线 `#d8d8e8`、subgraph 背景 `#2a2a3a`、边框 `#777788`、标签背景 `#3a3a4a`。

### 3.3 排版与形状

- 字号：流程图节点 15px、边标签 13px、subgraph 标题 12px（原 12.5/11.5/11 偏小，是不像官方的最大单一因素）。
- 节点内边距：水平 24px、垂直 16px（对齐官方 fontSize 16 的呼吸感）。
- 矩形圆角 rx=5（官方值），圆角矩形 rx=12→10。
- 箭头按新字号等比放大约 1.2 倍。
- 连线宽度 1.2→1.4，粗线 2.2→2.4。

### 3.4 实现方式

皮肤集中在 `internal/mermaid/mermaid_theme.go`：`flowTheme` 结构 + `flowThemeFor(t)`（按 `t.Dark` 二选一），节点/边标签/标题字号提为布局与绘制共用的包级常量（`flowFontSkin` 等，布局 measure 阶段拿不到 Theme）。`mermaid_render.go` 的 `drawFlow`/`drawFlowNode` 从皮肤取色取尺寸，不再直接用 `t.Surface`/`t.Border`/`t.TextMuted`。fallback 提示条、pie 与 sequence 保持应用主题（它们不是图形本体）。

## 4. 路线二：布局层补全到 dagre 水平（已实施，feature/mermaid-dagre-layout）

官方 v11 及之前的默认引擎是 dagre（标准 Sugiyama 框架）。此前实现是其简化版，修过的「分支对齐」「车道错开」都是对框架缺失部分的手工补丁。系统性做法（全部落在 `internal/mermaid/mermaid_order.go` 与 `mermaid_layout.go`）：

1. **长边虚拟节点**（已实施）：跨 N 层的边拆成链、中间层插虚拟节点参与 barycenter——长边对 merge/fork 的拉力逐层传导，替代此前的逐案加权。`buildOrderGraph`。
2. **barycenter 多轮迭代 + 交叉计数**（已实施）：正反扫描最多 4 轮，每轮后 `crossings()` 计数，取交叉最少的一版序。`orderByCrossings`。
3. **Brandes–Köpf priority 对齐**（已实施，简化版）：垂直布局的横向坐标不再「整层居中排开」；每层按声源强度（前驱数 × 邻近度）排序逐个认领前驱中心，冲突向旁推挤，无前驱成员填余位。`alignVerticalByPriority`。
4. **边标签计入 gap 预算**（已实施）：每个间隙独立预算 `gap = 基础间距 + max(标签高+8, (同源扇出边数-1)×车道宽14)`，替代固定 `flowLabelGapY`（常量已删除）。

回归测试：`TestLayoutLongEdgeVirtualNodes`（长边拉力/主链直线/正交）、`TestLayoutGapBudget`（同间隙标签 chip 不重叠），连同既有全部布局测试通过。

每步独立改动、独立测试（沿用 `ui.NewTester` 断言坐标与线段正交性的方式）。

## 5. 维护备忘

- 改布局后跑 `go test ./internal/mermaid/`；两张用户实测图（iptables 链、netfilter 报文流）已有回归测试（`TestLayoutLRForkMergeTracks` 等），新增案例按同样模式补。
- 官方主题参考：mermaid.js docs「Theme Configuration」页的 default/dark 变量表。
- 皮肤只改观感不改几何；布局参数（gap/字号）改动会让画布尺寸变化，注意 `l.W/l.H` 与测试断言同步。
