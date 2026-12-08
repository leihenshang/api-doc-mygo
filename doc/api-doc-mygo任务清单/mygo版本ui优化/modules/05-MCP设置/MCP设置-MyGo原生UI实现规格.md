# MCP 服务设置 · MyGo native 实现规格

> 依据：`mcp-settings.html`（本目录，900×800，8 分组可交互）。
> 现状：`view_mcp.go`（276 行，5 个子标签）。
> 视觉以 HTML 为准，**禁止移植 CSS**。字段全部对照 `internal/settings/settings.go` 核实。

---

## 0. 现状 → 目标

**现状** `view_mcp.go:mcpPanel` 是「标题 + 状态 + 停止按钮 + 5 个子标签（服务/权限/集合/客户端/审计）+ 保存」，
每个标签内是若干裸控件竖排（无分组卡片、无表头、工具组是逗号分隔文本框）。

| # | 现状 | 目标 | 理由 |
|---|---|---|---|
| 1 | 5 个子标签，切换才看到对应项 | **单页 8 个分组卡片**，一屏滚动看完 | 配置项只有 8 组，切标签反增加点击；设置类页面看"全貌"更重要 |
| 2 | 工具组 = 逗号分隔文本框（`read, write, send`） | **4 个复选框**：读取 / 写入 / 发送请求 / 文档 | 文本要用户记合法值；复选框可发现、防拼错 |
| 3 | 集合白名单 = 逗号分隔文本框 | **已打开集合勾选列表** | 同上；且能显示每个集合的请求数 |
| 4 | 写权限 = 独立勾选「允许写集合」 | 同（保留），移到集合分组标题右侧 | 与集合授权同视觉层级 |
| 5 | 永久信任只存在于 `MCPAlwaysGroups`，**界面无展示** | **永久信任的工具组列表**（可单条移除/清空） | 写了却看不到，用户无法撤销 |
| 6 | 审计 = 过滤输入 + 文本行 | 过滤 + **表格**（时间/工具/风险/结果/耗时） | 表格能扫读；风险与结果用彩色标签 |
| 7 | 保存按钮在各标签底部 | **统一底栏**（脏提示 + 取消 + 保存） | 与设置页其它分区一致 |

**保留不动**：顶部的运行状态与「停止」按钮（真在起停监听端口）、保存后的落盘逻辑、审计的打码与轮转说明。

---

## 1. 容器与尺寸

> ## 布局：**与 HTML 基准完全一致**（本页 = 8 个分组纵向单列）
>
> `mcp-settings.html` 里 8 个分组是**从上到下一条列**排下来的，实现必须与之一致：
> 不要为了"省滚动"把分组摆成 `ui.Row` 套两个 `Column` 的双列。理由只针对本页——
> 并排会让"服务"和"可访问的集合"同高，视线在左右之间来回跳；配置项本就有先后顺序。
>
> **这条只约束本页**。其它界面的列数一律照各自的设计稿，不要因为这条去动它们：
> 例如设置页「外观」是设计稿的 `.grid` 两列（语言 | 外观），**保持两列**；
> 概览页统计卡 4 列、信息卡 2 列，也**保持原样**。

| 项 | 值 |
|---|---|
| 面板 | 复用现有 `mcpPanel` 容器宽（不新增弹窗） |
| 分组排布 | 本页设计为**单列**：`ui.Column(c).Gap(10)` 顺序放 8 个 `mcpGroup`，不套 `ui.Row` 分栏 |
| 内容 padding | `Padding(12, 16)`，分组间距 `Gap(10)` |
| 分组卡片 | `Border(1, t.Border).Radius(10)`、`Padding(10, 12)`、白底 |
| 组标题 | `FontSize(12.5).Bold()`，与首行间距 7 |
| 表单行 | 标签宽 **96**、行间距 7 |
| 输入框 | 高 30、`Border(1, t.Border)`（**默认可见轮廓**，不要透明） |
| 列表行 | 高 32、行间 1 DIP `t.Border`、hover `t.Surface` |
| 审计表 | 表头 30 + `t.Surface` 底；行 32 |
| 底栏 | 高 52、上边框、右对齐 |

---

## 2. 字段映射（**逐项核实，勿新增字段**）

| 原型位置 | native 字段 | 控件与注意 |
|---|---|---|
| 服务 · 启用内嵌 MCP 服务 | `prefs.MCPEnabled bool` | Checkbox |
| 服务 · 只读模式 | `prefs.MCPReadOnly bool` | Checkbox；勾选后禁用「允许写集合」 |
| 服务 · MCP 地址 | `prefs.MCPAddr string` | TextInput，**单串 `host:port`**（不是 addr+port 两个框） |
| 启用的工具组 ×4 | `prefs.MCPGroups []string` | 值只能是 `read` / `write` / `send` / `docs`；至少留 1 个 |
| 风险操作前要求确认 | `prefs.MCPConsentDisabled bool` | **语义取反**：勾选「要求确认」= `MCPConsentDisabled=false` |
| 永久信任的工具组 | `prefs.MCPAlwaysGroups []string` | 组名列表；移除用切片删除 + `saveSettings` |
| 可访问的集合 | `prefs.MCPAllow []string` | 勾选已打开集合；值用 `col.Name`（与现有 `mcpClientConfig()` 一致） |
| 允许写集合 | `a.mcpWritable`（app 字段，非 prefs） | Checkbox；受「只读模式」禁用 |
| 鉴权 · 访问令牌 | `prefs.MCPToken string` | 只读展示 + 「重新生成」（`mcp_server.go` 已有生成逻辑，复用） |
| 鉴权 · 浏览器来源 | `prefs.MCPAllowOrigins []string` | TextInput 逗号分隔 ↔ `splitList()`（`view_mcp.go` 已有） |
| MCP 配置示例 | `a.mcpClientConfig()` | `pre` + 一键复制（已有） |
| 调用审计 | `a.mcpAuditFilter` + 审计条目 | 过滤输入 + 表格 |

> **不要**按 wails 版引入 `grants(tool+project)`：native 的信任粒度是**工具组**（`MCPAlwaysGroups`），
> 强行引入 tool 级授权需要改 `mcp_server.go` 的判定逻辑，超出 UI 范围。

---

## 3. 逐块改动

### 3.1 外壳

- [ ] 删除 5 个子标签行（`T("服务")/T("权限")/T("集合")/T("客户端")/T("审计")` 那段 `for`）
- [ ] 删除 `a.mcpSection int` 相关状态（若仅此处使用）
- [ ] 内容区改为 `ui.Scroll(...).Padding(12,16)` + 8 个 `mcpGroup(c, title, body)` 卡片
- [ ] 本页**单列**：卡片之间只靠 `Gap(10)` 纵向分隔，不套 `ui.Row` 两个 `Grow(1)` 的 `Column`（这是本页设计，不代表其它页）
- [ ] 底栏抽 `mcpFooter`：脏提示 + 取消 + 保存（保存仍调 `a.saveMCPSettings()`）

### 3.2 服务

- [ ] 状态徽标（运行中/已停止）+ 状态文案 + 「停止」按钮，放组标题右侧
- [ ] 启用 / 只读 两个 Checkbox 同一行
- [ ] MCP 地址输入（单串）+ tooltip「host:port」
- [ ] 说明：`只读模式下所有集合都不可写，「允许写集合」会一并失效。`

### 3.3 启用的工具组

- [ ] 4 个 Checkbox，值 `read` / `write` / `send` / `docs`
- [ ] 点击取消最后一个时回弹并 `setStatus("至少保留一个工具组")`
- [ ] 说明：`不用的组不注册，可缩小 AI 的工具列表。`

### 3.4 风险确认 + 永久信任

- [ ] 「风险操作前要求确认」Checkbox（写 `MCPConsentDisabled = !checked`）
- [ ] 取消勾选时「永久信任」整块隐藏
- [ ] 永久信任列表：组名 + 移除 + 「清空全部」
- [ ] 空态：`暂无永久信任的工具组；风险调用时可在弹窗里选择「总是允许」。`

### 3.5 可访问的集合

- [ ] 组标题右侧：`已授权 N 个` + 「允许写集合」Checkbox
- [ ] 列表：`N. 集合名` + 勾选（`MCPAllow` 增删）
- [ ] 说明：`只勾选需要的集合；未勾选的集合对 MCP 不可见。`

### 3.6 鉴权

- [ ] 访问令牌：只读输入（mono）+ 「重新生成」（生成后 `setStatus` 提示同步更新工具配置）
- [ ] 浏览器来源：逗号分隔输入（`MCPAllowOrigins`）
- [ ] 说明：`令牌用于外部 AI 工具鉴权；浏览器来源留空表示拒绝一切浏览器来源。`

### 3.7 配置示例

- [ ] `pre` 显示 `a.mcpClientConfig()` + 「一键复制」
- [ ] 说明：`配置 JSON 只保存集合白名单与写开关；Token 在 settings.json。`

### 3.8 调用审计

- [ ] 过滤输入（保留现有 `a.mcpAuditFilter`）
- [ ] 表格：时间 / 工具 / 风险 / 结果 / 耗时，风险与结果用彩色 `pill`
- [ ] 保留现有限制说明：`显示 N 条（参数中的 token/password/secret 已打码；文件超过 2 MB 自动轮转）`

---

## 4. 组件映射

| HTML | MyGo |
|---|---|
| `.grp` 分组卡片 | `ui.Column(c).Border(1, t.Border).Radius(10).Padding(10, 12)` |
| `.grp > .gt` 组标题行 | `ui.Row(c).Gap(8).AlignItems(ui.Center)` |
| `.row > label.lbl` | `ui.Text(c, lbl).Width(96).FontSize(11.5).TextColor(t.TextMuted)` |
| `.ck` | `ui.Checkbox(c, &b, label)`（MyGo 原生已带方框与勾） |
| `.inp` | `singleLineInput(c, &s).Border(1, t.Border)`（不要写 `Height()`，原因见 README §4.1） |
| `.list / .li` | `ui.Column(...).Border(1, t.Border)` + 每行 `ui.Row(c).Height(32)` |
| `.empty` | `ui.Text(...).FontSize(11).TextColor(t.TextMuted).Padding(10)` |
| `.tbl` 审计表 | `ui.Row(c).Height(30).Background(t.Surface)` 表头 + `Height(32)` 行 |
| `.pill` | `ui.Row(...).Padding(2,7).Radius(9).Background(color.Alpha(0.1))` + 文字同色 |
| `.badge.on` | 绿点 + 文字，`t.Success` 系 |

---

## 5. 文案清单（需同步 `locale_en.go`）

新增：`服务`、`监听`、`启用的工具组`、`读取（集合 / 请求 / 文档）`、`写入（创建 / 修改 / 删除）`、`发送请求`、`文档`、`风险操作前要求确认`、`永久信任的工具组`、`已授权 N 个`、`允许写集合`、`鉴权`、`浏览器来源`、`MCP 配置示例`、`调用审计`、`清空全部`、`移除`、`运行中`、`已停止`

删除：`服务`（子标签用）、`权限`、`集合`（子标签用）、`客户端`（子标签用）、`审计`（子标签用）、`MCP 分区：`（a11y 前缀）

**注意**：`集合` 与 `文档` 同时是子标签名与工具组名，删除子标签时要确认没误删分组标题用的同名 key。

---

## 6. 代码骨架

```go
func (a *app) mcpPanel(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(0).Children(func() {
		// 标题 + 状态 + 停止
		mcpHeader(c, a)
		// 8 个分组卡片
		ui.Scroll(c).Grow(1).Padding(12, 16).Children(func() {
			ui.Column(c).Gap(10).Children(func() {
				mcpGroup(c, T("服务"), func() { a.mcpServiceGroup(c) })
				mcpGroup(c, T("启用的工具组"), func() { a.mcpGroupsGroup(c) })
				mcpGroup(c, T("风险操作前要求确认"), func() { a.mcpConsentGroup(c) })
				if !a.prefs.MCPConsentDisabled {
					mcpGroup(c, T("永久信任的工具组"), func() { a.mcpAlwaysGroup(c) })
				}
				mcpGroup(c, T("可访问的集合"), func() { a.mcpAllowGroup(c) })
				mcpGroup(c, T("鉴权"), func() { a.mcpAuthGroup(c) })
				mcpGroup(c, T("MCP 配置示例"), func() { a.mcpExampleGroup(c) })
				mcpGroup(c, T("调用审计"), func() { a.mcpAuditGroup(c) })
			})
		})
		mcpFooter(c, a)
	})
}

func mcpGroup(c *ui.Context, title string, body func()) {
	t := c.Theme()
	ui.Column(c).Border(1, t.Border).Radius(10).Padding(10, 12).Children(func() {
		ui.Text(c, title).FontSize(12.5).Bold()
		ui.Spacer(c).Height(7)
		body()
	})
}
```

---

## 7. 验证清单

```bash
. ~/.vfox-env.sh
export TMPDIR=/home/zq-deepin/.cache/pwtmp GOTMPDIR=$TMPDIR
GOWORK=off MCPUI_SPEC_REPORT=1   go test . -run '^TestMCPSpec$'     -v
GOWORK=off MCPUI_GEOM_REPORT=1   go test . -run '^TestMCPGeometry$' -v
GOWORK=off MCPUI_VISUAL_REPORT=1 go test . -run '^TestMCPVisual$'   -v
bash doc/mygo版本ui优化/modules/05-MCP设置/verify-mcp.sh
```

人工确认：

- [ ] 启用/停用后徽标与状态文案同步变化
- [ ] 只读模式勾选后「允许写集合」变灰且被清空
- [ ] 工具组取消到只剩 1 个时不能再取消
- [ ] 永久信任：单条移除 / 清空全部 / 空态三种状态都对
- [ ] 取消「风险操作前要求确认」后永久信任整块消失
- [ ] 集合勾选数变化时「已授权 N 个」跟着变
- [ ] **8 个分组在同一列**：所有分组标题的左边缘 X 相同（两列布局会出现两个 X）
- [ ] 审计表在窄窗（1180）下不溢出，长工具名不撑破列
- [ ] 中英文切换后 4 个工具组名不截断

---

## 8. 契约测试（默认 skip）

| 层 | 文件 | 当前基线 | 测什么 |
|---|---|---|---|
| P0 语义 | `view_mcp_spec_test.go` | **0 项**（已达标） | 5 个子标签应消失；7 个分组标题存在；工具组 4 个复选框（且无逗号文本框）；集合无白名单文本框 + 有「允许写集合」；有「重新生成」；有「清空全部」；审计有表头列 |
| P1 几何 | `view_mcp_geometry_test.go` | **2 项** | **分组标题左缘不一致 → 被判成多列布局**（现状两列，差 462 DIP）；另有无溢出兜底与表头对齐 |
| P2 视觉 | `view_mcp_visual_test.go` | **0 项**（已达标） | 审计表头浅灰底（`t.Surface`） |

```bash
. ~/.vfox-env.sh
export TMPDIR=/home/zq-deepin/.cache/pwtmp GOTMPDIR=$TMPDIR
GOWORK=off MCPUI_SPEC_REPORT=1   go test . -run '^TestMCPSpec$'     -v
GOWORK=off MCPUI_GEOM_REPORT=1   go test . -run '^TestMCPGeometry$' -v
GOWORK=off MCPUI_VISUAL_REPORT=1 go test . -run '^TestMCPVisual$'   -v
bash doc/mygo版本ui优化/modules/05-MCP设置/verify-mcp.sh
```

> 当前唯一未达标项就是布局：语义与视觉已归零，几何 2 项全来自两列。
> 起因是实现方把 8 个分组排成了 `Row` 套两个 `Column` 的双列（宽窗省滚动），
> 与"单列纵向"不符。新增的「分组标题左缘一致」断言就是为此写的——两列必然出现两个不同的 X。

**两处试过但放弃的断言**（避免后来人重走）：

1. **「内容左留白」**：分组卡片把标题与内容一起包住，两者 X 相同；容器矩形又会取到全屏层 → 算不出真实 padding。弃用。
2. **「运行状态徽标底色」**：徽标底色需采文字**外侧**留白，但现状状态文字与面板背景同色（左 9px 纯白），
   采样拿到的 `found=false`（元素定位不稳定）。弃用，改为已验证可靠的表头底色。

> 说明：视觉层的徽标底色、分组卡片边框，建议在实现后**用截图人工确认**，不再写像素断言——
> 见 skill 规则「别为框架改不动的属性写死断言」。

---

## 附录：与 wails 版的差异（有意为之）

| 项 | wails（Naive UI） | 本规格 | 原因 |
|---|---|---|---|
| 信任粒度 | `grants(tool + project)` | `MCPAlwaysGroups`（**组级**） | native 的确认判定就是按组，改 tool 级要动 `mcp_server.go`，超出 UI 范围 |
| 监听 | addr + port 两个输入 | **一个 `host:port` 串** | `prefs.MCPAddr` 就是单串，拆开要改 schema |
| 集合写权限 | 每行一个「可写」 | **一个全局「允许写集合」** | native 只有 `a.mcpWritable` 一个开关 |
| 组织方式 | 4 个分区 + 弹窗 | 单页 8 分组 | 配置项少，一屏看全比切标签快 |
