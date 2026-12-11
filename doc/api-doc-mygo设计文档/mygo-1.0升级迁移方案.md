# mygo 0.11.1 → 1.0.0-beta.10 升级迁移方案

> 目标版本：`github.com/egoist/mygo v1.0.0-beta.10`（2026-12 最新 beta）
> 当前版本：`v0.11.1`
> 调研日期：2026-12-11
> 结论先行：**官方提供了迁移文档 + 迁移工具 + 检查工具**，不需要自己从零改；
> 但工具只能机械改写约三成工作量，剩下的迁移（信号化状态、样式属性、控件新签名）必须人工做。
> 本仓 `api-doc-mygo` 属于**重度改造**（858 个待办），同目录的 `api-doc-go-client`（webview 壳）属于**零改动升级**。

---

## 一、官方迁移资产盘点（重点结论）

### 1.1 有官方迁移方案，且是 1.0 专属的

| 资产 | 位置（beta.10 tag） | 说明 |
|---|---|---|
| 中文迁移指南 | `docs-zh/ui/migration.md`（931 行） | **主文档**，逐 API 给新旧对照表 |
| 英文迁移指南 | `docs/ui/migration.md`（1430 行） | 中文版的更详细原文 |
| 迁移命令 | `cmd/mygo/migrate_ui.go` + `internal/uimigrate/` | `mygo migrate-ui [-write] [dir]` |
| 静态检查 | `cmd/mygo/vet_ui.go` | `mygo vet [dir]`，专查信号/生命周期误用 |
| 移植方法论 | `docs/rfc/porting.md` | 引擎作者自用，说明控件怎么在新引擎上重建 |
| 引擎设计稿 | `docs/rfc/retained-ui.md` | 保留式引擎原理，理解「为什么每帧重建变成只跑一次」 |
| 各控件新用法 | `docs-zh/ui/*.md`（约 90 篇） | `list.md`、`table.md`、`styling.md`、`data.md`… |

`v0.11.1` 里**没有** `docs/ui/migration.md`、也没有 `migrate-ui` 的完整实现
（`internal/uimigrate/migrate.go` 在 0.11.1 只有雏形，`uiapi.go` 是符号表）。
也就是说：**迁移资料只在 1.0 侧提供，0.11.1 侧拿不到**，必须先能取到 beta.10。

### 1.2 迁移工具的真实能力边界

`mygo migrate-ui` 只做「语法层面能确定对等」的改写，改写不了的留 `// TODO(mygo 1.0): …`。

**它能自动改（实测确认）**

- 删掉 `c *ui.Context` 参数与实参；仍在用 `c` 的视图自动补 `c := ui.Current()`
- 链式样式方法 → `style` 属性包：`.Padding(16).Gap(8).Bold()` → `.Style(s.Padding(16), s.Gap(8), s.FontWeight(s.Bold))`，并自动加 `s "github.com/egoist/mygo/style"` 导入（`s` 被占用时退回包名 `style`，本仓就是这种情况）
- 改名符号：`ui.Scroll`→`ui.ScrollView`、`ui.Progress`→`ui.ProgressBar`、`ui.ElementEffect`、`ui.PageTransition`、`ui.Matrix`、`ui.AccessCurrent`…
- `ui.Text(fmt.Sprintf(...))` → `ui.Textf(...)`
- `ui.Grid` → 带 `s.Columns(...)` 的 `ui.Box`；`.Wrap()` → `s.Wrap(true)`
- 简单 `if el.Clicked() { … }` → `el.OnClick(func(){ … })`（**有条件**：无 init、无 else、不 return/break，否则原样保留并记 TODO）
- `p.Stroke(r,c,radius,width)` → `p.Border(r,c,width,radius)`（**后两位参数交换**）
- `ui.TreeParts`/`ui.TreeItemParts`、`ui.Modal`、`ui.Drop`、`ui.DragOver`、`c.Key`、`c.Shortcut` 等只记 TODO，不自动改

**它不做（必须人工）**

- 结构体字段 → 信号（`ui.NewSignal`），这是 1.0 的核心变化，工具只能列出「哪个 handler 改了哪个字段」
- `if`/`for`/`switch` 依赖状态的分支 → `ui.Show` / `ui.For` / `ui.Dynamic`（本仓共 157 处）
- 输入控件从指针改为信号（`ui.TextInput(&x)` → `ui.TextInput(sig)`）
- 组件化：把 223 行 `app` 结构体、161 个带 `*ui.Context` 的方法重构成信号驱动
- `ui/markdown`、`ui/editor`、`ui/richtext` 等子包的语义变化（工具明确说「所知不多」）

### 1.3 两条前置事实（决定策略）

1. **`mygo vet` 是迁移后的验收闸门**，不是可选项。它会抓「视图主体里读信号」
   （读一次就不再更新，画面卡死但编译通过）这类静默 bug。
2. **工具可反复运行且幂等**：不加 `-write` 只预览；`-write` 后第二次运行不再改动。
   这允许「先预览 → 分批写 → 复查」的渐进流程。

---

## 二、实测数据（本仓库真实跑出来的，不是估算）

### 2.1 `api-doc-mygo`（原生 UI，重度改造）

用 beta.10 的 CLI 在本仓**真实执行**了三步：

```sh
# 1) 装 beta.10 的 CLI（不改本仓 go.mod）
GOBIN=$PWD/.tmp go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.10

# 2) 只预览，不写盘
GOWORK=off .tmp/mygo.exe migrate-ui .

# 3) 在源码副本上真跑 -write，再编译
cp -r internal resources cmd main.go go.mod go.sum mygo.json .tmp/migprobe/
cd .tmp/migprobe && GOWORK=off ../mygo.exe migrate-ui -write .
GOWORK=off go mod edit -require=github.com/egoist/mygo@v1.0.0-beta.10 && GOWORK=off go mod tidy
GOWORK=off go build ./...
```

| 指标 | 数值 |
|---|---|
| 受影响 Go 文件 | **69 个**（`internal/app` 58、`internal/mermaid` 7、`jsonview` 2、`xmlview` 1、`iconbutton` 1） |
| 工具留下的 TODO | **858 条** |
| 工具改写 + 手改 4 个小包后，`go build ./...` 剩余编译错误 | **484 条**，集中在 `internal/app` |
| 其中 `internal/app/view_tree.go` | 46 条 |
| 其中 `internal/app/app_tabs.go` | 37 条 |
| 其中 `internal/app/view_mcp.go` | 29 条 |
| 其中 `internal/app/dialogs_env.go` | 23 条 |
| 代码总量 | 363 个 Go 文件、7.3 万行；其中 65 个非测试文件 import `ui` |

**TODO 的类别分布（按条数）**

| 类别 | 条数 | 迁移做法 |
|---|---|---|
| `if` 在视图里只跑一次（依赖状态） | 118 | `ui.Show` / `ui.Dynamic` |
| `.Background(...)` 变成样式属性 | 98 | `s.Background(...)`，变化的用 `s.Dynamic` |
| handler 改的字段、视图只读一次 | 85（涉及 130 个字段引用） | 字段 → `*ui.Signal` |
| `.TextColor(...)` 变成样式属性 | 84 | `s.TextColor(...)` / `s.Dynamic` |
| `Hovered()` 移除 | 54 | `s.Hover(...)` 或 `.OnHover` |
| `Changed()` 移除 | 36 | 控件收信号 + `ui.Watch`/`ui.Effect` |
| `for` 循环只跑一次 | 29 | `ui.For(items, key, row)` |
| `Clicked()` 移除（含带 init/else 的 5 处） | 23 | `.OnClick`，复杂场景手动重排 |
| `c.Size()` 返回 `ui.Reader` | 16 | 绑定里 `.Get().Width` |
| `switch` 只跑一次 | 10 | `ui.Dynamic` / `ui.Show` |
| `ui.Checkbox` 改收信号 | 8 | `ui.Checkbox(sig, label)` |
| `ui.Modal` 移除 | 7 | `ui.Dialog(open, fn)` |
| `c.MeasureText` / `p.MeasureText` 移除 | 6 | `ui.ShapeText(...)` + `p.Text(layout, x, y, c)` |
| `ui.Split`/`SplitPercent` 改收 `*ui.Signal` | 6 | 宽度字段改信号 |
| `ui.TreeParts` 移除 | 5 | `ui.Tree(items, key, children, row)` |
| `ui.Drop` / `DragOver` 移除 | 7 | `el.OnDrop` / `el.OnDragOver` |
| `c.Key(k)` 移除 | 6 | 元素上 `.Key(k)` |

**手改量已经很小、但必须手改的包**（已实测，改完即通过编译）

| 包 | 改动 | 规模 |
|---|---|---|
| `internal/iconbutton` | `Pressed()`/`Hovered()` → `s.Pressed`/`s.Hover` 属性 | 1 个函数 |
| `internal/jsonview` | `ui.Span{Color:…}` → `ui.Span{Style: s.TextColor(…)}` | 2 行 |
| `internal/xmlview` | 同上 | 2 行 |
| `internal/mermaid` | `c.MeasureText`/`p.MeasureText` → `ui.ShapeText(...).Width/.Height`；`p.Text(x,y,str,size,c)` → `p.Text(p.ShapeText(...), x,y,c)`；`b.Open` → `b.Open()` | 18 处调用 |

> 结论：**小包 4 个、共约 25 处调用可以当天改完**；真正的大头是 `internal/app` 的 484 条编译错误 + 858 条语义 TODO。

### 2.2 `api-doc-go-client`（webview 壳）

只用了 mygo 的**根包**（窗口、托盘、对话框、事件、协议），不碰 `ui`：

```sh
cd api-doc-go-client
cp go.mod .tmp/client-alt.mod && sed -i 's/v0.11.1/v1.0.0-beta.10/' .tmp/client-alt.mod
GOWORK=off go build -modfile=.tmp/client-alt.mod ./...     # exit 0，零报错
GOWORK=off go vet   -modfile=.tmp/client-alt.mod ./internal/shell/...   # 干净
```

用到且 beta.10 **全部保留**的根包 API（逐个核对过源码）：

`App.{SetName,Run,Quit,WhenReady,RequestSingleInstanceLock,OnSecondInstance}`、
`NewWindow`、`WindowOptions.{Title,Width,Height,MinWidth,MinHeight,URL,Hidden,Frameless,Transparent,StateKey,Content,TitleBarStyle,TitleBarHeight}`、
`Window.{Show,Hide,Minimize,Maximize,ToggleMaximize,IsMaximized,Center,SetSize,SetIcon,OnClose,OnReadyToShow,Update,Invalidate}`、
`CloseEvent.PreventDefault`、`Screen.PrimaryDisplay`、`Dialog.{Open,Save}`、`OpenDialogOptions`/`SaveDialogOptions`/`FileFilter`、
`NewEvent[T]`+`Event.Emit`、`FileServer`、`Protocol.Handle`、`IsDev`、`TitleBarDefault/Hidden`。

> 结论：**客户端零代码改动**，只改 `go.mod` 版本号 + `go mod tidy`。
> 唯一注意点：Windows 打包用 `energye/systray`，与 mygo 的 `NewTray` 无关，不受影响。

### 2.3 工作区（`go.work`）的坑

`go.work` 同时 `use` 了 `api-doc-go-client`、`api-doc-go-share`、`api-doc-mygo`。
`api-doc-go-share` **不依赖 mygo**，所以升级可以分模块推进，不必一次全改。
但 workspace 下 `go list -m github.com/egoist/mygo` 取的是**同一条 require**，
两个模块暂时不能各自锁不同 mygo 版本 —— 要么同批升，要么临时 `GOWORK=off` 或把
`api-doc-mygo` 从 `go.work` 里暂时移除。

---

## 三、迁移策略：三条路线与推荐

| 路线 | 做法 | 优点 | 缺点 | 适用 |
|---|---|---|---|---|
| **A. 分模块、客户端先行**（推荐） | 先把 `api-doc-go-client` 升到 1.0（零改动），验证 webview 路径无回归；`api-doc-mygo` 独立推进 | 风险隔离，随时可交付客户端；mygo 1.0 的 webview 稳定性先得到验证 | 两仓 mygo 版本短期不一致，要处理 `go.work` | 现在 |
| B. 全同步 | 两仓同一 PR 升到 1.0 | 版本一致、心智负担低 | `api-doc-mygo` 迁移周期长（数周），会拖住客户端 | 不推荐 |
| C. 分支长期并行 | 新建 `mygo-1.0` 分支重写 UI，`main` 保持 0.11.1 | 主线随时可发版 | UI 层要重写，两套并存维护成本高 | 若 A 的语义迁移失控再退到 C |

> 推荐 **A**。`api-doc-mygo` 的定位是「mygo 能力验证版」，不是必须与客户端同批发布的产品；
> 客户端先升级能立刻拿到 1.0 的渲染与稳定性收益，同时给 `api-doc-mygo` 争取迁移时间。

---

## 四、分阶段实施方案

### 阶段 0：准备（0.5 天）

1. 记录基线：`bash scripts/check.sh` 全绿，保存输出（迁移后要对比）。
2. 确认能取到 beta.10：
   ```sh
   go list -m -versions github.com/egoist/mygo | tr ' ' '\n' | grep 1.0.0-beta
   ```
3. 安装 beta.10 CLI 到本地（**不要**覆盖现有 `go install` 的版本）：
   ```sh
   GOBIN=$PWD/.tmp go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.10
   ```
4. 把官方迁移文档落到本仓参考：`docs-zh/ui/migration.md`（beta.10 的 §静默的变化 必读，见第五节）。
5. 建迁移分支：`git switch -c mygo-1.0`。

### 阶段 1：客户端 `api-doc-go-client` 升级（0.5 天，可独立交付）

```sh
cd api-doc-go-client
go mod edit -require=github.com/egoist/mygo@v1.0.0-beta.10
GOWORK=off go mod tidy
GOWORK=off go build ./... && GOWORK=off go vet ./... && GOWORK=off go test ./...
bash scripts/check.sh --all      # 含 -clean 出包自检
```

验收：客户端窗口能起、`/api/App/*`、`/api/events`、`/doc-assets/`、前端静态资源正常；
托盘、文件对话框、单实例、`stateKey` 记忆窗口位置正常（**逐项手工点一遍**，构建通过不代表运行时正常）。

> 若此刻 `api-doc-mygo` 还没迁完，`go.work` 会把两个模块绑在一起，
> 需要临时从 `go.work` 移除 `./api-doc-mygo`，或全程 `GOWORK=off`。

### 阶段 2：`api-doc-mygo` 机械迁移（1 天）

```sh
cd api-doc-mygo
.tmp/mygo.exe migrate-ui .            # 先看清单，确认没有意外文件
.tmp/mygo.exe migrate-ui -write .     # 写盘
gofmt -l .                            # 工具输出可能不合 gofmt，先格式化
```

按包逐个推进，**每包完成后立刻编译**，不要一次性改完再编译：

| 顺序 | 包 | 预计编译错误 | 备注 |
|---|---|---|---|
| 1 | `internal/iconbutton` | 4 | 已实测，`s.Hover`/`s.Pressed` 属性替代 |
| 2 | `internal/jsonview` | 1 | `ui.Span.Color` → `ui.Span.Style` |
| 3 | `internal/xmlview` | 1 | 同上 |
| 4 | `internal/mermaid` | 11 | 文本测量/绘制全部改写（18 处） |
| 5 | `internal/app`（按文件切） | 484 | 见阶段 3 的文件顺序 |

### 阶段 3：`api-doc-mygo` 语义迁移（主要工作量，按文件切）

工具留下的 858 条 TODO 里，**118 + 29 + 10 = 157 条是「在视图里只跑一次」**，
这是 1.0 最容易出错、也最费时的地方。建议按「错误数从少到多、依赖从浅到深」的顺序切：

1. **先迁状态层**：`internal/app/app.go` 的 `app` 结构体（223 行）。
   把视图读、handler 写的字段改成 `*ui.Signal[T]`；切片/映射类用 `ui.NewSignalFunc`。
   工具列出的 130 处字段引用就是清单（`a.settingsOpen`、`a.findOpen`、`tab.Dirty`、
   `a.selectedIDs`、`env.Vars[i]`…）。
2. **再迁事件层**：`c.Shortcut(mods,key)` → `ui.Shortcut(mods,key,fn)`（9 处）；
   `Clicked()`/`Changed()` → `.OnClick`/`.OnChange`；`Hovered()`/`Pressed()` → `s.Hover`/`s.Pressed`。
3. **再迁布局层**：157 处 `if`/`for`/`switch` → `ui.Show`/`ui.For`/`ui.Dynamic`。
   规则：**只依赖普通参数/常量/字面量的分支保持原样**，依赖状态的才换。
4. **最后迁控件签名**：
   - `ui.Split(&a.sidebarWidth, …)` → `ui.Split(sig, …)`（`a.sidebarWidth` 改信号）
   - `ui.SplitLimits(...)`/`SplitReset` → split 元素的 `.Limits(...)`/`.Reset(...)`（在 `.Style` 之前）
   - `ui.Checkbox(&on, …)` → `ui.Checkbox(sig, …)`；`ui.Switch(&on)` → `ui.Switch(sig, "标签")`
   - `ui.TreeParts`/`ui.TreeItemParts` → `ui.Tree(items, key, children, row)`（`view_tree.go` 46 条错误集中在这）
   - `ui.Modal(open, fn)` → `ui.Dialog(open, fn)`
   - `ui.Drop[T](el)`/`ui.DragOver[T](el)` → `el.OnDrop`/`el.OnDragOver`
   - `c.Key(k)` → 元素上 `.Key(k)`；`c.Size()` → 绑定里 `c.Size().Get()`
   - `ui.ScrollState` → `ui.NewScrollState()` + `.TrackScroll(st)`，字段 `X/Y` 改方法 `X()/Y()`
   - `ui.AlertDialog` 不再返回索引 → `ui.AlertButton{Label, OnClick}`
5. **rich text / editor / markdown**（`mdeditor.go`、`view_request_respdoc.go`）：
   - `markdown.View(c, text, &opts)` → `markdown.View(text, &opts)`（跟随信号）
   - `richtext.ParseMarkdown(...)` 仍在，`DefaultTheme()` 不再收 theme
   - `editor.State` 字段改完要 `st.Refresh()`

**每完成一个文件**：`go build ./internal/app` → 错误数应单调下降；
**每完成一组**：`go test ./internal/app -run <相关用例>`。

### 阶段 4：测试迁移（1–2 天）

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
| — | 新增 **必加**：`if u := tt.Untracked(); len(u) > 0 { t.Fatal(u) }` | 建议全部 |

> **关键**：`Tester` 的时钟改为固定起点 `time.Unix(1_000_000, 0)`，
> 读时间的断言（动画、`After`、toast 超时）要重算；每个输入动作会把时钟推进 16 ms。
> 截图基线（`dialogs_settings_golden_test.go` 等）**一定会失败**，要重录。

### 阶段 5：验收（1 天）

```sh
cd api-doc-mygo
gofmt -l .
go build ./...
go vet ./...
GOWORK=off go tool mygo vet .        # 必跑：抓「视图里读信号」等静默 bug
go test ./...
bash scripts/check.sh --all          # 含 race、跨平台编译
git checkout -B mygo-1.0-baseline -- testdata/   # 截图基线重录后单独提交，便于 review
```

手工验证清单（自动化测不到的）：

- [ ] 长文档 Markdown（`markdown.View`）滚动、Mermaid 图表绘制、分页
- [ ] 请求编辑器九分段、表格列宽拖拽、页签横向滚轮
- [ ] 集合树展开/折叠/右键菜单/拖放排序（`ui.Tree` 全量换过）
- [ ] 所有弹窗（设置、环境、历史、MCP）开关与 Esc
- [ ] 快捷键全套（`ui.Shortcut` 语义变化：隐藏控件不再接受命令）
- [ ] 深色/浅色切换、语言切换（`s.Palette` 无需绑定即跟随）
- [ ] 内存：长文档打开后的 heap（1.0 已重写文本栈，数字要重测，不能沿用旧结论）

---

## 五、必须人工盯的「静默变化」（编译通过但行为变了）

这一段**不能跳过**。摘自 `docs-zh/ui/migration.md` §静默的变化，已按本仓实际用法筛选：

| 项 | 现象 | 本仓影响 |
|---|---|---|
| **视图里读信号** | `ui.Text(fmt.Sprintf("%d", n.Get()))` 只读一次，之后不更新 | 全仓风险最高，靠 `tt.Untracked()` + `mygo vet` 抓 |
| **零值 `ui.Matrix` 压扁平面** | 旧的 `ui.Transform{}` 无操作，新的零值 Matrix 什么都不画 | `mermaid` 有 `ui.Path`/变换绘制 |
| **`style.Color{R,G,B,A}` 字面量被忽略** | 未导出的 `set` 标记保持 false，编译通过但不画 | 全仓颜色改 `s.RGB/s.Hex/s.RGBA` |
| **`s.Palette.X.Mix/Over` 按黑色混合** | 调色板令牌 RGB 全 0 | 要混色用 `c.Theme().Resolve(...)` |
| **`ui.Auto` 变成 `s.AutoMargin`** | `s.Auto` 现在是 `style.Length` | 自动外边距处 |
| **`p.Stroke` → `p.Border` 后两位交换** | 只改名则宽度=旧圆角 | `mermaid` 5 处 `p.Stroke` |
| **`el.Focus()` 只给一次焦点** | 以前每帧调用保持焦点，现在一次性 | 需改 `el.AutoFocus()` |
| **`ui.Transition` 默认属性变少** | 不再默认给位置/尺寸加动画 | 过渡效果会「少动」 |
| **`ui.DecodeBitmap` 只读 PNG/JPEG/GIF** | WebP/BMP 返回错误 | `doc_assets.go`、`icons.go` 用 `DecodeBitmap(Scaled)` |
| **行函数每行只跑一次** | `ListRow.Index()/Selected()` 在行体里读是创建时的值 | `ui.List` 迁移后行内容不刷新 |
| **watch 先读普通值再返回→永不再跑** | `if !dragging { return }` 开头会让 Effect 永不执行 | `ui.Effect`/`ui.Watch` 处 |
| **`Tester` 时钟固定** | 时间相关断言全变 | 88 个测试文件 |
| **`c.Theme()` 在视图主体读取得到创建时值** | 主题切换后不跟随 | 本仓 187 处 `c.Theme()`，必须改 `s.Palette` |

---

## 六、风险与回滚

| 风险 | 等级 | 应对 |
|---|---|---|
| 858 条 TODO 的语义迁移失控（编译过但界面不刷新） | **高** | 严格「一文件一编译」；每批用 `tt.Untracked()` 断言；`mygo vet` 进 CI |
| 截图基线全面失效，掩盖真实回归 | **高** | 先把基线重录**单独一个 commit**，再逐模块比对差异，不做「一起绿」 |
| `go.work` 两模块版本不一致导致构建漂移 | 中 | 阶段 1 期间 `GOWORK=off` 或临时移出 `api-doc-mygo`；迁完再统一 |
| beta 版本行为仍在变（beta.1→beta.10 有 1278 个提交） | 中 | 锁 `v1.0.0-beta.10` 不跟 main；beta.10 后若发新 beta，先看 tag 说明里的 `pre-1.0 behavior` 修复项 |
| 1.0 重写了文本/布局栈，性能与内存结论作废 | 中 | `doc/内存占用分析与优化.md`、`mygo长文档内存-issue草案.md` 需按 1.0 重测后重写 |
| `ui.Tree` 全量替换后树交互细节丢失 | 中 | `view_tree.go` 46 条错误，单独排期、单独验收 |

**回滚**：迁移全程在 `mygo-1.0` 分支，`main` 不动；客户端阶段 1 可独立 revert
（只有 `go.mod`/`go.sum` 两行）。`api-doc-mygo` 若阶段 3 进行过半仍无法收敛，
退回路线 C：保留 0.11.1 主线，1.0 作为「实验分支」继续。

---

## 七、工作量估算

| 阶段 | 内容 | 预估 |
|---|---|---|
| 0 | 准备、装 CLI、读迁移文档 | 0.5 天 |
| 1 | `api-doc-go-client` 升级（零改动）+ 手工验证 | 0.5 天 |
| 2 | `api-doc-mygo` 机械迁移 + 4 个小包手改 | 1 天 |
| 3 | 语义迁移（858 TODO，`internal/app` 为主） | **5–8 天** |
| 4 | 测试迁移（88 文件）+ 基线重录 | 1–2 天 |
| 5 | 验收、手工点测、性能重测 | 1 天 |
| 合计 | | **9–13 天**（单人；`internal/app` 是唯一大头） |

参照点：beta.1→beta.10 之间上游有 1278 个提交、其中大量是
「restore … as before 1.0」，说明 1.0 的行为对齐仍在收敛期。
**建议：迁移完成后再观察 1–2 个 beta，不要把 beta.10 当作长期锁定版本发布。**

---

## 八、本仓已可直接复用的产物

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
> 想自己演练一遍完整迁移而不动源码：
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

## 九、参考链接

- 发布页：https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.10
- 迁移指南（中文）：`mygo/docs-zh/ui/migration.md` @ `v1.0.0-beta.10`
- 迁移指南（英文，更全）：`mygo/docs/ui/migration.md`
- CLI 文档：`mygo/docs-zh/cli.md` 的 `## mygo migrate-ui` / `## mygo vet`
- 引擎原理：`mygo/docs/rfc/retained-ui.md`、`mygo/docs/rfc/porting.md`
- 控件新用法：`mygo/docs-zh/ui/*.md`（约 90 篇）
