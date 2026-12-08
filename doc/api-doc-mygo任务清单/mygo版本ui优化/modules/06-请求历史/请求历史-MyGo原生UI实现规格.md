# 请求历史 · MyGo 原生 UI 实现规格

> 视觉基准：同目录 `history.html`（960×720，可交互，禁止移植 CSS）
> 代码位置：`internal/app/dialogs_history.go`（视图）、`internal/app/history.go`（筛选）、`internal/app/app.go`（状态）

## 0. 现状 → 设计差异表

| # | 区块 | 现状 | 目标 |
|---|---|---|---|
| 1 | 弹窗宽 | `appModal` 固定 `Width(720)`，两栏挤在一起 | 历史弹窗单独 `Width(960)`（新 `historyModal`，**不动共享 `appModal`**） |
| 2 | 说明行 | 「共 N 条，最多保留 300 条；JSONL 持久化，按根隔离。」独占一行 | **删除**；条数改为标题旁的 pill 徽标 `7 条` |
| 3 | 清空历史 | 顶部右对齐的普通按钮（黑字） | 右对齐 + **红色文字**（危险操作），右侧再加 `×` 关闭 |
| 4 | 筛选 | 输入框(width 300) + 「显示全部根」Checkbox + 「范围：xxx」文字 | **搜索框(grow) + 集合下拉(164)**；删除 Checkbox 与范围文字 |
| 5 | 根筛选模型 | `historyAllRoots bool`（勾选=全部，否则当前根） | **`historyRootFilter string`**（`""` = 全部集合，否则为集合 Root） |
| 6 | 列表行 | 单行塞 6 项：方法 / URL / 集合 / 状态摘要 | **两行式**：主行=方法徽标+路径+状态码；次行=集合·时间 / 耗时·大小 |
| 7 | 列表分组 | 无分组 | 按日期分组：`今天` / `更早`（34 高，11px 弱色） |
| 8 | 选中态 | `Background(t.SurfaceHover)`（灰） | `#DBEAFE` 浅蓝 + 方法徽标反转成实心蓝白字 |
| 9 | 列表宽 | 420 | **392** |
| 10 | 详情标题 | `"%s %s"`（方法+URL）加粗一行 + 一串 meta 拼接 | **状态行**（方法徽标 + 状态 pill + 时间右对齐）→ URL 独占一行(13 mono) → 元信息行 |
| 11 | 详情结构 | 无分区，正文/响应头/按钮混在一条 Column(gap 6) | **四个分区**：请求信息(网格) / 请求体(代码块) / 响应头(键值) / 操作行(贴底右对齐) |
| 12 | 请求体 | `ui.Scroll` + 裸文本，未格式化 | 代码块：`#FAFAFA` 底 + 边框 + 圆角 8 + padding 12，**发送前做一次 JSON 美化** |
| 13 | 响应头 | 每行 `"Name: Value"` 拼成一个字符串 | **两列对齐**：键 104 宽（弱色）+ 值（grow） |
| 14 | 操作按钮 | `定位原请求` + `回到请求` 跟在正文流里 | 贴底右对齐；主按钮 `PrimaryButton`，次按钮描边 |
| 15 | 关闭 | 底部「关闭」按钮 | 标题栏右侧 `×`（`iconbutton`），删除底部按钮 |

## 1. 尺寸与 token（P0，先做）

| 项 | 值 |
|---|---|
| 弹窗 | **960 × 720**，`cornerRadius` 由 `appModal` 提供（不改） |
| 标题栏 | 高 **56**，`Padding(0,16)`，`Gap(8)` |
| 筛选栏 | 高 **54**，`Padding(0,12)`，`Gap(10)` |
| 搜索框 / 下拉 | 高 **32**，半径 `appControlRadius(6)`，边框 `1 DIP t.Border` |
| 列表列 | 宽 **392**，底 `t.Surface`(#FAFAFA)，右侧 1 DIP 分栏线 |
| 分组头 | 高 **34**，`Padding(0,12)`，11px `t.TextMuted` |
| 列表行 | 高 **72**，`Padding(12)`，`Gap(4)`；主行/次行各 18 高 |
| 方法徽标 | **40 × 18**，半径 4，字号 10 mono Bold |
| 详情列 | `Padding(24)`，`Gap(18)` |
| 分区标题 | 11.5px 600 `t.TextMuted` |
| 请求信息标签列 | 宽 **72**，11.5px `t.TextMuted`；值 12px |
| 响应头键列 | 宽 **104**，11 mono `t.TextMuted`；值 11 mono |
| 代码块 | `#FAFAFA` 底 + 1 DIP 边框 + 半径 8 + `Padding(12)`，11 mono / 行高 18 |
| 操作按钮 | 高 **32** |

**布局铁律**：详情列内部**单列纵向**（状态行 → URL → 元信息 → 请求信息 → 请求体 → 响应头 → 弹性 → 操作行）。
只有"列表 / 分栏线 / 详情"是三段横向。不要为了省空间把两个分区并排。

## 2. 数据模型改动（唯一一处非视图改动）

```go
// app.go —— 旧
historyAllRoots bool   // show rows from every root instead of the active one
// 新
historyRootFilter string // "" = 全部集合；否则按集合 Root 过滤
```

`history.go`：

- 删 `historyInRoot(h, root)`，改为：

```go
// historyInScope 按集合范围过滤：空串表示全部集合。
// 老记录（Root 为空）在任何范围下都显示——出处无法证明，藏起来反而像丢数据。
func (a *app) historyInScope(h *result, scope string) bool {
	if h == nil || scope == "" {
		return true
	}
	if h.Root == "" {
		return true
	}
	return h.Root == scope
}
```

- `historyMatches` 第一个参数仍是搜索词，内部改为 `historyInScope(h, a.historyRootFilter)`；
  不再调用 `a.currentRoot()`（**默认从"只看当前根"改为"看全部"**）。
- 删 `historyRootLabel()`，新增：

```go
// historyScope 是下拉里的一个选项。
type historyScope struct {
	Root  string // "" = 全部
	Name  string // 显示名（集合名；根未知时用 Root 尾段）
	Count int
}

// historyScopes 汇总历史里出现过的集合，按条数降序；"全部"永远排第一。
// 取自 a.history 而不是 a.collections：历史可能包含已删除或未打开的集合。
func (a *app) historyScopes() []historyScope
```

## 3. 逐块改动

### 3.1 弹窗外壳

- [ ] 新增 `historyModal(c, &a.historyOpen, body)`：内容同 `appModal`，但 `Width(960)`
- [ ] **不要改共享 `appModal` 的 720**（env/mcp/transfer/share/cookie 都在用）

### 3.2 标题栏（高 56）

- [ ] `Row`：`Text("请求历史").Bold().FontSize(16)` + 条数 pill + `Spacer().Grow(1)` + 清空 + `×`
- [ ] 条数 pill：`ButtonBase` 无用，用 `ui.Row` 包 `ui.Text`，`Background(t.Surface).Radius(100).Padding(4,8)`，
      文案 `fmt.Sprintf("%d 条", len(rows))`，11px `t.TextMuted`
- [ ] 清空历史：`ui.Button`，文字色 `t.Danger`，`Label("清空请求历史")`
- [ ] 关闭：`iconbutton.Button(c, iconClose, "关闭")`
- [ ] **删除**原来的说明行 `共 %d 条…` 与底部「关闭」按钮

### 3.3 筛选栏（高 54）

- [ ] 搜索框：`singleLineInput(c, &a.historyFilter).Placeholder("过滤 URL / 方法 / 状态码")`，
      外包一个带图标与边框的 `Row`（或用 `TextInput` 前置图标容器），`Grow(1)`
- [ ] 集合下拉：`ui.Select(c, &cur, labels)` + `Height(appControlHeight)`，宽 164
      - `labels` 来自 `a.historyScopes()`，第 0 项固定 `全部集合`
      - 选中变化时把 `labels[i]` 映射回 `Root` 写入 `a.historyRootFilter`
      - **`Select` 只认 `Height`，不要写 padding**（见 README §4.1）
- [ ] 删除「显示全部根」`Checkbox` 与两处「范围：」文字（含 narrow 分支）

### 3.4 列表列（392）

- [ ] `ui.Scroll(c).Width(392).Height(bodyH)`，底 `t.Surface`
- [ ] 按 `dayLabel(h.At)`（今天/更早/日期）分组，插入 34 高弱色分组头
- [ ] 行：`ButtonBase` 高 72、`Padding(12)`、`Gap(4)`、垂直居中
      - 主行 `Row(Gap(6)).Height(18)`：方法徽标(40×18, 半径 4) + 路径(`Grow(1)`, 12.5 mono, `SingleLine`) + 状态码(11 mono Bold, 按状态着色)
      - 次行 `Row(Gap(6)).Height(18)`：`集合 · 时间`(11 `t.TextMuted`, `Grow(1)`) + `耗时 · 大小`(11 mono `t.TextMuted`)
- [ ] 路径只显示 path+query（去掉 scheme+host），避免占满整行
- [ ] 选中行：`Background(t.Accent.Alpha(0.16))`；且方法徽标改为 `Background(t.Accent)` + 白字
- [ ] 空态：`Text("没有匹配的记录").TextColor(t.TextMuted)`，`Padding(32,16)` 居中

### 3.5 详情列

- [ ] 状态行：方法徽标(20 高) + 状态 pill(`Padding(4,8)`, 半径 100, `t.Success.Alpha(0.12)`/`t.Danger.Alpha(0.12)`) + `Spacer` + 时间 `2006-01-02 15:04:05`(11 mono `t.TextMuted`)
- [ ] URL：`Text(h.URL).Font("monospace").FontSize(13).Wrap()`（允许换行，`Selectable`）
- [ ] 元信息：`耗时 · 大小 · Proto`（11 mono `t.TextMuted`）
- [ ] 请求信息：4 行 `Row(Gap(12))`，标签 `Width(72)`、值 `Grow(1)`
      - 请求名称 = `ReqName`，空则 `临时请求`
      - 所属集合 = `RootName`，空则 `—`
      - 内容类型 = `ContentType`，空则 `—`
      - 请求来源 = `ReqID != "" ? "已保存的请求" : "直连发送 · 未绑定已保存的请求"`
- [ ] 请求体：先 `prettyJSON(h.Body)`（失败原样），放代码块；空则整块不渲染
- [ ] 响应头：`Textf("响应头")` + 数量；每行 `Row(Gap(12))`，键 `Width(104)` 弱色、值 `Grow(1)`
- [ ] `h.Err != nil` 时用错误块替代请求体（红字，代码块样式）
- [ ] `Spacer().Grow(1)` 后操作行：`Row(Gap(8)).Justify(End)`
      - `ReqID != ""` 才显示「定位原请求」（`ui.Button`）
      - 「回到请求」用 `ui.PrimaryButton`

## 4. 组件映射

| mock 元素 | MyGo API | 备注 |
|---|---|---|
| `.hdr` | `ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(0,16)` + `.Height(56)` | 高度靠外部容器 |
| `.count` pill | `ui.Row(...).Background(t.Surface).Radius(100).Padding(4,8)` | 里面一个 11px Text |
| `.search` | `singleLineInput(c, &a.historyFilter).Height(appControlHeight)` | 输入框统一 helper |
| `.scope-btn` | `ui.Select(c, &cur, labels).Width(164).Height(appControlHeight)` | **只认 Height** |
| `.row` | `ui.ButtonBase(c).Height(72).Padding(12).Radius(0)` | 选中改背景 |
| `.m` 徽标 | `ui.Box(...).Width(40).Height(18).Radius(4).Background(col)` | 内嵌 10px mono Text |
| `.code` | `ui.Scroll(...).Border(1,t.Border).Radius(8).Padding(12).Background(t.Surface)` | 内嵌 mono 11 Text |
| `.d-actions` | `ui.Row(c).Gap(8).Justify(ui.End)` | 前一个 `ui.Spacer(c).Grow(1)` |

## 5. 文案清单（新增，必须同时补 `locale_en.go`）

`全部集合`、`请求信息`、`请求名称`、`所属集合`、`内容类型`、`请求来源`、`临时请求`、
`已保存的请求`、`直连发送 · 未绑定已保存的请求`、`请求体`、`响应头`、`暂无记录`、
`%d 条`、`没有匹配的记录`

删除：`共 %d 条，最多保留 %d 条；JSONL 持久化，按根隔离。`、`范围：`、`显示全部根`

## 6. 验证

```bash
. ~/.vfox-env.sh
export TMPDIR=/home/zq-deepin/.cache/pwtmp GOTMPDIR=$TMPDIR
GOWORK=off go build ./...
GOWORK=off HIST_SPEC_ENFORCE=1   go test ./internal/app -run '^TestHistorySpec$'
GOWORK=off HIST_GEOM_ENFORCE=1   go test ./internal/app -run '^TestHistoryGeometry$'
GOWORK=off HIST_VISUAL_ENFORCE=1 go test ./internal/app -run '^TestHistoryVisual$'
GOWORK=off CTRLUI_GEOM_ENFORCE=1 go test ./internal/app -run '^TestControlHeights$'
```

外加**人工确认**：导出 1180×800 与 1440×900 截图，确认列表不溢出、详情操作行完整可见。

## 7. 实现与验证结果（已完成）

| 项 | 结果 |
|---|---|
| 实现文件 | `internal/app/dialogs_history.go`（重写）、`history.go`（筛选 + 作用域）、`app.go`（字段） |
| 一键验收 | `bash verify-history.sh` **exit=0**，6 步全过 |
| 三层契约 | 语义 0 / 几何 0 / 视觉 0 |
| golden | `history-*` 4 张基线已重生成（设计改版，已人工确认截图） |
| 反向验证 | 去掉选中行底色 → 视觉报 `0.03 < 0.35`、门禁 exit=1；行高 72→60 → 几何报 `60.0 应约 72`、exit=1 |
| 顺带修复 | ① `historyInfoRow` 先建 Text 再分支导致值渲染两遍（「内容类型」重复）；② 耗时 >1s 显示成 `3.2 s` 而非 `3200 ms` |
| i18n 门禁 | 已修根因：`TestNoMissingEnglishEntries` / `TestEnglishTableHasNoStaleKeys` 原来只扫 `../app/*.go`，而 store/send/model 也调 `T()`。改为扫全模块后 95 → 3（3 条真 stale 已删），缺英文 0；`verify-history.sh` 的隔离绕行随之删除 |

**实现时踩到的两个口径问题**（写下来避免重复）：

1. **几何断言必须除 zoom**：`a.zoom` 默认 1.1，行宽 392 实测 431.2、行高 72 实测 79.2。
   直接比像素会误判成"列宽错了 39"，断言里统一 `bounds/zoom` 按 DIP 比较。
2. **a11y 名带上下文**：主按钮 `Label(T("从历史回到请求"))`，测试按"回到请求"前缀找不到，
   控件查找改用 `strings.Contains`。

---

## 附录：为什么默认从「当前根」改成「全部」

旧模型只有一个 bool，默认只看当前根 —— 用户查历史时最常见的疑问恰恰是"我昨天在另一个集合里发过什么"。
下拉把"看哪个集合"变成显式选择，默认全部，需要收窄再选具体集合。语义上从「过滤开关」变成「范围筛选」。
