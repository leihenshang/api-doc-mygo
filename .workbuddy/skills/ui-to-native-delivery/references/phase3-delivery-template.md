# 阶段 3 · 跨栈交付三件套模板

## 核心认知

HTML/CSS 原型**不能直接翻译**成 native UI。native UI 有自己的布局模型、单位（如 DIP）、主题 token 系统。把 HTML 源码丢给实现 AI，会诱导它写出 `div/px/style=` 这类 Web 概念的错误代码。

交付必须包含**三件套 + 一段给 AI 的 prompt**，明确各自定位：

| 材料 | 定位 |
|---|---|
| 视觉基准 HTML | 仅作外观参考，**禁止移植其 CSS** |
| 实现规格 MD | 主要依据，逐条执行 |
| 现有代码 | 在其上做增量修改 |

## 前置动作：研究目标框架 API

在写规格之前，先读框架源码，确认以下准确签名：
- 布局容器（Row / Column / Scroll / Box）
- 控件（Text / Button / Checkbox / Switch / Segmented / Select / NumberInput / TextInput / Icon）
- 样式方法链（FontSize / Bold / TextColor / Padding / Gap / Radius / Background / Grow…）
- 主题 token（Accent / Text / TextMuted / Border / Surface…）
- 图标/资源加载方式（本项目踩坑：`ui.SVG(c,…)` 不存在，正确是 `ui.MustParseSVG([]byte(svg))` 包级变量 + `ui.Icon(c, icon)`）

规格里出现的每个 API 都要能在框架源码里找到——写错一个签名，实现方就会卡住。

## 规格 MD 章节结构

```markdown
# <模块> 实现规格（<框架> native UI）

## 0. 交付方式（给实现 AI 的 prompt，可直接复制）
   - 三件套定位说明 + 禁止移植 CSS + 改动范围 + 验收方式

## 1. 现有代码定位
   - 涉及的源文件、函数、行号；数据流约束（哪些不能改）

## 2. 改动清单
   - P0 必须 / P1 高 / P2 中，逐项写「改什么、怎么改」
   - 禁止项清单（不得删未列设置项、不得改绑定、不得引入 WebView、不得硬编码色值）

## 3. HTML → 框架 组件映射表
   - 每个 mock 元素对应哪个 ui.* API；核对过的签名

## 4. 逐分区字段清单
   - 每项字段的真实绑定字段、控件类型、校验范围（来自阶段 0）

## 5. 可编译代码骨架
   - 主对话框 + 分组 helper + 一个有代表性的分区

## 6. 验证清单
   - 编译/测试/功能走查/视觉对照/禁止项回归/门禁命令

## 附录：视觉 token、改动编年
```

## 给 AI 的 prompt 模板

```
任务：按 <规格MD路径> 重设计 <模块> 的界面，用 <框架> native UI 实现，
不要引入 HTML/CSS/WebView。
视觉基准见 <HTML路径>（仅作外观参考，勿移植其 CSS）。
执行顺序与验收标准见 <任务清单路径>。
改动范围：<源文件与函数>。
严格遵守规格中的"必须保留项""禁止项""组件映射"，并按验证说明逐条自测。
实现后运行 <一键脚本> 确认全绿。
```

## 质量门

- 每个 `ui.*` API 在框架源码可查
- 每个字段标注真实绑定
- 明确写「禁止移植 CSS」
- 三件套路径一致，prompt 可直接复制执行
