# 请求详情页 · MyGo native 实现清单

> 依据：`request-detail.html`（本目录，1120×740，9 分段可交互）。
> 现状：`view_request.go`（641 行）。本文只写**要改什么、改哪里、用什么 API**。
> 视觉以 HTML 为准，**禁止移植 CSS**。

---

## 0. 差异总表（先看这个）

| # | 区域 | 现状 | 目标 |
|---|---|---|---|
| 1 | 标题区 | 名称、概述、请求 ID（`folder/name.yml` 路径）挤在同一行，都有边框 | **两行**：第 1 行名称（13px、**加粗**），第 2 行概要（11px、浅色、占位「添加概要…」）；**移除 `.yml` 路径展示**，路径降级为名称的 Tooltip |
| 2 | URL 行 | method(100) + url + 发送 + **保存 + 另存为 + 更多** | method(88) + url + **⋯（5 项菜单，含编辑记录）** + 发送（保存/另存为见附录 A） |
| 3 | 分段 tab | MyGo `ui.Tabs` 默认样式 | 34 高、未选中灰字、选中蓝字 + 2px 蓝下划线、**前带 5px 小圆点**（有内容时） |
| 4 | 表格（4 处复用） | 无外框、表头无底色、行无分隔、输入框常驻边框、每行常驻 ↑↓ | 外框 `Border(1)+Radius(10)`、表头 30 高 + `t.Surface` 底、行 34 高 + 1px 分隔、输入框**默认带轮廓**（不是 hover 才显）、↑↓ 收进 hover |
| 5 | 参数/请求头部/变量 | `kvEditor` 同上 | 同上 + 右上「批量编辑」 |
| 6 | 请求体 | 类型下拉 + 从请求体生成字段 + 格式化；**TextArea 下方固定挂字段表格** | JSON 下拉 + 格式化 + 复制 + `原文/字段表格` **分段切换** + 生成数据表格；两者互斥占满 |
| 7 | 认证 | 类型下拉 + 按类型分支（basic/bearer/apikey/inherit/none） | **保留全部分支**，只对齐标签列宽（64）+ 控件宽度 |
| 8 | 响应字段 | 只有 `fieldTable`（`Req.Fields`）；响应文档另在响应面板（`responseTypeBar` + `responseSampleView`） | 把**已存在的 `Req.RespDoc`**（`Sample/Headers/Params/ContentType`）组织进本分段的三个子视图，**不新增字段**；`contentType` 的编辑入口**只保留在本分段** |
| 9 | 断言 | 无表头、无外框；底部有 3 个示例按钮 | 说明 + 表格（说明/表达式/×）+ 添加一行；**示例按钮保留**（设计稿没有，但有用） |
| 10 | 文档 | `Segmented(编辑/预览)` + TextArea 或渲染 | 右上三按钮「编辑 / 生成接口文档 / 下载」+ 直接渲染 Markdown |
| 11 | ⋯ 菜单 | 复制 cURL / 生成代码 / 从 cURL 导入 / 请求设置 / 生成接口文档 / 撤销 / 重做 | **5 项**：编辑记录 / 导入 CURL / 导出 CURL / 代码生成 / 格式化 URL |
| 12 | 请求设置 | 只在 ⋯ 菜单里弹 `reqSettingsOpen` 弹窗 | **独立成第 10 个分段「设置」**，内联在页内，不再弹窗 |

---

> ### 布局（先读这条）：**照设计稿，不自行增减列**
>
> 请求标题、URL、变量与分段 tab 始终全宽；只有**分段内容**与**响应**参与分栏。
> `toggleSplit` 在左右 / 上下之间切换：左右时响应从 tab 下方开始占右列，上下时响应在请求内容下方。
> 原型见同目录 `request-response-layout.html`。请求 URL 下方不再展示变量/变量值 chips，
> 变量仍通过「变量」分段编辑。参数/请求头/表单/字段表的表头可拖动名称列边界调整输入框宽度。
> 打开请求/文档不在底栏写 folder/name 路径。请求设置只保留可编辑项，不再显示生命周期/响应文档
> 只读镜像；响应示例菜单按切换、管理、保存/生成三组分隔。除此之外：
> - 每个分段内部**单列纵向**（工具行 → 表格 → 添加一行），不要把两个表格并排
> - 表格**整行占满**，不要做成左右两个半宽表格
>
> 判据：同一分段内两个区块/表格的左边缘 X 必须相同。

## 1. 尺寸与 token

| 项 | 值 |
|---|---|
| 表格外框 | `Border(1, t.Border).Radius(10)` |
| 表头 | 高 **30**、`Background(t.Surface)`、下边框 1 DIP、字号 11 `TextMuted` |
| 表格行 | 高 **34**、行间 1 DIP `t.Border`（末行不加） |
| 行列宽 | 勾选 26 / 名称 150 / 值 `Grow(1)` / 说明 130 / 删除 20 |
| 行内输入框 | 高 **26**、**默认 `Border(1, t.Border)`**；hover 加深；聚焦 `Border(1, t.Accent)` + 3 DIP 光圈 |
| 表单输入框（认证 / 设置分段） | `singleLineInputSignal(&v)`，高度用 `Height(appControlHeight)`（beta.20 起；旧口径「不要写 Height」已作废，原因见 README §4.1） |
| 分段 tab | 高 **34**、`FontSize(12)`、选中 `t.Accent` + 底边 2 DIP、圆点 5×5 `t.Accent.Alpha(0.85)` |
| 标题区 | 两行：名称 13/**加粗**/行高 17，概要 11 浅色/行高 15；行间不加 Gap，区高约 42（含上下 padding 4/5） |
| URL 行 | 高 32 控件、`Gap(8)`、`Padding(8,12)` |
| 按钮 | 常规 30，小号 26（`.btn.sm`） |

---

## 2. ⋯ 菜单（按设计方要求，其余项丢弃）

**5 项，顺序固定**（编辑记录由标题行的时钟图标迁入，每项带图标）：

| 顺序 | 文案 | 动作 |
|---|---|---|
| 1 | 编辑记录 | `a.openEditHistoryFor(tab.Req.ID)`（原标题行时钟按钮） |
| 2 | 导入 CURL | `a.curlOpen, a.curlText = true, ""` |
| 3 | 导出 CURL | `mygo.Clipboard.WriteText(cURLCommand(tab.Req))` + `a.setStatus(T("已复制 cURL"), false)` |
| 4 | 代码生成 | `a.openCodeGen(tab)` |
| 5 | 格式化 URL | 新增：规范化 URL（去多余空格、补协议、query 排序可选） |

**丢弃**（设计方确认）：

| 原菜单项 | 处理 | 影响 |
|---|---|---|
| 从 cURL 导入… | 被「导入 CURL」取代 | 无 |
| 复制 cURL | 被「导出 CURL」取代 | 无 |
| 生成代码… | 改名「代码生成」 | 无 |
| 生成接口文档… | **丢**（文档 tab 有「生成接口文档」按钮） | 无 |
| 撤销 / 重做 | **丢**（设计方已定：靠 Ctrl+Z / Ctrl+Y） | 无 |
| 请求设置… | **移入分段 tab**（设计方已定，见 §3.10） | 无，功能完整保留 |

菜单样式：白底、8 圆角、1 边框、`0 8px 24px` 阴影、`min-width 170`、padding 4、项高 30（图标 14 + 文字 12、`Gap(8)`）。

```go
more := ui.ButtonBase(c).Label(T("更多操作")).Width(32).Height(32).
    Border(1, t.Border).Radius(appControlRadius)
more.PopoverMenuButton(func(m *ui.Menu) {
    if m.Item(T("导入 CURL")).Chosen() { a.curlOpen, a.curlText = true, "" }
    if m.Item(T("导出 CURL")).Chosen() { /* 复制 */ }
    if m.Item(T("代码生成")).Chosen() { a.openCodeGen(tab) }
    if m.Item(T("格式化 URL")).Chosen() { a.formatURL(tab) }
})
```

---

## 3. 逐块改动

### 3.1 标题区（`requestTitle`）

- [ ] 由一行 `Row` 改为两行 `Column`：名称独占第 1 行，概要在第 2 行
- [ ] 名称 13px + **`Bold()`**：13 regular 与 11 概要并排会读成"两个同级字段"，加粗才有标题感
- [ ] 概要 11px、`TextMuted`，占位「添加概要…」，`Grow(1)` 占满行宽
- [ ] **删除请求 ID / `.yml` 路径的文字展示**（`ui.Text(c, tab.Req.ID)` 整段移除）；
      路径改挂到名称输入框的 `Tooltip`，信息不丢但不占版面
- [ ] 两行都用 `softField`（无边框、hover 显线、聚焦 accent）

> 为什么要拆两行：原来名称、概要、路径三者按 1:2:auto 挤在一行，概要被压成窄列，
> 而路径是树里已经能看到的冗余信息。拆开后名称是标题、概要是副标题，层级才对。

### 3.2 URL 行

- [ ] method 选择器宽 100 → **88**
- [ ] 「更多」按钮改为 §2 的 5 项菜单（`PopoverMenuButton`，每项 `Icon`）
- [ ] 「保存」改为**图标按钮**（磁盘图标、30×30、`iconbutton.Button`），放在 **⋯ 菜单左侧**（URL 行顺序：method → url → 保存 → ⋯ → 发送）
- [ ] 「另存为」移入集合树或文件菜单（设计稿 URL 行无此按钮）
- [ ] URL 输入框 `Font("monospace").FontSize(12)`，变量 `{{x}}` 高亮**已由 `urlInput` 实现**，只确认字号

### 3.3 分段 tab（`ui.Tabs` → 自绘或加样式）

`ui.Tabs` 若无下划线/圆点能力，改为 `ui.Row` + `ui.ButtonBase` 自绘：

```go
ui.Row(c).Height(34).Gap(2).Padding(0, 12).Children(func() {
    for i, label := range requestSectionLabels() {
        b := ui.ButtonBase(c).Label(T("请求分段：")+label).Height(34).Padding(0, 10)
        if i == tab.Section {
            b.BorderWidth(0, 0, 2, 0).BorderColor(t.Accent)
        }
        b.Children(func() {
            if sectionHasContent(tab, i) {
                ui.Box(c).Width(5).Height(5).Radius(2.5).Background(t.Accent.Alpha(0.85))
            }
            col := t.TextMuted
            if i == tab.Section { col = t.Accent }
            ui.Text(c, label).FontSize(12).TextColor(col)
        })
        if b.Clicked() { tab.Section = i }
    }
})
```

**圆点规则**（`sectionHasContent`）：请求体=有内容、请求头部=有行、响应字段=有字段、文档=有 Markdown、参数=有参数。
其余（认证/变量/脚本/断言/**设置**）不显示——它们没有"有内容/空"的语义。

### 3.4 表格组件（抽公共 helper，4 处复用）

新增 `kvTable(c, key, rows, tab, withDesc bool, opts...)`，替换 `kvEditor` 的内部渲染：

- [ ] 外层 `Border(1,t.Border).Radius(10)`，表头 `Height(30).Background(t.Surface)`
- [ ] 列宽按 §1（名称 150 固定、值 Grow、说明 130 固定）
- [ ] 行 `Height(34)` + 下边框
- [ ] 行内输入框 `Height(26)` + **默认 `Border(1, t.Border)`**
      **注意**：不要做成"透明边框、hover 才显"——表格里没有轮廓的输入框，用户分不清哪里能编辑
- [ ] **↑↓ 只在 `row.Hovered()` 时渲染**，各宽 20，紧贴 ✕ 左侧
- [ ] 底部「添加一行」（去掉 `+` 号），距表格 `Height(8)`
- [ ] 参数/请求头部右上加「批量编辑」文字按钮（打开批量文本编辑弹层）

### 3.5 请求体（`bodyEditor`）

- [ ] 顶部：类型下拉（宽 150，选项 JSON/Form/Text/XML/Binary）+ 「格式化」「复制」小按钮
- [ ] 次行：`原文 / 字段表格` 分段（`ui.Segmented`）+ 右对齐「生成数据表格」
- [ ] 正文按分段切换：
  - 原文 → `ui.TextArea(&tab.Req.BodyRaw).Font("monospace").Fill().MinHeight(160)`
  - 字段表格 → `fieldTable(&tab.Req.Fields)`（已存在，套用 §1 表格样式）
- [ ] **删除**原文下方固定挂的「请求体字段」标题 + 表格（改由分段承载）
- [ ] `form/multipart` 类型仍走 `kvEditor`（表单字段表格）

### 3.6 认证（`authEditor`）

- [ ] 标签列统一宽 **64**（「认证方式」「Token」等），样式 `FontSize(11.5).TextMuted`
- [ ] 下拉宽 200，输入框 `Grow(1)`
- [ ] **保留全部分支**（inherit/basic/bearer/apikey/none），设计稿只展示了 Bearer
- [ ] 删除"类型"「认证方式」重复表述，统一叫「认证方式」

### 3.7 响应字段（**复用已有 `Req.RespDoc`，不新增字段**）

数据源已核实：`model.go:88 Request` → `RespDoc *respDoc`（`respdoc.go:14`），结构为：

| respDoc 字段 | 用途 | 本分段对应 |
|---|---|---|
| `Sample string` | 响应样例文本 | **响应数据**子视图 |
| `Headers []KV` | 响应头 | **响应头**子视图 |
| `Params []respParam` | 响应字段表 | **字段表格**子视图 |
| `ContentType string` | json/text/xml/html/binary | **响应类型**下拉 |
| `Type string` | object/array | 保留不改 |

现状：`responseTypeBar`（响应面板标题旁）+ `responseSampleView`（响应面板里）已经能编辑 contentType 与 sample；
`respdoc.go` 与桌面端共享同一份 `respdoc` 块。

- [ ] 次行：`响应数据 / 响应头 / 字段表格` 分段（`ui.Segmented` 绑 `tab.DocsMode` 之类新枚举，或复用一个局部 int），右对齐「响应类型」下拉（绑 `doc.ContentType`，复用 `respTypeLabels()`）+ `JSON` tag（显示当前类型）
- [ ] 第三行：「生成数据表格」（`fields.Derive(doc.Sample)` → `doc.Params`）「从当前响应生成」（`a.saveResponseSample(tab)`）+ 右对齐「格式化」（JSON/XML 美化 `doc.Sample`）
- [ ] 说明行：`响应数据只作用于本页；字段表格需点「生成数据表格」手工派生。JSON/XML 可一键格式化`
- [ ] 正文按子视图切换：
  - 响应数据 → `ui.TextArea(&doc.Sample).Font("monospace")`
  - 响应头 → `kvTable`（绑 `doc.Headers`，无「说明」列）
  - 字段表格 → 复用 `fieldTable`（绑 `doc.Params`，注意 `respParam` 与 `Field` 结构不同，需单独渲染）
- [ ] `doc := tab.Req.ensureRespDoc()` 取指针，写入后 `tab.Dirty = true`
- [ ] **响应类型编辑只在分段**（已定）：把响应面板的 `responseTypeBar`（`respdoc_view.go:19`）**降级为只读**——
      去掉可编辑的 `ui.Select`，只保留「上次响应的实际类型徽标 + 样例大小」两个信息位；
      编辑入口统一走本分段的「响应类型」下拉
- [ ] 若认为那两个信息位也没必要，可整段删除 `responseTypeBar`；**但不要保留第二个可编辑下拉**

### 3.8 断言（`assertEditor`）

- [ ] 顶部说明：`断言在 post-response 后求值，表达式为 JS 布尔；可引用 res 与 bru 变量`
- [ ] 套用 §1 表格：表头 `说明 / 表达式 / (×)`，行高 34
- [ ] 底部「添加一行」
- [ ] **保留** 3 个示例按钮与「上次结果 N / M 通过」（设计稿没有，但有用）

### 3.9 文档（`requestDocs`）

- [ ] 右上三个按钮：`编辑` / `生成接口文档` / `下载`
- [ ] `编辑` → 切到编辑态（等价原 `DocsMode=edit` 的 TextArea）
- [ ] `生成接口文档` → `a.openDocGen()`
- [ ] `下载` → 导出 Markdown
- [ ] 非编辑态直接渲染 Markdown（现有 renderer 复用）

### 3.10 设置分段（原弹窗改为内联分段）

**已定：请求设置从 ⋯ 菜单里拿出来，独立成第 10 个分段。**

- [ ] `requestSectionLabels()` 追加 `T("设置")`（索引 9）
- [ ] `requestPane` 的 `switch tab.Section` 追加 `case 9: a.requestSettingsPane(c, tab)`
- [ ] 新增 `a.requestSettingsPane`：把 `view_request_settings.go` 的表单体搬到页内，**去掉 Modal 外壳与「完成」按钮**
- [ ] 删除 `requestSettingsDialog`（`view_request_settings.go`）与 `a.reqSettingsOpen` 菜单入口；
      若其它地方仍引用 `reqSettingsOpen`，一并清理（`grep -n reqSettingsOpen`）
- [ ] 布局：`标签宽 104 + 控件`，行间距 11（`.formrow`）
- [ ] 字段全部复用 `Request` 现有字段，**不新增**：

| 标签 | 字段 | 控件 |
|---|---|---|
| 超时 | `TimeoutSec int` | `a.numberStepper(...)`（`ui_stepper.go`，内部用 `ui.NumberInput` + 子部件设样式）+ 后缀「秒（0 = 跟随全局）」 |
| 跟随重定向 | `FollowRedirects *bool` | 三态下拉：跟随全局/跟随/不跟随 → `nil/true/false`（复用 `selectString`） |
| 最大重定向次数 | `MaxRedirects int` | `a.numberStepper(...)`（同上） |
| URL 编码 | `EncodeURL *bool` | 三态下拉：跟随全局/编码/不编码（复用 `selectString`） |
| 证书校验 | `InsecureSSL bool` | `ui.Checkbox` + 文案「忽略校验（仅调试自签证书时使用）」 |

- [ ] 底部两行只读信息：`生命周期` → `lifecycleLine(r)`；`响应文档` → `respDocSummary(r.RespDoc)`
- [ ] 顶部说明：`未显式设置时跟随全局设置；保存后写入请求文件`
- [ ] 每个控件变更后 `tab.Dirty = true`（步进器在 `numberStepper` 的 `onChange` 里置脏）
- [ ] 下拉走 `selectString`（已内含 `.Height(appControlHeight)`），与步进器同高

---

## 4. 组件映射

| HTML | MyGo |
|---|---|
| `.reqhead` 标题区 | `ui.Column(c)` 两行 + `softField`（无边框、hover 显线、聚焦 accent）；**不走 `singleLineInput`**（它是轻量文本行，不是表单控件） |
| `.urlbar` | `ui.Row(c).Gap(8)` |
| `.method` | `ui.Select(&method, methods).Width(88)` |
| `.morewrap .menu` | `ui.ButtonBase(...).PopoverMenuButton(func(m *ui.Menu){...})` |
| `.secs .sec` | 自绘 `ui.ButtonBase` + `BorderWidth(0,0,2,0)` |
| `.sec .dot` | `ui.Box(c).Width(5).Height(5).Radius(2.5)` |
| `.tbl` | `ui.Column(...).Border(1,t.Border).Radius(10)` |
| `.tbl .hd` | `ui.Row(c).Height(30).Background(t.Surface)` |
| `.tbl .tr` | `ui.Row(c).Height(34)` + 行下边框 |
| `.ck` | `ui.Checkbox(c, &b, "")` + `Label()` 提供 a11y |
| `.area` | `ui.TextArea(...).Font("monospace")` |
| `.seg` | `ui.Segmented(c, &mode, ...)`（**注意：不要给它加 Background，见 skill 规则 9**） |
| `.tag` | `ui.Row(...).Padding(1,7).Radius(10).Background(t.Accent.Alpha(0.12))` |

---

## 5. 文案清单（需同步 `locale_en.go`）

新增：`添加概要…`、`编辑`、`导入 CURL`、`导出 CURL`、`代码生成`、`格式化 URL`、`批量编辑`、`添加一行`、`原文`、`字段表格`、`生成数据表格`、`从当前响应生成`、`响应类型`、`响应数据`、`响应头`、`复制`、`下载`、`生成接口文档`、`设置`（分段名）、`未显式设置时跟随全局设置；保存后写入请求文件`

改动：`类型` → `认证方式`（认证段）；`+ 添加一行` → `添加一行`；`请求体字段`（删除）

保留：`发送`、`保存`、`格式化`、`断言` 相关全部

---

## 6. 代码骨架（表格 helper）

```go
// kvTable 是参数/头部/变量/表单四处共用的表格外观：
// 外框 + 浅灰表头 + 34 高行 + 默认带轮廓的输入框。
// 行内 ↑↓ 只在 hover 时出现，避免常态拥挤（设计稿无此控件，但排序功能保留）。
func kvTable(c *ui.Context, key string, rows *[]KV, tab *tab, withDesc bool, opts kvTableOpts) {
	t := c.Theme()
	ui.Column(c).Gap(0).Border(1, t.Border).Radius(10).Children(func() {
		// 表头
		ui.Row(c).Height(30).Padding(0, 10).Gap(8).Background(t.Surface).
			BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			ui.Box(c).Width(26)
			ui.Text(c, T("名称")).Width(150).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("值")).Grow(1).FontSize(11).TextColor(t.TextMuted)
			if withDesc {
				ui.Text(c, T("说明")).Width(130).FontSize(11).TextColor(t.TextMuted)
			}
			ui.Box(c).Width(20)
		})
		for i := range *rows {
			i := i
			c.Key(fmt.Sprintf("%s-%d", key, i))
			row := ui.Row(c).Height(34).Padding(0, 10).Gap(8).AlignItems(ui.Center)
			row.BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
			row.Children(func() {
				ui.Box(c).Width(26).Children(func() {
					ui.Checkbox(c, &(*rows)[i].Enabled, "").Label(...)
				})
				kvField(c, &(*rows)[i].Name, row, 150, T("名称"))
				kvField(c, &(*rows)[i].Value, row, 0, T("值")) // 0 = Grow(1)
				if withDesc {
					kvField(c, &(*rows)[i].Description, row, 130, T("说明"))
				}
				if row.Hovered() {
					// ↑↓ 收进 hover 区
				}
				ui.Box(c).Width(20).Children(func() { /* ✕ */ })
			})
		}
	})
}

// kvField 是行内输入框：常态无边框，hover 显线，聚焦显 accent。
func kvField(c *ui.Context, v *string, row ui.Element, w float32, label string) {
	in := ui.TextInput(c, v).Height(26).Label(label).Border(1, t.Border)
	if w > 0 { in = in.Width(w) } else { in = in.Grow(1) }
	// 轮廓默认可见：不要在未 hover 时清零，否则可编辑区域看不出来。
}
```

---

## 7. 验收清单

- [ ] 9 个分段逐个点开，无溢出、无错位
- [ ] 表格：表头浅灰底、行 34 高、行间分隔线、**输入框默认有轮廓**（未 hover 也看得出是可编辑框）
- [ ] 分段 tab：选中蓝字 + 2px 下划线，有内容的分段前有 5px 圆点
- [ ] 分段共 **10 个**，「设置」在最末
- [ ] 设置分段 5 个字段可改（超时/跟随重定向/最大重定向/URL 编码/证书校验），改后 `tab.Dirty` 为真；底部两行只读信息正确
- [ ] URL 行按钮顺序为 **保存 → ⋯ → 发送**（保存紧邻 ⋯ 左侧）；`另存为` 不在 URL 行
- [ ] ⋯ 菜单共 5 项，顺序为 编辑记录、导入/导出 CURL、代码生成、格式化 URL，每项带图标；点击空白关闭
- [ ] URL 中 `{{变量}}` 高亮可见
- [ ] 1180×800 与 1440×900 下右侧响应面板不被挤压（**导出截图人工确认**）
- [ ] 中英文切换后 tab 与表头不截断

---

## 8. 契约测试（已建，默认 skip）

三层测试在 `internal/app/`，`*_ENFORCE=1` 才作为门禁：

| 层 | 文件 | 当前基线 | 测什么 |
|---|---|---|---|
| P0 语义 | `view_request_spec_test.go` | **0 项**（已全部达标） | 分段数 10、⋯ 菜单 5 项、批量编辑、「添加一行」、请求体三件、响应字段三视图、设置 5 字段、文档三按钮、响应类型只在分段内 |
| P1 几何 | `view_request_geometry_test.go` | **0 项**（已全部达标） | 分段 tab 高（34±5）、表头到首行间距（≥28）、URL 行顺序 保存→⋯→发送、不溢出 |
| P2 视觉 | `view_request_visual_test.go` | **2 项**（1×2） | **表格内输入框没有可见轮廓**：`kvField/kvFieldShrink` 用 `Border(1, Transparent)`，hover 才画线 |

```bash
. ~/.vfox-env.sh
export TMPDIR=/home/zq-deepin/.cache/pwtmp GOTMPDIR=$TMPDIR
REQ_SPEC_REPORT=1   go test . -run '^TestReqSpec$'     -v
REQ_GEOM_REPORT=1   go test . -run '^TestReqGeometry$' -v
REQ_VISUAL_REPORT=1 go test . -run '^TestReqVisual$'   -v
bash doc/mygo版本ui优化/modules/04-请求详情/verify-request.sh   # 一键（改完必须 exit=0）
```

**反向验证结论**（已做过，说明断言有效）：

- 给表头加 `Height(30).Background(t.Surface)` → 视觉归零 ✓
- 分段改为自绘 `ButtonBase` → 分段高度项归零 ✓
- 表头到首行间距从 25.9 → 31.4，跨过 28 门槛 ✓
- URL 行顺序未改 → 该项仍红 ✓（确认不是假绿）

**框架限制与已废弃结论**：

1. `ButtonBase` 有约 **37.4 DIP** 的内在最小高，`.Height(34)` 压不住，所以分段高度容差给到 5、
   别写死 34。（`TextInput` 不同：它的高度由 padding + 行高决定，`.Height()` 根本不参与——
   要统一高度请用 `singleLineInput`，见 README §4.1。）
2. 表格行高同理，故用「表头到首行间距 ≥28」代替绝对行高（区分度足够：现状 25.9）。
3. 分支说明：早期「让复合控件独占一行避开参照物」的结论已废弃，`NumberInput` 一律换成
   `numberStepper` 自拼，高度与文字居中都能测。

---

## 附录 A：三项取舍（已由设计方决定）

| 项 | 决定 | 落地位置 |
|---|---|---|
| 请求设置 | **放进分段 tab**，成为第 10 个分段「设置」 | §3.10 |
| 撤销 / 重做 | **靠快捷键**（Ctrl+Z / Ctrl+Y），菜单项丢弃 | §2 丢弃表 |
| 保存 | **URL 行内的图标按钮**，位置在 ⋯ 菜单**左侧**（顺序：保存 → ⋯ → 发送） | §3.2 |

> 顺带：因为保存只留一个图标，`另存为` 必须另行安置（建议集合树右键），否则该功能无入口。

## 附录 B：字段核对结论（已核实，勿再新增）

| 规格初稿的猜测 | 实际 | 结论 |
|---|---|---|
| 需要新增 `Req.ResponseSample` / `ResponseType` | **已存在** `Req.RespDoc.Sample` / `.ContentType`（`respdoc.go:14`） | 直接复用，**不要新增字段** |
| 响应字段表格需要新结构 | 已有 `respDoc.Params []respParam` | 复用；注意 `respParam` ≠ `Field` |
| `formatURL` 需实现 | 不存在 | **需新增**，建议放 `url.go` |
| 导出 cURL | `cURLCommand(r *Request) string` 已有（`codegen.go:12`） | 复用 |
| 代码生成 | `a.openCodeGen(tab)` 已有（`view_codegen.go:10`） | 复用 |
| 导入 cURL 弹窗 | `a.curlOpen` / `a.curlText` 已有 | 复用 |

> 教训：写清单时凡引用"新增字段"，必须先 grep 结构体；本项目响应文档能力早已存在，
> 若照截图猜会造出重复字段并破坏与桌面端的 `respdoc` 共享格式。
