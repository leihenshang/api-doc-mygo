# 设置页重设计 · MyGo 原生 UI 实现规格

> 交付给实现方（AI 或人）执行。目标是把已定稿的视觉方案落到 `api-doc-mygo` 的 **MyGo native UI**（Go + `github.com/egoist/mygo/ui`），不是 HTML/CSS。
>
> 定稿截图：`settings-page.html`（浏览器打开即为最终视觉基准）+ 本文附录的设计 token。
> 生成日期：2026-12-04。MyGo 版本：`github.com/egoist/mygo v0.11.1`。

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
严格遵守规格文档中的"必须保留项""禁止项""组件映射"和"验证清单"。
实现后运行 go test ./api-doc-mygo/... 确认通过。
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
| 同上 | `settingsSync` (L415) | 同步分区 |
| 同上 | `settingsMCP` (L449) | MCP 分区 |
| 同上 | `settingsAbout` (L472) | 关于分区 |
| `api-doc-mygo/ui_metrics.go` | L12/L14 | `appControlHeight=28`、`appControlRadius=6`，全应用统一的控件高度/圆角 |

**关键约束**：这是即时预览 mock，字段值目前多为局部变量（`lang`、`zoom`、`docSplit`…），点击「保存」才由 `a.saveSettings()` 写盘。本次重设计**不改变这个数据流**，只改布局、分组、标签、字号、文案与显隐。

---

## 2. 必须落实的改动清单（相对现有 dialogs.go）

按优先级排列，每条都可在现有代码上定位。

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

7. **左侧导航**：无背景色块区分（去掉依赖 `t.SurfaceHover` 的差异？**注意**：选中态必须保留，用 `t.Accent` 蓝底白字），导航与内容之间靠一条竖线分隔。现有实现选中态是 `b.Background(t.SurfaceHover)`，改为蓝底白字（见 §3.3）。导航项：外观/网络/本地/同步/MCP/关于。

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

mock 中每组标题是「蓝竖条 + 14px 加粗字」，无底色。MyGo 用 Row 手搓竖条：

```go
// 分组标题：蓝竖条 + 文字
ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
    ui.Box(c).Width(3).Height(14).Radius(2).Background(t.Accent)   // 蓝竖条
    ui.Text(c, T("显示")).FontSize(14).Bold()                       // 组名
})
ui.Spacer(c) // 组标题与上一组的间距；或在外层 Column .Gap(14) 控制
```

> 说明：若 `ui.Box` 不可用，用 `ui.Row(c).Width(3).Height(14).Background(t.Accent)` 亦可（Row 可作纯色块）。组间距 14、标题到内容 12，用包裹各组的 `ui.Column(c).Gap(12)` + 组间 `ui.Spacer(c)` 实现。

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
    ui.NumberInput(c, &timeout, 0, 300, 1)  // 单位"秒"用同行 Text 补充
})
```

### 3.5 控件对照表

| mock 元素 | MyGo API | 备注 |
|---|---|---|
| 分段控件 `.seg` | `ui.Segmented(c, &idx, labels...)` | 语言/外观已用此 |
| 下拉 `.sel` | `ui.Select(c, &val, options).Width(w)` | 界面缩放/Markdown 模式 |
| 数字步进 `.step` | `ui.NumberInput(c, &v, lo, hi, step).Label(...)` | 内置 −/+ 与边界 |
| 文本输入 `.inp` | `ui.TextInput(c, &s).Placeholder(...).Width(w)` | 路径类 mono 字体无法精确指定，可接受 |
| 复选框 `.check` | `ui.Checkbox(c, &b, label)` | 网络 4 项、MCP 2 项 |
| 开关 `.sw` | `ui.Switch(c, &on)` | 自动保存/Mock/启用 MCP |
| 状态条 `.status` | `ui.Row(c).Gap(8).Children(func(){ ui.Text(...).TextColor(t.Success) ... })` | 绿点用 `t.Success` 小方块 |
| 操作按钮 `.btn` | `ui.Button(c, label)` | 停止 Mock、重建索引等 |
| 主按钮 `.btn.pri` | `ui.PrimaryButton(c, label)` | 「完成」 |
| GitHub 猫头 | `ui.Icon(c, iconGitHub).FontSize(13).TextColor(t.Text)` | 图标用 `ui.MustParseSVG([]byte(svg))` 解析一次存包级变量（见下方代码） |
| 竖线分隔 | `ui.Box(c).Width(1).Background(t.Border)` | 导航与内容之间 |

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
| 分栏与窗口 | 文档分屏比例 | NumberInput 10–90 | `a.prefs.DocSplit`，单位 % |
| 分栏与窗口 | 启动时窗口化 | Checkbox | `a.prefs.StartWindowed` |
| 分栏与窗口 | 关闭到托盘 | Checkbox | `a.prefs.CloseToTray` |
| 分栏与窗口 | 编辑器行号 | Checkbox | `a.lineNumbers` |
| 文档与响应 | Markdown 默认模式 | Select | `a.prefs.MdEditorMode`，rich/source/preview/split |
| 文档与响应 | 响应读取上限 | NumberInput 1–200 | `a.prefs.MaxResponseMiB`，单位 MB |
| 文档与响应 | PDF 导出字体(.ttf) | TextInput | `a.prefs.PDFFont`，状态行显示 `findPDFFont` 结果 |
| ~~顶栏~~ | ~~融合/系统标题栏~~ | — | **整段删除** |
| ~~分栏与窗口~~ | ~~左右分栏 / 地址栏变量高亮~~ | — | **两项删除** |

### 网络（副标题：代理、超时与客户端证书）
| 分组 | 字段 | 控件 | 绑定/范围 |
|---|---|---|---|
| 连接 | 默认超时 | NumberInput 0–300 秒 | `a.prefs.TimeoutSec` |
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
| 保存与集合 | 自动保存间隔 | NumberInput 1–600 秒 | `a.prefs.AutoSaveSec` |
| 保存与集合 | 默认集合根 | TextInput | `a.prefs.CollectionRoot` |
| 保存与集合 | 集合排序模式 | NumberInput 0–5 | `a.prefs.SortMode` |
| Mock 服务（状态：运行中） | Mock 开关 | Switch | `a.prefs.MockEnabled` |
| Mock 服务 | Mock 地址 | TextInput | `a.prefs.MockAddr` 默认 `127.0.0.1:2027` |
| Mock 服务 | 操作 | 按钮：停止 Mock / 托盘：开 / 快捷键 | 现有 data-act |
| Mock 服务 | 状态条 | 最近集合 2 · 环境覆盖 2 · Mock 目录 0 | 只读 |

### 同步（副标题：仓库、集合路径与索引）
| 分组 | 字段 | 控件 | 绑定 |
|---|---|---|---|
| 仓库与集合 | 更新/同步仓库 | TextInput | `a.prefs.UpdateRepo` |
| 仓库与集合 | 上次集合 | TextInput | `a.prefs.LastCollection` |
| 仓库与集合 | 活动集合序号 | NumberInput 0–20 | `a.prefs.ActiveCollection` |
| 仓库与集合 | 最近集合 | TextInput（分号分隔） | `a.prefs.RecentCollections` |
| 绑定状态 | 状态条 | 当前根未绑定同步项目 | 只读，红/灰点 |
| 绑定状态 | 操作 | 按钮：打开同步面板 / 重建索引 | 现有 data-act |

### MCP（副标题：服务开关、访问控制与工具过滤）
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
| Hero | Logo「AD」+ `api-doc-mygo v0.1.0` + `轻量的 API 文档与请求测试桌面客户端。` |
| 信息·仓库 | GitHub 猫头图标 + `https://github.com/owner/api-doc-go` |
| 信息·许可 | `THIRD_PARTY_NOTICES.md（第三方依赖、资源与发布许可）` |
| 信息·配置 | `~/.config/api-doc-mygo/settings.json` |
| 操作 | 仅「检查更新」按钮 |

---

## 5. 代码骨架（可直接改写 dialogs.go 的起点）

```go
func (a *app) settingsDialog(c *ui.Context) {
    appModal(c, &a.settingsOpen, func() {
        t := c.Theme()
        ui.Text(c, T("设置")).Bold().FontSize(18) // P1: 顶栏标题放大，无横线/无×
        _, winH := c.Size()
        bodyH := float32(0)
        if winH > 0 { bodyH = winH*0.88 - 120 }

        ui.Row(c).Grow(1).MinHeight(0).Gap(12).Children(func() {
            // 左导航：无底色，选中态蓝底白字；与内容间靠竖线
            ui.Column(c).Width(148).Gap(2).Children(func() {
                for i, label := range []string{T("外观"), T("网络"), T("本地"), T("同步"), "MCP", T("关于")} {
                    i, label := i, label
                    b := ui.ButtonBase(c).Label(T("设置分区：")+label).Height(appControlHeight).
                        Padding(0, 10).Radius(appControlRadius).Gap(8)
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
            scroll := ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0)
            if bodyH > 0 { scroll = scroll.MaxHeight(bodyH) }
            scroll.Children(func() {
                switch a.settingsSection {
                case 0: a.settingsAppearance(c)
                case 1: a.settingsNetwork(c)
                case 2: a.settingsLocal(c)
                case 3: a.settingsSync(c)
                case 4: a.settingsMCP(c)
                default: a.settingsAbout(c)
                }
            })
        })
        ui.Row(c).Gap(8).Justify(ui.End).Children(func() { // 底栏：无横线、去掉状态文字
            if ui.Button(c, T("保存")).Label(T("保存设置")).Clicked() { /* 原逻辑 */ }
            if ui.PrimaryButton(c, T("完成")).Label(T("关闭设置")).Clicked() { a.settingsOpen = false }
        })
    })
}

// 分组标题 helper（建议抽取，避免 6 处重复）
func settingsGroup(c *ui.Context, title string, body func()) {
    t := c.Theme()
    ui.Column(c).Gap(12).Children(func() {
        ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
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
        // 文档分屏比例、启动时窗口化、关闭到托盘、编辑器行号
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

- [ ] 六个分区可切换；左导航选中态为蓝底白字，导航与内容间有竖线，导航无灰底色块
- [ ] 顶栏只有 `设置`（18 DIP），无横线、无 ×；底栏只有「保存」「完成」，无横线、无状态文字
- [ ] 每分区顶部有标题 + 副标题；内部分组标题为「蓝竖条 + 14 DIP 加粗字」，无底色、无分隔线
- [ ] 分组标题与上一组、与下方控件分别约 14 / 12 DIP 留白
- [ ] **无顶栏模式**；外观**无左右分栏、无地址栏变量高亮**；其余设置项一项不少
- [ ] 关于页：描述无「原生验证/集合格式」；仓库带猫头图标 + git 地址；配置为 `~/.config/api-doc-mygo/settings.json`；只有「检查更新」按钮
- [ ] 网络「不加密敏感值」文案正确（不是"不加敏感值"）
- [ ] 所有颜色来自 `c.Theme()` token；控件高度用 `appControlHeight`
- [ ] 六个分区一屏可见、无溢出；`go test ./api-doc-mygo/...` 通过
- [ ] 中英文切换（T()/locale）新增文案已补 `locale_en.go` 对应条目

---

## 附录 A · 定稿视觉 token（来自 settings-page.html :root，供核对，implementation 用主题 token）

```css
--brand:#2563eb;  --ink:#1f2329; --ink-2:#4b5563; --ink-3:#8a9099;
--line:#e6e8eb;   --line-2:#d8dbe0; --panel:#fff; --soft:#f7f8fa; --soft-2:#f2f4f7;
--ok:#0f9d6e;     --r:10px; --r-sm:7px;
窗口 960×760；标题栏 46px / 18px 字；导航 148px；内容 padding 16/20px；
分组标题 14px 加粗 + 3×14px 蓝竖条，组间距 14px，标题到内容 12px；
字段网格两列 gap 10px×18px；控件高 30px（native 统一 28）。
```

## 附录 B · 本次相对最初的改动编年（便于 AI 理解"为什么这样"）

1. 初版评审 12 项 UI 问题（P0–P3）→ `settings-ui-redesign.html`。
2. 按 6 张截图重做成纯设置页，移除顶栏模式，从源码核对每项真实标签。
3. 顶栏去三点/版本/加×→随后去掉×；外观移除左右分栏、地址栏变量高亮。
4. 分组样式多轮迭代：卡片框→分隔线→灰底标题条→**最终无底色 + 放大标题 + 蓝竖条**（即定稿）。
5. 背景色逐步去除：左导航、顶栏、底栏均白底，仅保留导航竖线。
6. 顶栏去掉横线、标题放大 1.5×；底栏去横线、删状态文字。
7. 关于页按 §2.5 调整。
8. 最终视觉以 `settings-page.html` 为准，本文是把该视觉翻译成 MyGo native UI 的规格。
