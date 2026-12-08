# 集合概览页 · MyGo native 实现规格

> 依据：`collection-overview.html`（本目录，定稿视觉基准）+ `修正对照 · 22 项` 抽屉清单。
> 目标：把概览页从「功能可用但信息结构散」改为「一眼看懂当前集合状态」。
> 本文只描述**要改什么、用什么 API、如何验收**；视觉以 HTML 为准，**禁止移植 CSS**。

---

## 0. 现状与目标差异（先看这张表）

| # | 现状（`view_overview.go`） | 设计稿 | 来源 |
|---|---|---|---|
| 1 | H1 是「概览」，与标签页重名 | H1 是**集合名** + 「集合概览」tag | P1-4 |
| 2 | 无面包屑、无路径行、无复制 | 面包屑「工作区 / 集合名」+ 路径 `~/…` + 复制按钮 | 新增 |
| 3 | 右上「7 个请求 · 0 个文档」重复计数 | 改为「刚刚刷新」按钮 | P0-3 |
| 4 | 4 卡无 tooltip、hint 口径含糊 | 每卡带 tooltip + 明确 hint | P0-3 / P3-16 |
| 5 | 小节叫「快捷动作」 | 「常用操作」，标题带 3 DIP 蓝竖条 | 本轮 |
| 6 | 按钮：新建请求 / 新建文档 / **打开集合** / 刷新 | 新建请求 / 新建文档 / 刷新 / **Mock 设置** / **同步设置**（无「打开集合」） | P1-9 / R5 |
| 7 | 字段映射卡无「查看文件格式」 | 卡内有 link 按钮 | P2-11 |
| 8 | 同步卡 `infoBox` + 卡外「无生命周期标记」 | 卡内「说明 + 底部操作行（按钮 + 状态 tag）」 | P2-10 / N4 |
| 9 | **完全没有「最近使用」区块** | 有，列出最近打开的请求/文档 | 新增 |
| 10 | 计数在 3 处各算一遍 | 一次算好共用 | N1 |

---

## 1. 代码定位

| 位置 | 作用 |
|---|---|
| `view_overview.go:12 overviewPane` | 整页主体（Scroll + 页头 + 卡片 + 小节 + 两张信息卡） |
| `view_overview.go:87 overviewCard` | 单张统计卡 |
| `view_overview.go:97 infoBox` | 同步卡（**将被 `overviewInfoCard` 取代**） |
| `view_overview.go:107 overviewSyncLine` | 同步卡文案 |
| `view_overview.go:114 overviewActions` | 常用操作按钮行 |
| `app.go` `statusBar` / `topBar` | 顶栏、底栏（本轮只加重载入口，不改结构） |
| `view_tree.go` `collectionRow` | 树上的云朵标识（R6） |

---

> ### 布局（先读这条）：**照设计稿，不自行增减列**
>
> 列数以 `collection-overview.html` 为准：统计卡 **4 列一行**（窄窗退 2 列）、两张信息卡 **2 列**，
> 其余区块（面包屑 → 页头 → 常用操作 → 最近使用）**单列纵向**。
> **不要**把设计稿里单列的区块并排，也**不要**把设计稿里并排的卡片改成单列——两边都算偏离。
> 判据：同一水平线上出现两个区块标题左缘不一致，就说明列数被改了。

## 2. 容器与尺寸（P0，最先做）

| 项 | 值 | 说明 |
|---|---|---|
| 内容区 padding | `Padding(14, 20)` | HTML `.page{padding:14px 20px 10px}`；**当前是 18/20，需改 14** |
| 内容最大宽度 | 不限制 | HTML 有 `max-width:1080px`，但 native 窗口可变，**不做**（见附录 A 说明） |
| 统计卡 | `min-height 76`、`Padding(10,12)`、`Radius(appCardRadius)`、`Border(1, t.Border)` | 4 列等宽，`gap 10` |
| 信息卡 | `min-height 88`、`Padding(10,12)`、`Radius(appCardRadius)` | 2 列等宽，`gap 10` |
| 小节间距 | 上 14、标题下 7 | `.sec{margin-top:14px}` / `h2{margin-bottom:7px}` |
| 最近使用行 | 高 34、`Padding(6,12)`、行间 1 DIP 分隔 | `.recent-row{padding:6px 12px}` |
| 按钮 | 高 30 | `.btn{height:30px}`；native 用 `appControlHeight`(28) 亦可，**本页统一 30** |

> ⚠️ 不要改 `appModal` / `appToolbarHeight` / `appSidebarWidth` 等共享常量——它们被其它界面复用。

---

## 3. 逐块改动清单

### 3.1 页头（面包屑 + 标题 + 路径 + 刷新）

- 面包屑：`ui.Text("工作区") + ui.Text("/") + ui.Text(col.Name)`，`FontSize(11.5)`、`TextMuted`，分隔符用 `t.Border`
- 标题行：**`ui.Text(col.Name)`**（不是「概览」）+ 紧跟一个小 tag「集合概览」
  - tag：`ui.Row(...).Padding(1,6).Radius(10).Background(t.Accent.Alpha(0.12))`，文字 `FontSize(10).TextColor(t.Accent)`
- 路径行：`ui.Text(pathShort(col.Dir))`（`~` 缩写，`Tooltip` 放完整路径）+ 复制按钮（`iconCopy`）
- 右侧：`ui.Button(c, T("刚刚刷新")).Icon(...)` 样式按钮，点击 `a.reloadCollection(col)`
- **移除** `ui.Textf(T("%d 个请求 · %d 个文档"))`（P0-3：与卡片重复）

### 3.2 统计卡 ×4

保持 `overviewCard(label, value, hint)` 结构，补：

| 卡 | label | hint | tooltip |
|---|---|---|---|
| 1 | 集合 | 已打开的根 | 当前工作区打开的根集合数 |
| 2 | 请求 | 当前集合 | 当前集合内的请求数 |
| 3 | 文档 | Markdown | 当前集合内的 Markdown 文档数 |
| 4 | 环境 | 变量集 | 当前集合的环境变量集数 |

数值 `FontSize(24).Bold()`，hint `FontSize(10.5).TextMuted().SingleLine()`。
计数**只算一次**（N1）：`stats := struct{ cols, reqs, docs, envs int }{...}` 在 `overviewPane` 开头算好，卡片/状态栏共用。

### 3.3 常用操作（原「快捷动作」）

- 标题：`ui.Text(T("常用操作")).FontSize(13).Bold()`，**前加 3×13 DIP 蓝竖条**
  ```go
  ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
      ui.Box(c).Width(3).Height(13).Radius(2).Background(t.Accent)
      ui.Text(c, T("常用操作")).FontSize(13).Bold()
  })
  ```
- 按钮（顺序固定）：`新建请求`(Primary) → `新建文档` → `刷新` → `Mock 设置` → `同步设置`
- **删除**「打开集合」按钮（P1-9，切换集合走顶栏 chip 下拉）
- 新增两个：
  - `Mock 设置` → `a.mockPanelOpen = true`
  - `同步设置` → `a.syncOpen = true`

### 3.4 两张信息卡（统一 helper）

抽 `overviewInfoCard(c, title, body, foot func())`，两卡同结构：标题 / 说明 / 底部操作行（`margin-top:auto`）。

- **字段映射**：`项目级字段字典，共 N 条；在 field_mappings.yml 中维护，随集合同步。`
  - 说明里嵌 link「查看文件格式」→ 打开字段映射说明
  - foot：「打开字段映射」按钮
- **同步**：`overviewSyncLine(col)` 文案
  - foot：「绑定同步」/「立即同步」按钮 + 状态 tag（已绑定时 `同步正常`，用 `t.Success`）
  - **把 `lifecycleSummary` 移出同步卡**（N4）：无标记则不显示，有标记放到文档卡或独立 tag 行

### 3.5 最近使用（新增区块）

- 标题同 3.3 样式（蓝竖条 + 「最近使用」）
- 数据来源（**零新增持久化状态**）：
  ```go
  // a.recentItems 从已打开标签 + 发送历史合并去重，取前 5 条。
  // tabs 提供文档，history 提供请求；两者都已有，不需要新字段。
  ```
- 每行：`kind` 徽标（GET/POST 用 `t.Accent` 淡底；MD 用 `t.Success` 淡底）+ 名称 + URL/Folder + 相对时间
- 容器：`Border(1, t.Border).Radius(appCardRadius)`，行间 1 DIP `t.Border` 分隔
- 空态：无数据时整块不渲染（不要留空框）

### 3.6 其余

- `VersionWarning` 提示条**保留**（HTML 无，但它是真实保护，不属视觉对齐范围）
- `col.Version` 行保留，`FontSize(10.5).Muted`

---

## 4. HTML → MyGo 组件映射

| HTML | MyGo |
|---|---|
| `.breadcrumb` | `ui.Row(c).Gap(6)` + 三个 `ui.Text` |
| `.page-head h1` | `ui.Text(col.Name).FontSize(19).Bold()` |
| `.tag` | `ui.Row(c).Padding(1,6).Radius(10).Background(t.Accent.Alpha(0.12))` |
| `.pathline .copy` | `ui.Icon(c, iconCopy).FontSize(12)` |
| `.head-right button` | `ui.Button(c, label)`（secondary） |
| `.stats`（4 列 grid） | `ui.Row(c).Gap(10)` + 4×`ui.Column(c).Grow(1)`（**不用 Grid**，与现有一致） |
| `.stat` | `ui.Column().Padding(10,12).MinHeight(76).Background(t.Surface).Border(1,t.Border).Radius(appCardRadius)` |
| `.sec h2::before` | `ui.Box(c).Width(3).Height(13).Radius(2).Background(t.Accent)` |
| `.btn` | `ui.Button(c, label)`；`.btn.primary` → `ui.PrimaryButton` |
| `.btn.link` | `ui.ButtonBase(c).Label(...)` + `TextColor(t.TextMuted)`，或 `ui.Text` + `Clicked()` |
| `.cards`（2 列） | `ui.Row(c).Gap(10)` + 2×`ui.Column(c).Grow(1)` |
| `.recent-list` | `ui.Column().Border(1,t.Border).Radius(appCardRadius)` |
| `.recent-row .kind` | `ui.Box(c).Width(22).Height(22).Radius(5).Background(t.Accent.Alpha(0.12))` + 文字 |

---

## 5. 文案清单（逐字，需同步 `locale_en.go`）

| key | zh |
|---|---|
| 常用操作 | 常用操作 |
| 最近使用 | 最近使用 |
| 集合概览 | 集合概览 |
| 工作区 | 工作区 |
| 刚刚刷新 | 刚刚刷新 |
| Mock 设置 | Mock 设置 |
| 同步设置 | 同步设置 |
| 查看文件格式 | 查看文件格式 |
| 同步正常 | 同步正常 |
| 项目级字段字典，共 %d 条；在 field_mappings.yml 中维护，随集合同步。 | 同左 |
| 已绑定项目 %d · %s；最近同步 %s | 同左 |
| 当前工作区打开的根集合数 / 当前集合内的请求数 / 当前集合内的 Markdown 文档数 / 当前集合的环境变量集数 | 同左 |

**删除的文案**：`快捷动作`、`打开集合`、`%d 个请求 · %d 个文档`（页头那个）、`写入 field_mappings.yml 并随集合同步。`（改为"在…中维护"）

---

## 6. 代码骨架（页头 + 小节标题 + 信息卡）

```go
func (a *app) overviewPane(c *ui.Context) {
    t := c.Theme()
    col := a.currentCollection()
    ui.Scroll(c).Fill().Padding(14, 20).Children(func() {
        if col == nil { /* 空态保持 */ return }

        // 计数只算一次（N1）
        st := overviewStatsOf(a, col)

        // 面包屑
        crumbs(c, T("工作区"), col.Name)

        // 页头：集合名 + tag + 路径 + 刷新
        ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
            ui.Column(c).Gap(3).Grow(1).Children(func() {
                ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
                    ui.Text(c, col.Name).FontSize(19).Bold().SingleLine()
                    pill(c, T("集合概览"), t.Accent)
                })
                pathRow(c, col.Dir) // pathShort + 复制
            })
            refreshBtn(c, func() { a.reloadCollection(col) })
        })

        // 统计卡 4 列
        ui.Spacer(c).Height(13)
        ui.Row(c).Gap(10).Children(func() {
            overviewCard(c, T("集合"), st.cols, T("已打开的根"), T("当前工作区打开的根集合数"))
            overviewCard(c, T("请求"), st.reqs, T("当前集合"), T("当前集合内的请求数"))
            overviewCard(c, T("文档"), st.docs, "Markdown", T("当前集合内的 Markdown 文档数"))
            overviewCard(c, T("环境"), st.envs, T("变量集"), T("当前集合的环境变量集数"))
        })

        sectionTitle(c, T("常用操作"))
        a.overviewActions(c)

        ui.Spacer(c).Height(10)
        ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
            ui.Column(c).Grow(1).Children(func() { fieldMapCard(c, a, col) })
            ui.Column(c).Grow(1).Children(func() { syncCard(c, a, col) })
        })

        if items := a.recentItems(); len(items) > 0 {
            sectionTitle(c, T("最近使用"))
            recentList(c, items)
        }
    })
}
```

---

## 7. 验证清单

三层门禁（默认 skip，显式开关启用）：

```bash
. ~/.vfox-env.sh
GOWORK=off SETTINGS_OVERVIEW_SPEC_REPORT=1  go test . -run '^TestOverviewSpec$'     -v  # 语义
GOWORK=off SETTINGS_OVERVIEW_GEOM_REPORT=1  go test . -run '^TestOverviewGeometry$' -v  # 几何
GOWORK=off SETTINGS_OVERVIEW_VISUAL_REPORT=1 go test . -run '^TestOverviewVisual$'  -v  # 视觉像素
# 门禁：把 *_REPORT 换成 *_ENFORCE
```

逐条人工确认（测试测不到的）：

- [ ] H1 是集合名，标签页仍叫「概览」，两者不再同名
- [ ] 面包屑 / 路径 / 复制按钮在 `Dir` 为空时合理降级（不显示空路径行）
- [ ] 「最近使用」在无数据时不渲染空框
- [ ] 同步已绑定 / 未绑定两种文案都正确
- [ ] 1180×760 与 1440×900 下底部不被裁切（**必须导截图看，见 skill 规则 11**）
- [ ] 中英文切换后无截断（`locale_en.go` 补齐）

---

## 附录 A：为什么不做 `max-width:1080px`

HTML 用固定 1080 是为了演示；native 窗口可 800–2000 宽自由缩放，硬设最大宽会在宽屏留下大片空白。
统计卡用 `Grow(1)` 自适应即可，视觉效果与设计稿一致。

## 附录 B：已知约束

1. **「最近使用」无持久化数据源**：现只有 `a.history`（发送历史）。本规格采用 `tabs + history` 合并方案，
   不新增字段；若要跨会话保留，需另加 `prefs.RecentItems`，属后续增强。
2. **`infoBox` 会被删除**：与之同名的调用点只有概览页一处，删前全局搜一次。
3. **树上的云朵（R6）不在本页范围**：属 `view_tree.go`，单独验收（视觉测试里已覆盖）。
4. 卡片 `Border(1, t.Border)` 而非 `t.BorderStrong`：MyGo 无 BorderStrong token，
   用 `t.Border` 即可；如视觉偏浅，可 `t.Border.Alpha(0.9)`，**不要硬编码色值**。
