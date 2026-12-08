# 环境管理 · MyGo native 实现规格（AI 可复刻）

> 依据：`environment-manager.html`（本目录，定稿视觉基准，900×442）。
> 目标：把「新建/重命名/删除 + 变量录入行」这条纵向控制流，改成
> **左环境列表 + 右变量表格** 的两栏结构。视觉以 HTML 为准，**禁止移植 CSS**。

---

## 0. 现状 → 目标（先读这张表）

现状 `dialogs.go:857 envDialog`，弹窗内容宽 748，全部控件竖向堆叠：

| # | 现状 | 目标 | 依据 |
|---|---|---|---|
| 1 | 标题「环境与变量」16 DIP | 「环境变量」14.5 DIP | HTML |
| 2 | 说明「发送前按顺序替换 {{变量}}…」 | 「敏感值的明文保存在 environments/&lt;环境&gt;.secrets.yml（已加入 .gitignore）」 | HTML |
| 3 | 「当前环境」+ `Select` 切换 | **删除**，由左侧列表取代 | HTML |
| 4 | 「新环境名」输入框 + 「新建环境」按钮 | **删除**，改左侧底部虚线「+ 新建环境」（点击内联输入） | HTML |
| 5 | 「环境新名称」+「重命名当前环境」 | **删除**，改为右侧「环境名」输入框就地改名 | HTML |
| 6 | 「删除当前环境」按钮 | **移到每个环境行内**（行尾垃圾桶） | HTML |
| 7 | 「新变量名」+「新变量值」+「添加环境变量」 | **删除三件套**，改「添加变量」文字按钮（在表格下方） | HTML |
| 8 | 表头 `启用/名称/值/敏感` | `启用/变量名/值/敏感值` + 行尾删除列 | HTML |
| 9 | 「保存环境」+「完成」 | 「取消」+「保存」 | HTML |
| 10 | 单列纵向流 | **左栏 196 + 右栏自适应**，中间 1 DIP 分隔线 | HTML |
| 11 | 全局变量独立一大块 | 降级为虚线分隔的一行（标题加粗 + 说明 + 刷新小按钮） | HTML |

---

> ### 布局（先读这条）：**照设计稿，不自行增减列**
>
> 本页设计为两栏：左环境列表（196 固定）+ 右编辑区（自适应），这是 `environment-manager.html` 的结构。
> 右栏内部**单列纵向**：环境名 → 说明 → 变量表格 → 添加变量 → 全局变量。
> 不要在两栏之外再切分栏，也不要因为"宽窗有空地"就把右栏再拆成两列。
>
> 判据：右栏内两个区块标题的左边缘 X 必须相同。

## 1. 容器与尺寸（P0，最先做）

| 项 | 值 | 说明 |
|---|---|---|
| 弹窗宽 | **900** | 当前 `appModal` 固定 720，**不得改 `appModal`**（5 个弹窗共用）。见 §2 做法 |
| 弹窗高 | 440–460，内容超出时整体滚动 | `MaxHeight` 沿用 `min(88% 窗高, 460)` |
| 左栏 | `Width(196)` + 右边框 1 DIP `t.Border` | 内 `Padding(10,8)`、项间距 2 |
| 环境项 | 高 **34**、`Radius(6)`、`Padding(0,8)`、`Gap(6)` | 选中淡蓝底 + 蓝字 600 |
| 表头 | 高 **30**、浅灰底 `t.Surface`、下边框 | 字号 11、`TextMuted` |
| 表格行 | 高 **34**、行间 1 DIP 分隔 | 外框 `Border(1, t.Border).Radius(10)` |
| 表格列宽 | 启用 46 / 变量名 180 / 值 自适应 / 敏感值 64 / 删除 24 | 用 Row + 固定宽 + `Grow(1)` 实现 |
| 底栏 | 高 52、上边框、右对齐 | 「取消」secondary +「保存」primary |
| 顶部标题栏 | 高 48、下边框 | 标题 14.5 600，右上 ✕ |

> ⚠️ 不要改 `appModal` / `appToolbarHeight` / `appSidebarWidth`。

---

## 2. 弹窗宽度的做法（关键决策）

`appModal` 的 720 是硬编码且被 `historyDialog`/`transferDialog`/`shareDialog`/`cookieDialog` 等共用，
改它会让别的弹窗一起变宽。正确做法：**在本文件内单独开一个 900 宽的 Modal**。

```go
// envModal 与 appModal 同语义，只是宽度不同：环境管理是两栏表格，720 放不下
// 左列表 + 变量表格。不要改 appModal 的 720——其它弹窗靠它保持一致。
func envModal(c *ui.Context, open *bool, body func()) {
	_, h := c.Size()
	m := ui.Modal(c, open, func() {
		ui.Column(c).Gap(0).Children(body)
	}).Width(900)
	if h > 0 {
		m = m.MaxHeight(min(h*0.88, 460))
	}
	_ = m
}
```

调用处：`envDialog` 第一行的 `appModal(c, &a.envOpen, func() {` → `envModal(c, &a.envOpen, func() {`。

---

## 3. 逐块改动清单

### 3.1 顶部标题栏

```go
ui.Row(c).Height(48).Padding(0, 18).AlignItems(ui.Center).
    BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
    ui.Text(c, T("环境变量")).FontSize(14.5).Bold()
    ui.Spacer(c).Grow(1)
    if iconbutton.Button(c, iconClose, T("关闭环境变量")).Clicked() {
        a.envOpen = false
    }
})
```
删除原「环境与变量」标题与顶部说明（说明移到右栏环境名下方）。

### 3.2 主体两栏

```go
ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
    a.envList(c, col)   // 左栏 196
    a.envPane(c, col)   // 右栏自适应
})
```

### 3.3 左栏 `envList`

- 容器 `Width(196).Padding(10,8)`，右边框 1 DIP
- 每个环境一行：
  ```go
  b := ui.ButtonBase(c).Label(T("环境：")+name).Height(34).Padding(0, 8).Radius(6).Gap(6)
  if name == cur { b.Background(t.Accent.Alpha(0.12)) }
  b.Children(func() {
      ui.Text(c, name).FontSize(12.5).SingleLine().Grow(1).Tooltip(name)
      if name == cur { /* 蓝字 */ }
      if iconbutton.Button(c, iconTrash, T("删除环境 ")+name).Clicked() { ... }
  })
  ```
  - **a11y 命名规则（测试依赖，必须照写）**：项 = `环境：<名称>`，删除 = `删除环境 <名称>`
- 底部虚线按钮：
  ```go
  ui.ButtonBase(c).Label(T("新建环境")).Height(32).Radius(6).
      BorderWidth(1).BorderColor(t.Border).Children(func() {
      ui.Text(c, T("+ 新建环境")).FontSize(12).TextColor(t.TextMuted)
  })
  ```
  点击后：在该位置换成 `ui.TextInput`（绑定 `a.envNewName`），回车/失焦提交 `createEnvironment`。
  若框架内联切换麻烦，可退化为：点击后弹出原有输入框（保留 `a.envNewName` 一处输入），**但视觉上必须在左栏内**。

### 3.4 右栏 `envPane`

顺序与间距（`Gap(10)`，`Padding(14,18)`）：

1. **环境名行**：`ui.Text("环境名").FontSize(11).TextMuted()` + `ui.TextInput(&env.Name).Width(280)`
   —— 就地改名，提交时调用 `renameEnvironment(col, 旧名, 新名)`
2. **说明行**：`ui.Text("敏感值的明文保存在 environments/<环境>.secrets.yml（已加入 .gitignore）").FontSize(11).TextMuted()`
3. **变量表格**：见 3.5
4. **添加变量**：`ui.ButtonBase(c).Label("添加变量").TextColor(t.Accent)` → `env.Vars = append(env.Vars, KV{Enabled: true})`
5. **全局变量行**：`BorderWidth(1,0,0,0)`（虚线上边框）+ 标题加粗 11 + 说明 11 Muted + 右侧「刷新」小按钮
   —— 复用现有 `globalsSection` 的数据，但压成一行（原三行结构删除）

### 3.5 变量表格

外层 `Border(1, t.Border).Radius(10)`，内部：

```
[表头] 启用(46) | 变量名(180) | 值(Grow) | 敏感值(64) | (24)
[行  ] 勾选     | TextInput  | TextInput| 勾选       | ✕
```

- 表头：`Height(30).Background(t.Surface)`，下边框 1 DIP，文字 `FontSize(11).TextMuted()`
- 行：`Height(34)`，下边框（最后一行不加）
- 行内输入框：`.Height(26)`，**默认带轮廓** `Border(1, t.Border)`；`row.Hovered()` 时边框加深；聚焦 `Border(1, t.Accent)` + 3 DIP 淡蓝光圈
  > **注意**：不要做成"透明边框、hover 才显"。表格里一列没有轮廓的输入框，用户分不清哪里能打字、哪里是纯文本。
  —— 这是"看起来像表格而不是一排输入框"的关键
- 删除按钮：`iconClose`，`Width(22).Height(22)`，`row.Hovered()` 时可见
- **上移/下移**：设计稿没有，但排序功能不能丢 → 仅 `row.Hovered()` 时显示在 ✕ 左侧，各宽 20；不占常态宽度
- 空态：`ui.Text("这个环境还没有变量").FontSize(11).TextMuted().Padding(14,10)`

### 3.6 底栏

```go
ui.Row(c).Height(52).Padding(0, 18).AlignItems(ui.Center).Justify(ui.End).Gap(8).
    BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
    if ui.Button(c, T("取消")).Label(T("取消")).Clicked() { a.envOpen = false }
    if ui.PrimaryButton(c, T("保存")).Label(T("保存环境变量")).Clicked() {
        if err := saveEnvironment(col, env); err != nil { a.setStatus(err.Error(), true) } else {
            a.envOpen = false
            a.setStatus(T("已保存环境 ")+env.Name, false)
        }
    }
})
```
- 「取消」= 直接关闭（不写盘，因为编辑是就地绑定到 `env.Vars`，真正落盘在 `saveEnvironment`）
- 删除原「保存环境」按钮与底部「完成」按钮

---

## 4. HTML → MyGo 组件映射

| HTML | MyGo |
|---|---|
| `.win` | `envModal`（`ui.Modal` + `Width(900)` + `MaxHeight`） |
| `.hdr` | `ui.Row(c).Height(48)` + `BorderWidth(0,0,1,0)` |
| `.envlist` | `ui.Column(c).Width(196).Padding(10,8)` + 右边框 |
| `.env`（选中） | `ui.ButtonBase(...).Height(34).Radius(6).Background(t.Accent.Alpha(0.12))` |
| `.env .del` | `iconbutton.Button(c, iconTrash, ...)` |
| `.env-new`（虚线） | `ui.ButtonBase(...).BorderWidth(1).BorderColor(t.Border)` |
| `.pane` | `ui.Column(c).Grow(1).Padding(14,18).Gap(10)` |
| `.inp` | `singleLineInput(c, &s)`（表格内同款，只是再加 `Border(1, t.Border)` 画轮廓）；**不要写 `Height()`**（原因见 README §4.1） |
| `.vars` | `ui.Column(...).Border(1, t.Border).Radius(10)` |
| `.vars .hd` | `ui.Row(c).Height(30).Background(t.Surface)` |
| `.vars .tr` | `ui.Row(c).Height(34)` + 行下边框 |
| `.ck` | `ui.Checkbox(c, &b, "")`（无文字标签，靠 `Label()` 提供 a11y） |
| `.addvar` | `ui.ButtonBase(c).Label(T("添加变量"))` + `TextColor(t.Accent)` |
| `.globals` | `ui.Row(c).BorderWidth(1,0,0,0)` + 说明 + 小按钮 |
| `.foot` | `ui.Row(c).Height(52).Justify(ui.End)` |

---

## 5. 字段与文案清单

| 项 | 绑定 |
|---|---|
| 环境列表 | `col.EnvOrder []string` |
| 当前环境 | `a.envNames[col.Name]` |
| 环境名输入 | `env.Name`（保存时 `renameEnvironment`） |
| 变量行 | `env.Vars[i].Enabled / .Name / .Value / .Secret` |
| 新建环境草稿 | `a.envNewName` |
| 显示敏感值 | `a.envShowSecret`（**保留**：表格里 `Secret && !envShowSecret` 时值显示 `••••••`） |
| 全局变量 | `col.Globals`（只读） |

文案（逐字，需同步 `locale_en.go`）：

| key | 说明 |
|---|---|
| 环境变量 | 标题（原「环境与变量」删） |
| 环境： | 左栏项 a11y 前缀，后接环境名 |
| 删除环境  | 行内删除 a11y 前缀，后接环境名 |
| 环境名 | 右栏标签 |
| 敏感值的明文保存在 environments/<环境>.secrets.yml（已加入 .gitignore） | 说明行 |
| 启用 / 变量名 / 值 / 敏感值 | 表头 |
| 添加变量 | 表格下方文字按钮 |
| 这个环境还没有变量 | 空态 |
| 全局变量 | 一行区块标题 |
| 取消 / 保存 | 底栏 |

**删除的文案**：`环境与变量`、`当前环境`、`选择环境`、`新环境名`、`环境新名称`、`重命名环境`、`删除环境`（独立按钮）、`添加环境变量`、`名称`（表头）、`敏感`（表头）、`保存环境`、`完成`

---

## 6. 代码骨架

```go
func (a *app) envDialog(c *ui.Context) {
	envModal(c, &a.envOpen, func() {
		t := c.Theme()
		col := a.currentCollection()
		if col == nil {
			ui.Text(c, T("请先打开集合。")).TextColor(t.TextMuted)
			return
		}
		if a.envNames[col.Name] == "" && len(col.EnvOrder) > 0 {
			a.envNames[col.Name] = col.EnvOrder[0]
		}
		// 标题栏
		envHeader(c)
		// 两栏
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			a.envList(c, col)  // 196
			a.envPane(c, col)  // 自适应
		})
		// 底栏
		envFooter(c, a, col)
	})
}
```

（`envHeader` / `envList` / `envPane` / `envFooter` / `envVarTable` 各拆一个函数，单函数不超过一屏。）

---

## 7. 验证清单

```bash
. ~/.vfox-env.sh
export TMPDIR=/home/zq-deepin/.cache/pwtmp GOTMPDIR=$TMPDIR
GOWORK=off ENVUI_SPEC_REPORT=1   go test . -run '^TestEnvSpec$'     -v
GOWORK=off ENVUI_GEOM_REPORT=1   go test . -run '^TestEnvGeometry$' -v
GOWORK=off ENVUI_VISUAL_REPORT=1 go test . -run '^TestEnvVisual$'   -v
# 门禁：*_REPORT 换 *_ENFORCE
bash doc/mygo版本ui优化/modules/03-环境管理/verify-env.sh
```

人工确认（测试覆盖不到的）：

- [ ] 只有一个环境时，删除该项被拒绝（至少留一个）
- [ ] 敏感值勾选 + 关闭「显示敏感值」时，值是 `••••••`
- [ ] 环境名改完点保存，磁盘上文件名真的变了（`renameEnvironment` 生效）
- [ ] 变量很多时表格内部滚动、弹窗本身不溢出
- [ ] 中英文切换后左栏不塌（`locale_en.go` 补齐）

---

## 附录：已知约束

1. **上移/下移**：设计稿无此控件，但排序是既有功能，收进 hover 次要区，不占常态宽度。
2. **内联新建环境**：若 MyGo 在同位置切换输入框成本高，可退化为弹层输入，但入口必须在左栏底部。
3. **不改 `appModal`**：新增 `envModal`，避免影响其它 5 个弹窗。
4. **就地编辑的落盘时机**：`env.Vars` 是内存绑定，只有点「保存」才 `saveEnvironment`；「取消」直接关，不写盘。
