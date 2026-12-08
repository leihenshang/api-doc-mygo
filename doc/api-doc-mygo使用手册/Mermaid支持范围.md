# Mermaid 支持范围

> 回到 [使用手册](README.md)

文档页签的预览、以及请求编辑器「文档」分段的预览，都走同一套
`markdown.Options.Code` 钩子：解析 → 分层/时间线布局 → `ui.Painter` 文字、路径与箭头绘制。
解析缓存跨视图共享。

支持范围是**刻意收敛的子集** —— 宁可明确报错，也不画出错误的图。

## flowchart / graph

- 方向：`TD` / `TB` / `LR` / `RL` / `BT`
- 节点：矩形 `[]`、圆角 `()`、菱形 `{}`、圆形 `(())`
- 连线：`-->`、`---`、`-.->`、`==>`、`--x`、`--o`
- 边标签：`-->|文本|` 与 `-- 文本 -->`
- 多目标：`A --> B & C`
- 换行：`<br/>`
- 反向边从图的外侧绕行
- `subgraph id["标题"]`（或裸标题）分组框，可嵌套；组内可写 `direction` 单独定向，
  每个组作为独立子图布局、组与组按盒子排列，边也可以指向组名（`R -.查找.-> SET`）

## sequenceDiagram

- 参与者：`participant` / `actor`
- 消息：`->>`、`-->>`、`->`、`-->`、`-x` 等
- 备注：`Note over` / `left of` / `right of`
- 框：`alt/else`、`loop/opt/par/critical/break/rect`

## 明确不支持

不支持时**不画半张图**：保留原始代码块，并在上方显示「Mermaid 渲染失败：原因」。

- 双向箭头 `<-->`
- HTML 标签
- 纯样式指令 `classDef` / `style` / `click` / `direction`（忽略，不报错）
- `sequenceDiagram` 的 `autonumber` / `activate` / `deactivate` / `title`（忽略，不改变布局）

图较宽时在预览内横向滚动；图同时带 `RoleImage` 与「Mermaid 流程图/时序图」无障碍标签。

```mermaid
flowchart LR
  md[.md 代码块] --> hook[Options.Code 钩子]
  hook --> parse[解析 + 布局]
  parse --> draw[ui.Painter 绘制]
  parse -. 不支持 .-> fallback[代码块 + 原因]
```
