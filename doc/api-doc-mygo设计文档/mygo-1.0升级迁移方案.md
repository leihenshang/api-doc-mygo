# mygo 0.11.1 → 1.0.0-beta.10 升级迁移方案（api-doc-mygo）

> 迁移范围：**仅 `api-doc-mygo` 一个模块**。同目录其他模块不在本次范围内。
> 演练版本：`github.com/egoist/mygo v1.0.0-beta.10`（实际落地版本为 `v1.0.0-beta.15`，能力对比与本轮调整见 `../api-doc-mygo优化记录/mygo-1.0-beta15能力对比与优化.md`）
> 迁移前版本：`v0.11.1`
> 调研日期：2026-12-11
>
> 结论先行：**官方提供了迁移文档 + 迁移工具 + 检查工具**，不需要自己从零改；
> 但工具只能机械改写，剩下的大量语义迁移（状态信号化、样式属性、控件新签名）必须人工做。
> 本仓属于**重度改造**：69 个文件受影响、858 条待办、迁移后仍有 484 条编译错误需手改。

---

## 一、官方迁移资产盘点

### 1.1 有官方迁移方案，且是 1.0 专属的

| 资产 | 位置（beta.10 tag） | 说明 |
|---|---|---|
| 中文迁移指南 | `docs-zh/ui/migration.md`（931 行） | **主文档**，逐 API 给新旧对照表 |
| 英文迁移指南 | `docs/ui/migration.md`（1430 行） | 更详细的原文 |
| 迁移命令 | `cmd/mygo/migrate_ui.go` + `internal/uimigrate/` | `mygo migrate-ui [-write] [dir]` |
| 静态检查 | `cmd/mygo/vet_ui.go` | `mygo vet [dir]`，专查信号/生命周期误用 |
| 移植方法论 | `docs/rfc/porting.md` | 引擎作者自用，说明控件怎么在新引擎上重建 |
| 引擎设计稿 | `docs/rfc/retained-ui.md` | 保留式引擎原理（每帧重建 → 只跑一次） |
| 各控件新用法 | `docs-zh/ui/*.md`（约 90 篇） | `list.md`、`table.md`、`styling.md`、`data.md`… |

`v0.11.1` 里**没有** `docs/ui/migration.md`，`internal/uimigrate` 也只是雏形。
迁移资料只在 1.0 侧提供，**必须先能取到 beta.10 的源码/文档**。

### 1.2 迁移工具的能力边界

`mygo migrate-ui` 只做「语法层面能确定对等」的改写，改不动的留 `// TODO(mygo 1.0): …`。

**它能自动改（实测确认）**

- 删掉 `c *ui.Context` 参数与实参；仍用 `c` 的视图自动补 `c := ui.Current()`
- 链式样式 → `style` 属性包：`.Padding(16).Gap(8).Bold()` → `.Style(s.Padding(16), s.Gap(8), s.FontWeight(s.Bold))`，并自动加 `s "github.com/egoist/mygo/style"` 导入（`s` 被占用时退回包名 `style`，**本仓就是用的 `style`**）
- 改名符号：`ui.Scroll`→`ui.ScrollView`、`ui.Progress`→`ui.ProgressBar`、`ui.ElementEffect`、`ui.PageTransition`、`ui.Matrix`、`ui.AccessCurrent`…
- `ui.Text(fmt.Sprintf(...))` → `ui.Textf(...)`
- `ui.Grid` → 带 `s.Columns(...)` 的 `ui.Box`；`.Wrap()` → `s.Wrap(true)`
- 简单 `if el.Clicked() { … }` → `el.OnClick(func(){ … })`（**有条件**：无 init、无 else、不 return/break；否则原样保留记 TODO，本仓 5 处）
- `p.Stroke(r,c,radius,width)` → `p.Border(r,c,width,radius)`（**后两位参数交换**）

**它不做（必须人工）**

- 结构体字段 → `ui.NewSignal`：1.0 的核心变化，工具只能列出「哪个 handler 改了哪个字段」
- `if`/`for`/`switch` 依赖状态的分支 → `ui.Show`/`ui.For`/`ui.Dynamic`
- 输入控件从指针改信号（`ui.TextInput(&x)` → `ui.TextInput(sig)`）
- 把 223 行 `app` 结构体、161 个带 `*ui.Context` 的方法重构成信号驱动
- `ui/markdown`、`ui/editor`、`ui/richtext` 的语义变化（工具自述「所知不多」）

### 1.3 两条前置事实

1. **`mygo vet` 是验收闸门，不是可选项**。它抓「视图主体里读信号」（编译通过但画面永不更新）这类静默 bug。
2. **工具幂等**：不加 `-write` 只预览；`-write` 后第二次运行不再改动。允许「预览 → 分批写 → 复查」。

---

## 二、实测数据（本仓库真实跑出来的）

装 beta.10 的 CLI 在本仓真实执行了三步：

> 命令里的 `GOWORK=off`：本仓所在目录有 `go.work`，关掉它才能保证只按本模块的
> `go.mod` 解析依赖，不受工作区里其他模块影响。本仓的 `scripts/check.sh` 也是这么做的。

```sh
# 1) 装 beta.10 的 CLI（不改本仓 go.mod）
GOBIN=$PWD/.tmp go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.10

# 2) 只预览，不写盘
GOWORK=off .tmp/mygo.exe migrate-ui .

# 3) 在源码副本上真跑 -write，再编译
cp -r internal resources cmd main.go go.mod go.sum mygo.json .tmp/probe/
cd .tmp/probe
GOWORK=off ../mygo.exe migrate-ui -write .
GOWORK=off go mod edit -require=github.com/egoist/mygo@v1.0.0-beta.10
GOWORK=off go mod tidy
GOWORK=off go build -gcflags=-e ./...     # -e：一次报出全部错误
```

### 2.1 总体数字

| 指标 | 数值 |
|---|---|
| 受影响 Go 文件 | **69 个** |
| 工具留下的 TODO | **858 条** |
| 工具改写 + 手改 4 个小包后剩余编译错误 | **484 条**（`internal/app`） |
| 代码总量 | 363 个 Go 文件 / 7.3 万行；65 个非测试文件 import `ui` |
| 视图方法 | `func (a *app) …(*ui.Context)` 共 161 个 |
| `app` 结构体 | 223 行 |
| `ui.*` 调用点 | 2818 处 |

### 2.2 受影响的目录

| 目录 | 文件数 |
|---|---|
| `internal/app` | 58 |
| `internal/mermaid` | 7 |
| `internal/jsonview` | 2 |
| `internal/xmlview` | 1 |
| `internal/iconbutton` | 1 |

### 2.3 TODO 类别分布

| 类别 | 条数 | 迁移做法 |
|---|---|---|
| `if` 在视图里只跑一次（依赖状态） | 118 | `ui.Show` / `ui.Dynamic` |
| `.Background(...)` → 样式属性 | 98 | `s.Background(...)`，变化的用 `s.Dynamic` |
| handler 改的字段、视图只读一次 | 85（涉及 130 处字段引用） | 字段 → `*ui.Signal` |
| `.TextColor(...)` → 样式属性 | 84 | `s.TextColor(...)` / `s.Dynamic` |
| `Hovered()` 移除 | 54 | `s.Hover(...)` 或 `.OnHover` |
| `Changed()` 移除 | 36 | 控件收信号 + `ui.Watch`/`ui.Effect` |
| `for` 循环只跑一次 | 29 | `ui.For(items, key, row)` |
| `Clicked()` 移除 | 23（含带 init/else 的 5 处） | `.OnClick`，复杂场景手排 |
| `c.Size()` 返回 `ui.Reader` | 16 | 绑定里 `c.Size().Get().Width` |
| `switch` 只跑一次 | 10 | `ui.Dynamic` / `ui.Show` |
| `ui.Checkbox` 改收信号 | 8 | `ui.Checkbox(sig, label)` |
| `ui.Modal` 移除 | 7 | `ui.Dialog(open, fn)` |
| `c/p.MeasureText` 移除 | 6 | `ui.ShapeText(...)` + `p.Text(layout,x,y,c)` |
| `ui.Split`/`SplitPercent` 改收 `*ui.Signal` | 6 | 宽度字段改信号 |
| `ui.Drop`/`DragOver` 移除 | 7 | `el.OnDrop`/`el.OnDragOver` |
| `c.Key(k)` 移除 | 6 | 元素上 `.Key(k)` |
| `ui.TreeParts` 移除 | 5 | `ui.Tree(items, key, children, row)` |
| `c.Invalidate` 移除 | 5 | 改信号；后台用 `c.Post` |

### 2.4 编译错误最集中的文件

| 文件 | 错误数 |
|---|---|
| `internal/app/view_tree.go` | 46 |
| `internal/app/app_tabs.go` | 37 |
| `internal/app/view_mcp.go` | 29 |
| `internal/app/dialogs_env.go` | 23 |
| `internal/app/view_request_table.go` | 22 |
| `internal/app/dialogs_settings_panes.go` | 19 |
| `internal/app/dialogs_history.go` | 18 |
| `internal/app/app_topbar.go` | 18 |
| `internal/app/view_request_panes.go` | 17 |
| `internal/app/app.go` | 17 |

### 2.5 小包可以当天改完（已实测跑通）

| 包 | 改动 | 规模 |
|---|---|---|
| `internal/iconbutton` | `Pressed()`/`Hovered()`/`.Background()` → `s.Pressed`/`s.Hover`/`s.Background` 属性 | 1 个函数 |
| `internal/jsonview` | `ui.Span{Color:…}` → `ui.Span{Style: s.TextColor(…)}` | 2 行 |
| `internal/xmlview` | 同上 | 2 行 |
| `internal/mermaid` | `c.MeasureText`/`p.MeasureText` → `ui.ShapeText(...).Width/.Height`；`p.Text(x,y,str,size,c)` → `p.Text(p.ShapeText(...),x,y,c)`；`b.Open` → `b.Open()` | 18 处调用 |

改完这 4 个包后，`internal/app` 的 484 条错误就全部暴露出来。

> 注意：迁移工具在 `mermaid_render.go` 产生了一处**误报**——
> 把 `if b.Open {` 报成「non-boolean condition」。原始代码 `b.Open` 是字段，
> 1.0 改成方法 `Open()`，需手改。**工具不会改这种，只会让编译器报错。**

---

## 三、迁移路线

本仓是「mygo 原生 UI 能力验证版」，UI 层用满 `ui` 包，因此没有捷径可走。
唯一现实路线：**在独立分支上机械迁移 + 按文件语义迁移 + 逐批验收**。

| 方案 | 说明 | 结论 |
|---|---|---|
| 独立分支 `mygo-1.0` | 全量迁移，`main` 保持 0.11.1 | **采用** |
| 原地小步升级 | 直接改 `main` | 不接受：858 条待办期间主线不可用 |
| 重写 UI 层 | 按 1.0 范式从零写视图 | 不接受：161 个方法、2818 处调用，重写成本远高于迁移 |

---

## 四、分阶段实施

### 阶段 0：准备（0.5 天）

1. 记录基线：`bash scripts/check.sh` 全绿，保存输出。
2. 确认能取到 beta.10：
   ```sh
   go list -m -versions github.com/egoist/mygo | tr ' ' '\n' | grep 1.0.0-beta
   ```
3. 装 beta.10 CLI 到本地（**不覆盖**已 `go install` 的版本）：
   ```sh
   GOBIN=$PWD/.tmp go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.10
   ```
4. 读官方迁移文档：`docs-zh/ui/migration.md`，**§静默的变化**必读（见第六节）。
5. 建分支：`git switch -c mygo-1.0`。

### 阶段 1：机械迁移（1 天）

```sh
cd api-doc-mygo
.tmp/mygo.exe migrate-ui .            # 先看清单，确认没有意外文件
.tmp/mygo.exe migrate-ui -write .     # 写盘
gofmt -l .                            # 工具输出可能不合 gofmt，先格式化
```

然后**按包逐个推进，每包完成后立刻编译**，不要一次性改完再编译：

| 顺序 | 包 | 预计编译错误 | 备注 |
|---|---|---|---|
| 1 | `internal/iconbutton` | 4 | `s.Hover`/`s.Pressed` 属性替代 |
| 2 | `internal/jsonview` | 1 | `ui.Span.Color` → `ui.Span.Style` |
| 3 | `internal/xmlview` | 1 | 同上 |
| 4 | `internal/mermaid` | 11 | 文本测量/绘制全部改写（18 处） |
| 5 | `internal/app`（按文件切） | 484 | 见阶段 2 |

### 阶段 2：语义迁移（主要工作量，5–8 天）

858 条 TODO 里，**118 + 29 + 10 = 157 条是「在视图里只跑一次」**，
这是 1.0 最容易出错、也最费时的地方。按「依赖从浅到深」切：

**2.1 先迁状态层：`app` 结构体（223 行）**

把「视图读、handler 写」的字段改成 `*ui.Signal[T]`；切片/映射用 `ui.NewSignalFunc`。
工具列出的 130 处字段引用就是现成清单，集中在：

```
a.settingsOpen / a.findOpen / a.syncOpen / a.envOpen / a.confirmOpen
a.newDocOpen / a.newDocName / a.newDocFolder / a.newFolderOpen / a.newFolderName
a.aboutOpen / a.shortcutsOpen / a.curlOpen / a.mockPanelOpen / a.trashOpen
a.renameOpen / a.saveAsOpen / a.placeholderOpen / a.exampleOpen / a.docGenOpen
a.runnerOpen / a.bulkOpen / a.cookieOpen / a.fieldMapOpen / a.envNewOpen
a.selectedIDs / a.toolInput / a.toolOutput / a.toolMsg / a.toolErr
a.sidebarWidth / a.paneVertical / a.panePercent      ← Split 要用信号
tab.Dirty / tab.StreamEvents / doc.Params / env.Vars / e.status
```

**2.2 再迁事件层**

- `c.Shortcut(mods,key)` → `ui.Shortcut(mods,key,fn)`（9 处）
- `Clicked()` → `.OnClick`；`Changed()` → `.OnChange`（36 处）
- `Hovered()`/`Pressed()` → `s.Hover`/`s.Pressed`（54+11 处）
- `c.Invalidate` → 改信号，后台用 `c.Post`（5 处）

**2.3 再迁布局层**

157 处 `if`/`for`/`switch` → `ui.Show`/`ui.For`/`ui.Dynamic`。
规则：**只依赖普通参数/常量/字面量的分支保持原样**，依赖状态的才换。

**2.4 最后迁控件签名**

| 旧写法 | 1.0 写法 | 本仓位置 |
|---|---|---|
| `ui.Split(&a.sidebarWidth, …)` | `ui.Split(sig, …)` | `app.go` |
| `ui.SplitLimits(...)` / `SplitReset` | 元素的 `.Limits(...)`/`.Reset(...)`（在 `.Style` 之前） | `app.go`、`app_tabs.go` |
| `ui.Checkbox(&on, …)` | `ui.Checkbox(sig, …)` | 8 处 |
| `ui.Switch(&on)` | `ui.Switch(sig, "标签")` | 3 处 |
| `ui.TreeParts` / `ui.TreeItemParts` | `ui.Tree(items, key, children, row)` | `view_tree.go`（46 条错误集中在这） |
| `ui.Modal(open, fn)` | `ui.Dialog(open, fn)` | 7 处 |
| `ui.Drop[T](el)` / `ui.DragOver[T](el)` | `el.OnDrop` / `el.OnDragOver` | 7 处 |
| `c.Key(k)` | 元素上 `.Key(k)` | 6 处 |
| `c.Size()` | 绑定里 `c.Size().Get()` | 16 处 |
| `ui.ScrollState`（字段 `X/Y`） | `ui.NewScrollState()` + `.TrackScroll(st)`，方法 `X()/Y()` | `app.go:36`、`mdeditor.go:108` |
| `ui.AlertDialog` 返回索引 | `ui.AlertButton{Label, OnClick}` | — |
| `ui.Auto` | `s.AutoMargin`（`s.Auto` 现在是 `style.Length`） | 1 处 |
| `ui.Center` / `ui.Start` 等 | `style.Center` / `style.Start` | 193 处 `ui.Center` |
| `ui.Color` / `ui.RGB` / `ui.Hex` | `style.Color` / `style.RGB` / `style.Hex` | 32+43+20 处 |

**2.5 子包迁移**

- `markdown.View(c, text, &opts)` → `markdown.View(text, &opts)`（跟随信号）
- `markdown.CodeBlockView.Open` 字段 → `Open()` 方法
- `richtext.ParseMarkdown(...)` 保留；`DefaultTheme()` 不再收 theme
- `editor.State` 字段改完需 `st.Refresh()`
- `ui.DecodeBitmap` 只读 PNG/JPEG/GIF（WebP/BMP 报错）→ `doc_assets.go:91`、`icons.go:50/54`

**每完成一个文件**：`go build ./internal/app`，错误数应单调下降。
**每完成一组**：`go test ./internal/app -run <相关用例>`。

### 阶段 3：测试迁移（1–2 天）

88 个测试文件用 `ui.NewTester`，全部要改：

| 旧写法 | 1.0 写法 | 本仓出现次数 |
|---|---|---|
| `ui.NewTester(a.view, 1440, 900)` | `ui.NewTester(view, 1440, 900)`（`func()`；尺寸 `float32`） | 88 文件 |
| `tt.SetSize(w, h)` | `tt.Resize(w, h)` | 1 |
| `tt.Access("…")` | `tt.AccessNamed("…")` | 15 |
| `tt.Press(x, y)` / `tt.Release(x, y)` | `tt.Press(p, mods)` / `tt.Release(p)`，`ui.Point` | 14 |
| `tt.Move(x, y)` | `tt.MoveTo(p)` / `tt.Hover("text")` | 25 |
| `tt.Scroll(x,y,dx,dy)` | `tt.Scroll(p, dx, dy)` | 2 |
| `tt.ClickWith(mods, s)` | `tt.Press(p, mods)` + `tt.Release(p)` | 2 |
| — | 新增**必加**：`if u := tt.Untracked(); len(u) > 0 { t.Fatal(u) }` | 建议全部 |

**关键**：`Tester` 时钟改为固定起点 `time.Unix(1_000_000, 0)`，
读时间的断言（动画、`After`、toast 超时）要重算；每个输入动作把时钟推进 16 ms。
截图基线（`dialogs_settings_golden_test.go`、`dialogs_history_visual_test.go`、
`dialogs_settings_visual_test.go`、`dialogs_settings_geometry_test.go`）
**一定会失败**，必须重录，且**单独一个 commit**。

### 阶段 4：验收（1 天）

```sh
cd api-doc-mygo
gofmt -l .
go build ./...
go vet ./...
GOWORK=off go tool mygo vet .        # 必跑：抓「视图里读信号」等静默 bug
go test ./...
bash scripts/check.sh --all          # 含 race、跨平台编译
```

手工验证清单（自动化测不到的）：

- [ ] 长文档 Markdown 滚动、Mermaid 图表（流程图/时序图/饼图）绘制
- [ ] 请求编辑器九分段、表格列宽拖拽、页签横向滚轮
- [ ] 集合树展开/折叠/右键菜单/拖放排序（`ui.Tree` 全量换过，46 条错误）
- [ ] 所有弹窗（设置、环境、历史、MCP、重命名、新建）开关与 Esc
- [ ] 快捷键全套（`ui.Shortcut` 语义变化：隐藏控件不再接受命令）
- [ ] 深色/浅色切换、语言切换（`s.Palette` 无需绑定即跟随）
- [ ] MD 编辑器实验窗口（`-md-editor`）源码/预览/分屏
- [ ] 内存：长文档打开后的 heap（1.0 重写了文本栈，旧结论作废）

---

## 五、改法速查（本仓高频项）

### 状态 → 信号

```go
// 0.11.1
type app struct { settingsOpen bool }
func (a *app) view(c *ui.Context) {
    if a.settingsOpen { ui.Modal(c, &a.settingsOpen, func(){…}) }
    if ui.Button(c, "设置").Clicked() { a.settingsOpen = true }
}

// 1.0
type app struct { settingsOpen *ui.Signal[bool] }
func (a *app) view() {
    c := ui.Current()
    ui.Dialog(a.settingsOpen, func(panel ui.Element) { … })
    ui.Button("设置").OnClick(func() { a.settingsOpen.Set(true) })
}
```

### hover / press → 样式状态

```go
// 0.11.1
if b.Hovered() { b.Background(t.SurfaceHover) }
if b.Pressed() { b.Background(t.SurfacePressed) }

// 1.0
b.Style(s.Pressed(s.Background(s.Palette.SurfacePressed)),
        s.Hover(s.Background(s.Palette.SurfaceHover)))
```

### 条件分支 → Show

```go
// 0.11.1
if a.activity == activityTools { a.toolsSidebar(c) } else { a.tree(c) }

// 1.0
ui.Show(a.toolsOpen, func(){ a.toolsSidebar() }, func(){ a.tree() })
```

### 列表 → For / List

```go
// 0.11.1
for i, it := range a.items { ui.Text(c.Key(i), it.Name) }

// 1.0
ui.For(items, func(it Item) int { return it.ID }, func(it Item) {
    ui.Text(it.Name)
})
```

### 主题色 → Palette

```go
// 0.11.1：187 处 c.Theme()，视图主体读一次后不再跟随
t := c.Theme(); row.Background(t.Surface)

// 1.0
row.Style(s.Background(s.Palette.Surface))
```

---

## 六、必须人工盯的「静默变化」

这一段**不能跳过**。摘自 `docs-zh/ui/migration.md` §静默的变化，按本仓实际用法筛选：

| 项 | 现象 | 本仓影响 |
|---|---|---|
| **视图里读信号** | `ui.Text(fmt.Sprintf("%d", n.Get()))` 只读一次，永不更新 | 全仓最高风险，靠 `tt.Untracked()` + `mygo vet` 抓 |
| **`c.Theme()` 在视图主体读** | 得到创建时值，主题切换不跟随 | 187 处，必须改 `s.Palette` |
| **零值 `ui.Matrix` 压扁平面** | 旧 `ui.Transform{}` 无操作，新零值什么都不画 | `mermaid` 的 `ui.Path`/变换绘制 |
| **`style.Color{R,G,B,A}` 字面量被忽略** | 未导出 `set` 标记为 false，编译通过但不画 | 全仓颜色改 `s.RGB/s.Hex/s.RGBA` |
| **`s.Palette.X.Mix/Over` 按黑色混合** | 调色板令牌 RGB 全 0 | 混色用 `c.Theme().Resolve(...)` 或 `s.LightDark` |
| **`p.Stroke` → `p.Border` 后两位交换** | 只改名则宽度=旧圆角 | `mermaid` 5 处 `p.Stroke` |
| **`el.Focus()` 只给一次焦点** | 以前每帧调用保持焦点 | 改 `el.AutoFocus()` |
| **`ui.Transition` 默认属性变少** | 不再默认给位置/尺寸加动画 | 过渡会「少动」 |
| **`ui.DecodeBitmap` 只读 PNG/JPEG/GIF** | WebP/BMP 返回错误 | `doc_assets.go`、`icons.go` |
| **行函数每行只跑一次** | 行体内读 `ListRow.Index()/Selected()` 是创建时值 | `ui.List` 迁移后行不刷新 |
| **watch 先读普通值再返回 → 永不跑** | `if !dragging { return }` 让 Effect 永不执行 | `ui.Effect`/`ui.Watch` 处 |
| **`Tester` 时钟固定** | 时间相关断言全变 | 88 个测试文件 |
| **隐藏控件不接受快捷键** | `ui.Shortcut` 只在控件已构建且启用时触发 | 快捷键迁移后要重测 |
| **`ui.TouchStationary` 移除** | `TouchEnded`=2、`TouchCanceled`=3，数字含义变了 | 若有手势代码 |

---

## 七、风险与回滚

| 风险 | 等级 | 应对 |
|---|---|---|
| 858 条 TODO 的语义迁移失控（编译过但界面不刷新） | **高** | 严格「一文件一编译」；每批断言 `tt.Untracked()`；`mygo vet` 进 CI |
| 截图基线全面失效，掩盖真实回归 | **高** | 基线重录**单独一个 commit**，再逐模块比对，不「一起绿」 |
| `ui.Tree` 全量替换后树交互细节丢失 | 中 | `view_tree.go` 46 条错误，单独排期、单独验收 |
| beta 行为仍在变（beta.1→beta.10 有 1278 个提交） | 中 | 锁 `v1.0.0-beta.10` 不跟 main；先看新 tag 里 `pre-1.0 behavior` 修复项 |
| 1.0 重写文本/布局栈，性能与内存结论作废 | 中 | `doc/优化记录/` 两份分析需按 1.0 重测后重写 |
| `markdown` 长文档内存问题在 1.0 仍未解决 | 中 | `doc/优化记录/mygo长文档内存-issue草案.md` 已按 beta.6 重写，迁完再复测 |

**回滚**：迁移全程在 `mygo-1.0` 分支，`main` 不动；任阶段无法收敛就 `git switch main`，
1.0 分支留作实验。迁移只动本仓的 `go.mod`/`go.sum` 与源码，不影响任何其他模块。

---

## 八、工作量估算

| 阶段 | 内容 | 预估 |
|---|---|---|
| 0 | 准备、装 CLI、读迁移文档 | 0.5 天 |
| 1 | 机械迁移 + 4 个小包手改 | 1 天 |
| 2 | 语义迁移（858 TODO，`internal/app` 为主） | **5–8 天** |
| 3 | 测试迁移（88 文件）+ 基线重录 | 1–2 天 |
| 4 | 验收、手工点测、性能重测 | 1 天 |
| 合计 | | **9–13 天**（单人） |

参照点：beta.1→beta.10 之间上游 1278 个提交、大量是
「restore … as before 1.0」，说明行为对齐仍在收敛期。
**建议：迁移完成后再观察 1–2 个 beta，不要把 beta.10 当作长期锁定版本发布。**

---

## 九、可复用产物与复现方式

调研过程中在 `api-doc-mygo/.tmp/` 生成了（**在 `.gitignore` 内，勿提交**）：

| 文件 | 用途 |
|---|---|
| `.tmp/mygo.exe` | beta.10 的 CLI，可直接跑 `migrate-ui` / `vet` |
| `.tmp/migrate-preview.txt` | 本次 `migrate-ui` 完整预览（69 文件、858 TODO，带行号） |
| `.tmp/app-errs.log` | 迁移后 484 条编译错误全量（按文件可排序） |

> 可随时重建（不依赖上面这些临时文件）：
>
> ```sh
> GOBIN=$PWD/.tmp go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.10
> GOWORK=off .tmp/mygo.exe migrate-ui . > .tmp/migrate-preview.txt
> ```
>
> 想演练完整迁移而不动源码：
>
> ```sh
> rm -rf .tmp/probe && mkdir -p .tmp/probe
> cp -r internal resources cmd main.go go.mod go.sum mygo.json .tmp/probe/
> cd .tmp/probe && GOWORK=off ../mygo.exe migrate-ui -write .
> GOWORK=off go mod edit -require=github.com/egoist/mygo@v1.0.0-beta.10
> GOWORK=off go mod tidy && GOWORK=off go build -gcflags=-e ./...
> ```
>
> `-gcflags=-e` 让编译器一次报出全部错误（默认只报前 10 条），这是拿到「484 条」的原因。

---

## 十、参考链接

- 发布页：https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.10
- 迁移指南（中文）：`mygo/docs-zh/ui/migration.md` @ `v1.0.0-beta.10`
- 迁移指南（英文，更全）：`mygo/docs/ui/migration.md`
- CLI 文档：`mygo/docs-zh/cli.md` 的 `## mygo migrate-ui` / `## mygo vet`
- 引擎原理：`mygo/docs/rfc/retained-ui.md`、`mygo/docs/rfc/porting.md`
- 控件新用法：`mygo/docs-zh/ui/*.md`（约 90 篇）
