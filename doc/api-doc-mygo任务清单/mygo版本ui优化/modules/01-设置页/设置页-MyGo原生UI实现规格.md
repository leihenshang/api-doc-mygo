# 设置页重设计 · MyGo 原生 UI 实现规格

> 交付给实现方（AI 或人）执行。目标是把已定稿的视觉方案落到 `api-doc-mygo` 的 **MyGo native UI**（Go + `github.com/egoist/mygo/ui`），不是 HTML/CSS。
>
> 定稿截图：`settings-page.html`（浏览器打开即为最终视觉基准）+ 本文附录的设计 token。
> 生成日期：2026-12-04。MyGo 版本：`github.com/egoist/mygo v0.11.1`。

> **现状修订（2026-12-31，mygo 1.0-beta.20）**：单行文本输入的写法已变——**写
> `Height(appControlHeight)` + `Padding(0, appControlPadX)`**，靠 TextInput 自己的竖直居中（#4962/#4970），
> 旧的「对称 padding 撑高、不要写 Height」口径在 beta.20 已作废（`inputStyle` 去掉了 `MinHeight(28)`，
> 旧写法实测只有 26.16 DIP）。本文中凡写「靠对称 padding / 不要写 Height」的地方按此读；
> 仍靠对称 padding 的只有请求 URL 行内嵌的自绘 editor。口径真源见 README §4.1 与
> `api-doc-mygo操作手册/硬规则.md` 第 10 条。
>
> **现状修订（2026-12-06）**：设置窗现在只有 **四个分区**——外观 / 网络 / 本地 / 关于。
> MCP 已迁到状态栏独立面板（改动即时生效，不随本窗「保存」）；同步不再有全局页，
> 属于每个集合（底栏总览 + 集合概览「同步设置」）。本文 §1 的文件位置已随结构重构迁移到
> `internal/app/dialogs_settings.go` / `dialogs_settings_panes.go`，§4 的「同步」「MCP」两节
> 仅作历史存档，不再执行。契约测试与像素基线均已按四分区更新，命令统一用
> `go test ./internal/app`（拆包后 `go test .` 是 no-op）。视觉以 `settings-page.html` 的外观为准，
> 导航项数以当前实现（四项）为准。

---

## 0. 交付方式：给另一个 AI 什么、怎么给

**核心结论：不要把 HTML/CSS 原样交给实现 AI 去"翻译"，也不要让它照搬 CSS 数值。** MyGo 是自带布局模型、DIP 单位和主题 token 的声明式 DSL，与 Web 的盒模型、px、级联样式完全不同。正确做法是把本次交付的 3 份材料一起给它：

| 材料 | 文件 | 作用 | 给 AI 时的定位 |
|---|---|---|---|
| ① 视觉基准 | `settings-page.html` | 定稿截图，告诉它"长什么样" | **仅作视觉参考**：明确告知这是 mock，不要移植其中的 HTML/CSS |
| ② 实现规格 | 本文 | 告诉它"改成什么、改哪里、用什么 API" | **主要依据**，逐条执行 |
| ③ 现有代码 | `api-doc-mygo/dialogs.go`、`ui_metrics.go` | 告诉它"现在的代码在哪" | 在其上做增量修改 |

**给 AI 的 prompt 建议（可直接复制）：**

```
任务：按 .doc/设置页-MyGo原生UI实现规格.md 重设计 api-doc-mygo 的设置页，
用 MyGo native UI（github.com/egoist/mygo/ui）实现，不要引入 HTML/CSS/WebView。
视觉基准见 .doc/settings-page.html（仅作外观参考，勿移植其 CSS）。
改动范围：api-doc-mygo/dialogs.go 的 settingsDialog 及各 settingsXxx 函数。
**第一步必须先锁定容器外壳（§2 P0-0）：弹窗 960×760、内容 padding 16/20**——
不要先改内部字段；容器错了，字段全对看起来也不像。
严格遵守规格文档中的"必须保留项""禁止项""组件映射"和"验证清单"。
实现后运行 SETTINGS_GEOMETRY_REPORT=1 go test ./internal/app -run TestSettingsGeometry -v，
确认含 [容器] 前缀的 9 项差距全部归零。
```

**为什么这样交付**：AI 擅长读结构化规格 + 现有代码做增量修改；给它 HTML 源码反而容易诱导它写出 `div/px/style=` 这类 Web 概念的错误代码。规格文档把"意图"和"MyGo API"直接对齐，消除翻译歧义。

---

## 1. 现有代码定位（改哪里）

| 文件 | 位置 | 内容 |
|---|---|---|
| `api-doc-mygo/dialogs.go` | `settingsDialog` (L218) | 弹窗外壳：标题、左右分栏、底部「保存/完成」按钮 |
| 同上 | `settingsAppearance` (L283) | 外观分区 |
| 同上 | `settingsNetwork` (L359) | 网络分区 |
| 同上 | `settingsLocal` (L376) | 本地分区 |
| 同上 | `settingsSync` (L415) | 同步分区（**已移除**，迁到集合概览「同步设置」） |
| 同上 | `settingsMCP` (L449) | MCP 分区（**已移除**，迁到状态栏 MCP 面板） |
| 同上 | `settingsAbout` (L472) | 关于分区 |
| `api-doc-mygo/ui_metrics.go` | L12/L14 | `appControlHeight=28`、`appControlRadius=6`，全应用统一的控件高度/圆角 |

**关键约束**：这是即时预览 mock，字段值目前多为局部变量（`lang`、`zoom`、`docSplit`…），点击「保存」才由 `a.saveSettings()` 写盘。本次重设计**不改变这个数据流**，只改布局、分组、标签、字号、文案与显隐。

---

## 2. 必须落实的改动清单（相对现有 dialogs.go）

按优先级排列，每条都可在现有代码上定位。

### P0-0 · 容器外壳（最优先，必须先于下面所有项）

> 这是上一轮「语义 13 + 几何 36 全部归零，截图却明显不像」的根因。**容器尺寸不是参考值，是硬约束**：
> 720 宽和 960 宽都满足所有"相对关系"断言，但一个是竖长条、一个是横宽窗口。先锁容器，再谈内部。

1. **设置弹窗固定 960×760 DIP（横宽，比例≈1.26）**。现有 `appModal(...).Width(720)` 是**所有弹窗共用**的公共外壳，
   **不要改 `appModal`**（会波及其他弹窗）；给设置页单独用 `ui.Modal(c, &a.settingsOpen, ...).Width(960).Height(760)`，
   或给 `appModal` 增加 width/height 参数后只让设置页传 960/760。
2. **顶栏 60.8 DIP**（连加两次 15%：46×1.15×1.15）：`ui.Row(c).Height(appSettingsTitleBar).AlignItems(ui.Center)` 包住 13.5 DIP「设置」标题（原 18 的 75%）；无横线、无 ×。
   （MyGo 的 `Align` 枚举只有 `Start/Center/End/Stretch/…`，**没有 `Middle`**，垂直居中用 `ui.Center`。）
3. **左侧导航 148 DIP**：`ui.Column(c).Width(148).Padding(0, 8)`；与内容之间一条 `ui.Box(c).Width(1)` 竖线。
4. **内容区 `ui.Scroll(c).Padding(16, 20)`**：MyGo 的 `Padding(v...)` 是 CSS 简写，`Padding(16,20)` = 上下 16 / 左右 20，
   正对应设计稿 `.content{padding:16px 20px}`。**当前实现完全没有 Padding，字段 X 与 Scroll 左缘重合**。
5. **去掉 `Scroll.Height(bodyH)` 固定高度**：当前 `bodyH = winH*0.88 - 136` 把内容撑成定高，内容不足时下半截大片空白
   （截图里"内容堆顶部、下面空一半"的直接来源）。改用 `Grow(1).MinHeight(0).MaxHeight(...)` 让内容自然收；
   如需防止切换分区时高度跳动，按内容测量后的高度设，而不是给一个与内容无关的公式值。
6. **底栏 71.4 DIP**（连加两次 15%：54×1.15×1.15）：`ui.Row(c).Height(appSettingsFooter).AlignItems(ui.Center).Justify(ui.End).Padding(0, 14)`，只放「保存」「完成」。
7. **缩放补偿只作用于容器，不作用于文字**：用 `frame(v) = v / a.zoom` 包住上面的 960 / 760 / 46 / 54 / 148 / 16 / 20 / 1 等**外壳尺寸**。
   MyGo 的 `c.SetZoom(a.zoom)` 会把 view 里每个尺寸乘 zoom；直接写 `Width(960)` 在默认 zoom=1.1 下会画成 1056。
   字号、`appControlHeight` 等**内容尺寸不要 frame()**——它们需要随用户 zoom 放大，才是"缩放"的意义。
8. **小窗钳制是预期行为**：window DIP 高度不足 760 时（1080P@150% ≈1280×720、1366×768 笔电），面板高被 MyGo 压到 640–728，
   宽仍为 960，宽高比会升到 1.33–1.50。"一屏可见"只在 ≥1120×760 的窗口保证；小窗必须**可滚动到达**，不能越界、不能丢按钮。
   几何测试用 `TestSettingsGeometrySmallScreen`（1280×720，zoom 1.1/1.25）锁定这一档。
9. **输入框统一 12 DIP 字号；数字框已改用 `a.numberStepper(...)`**（`ui_stepper.go`）：
   `a.numberStepper(...)` 内部用 `ui.NumberInput`，并通过 `Input()` / `Decrease()` / `Increase()`
   给三个子部件分别设样式（输入框 12 字号 + 对称 padding、两个按钮 `Height(appControlHeight)`），
   实测三者全 30.8、文字居中。早期的自拼实现（`ui.TextInput` + 两个 `ui.Button`）已经换下，
   见 README §4.1 与硬规则第 10 条。

**对应测试**：`dialogs_settings_geometry_test.go` 的 ⓪ 容器断言块，当前实测 9 项红（desktop 4 / wide 5）：
弹窗宽 792（期望 960±34）、内容左/上 padding 0（期望 20/16）、内容距弹窗左缘 212（期望 168±10）、
宽高比 1.02（期望 1.26）。**这 9 项必须归零，否则不算完成**——语义契约与旧几何断言全绿不代表视觉正确。
第二轮容器改造已把这 9 项归零；第三轮新增两类断言：① 数字输入框与下拉框等高（当前 2 项红，差 6.6 DIP）；
② 1280×720 高缩放小窗的按钮/导航/滚动可达性（当前通过）。

### P0 · 结构与显隐

1. **每个分区加"页面标题 + 副标题"**
   在 `scroll.Children` 内、各 `settingsXxx(c)` 调用之前，先输出一个分区头。外观/网络/本地/同步/MCP/关于的文字见 §4。标题 `FontSize(16).Bold()`，副标题 `FontSize(11.5).TextColor(t.TextMuted)`，二者间距用 `ui.Column(c).Gap(2)` 或直接顺序 Text。

2. **每分区内部改为"分组"结构**：每组一个 `ui.Text(c, 组名).FontSize(14).Bold()`，前面带一根蓝色竖条（见 §3.2），组与组之间留白 14 DIP。组标题到下方控件留白 12 DIP。

3. **移除"顶栏模式"整段**（`settingsAppearance` 末尾 L350-356：`ui.Text("顶栏")`、`当前：融合…`、`-titlebar` 提示）。这是 P3 死路项，定稿已删除。

4. **外观分区移除两项**（L311 `左右分栏` Checkbox、L327 `地址栏变量高亮` Checkbox），其余设置全部保留。

5. **关于分区**（`settingsAbout`）：
   - 描述行删掉「原生验证/集合格式」措辞，改为 `轻量的 API 文档与请求测试桌面客户端。`（需加 locale 条目）
   - 仓库行：显示 git 地址 `https://github.com/owner/api-doc-go`，**前面带 GitHub 猫头图标**（用 `ui.SVG` 解析内置 path，见 §3.5）
   - 许可行保留：`THIRD_PARTY_NOTICES.md（第三方依赖、资源与发布许可）`
   - 配置行改为真实路径：`~/.config/api-doc-mygo/settings.json`（源码 `internal/settings/settings.go` 的 `settings.Path()` 即 `os.UserConfigDir()/api-doc-mygo/settings.json`）
   - 删除「复制仓库」「复制许可路径」两个按钮，只留「检查更新」

### P1 · 顶栏/底栏/导航

6. **顶栏**：只保留一个 `设置` 标题，`FontSize(18)`，**不加横向分割线，不加关闭 ×**。现有 `settingsDialog` 里 `ui.Text("设置").Bold().FontSize(16)` 改为 `FontSize(18)`。MyGo 弹窗本身有关闭机制（`appModal`），不要额外画 ×。

7. **左侧导航**：无背景色块区分（去掉依赖 `t.SurfaceHover` 的差异？**注意**：选中态必须保留，用 `t.Accent` 蓝底白字），导航与内容之间靠一条竖线分隔。现有实现选中态是 `b.Background(t.SurfaceHover)`，改为蓝底白字（见 §3.3）。导航项：外观/网络/本地/关于（同步与 MCP 已迁出，见文首现状修订）。

8. **底栏**：去掉「设置保存在 settings.json」状态文字，只留右侧「保存」「完成」；不加横向分割线；「完成」为主按钮（`ui.PrimaryButton`）。

### P2 · 视觉细化（全部用主题 token，不硬编码颜色）

9. 分组标题放大到 14 DIP（原 12），加粗，配蓝竖条；组内字段按两列网格排布。
10. 字段标签 `FontSize(11)`、`TextColor(t.TextMuted)`；控件高度统一 `appControlHeight=28`。
11. 全部分区内容无溢出，一屏可见（沿用现有 `ui.Scroll` + `MaxHeight(bodyH)` 策略）。

### 禁止项

- 不得移除任何未在 §2 明确列出的设置项（尤其网络 4 个 checkbox、MCP 4 个输入框、本地 3 个操作按钮）。
- 不得改动设置项的真实含义/绑定字段（字段名以 §4 与现有代码为准）。
- 不得引入 `WebView`/HTML/CSS 渲染；全部用 `ui.*` 原生控件。
- 不得硬编码 `#2563eb` 等 CSS 颜色——用 `c.Theme()` token（见 §3.1）。
- 不得**只改内部字段而跳过 P0-0 容器外壳**；也不得改公共 `appModal` 的 720 宽度影响其他弹窗。

---

## 3. HTML → MyGo UI 组件映射（关键）

MyGo UI 是声明式 DSL：容器用 `.Children(func(){...})`，样式用链式方法，尺寸单位为 **DIP**（约等于 CSS px，但随缩放）。以下映射经 `mygo v0.11.1` 源码核对，方法签名准确。

### 3.1 设计 token → 主题 token

**不要硬编码颜色。** 定稿 mock 的色值与 MyGo 主题的对应：

| mock CSS 变量 | 色值 | MyGo 主题 token | 用途 |
|---|---|---|---|
| `--brand` | #2563eb | `t.Accent` | 蓝竖条、选中导航、主按钮、选中 segmented |
| `--ink` | #1f2329 | `t.Text` | 分组标题、正文 |
| `--ink-2` | #4b5563 | `t.Text`（次级用 `t.TextMuted`） | 普通标签 |
| `--ink-3` | #8a9099 | `t.TextMuted` | 副标题、占位说明 |
| `--line` / `--line-2` | #e6e8eb / #d8dbe0 | `t.Border` | 输入框边框、导航竖线 |
| `--panel` | #ffffff | `t.Surface` | 控件底面 |
| `--soft` | #f7f8fa | `t.SurfaceHover` | segmented 底、hover |
| 状态绿点 | #0f9d6e | `t.Success` | 运行中状态点 |

> `t := c.Theme()`；`Accent/AccentText/Text/TextMuted/Border/Surface/SurfaceHover/Success/Danger/Radius` 均为 MyGo Theme 标准字段。`Radius` 是全局圆角标量，控件圆角统一用 `appControlRadius`（6）。

### 3.2 分组标题（本次视觉核心）

**定稿（HTML 基准 `.group>h3`）**：每组标题是「浅灰蓝底条 + 蓝竖条 + 14px 加粗字」。**底色是必备层级信号，不能只留竖条**——第一轮实现就因"无底色"被否决。底色 `#eef2f8` 是浅色主题常量，深色主题需配一个深一档的蓝灰（如 `#242b3a`）；按 `t.Dark` 选择，不要两个主题共用硬编码 `#eef2f8`（深色下会刺眼）。MyGo 无 token 直接对应，需在设置页本地定义该 Color：

```go
// 分组标题底色：浅色主题 #eef2f8，深色主题 #242b3a（参考 HTML .group>h3）
groupBg := ui.Hex("#eef2f8")
if t.Dark { groupBg = ui.Hex("#242b3a") }

// 分组标题：浅灰蓝底条 + 蓝竖条 + 文字（整行是一个带底色的 Row）
ui.Row(c).Gap(8).AlignItems(ui.Center).
    Padding(6, 10).Radius(appControlRadius).Background(groupBg).Children(func() {
    ui.Box(c).Width(3).Height(14).Radius(2).Background(t.Accent)   // 蓝竖条
    ui.Text(c, T("显示")).FontSize(14).Bold()                       // 组名
})
ui.Spacer(c) // 组标题与上一组的间距；或在外层 Column .Gap(14) 控制
```

> 说明：`Padding(6,10)` 与 `Radius` 让底色成为一条独立标题条（对齐 HTML 的 `padding:6px 10px` + `border-radius`）。若 `ui.Box` 不可用，用 `ui.Row(c).Width(3).Height(14).Background(t.Accent)` 亦可。组间距 14、标题到内容 12，用包裹各组的 `ui.Column(c).Gap(12)` + 组间 `ui.Spacer(c)` 实现。

### 3.3 左侧导航选中态（蓝底白字）

```go
b := ui.ButtonBase(c).Label(T("设置分区：")+label).Height(appControlHeight).
    Padding(0, 8).Radius(appControlRadius).Gap(6)
if a.settingsSection == i {
    b.Background(t.Accent)
    // 子文字用 AccentText：在 Children 里按选中态切换颜色
}
b.Children(func() {
    col := t.Text
    if a.settingsSection == i { col = t.AccentText }
    ui.Text(c, label).FontSize(12.5).TextColor(col)
})
```

### 3.4 两列字段网格

MyGo 无 CSS Grid，用两个 `ui.Column(c).Grow(1)` 并排模拟两列：

```go
ui.Row(c).Gap(18).Children(func() {
    ui.Column(c).Grow(1).MinWidth(0).Gap(10).Children(func() {
        // 左列字段
    })
    ui.Column(c).Grow(1).MinWidth(0).Gap(10).Children(func() {
        // 右列字段
    })
})
```

每个字段 = 标签 + 控件，`ui.Column(c).Gap(4)`：

```go
ui.Column(c).Gap(4).Children(func() {
    ui.Text(c, T("默认超时")).FontSize(11).TextColor(t.TextMuted)
    timeout := float64(a.prefs.TimeoutSec)
    a.numberStepper(c, "settings-timeout", &timeout, 0, 300, 1, func() {
        a.prefs.TimeoutSec = int(timeout)
    }) // 单位"秒"用同行 Text 补充
})
```

### 3.5 控件对照表

**白底只适用于「录入框」，不适用于「选择器」**：HTML 基准里 `.sel/.inp/.step` 是白底（录入/编辑值），
但 **`.seg` 分段控件是浅灰轨道 + 白选中块**（选择状态）。MyGo 控件默认 `Background(t.Surface)`，
浅色主题 `t.Surface = #f4f4f5`（灰）。改法**只作用于设置页、不得全局改 theme**：
对 `Select / TextInput` 链 `.Background(t.Background)`（浅色 = `#ffffff`，深色 = `#18181b`，自动跟主题）。

**⚠️ 三条实测结论（别踩坑）**：

1. **Segmented 绝对不能改白底**（血泪教训）：MyGo `coreSegmented`（`ui/toggle.go:152`）的选中态是
   「灰轨道 `t.Surface` + 白色选中块 `pressedColor()`（浅色主题 = `t.Background`）+ 阴影」。
   一旦给容器加 `.Background(t.Background)`，轨道与选中块都变 `#ffffff`，**选中态对比度归零**。
   实测原生横向分布：选中块 `x=4..49 #ffffff`、未选轨道 `x=52..397 #f4f4f5`；加白底后整条 `#ffffff`。
   → **Segmented 保留框架原生灰轨道，不加任何 Background**（已实施：`dialogs.go` 两处 `ui.Segmented` 删掉 `.Background(t.Background)`）。HTML 基准 `.seg` 已同步订正为灰轨道 + 白选中块 + 蓝字。
2. **`NumberInput` 的三个子部件各有默认样式**：内部输入框与 ± 按钮在框架里是独立节点，
   外层 `.Background()` 或 `.Height()` 管不到它们。`a.numberStepper(...)` 通过 beta.16 新增的
   `Input()` / `Decrease()` / `Increase()` 分别设样式，三者等高、白底可设。
3. **`NumberInput` 高度不齐的根因与解法**：设计稿 `.step` 是一整条单边框容器，
   而 `NumberInput` 是 Row 里 3 个独立控件，`.Height()` 只压外层 Row。早先靠自拼（`ui.TextInput` +
   两个 `ui.Button`）解决；beta.16 提供子部件访问后，改回 `NumberInput`，同样三者各自设样式、等高。
   不要为白底硬编码 `#fff` 色值——那会破坏深色主题切换。

| mock 元素 | MyGo API | 备注 |
|---|---|---|
| 分段控件 `.seg` | `ui.Segmented(c, &idx, labels...).Height(appControlHeight).FontSize(12)` | **不加 Background**：保留灰轨道 + 白选中块，否则选中态消失（见上 1） |
| 下拉 `.sel` | `ui.Select(c, &val, options).Width(w).Background(t.Background)` | 界面缩放/Markdown 模式，加后白底 |
| 数字步进 `.step` | `a.numberStepper(c, key, &v, lo, hi, step, onChange)`（`ui_stepper.go`） | 内部用 `ui.NumberInput`，并通过 `Input()` / `Decrease()` / `Increase()` 给三个子部件分别设样式；实测三者全 30.8、文字居中 |
| 文本输入 `.inp` | `singleLineInputSignal(&s).Placeholder(...).FillWidth().Background(t.Background)` | 统一高度用 `Height(appControlHeight) + Padding(0, appControlPadX)`（beta.20 起；旧写法「对称 padding、不要写 Height」已作废，见顶部现状修订与 README §4.1） |
| 复选框 `.check` | `ui.Checkbox(c, &b, label)` | 网络 4 项、MCP 2 项 |
| 开关 `.sw` | `ui.Switch(c, &on)` | 自动保存/Mock/启用 MCP |
| 状态条 `.status` | `ui.Row(c).Gap(8).Children(func(){ ui.Text(...).TextColor(t.Success) ... })` | 绿点用 `t.Success` 小方块 |
| 操作按钮 `.btn` | `ui.Button(c, label)` | 停止 Mock、重建索引等 |
| 主按钮 `.btn.pri` | `ui.PrimaryButton(c, label)` | 「完成」 |
| GitHub 猫头 | `ui.Icon(c, iconGitHub).FontSize(13).TextColor(t.Text)` | 图标用 `ui.MustParseSVG([]byte(svg))` 解析一次存包级变量（见下方代码） |
| 竖线分隔 | `ui.Box(c).Width(1).Background(t.Border)` | 导航与内容之间 |

### 3.6 数字框与下拉框「高度不齐」的处置（实测数据）

**先排除一个误区**：换行只改控件的**位置**，不改控件**内部结构**。数字框比下拉框高是
`ui.NumberInput` 内部 3 个独立带边框子控件造成的（§3.5 结论 3），换行后数字框仍然会高出 3~5 DIP，
所以**换行解决不了高度问题**——它解决的是上一轮"1 输入框对 2 勾选"的并排错觉，两者是不同问题。

实测当前设置页（`SETTINGS_VISUAL` 环境，1440×900）：

| 元素 | 高度 | 与 Select 差 |
|---|---|---|
| `Select` 界面缩放 | 30.8 DIP | — |
| NumberInput 内 TextField | 34.1 DIP | **+3.3** |
| `−` 按钮 / `+` 按钮 | 30.8 / 29.7 DIP | 0 / −1.1 |

三者基线也不齐（TextField Y=452.7、按钮 Y=454.3/454.9）。三种处置方案：

| 方案 | 做法 | 效果 | 代价 |
|---|---|---|---|
| **A（已落地）** | **保持两列网格不增高**，把「响应读取上限」数字框换到第二行左列（同行右侧是灰色「当前字体」说明文字），第一行左/右改为「Markdown 下拉」+「PDF 字体输入框」两个等高白底控件 | 数字框不再与白底录入框同水平带，高度差失去参照物；总高度不变，首页仍一屏可见 | 只交换字段位置，零回归风险 |
| **A′（试过，已否决）** | 把「文档与响应」整组改成单列、每个控件独占一行 | 同样消除参照物 | ❌ 实测 1120×760 下把「PDF 导出字体」挤到窗口底部、标签裁切、输入框看不见——**几何门禁只查首末字段没抓到，靠截图才发现** |
| **B（已落地）** | 用 `ui.NumberInput`，并通过 `Input()` / `Decrease()` / `Increase()` 给三个子部件分别设样式（`ui_stepper.go` 的 `numberStepper`） | 完全对齐设计稿：白底、等高、基线齐（实测三者全 30.8、文字墨迹居中） | 数值解析/边界/± 逻辑由框架处理；6 处都已改，行为已补回 |
| **C（不推荐）** | 继续调 `.FontSize()` / `.Height()` 想压齐 | ❌ 实测无效：FontSize(10) 下 TextField=28 但 ± 按钮=25/24，仍差 3~4 DIP，且数字字比下拉框小 | 白费功夫，还可能引入"数字变小"的新不协调 |

**定稿决策**：采用 **A**（已实施于 `dialogs.go` 的 `settingsAppearance`，HTML 基准 `settings-page.html` 同步为相同四格布局）。
理由：① 不动框架控件，零回归风险；② **总高度不变**，避免了 A′ 的溢出问题；③ 视觉契约测试新增
`[等高布局]` 断言（数字框不得与 Markdown 下拉同一水平带）防止回退。
落地后实测：`Markdown` Y=563.6 / `PDF 字体` Y=563.6（同行等高）、`响应读取上限` Y=628.5（下一行），
1120×760 与 1440×900 下底部状态行与保存/完成按钮均完整可见。
**后续已实施 B**：`numberStepper` 自拼后 6 处数字框全部换成它，等高与文字居中都已达标，
`ui_controls_test.go` 的 `TestControlHeights` 覆盖这三项。A 的布局（独占一行）保留现状但不再是必需——
新页面直接用 B，不必为"消除参照物"再拆行。

> **教训**：改布局不能只信断言——几何门禁只校验首末字段在窗口内，中间字段被挤出视口时不会报红。
> 任何改变纵向排布的改动，都必须导出 native 渲染截图人工确认一屏可见。

**GitHub 猫头图标的正确写法**（mygo 无 `ui.SVG(c,...)` 构造函数；图标是预解析的 `*ui.SVG`，用 `ui.Icon` 渲染）：

```go
// 包级变量，解析一次（svg 内容取 settings-page.html 里 .gh svg 的 path）
var iconGitHub = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27s1.36.09 2 .27c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8z"/></svg>`))

// 在关于页仓库行：
ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
    ui.Icon(c, iconGitHub).FontSize(13).TextColor(t.Text).Shrink(0)
    ui.Text(c, "https://github.com/owner/api-doc-go").FontSize(11).Selectable()
})
```

**已核对的 MyGo API 签名**（`v0.11.1 ui/api_gen.go` / `svg.go`）：
`Row/Column/Scroll(c)`、`Text(c, s)`、`Button(c,label)`、`PrimaryButton(c,label)`、`Checkbox(c,*bool,label)`、`Switch(c,*bool)`、`Segmented(c,*int,labels...)`、`Select(c,*string,[]string)`、`NumberInput(c,*float64,lo,hi,step)`、`TextInput(c,*string)`、`Divider(c)`、`Spacer(c)`、`Box(c)`、`Icon(c,*SVG)`、`MustParseSVG([]byte)*SVG`。
样式链：`FontSize(float32)`、`Bold()`、`TextColor(Color)`、`Background(Color)`、`BorderColor/BorderWidth`、`Radius(...float32)`、`Padding(...float32)/PaddingX/PaddingY`、`Gap(float32)`、`Width/Height/MinWidth/MinHeight/MaxWidth/MaxHeight(float32)`、`Grow/Shrink(float32)`、`FillWidth()`、`AlignItems(Align)`、`Justify(Align)`、`Center()`、`SingleLine()`、`Selectable()`、`Label(s)`、`Placeholder(s)`。

---

## 4. 各分区字段清单（逐项，含真实含义）

> 标签与校验范围来自源码 `dialogs.go` + `internal/settings/settings.go`，不要用截图猜。所有项在 native 版都要保留（除非 §2 明确删除）。

### 外观（副标题：语言、主题与显示比例）
| 分组 | 字段 | 控件 | 绑定/范围 |
|---|---|---|---|
| 显示 | 语言 | Segmented 中文/English | `uiLang` |
| 显示 | 外观 | Segmented 跟随系统/浅色/深色 | `a.themeSource` |
| 显示 | 界面缩放 | Select | `a.zoom`，100/125/150/200% |
| 分栏与窗口 | 文档分屏比例 | `numberStepper` 10–90 | `a.prefs.DocSplit`，单位 % |
| 分栏与窗口 | 启动时窗口化 | Checkbox | `a.prefs.StartWindowed` |
| 分栏与窗口 | 关闭到托盘 | Checkbox | `a.prefs.CloseToTray` |
| 分栏与窗口 | 编辑器行号 | Checkbox | `a.lineNumbers` |
| 文档与响应 | Markdown 默认模式 | Select | `a.prefs.MdEditorMode`，rich/source/preview/split |
| 文档与响应 | 响应读取上限 | `numberStepper` 1–200 | `a.prefs.MaxResponseMiB`，单位 MB |
| 文档与响应 | PDF 导出字体(.ttf) | TextInput | `a.prefs.PDFFont`，状态行显示 `findPDFFont` 结果 |
| ~~顶栏~~ | ~~融合/系统标题栏~~ | — | **整段删除** |
| ~~分栏与窗口~~ | ~~左右分栏 / 地址栏变量高亮~~ | — | **两项删除** |

### 网络（副标题：代理、超时与客户端证书）
| 分组 | 字段 | 控件 | 绑定/范围 |
|---|---|---|---|
| 连接 | 默认超时 | `numberStepper` 0–300 秒 | `a.prefs.TimeoutSec` |
| 连接 | 代理 | TextInput | `a.prefs.Proxy` |
| mTLS 与请求行为 | mTLS 证书 | TextInput | `a.prefs.ClientCert` |
| mTLS 与请求行为 | mTLS 私钥 | TextInput | `a.prefs.ClientKey` |
| mTLS 与请求行为 | 不跟随重定向 | Checkbox | `a.prefs.NoRedirect` |
| mTLS 与请求行为 | 忽略证书校验 | Checkbox | `a.prefs.InsecureTLS` |
| mTLS 与请求行为 | 不持久化 Cookie | Checkbox | 对应 prefs 字段 |
| mTLS 与请求行为 | 不加密敏感值 | Checkbox | `a.prefs.NoSealSecrets`（**注意不是"不加敏感值"**） |

### 本地（副标题：自动保存、集合与 Mock 服务）
| 分组 | 字段 | 控件 | 绑定/范围 |
|---|---|---|---|
| 保存与集合 | 自动保存开关 | Switch | 对应 prefs |
| 保存与集合 | 自动保存间隔 | `numberStepper` 1–600 秒 | `a.prefs.AutoSaveSec` |
| 保存与集合 | 默认集合根 | TextInput | `a.prefs.CollectionRoot` |
| 保存与集合 | 集合排序模式 | `numberStepper` 0–5 | `a.prefs.SortMode` |
| Mock 服务（状态：运行中） | Mock 开关 | Switch | `a.prefs.MockEnabled` |
| Mock 服务 | Mock 地址 | TextInput | `a.prefs.MockAddr` 默认 `127.0.0.1:2027` |
| Mock 服务 | 操作 | 按钮：停止 Mock / 托盘：开 / 快捷键 | 现有 data-act |
| Mock 服务 | 状态条 | 最近集合 2 · 环境覆盖 2 · Mock 目录 0 | 只读 |

### 同步（已下线：迁到集合概览「同步设置」，本节仅存档）
| 分组 | 字段 | 控件 | 绑定 |
|---|---|---|---|
| 仓库与集合 | 更新/同步仓库 | TextInput | `a.prefs.UpdateRepo` |
| 仓库与集合 | 上次集合 | TextInput | `a.prefs.LastCollection` |
| 仓库与集合 | 活动集合序号 | `numberStepper` 0–20 | `a.prefs.ActiveCollection` |
| 仓库与集合 | 最近集合 | TextInput（分号分隔） | `a.prefs.RecentCollections` |
| 绑定状态 | 状态条 | 当前根未绑定同步项目 | 只读，红/灰点 |
| 绑定状态 | 操作 | 按钮：打开同步面板 / 重建索引 | 现有 data-act |

### MCP（已迁到状态栏独立面板，本节仅存档）
| 分组 | 字段 | 控件 | 绑定 |
|---|---|---|---|
| 服务 | 启用 MCP | Switch | 对应 prefs |
| 服务 | MCP 地址 | TextInput 默认 `127.0.0.1:3010` | 对应 prefs |
| 服务 | 只读模式 | Checkbox | 对应 prefs |
| 服务 | 关闭授权确认 | Checkbox | 对应 prefs |
| 令牌与访问 | MCP 令牌 | TextInput | Token in settings.json |
| 令牌与访问 | MCP 允许来源 | TextInput（逗号分隔） | 对应 prefs |
| 令牌与访问 | MCP 分组 | TextInput（逗号分隔） | 对应 prefs |
| 令牌与访问 | MCP 允许工具 | TextInput（逗号分隔） | 对应 prefs |

### 关于（副标题：版本、许可与配置位置）
| 元素 | 内容 |
|---|---|
| Hero | Logo「AD」+ `api-doc-mygo v0.1.2` + `轻量的 API 文档与请求测试桌面客户端。` |
| 信息·仓库 | GitHub 猫头图标 + `https://github.com/owner/api-doc-go` |
| 信息·许可 | `THIRD_PARTY_NOTICES.md（第三方依赖、资源与发布许可）` |
| 信息·配置 | `~/.config/api-doc-mygo/settings.json` |
| 操作 | 仅「检查更新」按钮 |

---

## 5. 代码骨架（可直接改写 dialogs.go 的起点）

```go
func (a *app) settingsDialog(c *ui.Context) {
    // P0-0：设置页专用外壳 960×760 横宽，不动公共 appModal(720)
    ui.Modal(c, &a.settingsOpen, func() {
        t := c.Theme()
        // 顶栏 60.8 DIP："设置" 13.5 DIP 垂直居中，无横线、无 ×
        ui.Row(c).Height(46).AlignItems(ui.Center).Children(func() {
            ui.Text(c, T("设置")).Bold().FontSize(18)
        })
        ui.Row(c).Grow(1).MinHeight(0).Children(func() {
            // 左导航 148 DIP：无底色，选中态蓝底白字
            ui.Column(c).Width(148).Padding(0, 8).Gap(2).Children(func() {
                for i, label := range []string{T("外观"), T("网络"), T("本地"), T("关于")} {
                    i, label := i, label
                    b := ui.ButtonBase(c).Label(T("设置分区：")+label).Height(appControlHeight).
                        Padding(0, 8).Radius(appControlRadius).Gap(8)
                    sel := a.settingsSection == i
                    if sel { b.Background(t.Accent) }
                    b.Children(func() {
                        col := t.Text
                        if sel { col = t.AccentText }
                        ui.Text(c, label).FontSize(12.5).TextColor(col)
                    })
                    if b.Clicked() { a.settingsSection = i }
                }
            })
            ui.Box(c).Width(1).Background(t.Border) // 竖线分隔左右
            // 内容区 padding 16/20；不设固定 Height，让内容自然收（避免下半截空白）
            ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0).Padding(16, 20).Children(func() {
                switch a.settingsSection {
                case 0: a.settingsAppearance(c)
                case 1: a.settingsNetwork(c)
                case 2: a.settingsLocal(c)
                default: a.settingsAbout(c)
                }
            })
        })
        // 底栏 71.4 DIP：无横线、去掉状态文字
        ui.Row(c).Height(54).AlignItems(ui.Center).Justify(ui.End).Padding(0, 14).Gap(8).Children(func() {
            if ui.Button(c, T("保存")).Label(T("保存设置")).Clicked() { /* 原逻辑 */ }
            if ui.PrimaryButton(c, T("完成")).Label(T("关闭设置")).Clicked() { a.settingsOpen = false }
        })
    }).Width(960).Height(760)
}

// 分组标题 helper（建议抽取，避免 6 处重复）
func settingsGroup(c *ui.Context, title string, body func()) {
    t := c.Theme()
    groupBg := ui.Hex("#eef2f8")       // 浅色主题底色（见 §3.2）
    if t.Dark { groupBg = ui.Hex("#242b3a") }
    ui.Column(c).Gap(12).Children(func() {
        ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(6, 10).Radius(appControlRadius).Background(groupBg).Children(func() {
            ui.Box(c).Width(3).Height(14).Radius(2).Background(t.Accent)
            ui.Text(c, T(title)).FontSize(14).Bold()
        })
        body()
    })
}

func (a *app) settingsAppearance(c *ui.Context) {
    t := c.Theme()
    ui.Column(c).Gap(2).Children(func() {
        ui.Text(c, T("外观")).FontSize(16).Bold()
        ui.Text(c, T("语言、主题与显示比例")).FontSize(11.5).TextColor(t.TextMuted)
    })
    ui.Spacer(c)
    settingsGroup(c, "显示", func() {
        // 语言/外观/界面缩放：用 §3.4 两列网格 + §3.5 控件
    })
    ui.Spacer(c)
    settingsGroup(c, "分栏与窗口", func() {
        // 文档分屏比例独占一整行（FillWidth，不要让输入框只占左半列）
        settingsField(c, T("文档分屏比例"), func() { /* 自拼步进器，白底/等高都可控 */ })
        // 三个勾选另起一行、两列排布；勾选区本身无底色/无边框
        settingsCheckRow(c,
            func() { ui.Checkbox(c, &a.prefs.StartWindowed, T("启动时窗口化")) },
            func() { ui.Checkbox(c, &a.prefs.CloseToTray, T("关闭到托盘")) })
        ui.Checkbox(c, &a.lineNumbers, T("编辑器行号"))
        // ⚠️ 禁止把输入框与勾选放进同一个 settingsGrid 左右两列——
        //    会造成"1 个输入框对着 2 个勾选"的错觉，这是本轮要修的 bug。
        // 已删除：左右分栏、地址栏变量高亮
    })
    ui.Spacer(c)
    settingsGroup(c, "文档与响应", func() {
        // Markdown 默认模式、响应读取上限、PDF 导出字体 + 状态行
    })
    // 顶栏整段已删除
}
```

> 其余 `settingsNetwork/Local/Sync/MCP/About` 依 §4 字段清单套用同样的「分区头 + settingsGroup」结构。数据流（局部变量→`a.saveSettings()`）保持不变。

---

## 6. 验证清单（实现后逐条确认）

- [ ] **【P0-0】弹窗 960×760 横宽**（不是 720 竖长条）；顶栏 60.8 / 导航 148 / 底栏 71.4 DIP；内容区 `Padding(16,20)` 且无固定 Height
- [ ] **【P0-0】`SETTINGS_GEOMETRY_REPORT=1` 报告中 9 项 `[容器]` 差距全部归零**
- [ ] **【P0-0】缩放补偿只包容器尺寸（frame），字号/控件高不包**；1280×720 下按钮导航不越界、末尾字段可滚动到
- [x] **【P0-0】6 个数字框改为 `a.numberStepper(...)`**，与下拉同高（30.8）且文字居中；
      `CTRLUI_GEOM_ENFORCE=1 go test ./internal/app -run '^TestControlHeights$'` 归零
- [ ] 四个分区可切换；左导航选中态为蓝底白字，导航与内容间有竖线，导航无灰底色块
- [ ] 顶栏只有 `设置`（13.5 DIP），无横线、无 ×；底栏只有「保存」「完成」，无横线、无状态文字
- [ ] 每分区顶部有标题 + 副标题；内部分组标题为「浅灰蓝底条 + 蓝竖条 + 14 DIP 加粗字」（底色 `#eef2f8` / 深色 `#242b3a`），无分隔线
- [ ] **【P3 视觉】`SETTINGS_VISUAL_REPORT=1` 报告中 14 项视觉差距全部归零**（底色 6 + 换行 6 + 白底 2，desktop/wide 各半）
- [ ] **录入控件白底**：`Segmented/Select/TextInput` 为白底（浅色 `#ffffff`），不是 `t.Surface` 灰；**NumberInput 例外——内部 TextField 强画 `t.Surface`，`.Background()` 无效，保留框架灰底即可**（见 §3.5）
- [ ] **「分栏与窗口」输入框与三个勾选垂直分行**；勾选区无底色无边框；不存在"1 输入框对 2 勾选"的左右并排
- [ ] 分组标题与上一组、与下方控件分别约 14 / 12 DIP 留白
- [ ] **无顶栏模式**；外观**无左右分栏、无地址栏变量高亮**；其余设置项一项不少
- [ ] 关于页：描述无「原生验证/集合格式」；仓库带猫头图标 + git 地址；配置为 `~/.config/api-doc-mygo/settings.json`；只有「检查更新」按钮
- [ ] 网络「不加密敏感值」文案正确（不是"不加敏感值"）
- [ ] 所有颜色来自 `c.Theme()` token；控件高度用 `appControlHeight`
- [ ] 四个分区一屏可见、无溢出；`go test ./...` 通过
- [ ] 中英文切换（T()/locale）新增文案已补 `locale_en.go` 对应条目

---

## 附录 A · 定稿视觉 token（来自 settings-page.html :root，供核对，implementation 用主题 token）

```css
--brand:#2563eb;  --ink:#1f2329; --ink-2:#4b5563; --ink-3:#8a9099;
--line:#e6e8eb;   --line-2:#d8dbe0; --panel:#fff; --soft:#f7f8fa; --soft-2:#f2f4f7;
--ok:#0f9d6e;     --r:10px; --r-sm:7px;
窗口 960×760；标题栏 60.8px / 13.5px 字；导航 148px；内容 padding 16/20px；
分组标题 14px 加粗 + 3×14px 蓝竖条，组间距 14px，标题到内容 12px；
字段网格两列 gap 10px×18px；控件高 30px（native 统一 28）。
```

> ⚠️ 上面第一行（弹窗 960×760 / 顶栏 46 / 导航 148 / 内容 padding 16/20）是**硬约束**，
> 不是"供参考的视觉值"，详见 §2 P0-0，且必须由几何测试的 ⓪ 容器断言锁定。
> **只在附录出现等于没写**：上一轮正是漏了这一层，导致语义 13 + 几何 36 全绿，
> 弹窗却只有 792 DIP 宽、内容 padding 为 0。

## 附录 B · 本次相对最初的改动编年（便于 AI 理解"为什么这样"）

1. 初版评审 12 项 UI 问题（P0–P3）→ `settings-ui-redesign.html`。
2. 按 6 张截图重做成纯设置页，移除顶栏模式，从源码核对每项真实标签。
3. 顶栏去三点/版本/加×→随后去掉×；外观移除左右分栏、地址栏变量高亮。
4. 分组样式多轮迭代：卡片框→分隔线→灰底标题条→一度定为"无底色 + 放大标题 + 蓝竖条"→**最终定稿恢复浅灰蓝底条 `#eef2f8` + 蓝竖条 + 14px 标题**。native 曾按"无底色"实现被否决；底色是层级信号，不能省。
5. 背景色逐步去除：左导航、顶栏、底栏均白底，仅保留导航竖线。
6. 顶栏去掉横线、标题放大 1.5×；底栏去横线、删状态文字。
7. 关于页按 §2.5 调整。
8. 最终视觉以 `settings-page.html` 为准，本文是把该视觉翻译成 MyGo native UI 的规格。
9. **实施方按 P0–P2 改完后，语义 13 + 几何 36 全部归零，但截图仍是竖长条 + 内容贴边**：
   根因是容器外壳（`appModal` 720 宽、`Scroll` 无 padding、固定 `bodyH`）只写在附录 A，
   既没进执行清单也没进测试断言。**教训：容器级尺寸必须同时进执行清单 + 绝对断言，
   不能只靠相对关系**——相对断言下 720 宽和 960 宽一样通过。由此新增 §2 P0-0
   与几何测试的 9 条 `[容器]` 断言。
10. 第二轮把容器 9 项归零（用 `frame(v)=v/zoom` 只补偿外壳），并补了导航图标、Stretch、MaxHeight。
    截图里仍能看到"50/10 两个数字框高一截"：MyGo 的 `NumberInput` 由内部默认 14 DIP 字号撑高，
    `.Height(28)` 压不住。**教训：native 控件的内在最小高不受父级 Height 约束时，要改字号而不是加 Height。**
    由此新增 P0-0 第 9 条与几何测试的数字框等高断言；同时补 1280×720 高缩放小窗场景。
11. 第四轮视觉比对发现 3 处 native 与 HTML 基准不符：①分组标题底色被实现成"无底色"（规格旧稿也写错为无底色，已订正）；
    ②录入控件是灰底（MyGo 默认 `t.Surface`=#f4f4f5），需改白底（`t.Background`）；
    ③「分栏与窗口」把输入框与 3 个勾选塞进左右两列，形成"1 输入框对 2 勾选"错觉，须让输入框独占一行、勾选另起一行。
    **教训：①交付文档里被"一度否决后又恢复"的样式，必须在规格里留最终定稿，不能只记中间态；
    ②native 框架默认色（如 t.Surface 灰）与视觉基准的白底冲突时，要显式覆盖，不能假设默认即设计；
    ③勾选区本身不加底色——底色只属于分组标题（原型曾误加浅底块被否决）。**
12. 这 3 处视觉差异原先"只能截图肉眼核对"，本轮补了 `dialogs_settings_visual_test.go`（P3 视觉契约）：
    `AccessInfo` 无颜色字段，改由 `tt.Image()` 像素采样（Image 与 `Access().Bounds` 同处 window DIP 坐标系）；
    底色用区域 `#eef2f8` 占比（阈值 0.4，实测改后 0.73/当前 0.01）、白底用控件内部白色占比（阈值 0.5）、
    换行用"输入框与勾选垂直带不重叠"。反向验证：当前实现报 14 项、模拟改后全绿。
    **教训：①颜色断言要采样真控件节点**——每个控件有两个可访问节点（RoleText 标签 H≈18.7 与控件本体
    H≈30.8），按名字 `Access()` 会命中标签导致假阳性，必须用 `(role, name)` 定位本体；
    **②先判"是框架改不动还是没绕开"**（`NumberInput` 已换自拼，可绕开）——实测其内部强画 `t.Surface`，外层 `.Background()`
    无效，把它纳入白底门禁会造成"改对了仍红"，故只测可改的 Select；
    **③断言要落在语义本质**（换行=垂直不重叠），不锁"输入框宽≥200"这类依赖外层 Grow 的实现细节。
13. 3 处视觉差异实施后，第五轮真机截图又暴露 2 个新问题：
    ①**「语言/外观」分段控件看不出选中项**——上一轮把"录入控件白底"扩大化，给 `ui.Segmented` 也加了
      `.Background(t.Background)`。MyGo `coreSegmented` 的选中态是「灰轨道 `t.Surface` + 白色选中块 +
      阴影」，轨道变白后选中块与轨道都是 `#ffffff`，对比度归零。实测原生分布：选中块 `#ffffff` /
      未选轨道 `#f4f4f5`；加白底后整条 `#ffffff`。**修复：Segmented 撤回白底，保留框架原生灰轨道**；
      HTML 基准 `.seg` 已同步订正，视觉测试新增 `[选中态]` 断言（灰轨道占比 ≥0.15，当前 0.01、
      撤回后全绿）。**教训：「录入框白底」不能一刀切套到「选择器」上——先读框架控件源码，
      确认底色是否承担状态语义，再决定要不要覆盖。**
    ②**数字框与下拉框高度不齐**（`Select` 30.8 / 数字框内 TextField 34.1 / ± 按钮 30.8、29.7，
      基线也不齐）。结构性根因：设计稿 `.step` 是单边框 30px 容器，MyGo `NumberInput` 是
      Row 里 3 个独立带边框子控件，`.Height()` 只压外层。实测 `FontSize(10/11/12/13)` 均无法让
      三者同时等高。**换行解决不了高度问题**（换行只改位置，不改控件内部结构）。
      当时定稿采用 §3.6 方案 A：数字框独占一行、不与其它录入控件并排，消除"矮一截的参照物"。
      **后续已改用方案 B 并落地**：`ui_stepper.go` 的 `numberStepper` 用 `ui.NumberInput`，并通过
      `Input()` / `Decrease()` / `Increase()` 给三个子部件分别设样式，三者实测全 30.8、中心线完全一致
      （当时输入框高度靠 `appControlPadY` 对称 padding；beta.20 起改为 `Height(appControlHeight)`，见 README §4.1）。
      **方案 A 只是绕开问题、会让页面变高，新页面不要再照它做。**
14. 第七轮设计方要求：**顶栏「设置」标题缩小 25%（18 → 13.5 DIP）、上下栏各增高 15%（46 → 52.9、54 → 62.1 DIP）**。
   目的是让标题退为"标签"、两条栏读起来更像独立的栏而非贴着内容。三个值已抽到 `ui_metrics.go`
   的 `appSettingsTitleSize / appSettingsTitleBar / appSettingsFooter`，`bodyH` 公式改为引用常量，
   不再硬编码 46/54（此前这几处一旦漂移，内容区高度会算错）。
   几何测试的标题层级门槛随之从 1.35 降到 1.15（13.5/11≈1.23），仍能抓"标题退化成字段同字号"。
   **注意：13.5 是有意为之，不是字号退化，后续不要按旧规格改回 18。**
15. 第八轮再追加一次：设计方要求**上下栏各自再加高 15%**。顶栏 52.9 → **60.8**、底栏 62.1 → **71.4**
    （即相对原始 46/54 各 +32.25%）。栏高合计多占约 17 DIP，直接把 1120×760 下的
    「响应读取上限」数字框挤成半截（实测 H 从 34.1 被裁到 24.95，滚动后才完整）——
    **几何门禁只查首末字段，这次没报红，又是靠截图发现的**。
    补偿方式：收紧内容区间距（`settingsStack` 14→10、`settingsGroup` 12→10 且标题 padding 6→5、
    `settingsField` 4→3），共让出约 25 DIP；实测四分区 × 两种尺寸零裁切。
    **教训：改外壳尺寸必须同时核对内容区是否还放得下，只改栏高不看内容会静默裁切。**
