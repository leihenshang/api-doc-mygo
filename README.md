# api-doc-mygo

用 [MyGo](https://github.com/egoist/mygo) 的原生 UI（纯 Go 绘制，**不用 webview**）实现的
**api-doc-go 桌面客户端验证版**。它读取与正式客户端相同的集合目录，真实发请求、跑断言，
并顺带验证托盘、无边框标题栏、主题切换、Markdown 编辑等桌面能力。

> 定位：技术可行性验证，不是替代品。环境变量修改、历史记录等都只存在内存里，也没有同步、
> 导入导出、Web 详情等完整客户端功能。

## 功能

- **集合树**：多根同时打开；方法与文档徽标着色、层级连接线、选中/悬停高亮；
  按 `seq` 排序（可切 A→Z / Z→A）、过滤并保留祖先；集合/分组菜单可新建请求、文档、
  分组与子分组，以及刷新、展开/折叠全部、在文件管理器中打开；请求/文档行级 `⋯` 菜单
  支持打开、重命名、删除。
- **请求编辑器**：参数、请求体、请求头、认证、响应字段、变量、脚本、断言、文档 九分段；
  「文档」分段可切换编辑 / Markdown 预览，预览与文档页签共用 Mermaid 渲染。
- **变量**：`{{var}}` 请求级变量优先、其次环境变量；地址栏做行内高亮，hover 显示值与来源。
- **真实发送**：`none/json/text/form` 请求体、Query 参数、Basic / Bearer / API Key（header 或 query）、
  请求级超时与 `insecureSsl`。
- **断言**：`response.status`、`response.json.<路径>` 比较、`response.body/text contains`，
  发送后即时判定。
- **响应查看**：状态/耗时/大小、JSON 缩进与主题感知着色、响应头、断言明细、原始正文切换。
- **Markdown 文档**：集合内 `.md`（`uid/name/seq` frontmatter）新建、编辑、保存；
  富文本 / 源码 / 预览三模式共用一个源码真相源。预览支持 **Mermaid 子集**，
  纯 Go 解析并用原生 `ui.Painter` 绘制，不加载 JS/WebView。
- **合并顶栏**：品牌区与侧栏对齐，集合 / 环境 / 搜索三个胶囊控件，右侧主题、设置与更多菜单；
  无边框模式下顶栏即标题栏（`-titlebar hidden`），并为系统窗口按钮留出内边距。
- **命令面板**：`Ctrl/Cmd+K` 或顶栏搜索框打开，统一搜索并打开请求、文档与常用命令。
- **设置**：界面缩放（90%–200%，默认 110%，按新尺寸重新排版、文字保持清晰）、
  外观（跟随系统 / 浅色 / 深色）、地址栏变量高亮、Mock 与托盘开关；
  顶栏当前模式（融合 / 系统标题栏）在设置中说明，切换需用启动参数。缩放比例会记忆。
- **桌面集成**：深浅色主题跟随或强制切换、系统托盘、SVG 图标栅格化为窗口/托盘图标、可拖动分栏。
- **集合记忆**：上次打开的集合目录、活动根与选中的环境写在用户配置目录，下次启动自动恢复；
  目录失效时跳过，全部不可用时回落到内置示例。
- **开箱即用**：无参数启动会恢复上次集合（首次启动用内置示例），并自动在 `127.0.0.1:2027`
  起一个本地 Mock 服务。

## 快速开始

前置：Go **1.27.4**（见 `go.mod`），依赖 `github.com/egoist/mygo` **v0.11.1**，首次构建会自动下载。

不带 `-collection` 启动时，会恢复上次打开的集合（含活动根、环境与界面缩放比例）；显式传
`-collection` 则以参数为准并更新这份记忆。记忆文件在用户配置目录，例如
`~/.config/api-doc-mygo/session.json`，只记录目录路径、环境名与缩放比例，不含请求内容。

运行方式二选一：一次性运行用 `go run .`；日常开发用 MyGo 工具（热重载、打包）。

> 本模块是独立 module，父级 `../go.work` 只 `use` 了 share/server/client，没有包含本目录；
> 集合格式通过 `internal/explorer` 使用 `api-doc-go-share v0.15.3`。
> 若直接运行 `go` 命令报 `not one of the workspace modules`，在命令前加 `GOWORK=off`
> （下文统一这样写），或临时执行 `go work use .`。

```bash
# 直接运行（内置示例集合 + 本地 Mock）
GOWORK=off go run .

# 打开磁盘集合，选中 dev 环境
GOWORK=off go run . -collection /path/to/collection -env dev

# 多根集合
GOWORK=off go run . -collection ./col-a,./col-b

# 启动 MCP 设置面板
GOWORK=off go run . -panel mcp

# 单独体验 Markdown 编辑器实验窗口
# 示例文档里已包含 flowchart 和 sequenceDiagram，切到「预览」即可看到
GOWORK=off go run . -md-editor -md-mode preview
```

### Mermaid 图表

文档页签的预览、以及请求编辑器「文档」分段的预览，都走同一套
`markdown.Options.Code` 钩子：解析 → 分层/时间线布局 → `ui.Painter` 文字、路径与箭头绘制。
解析缓存跨视图共享。支持范围是刻意收敛的子集：

- **flowchart / graph**：`TD/TB/LR/RL/BT`；矩形 `[]`、圆角 `()`、菱形 `{}`、圆形 `(())`；
  `-->`、`---`、`-.->`、`==>`、`--x`、`--o`；边标签 `-->|文本|` 与 `-- 文本 -->`；
  `A --> B & C` 多目标；`<br/>` 换行；反向边从图的外侧绕行。
- **sequenceDiagram**：`participant/actor`、`->>`、`-->>`、`->`、`-->`、`-x` 等消息、
  `Note over/left of/right of`、`alt/else`、`loop/opt/par/critical/break/rect` 框。

不支持时**不画半张图**：保留原始代码块，并在上方显示「Mermaid 渲染失败：原因」。目前明确不支持
`subgraph`、双向箭头 `<-->`、HTML 标签；`classDef/style/click/direction` 这类纯样式指令会被忽略，
`sequenceDiagram` 的 `autonumber/activate/deactivate/title` 也会被忽略（不改变布局）。

```mermaid
flowchart LR
  md[.md 代码块] --> hook[Options.Code 钩子]
  hook --> parse[解析 + 布局]
  parse --> draw[ui.Painter 绘制]
  parse -. 不支持 .-> fallback[代码块 + 原因]
```

图较宽时在预览内横向滚动；图同时带 `RoleImage` 与「Mermaid 流程图/时序图」无障碍标签。

热重载与打包（`go.mod` 已用 `tool` 指令 pin 了 mygo 的版本）：

```bash
# 已安装 mygo 命令时直接用工具
# 安装：go install github.com/egoist/mygo/cmd/mygo@v0.11.1
# 二进制默认在 $(go env GOPATH)/bin，确认它在 PATH 里
GOWORK=off mygo dev .              # 热重载开发窗口，产物在 .mygo/dev/<os>-<arch>/
GOWORK=off mygo build .            # 打包到 build/

# 没装 mygo 命令时，用 go tool 调 go.mod 里 pin 的同一版本
GOWORK=off go tool mygo dev .
GOWORK=off go tool mygo build .
```

### 命令行参数

| 参数 | 默认 | 说明 |
|---|---|---|
| `-collection` | 空 | 集合目录，多个用逗号分隔；留空使用内置示例集合 |
| `-env` | 空 | 启动时选中的环境名（集合里存在该环境才生效） |
| `-no-mock` | `false` | 不自动启动内置 Mock 服务 |
| `-md-editor` | `false` | 打开 MD 编辑器独立实验窗口（不加载集合） |
| `-md-mode` | `rich` | 实验窗口初始模式：`rich` / `source` / `preview`（预览含 Mermaid 图表） |
| `-url-highlight` | `true` | 地址栏使用可编辑的 `{{var}}` 行内高亮组件 |
| `-theme` | 空 | `dark` / `light` / `system`，留空跟随系统 |
| `-tray` | `true` | 启动时添加系统托盘图标 |
| `-titlebar` | `hidden` | `hidden` 顶栏与应用工具栏融合；`default` 用系统标题栏 |
| `-panel` | 空 | `mcp` 启动 MCP 设置面板 |

### 内置 Mock

默认监听 `127.0.0.1:2027`，可用工具栏「停止 Mock / 启动 Mock」或 `-no-mock` 控制。

| 路由 | 说明 |
|---|---|
| `GET /__mock/routes` | 列出可用路由 |
| `POST /echo`（任意方法） | 回显方法、路径、Query、头与请求体 |
| `GET /api/users` | 分页返回内置用户（`page`、`size`） |
| `POST /api/users` | 创建用户，`name` 必填，返回 201 |
| `GET /api/users/{id}` | 用户详情，不存在返回 404 |
| `GET /slow?ms=` | 延迟返回，用于验证超时（最大 10000ms） |
| 其它路径 | 404 JSON |

## 集合目录格式

集合就是普通文件夹，**文件即真相源**：

```text
<root>/
├── opencollection.yml          # info.name + opencollection 版本，缺它就不是集合
├── folder.yml                  # 根目录显示名（可选）
├── environments/
│   ├── dev.yml                 # vars: name / value / description / enabled
│   └── dev.secrets.yml         # secrets: { name: value }，加载时合入，不写回
├── docs/                       # 新建文档的默认位置
│   └── 快速开始.md             # --- uid/name/seq --- + 正文
├── 用户中心/
│   ├── folder.yml
│   └── 用户列表.yml
└── 工具/
    └── 回显.yml
```

一个请求文件的最小形态：

```yaml
info:
  name: 用户列表
  type: http
  seq: 1
summary: 分页查询用户
http:
  method: GET
  url: '{{host}}/api/users'
  params:
    - name: page
      value: "1"
      enabled: true
  headers:
    - name: Authorization
      value: Bearer {{token}}
      enabled: true
  body:
    type: none
auth:
  type: none
assert:
  - name: 状态码 200
    expr: response.status === 200
docs: |
  ## 查询参数
```

## 界面速览

- **合并顶栏**：左侧品牌区（图标 / 名称 / 版本，宽度对齐侧栏），
  中间集合切换、环境切换、搜索（`Ctrl/Cmd+K`），右侧主题、设置、更多（新建、打开集合、
  变量高亮、Mock、历史、托盘、快捷键、关于）。顶栏同时是窗口拖动区。
- **左侧集合树**：集合 → 分组 → 请求与文档；头部可切换排序。
- **页签区**：请求与文档共用页签；方法色标 / `MD` 前缀、未保存圆点、选中下划线；
  行内关闭、`+` 新建请求；右键可关闭当前 / 其他 / 左侧 / 右侧 / 全部，请求可复制新建；
  支持横向滚动、活动页签自动滚入视野与拖拽排序。
- **请求区 / 响应区**：中间分隔条可拖动，宽度比例会保持。
- **底部状态栏**：左侧操作结果/错误与 Mock 状态；右侧「请求历史 / 环境 / Mock（运行中带圆点）/
  全局设置」入口，以及当前集合的「N 个请求 · M 个环境」和「已保存 HH:mm」。

### 快捷键

| 快捷键 | 作用 |
|---|---|
| `Ctrl/Cmd + Shift + Enter` | 发送当前请求 |
| `Ctrl/Cmd + S` | 保存当前请求 / 文档 |
| `Ctrl/Cmd + K` | 打开命令面板（请求 / 文档 / 命令） |
| `Esc` | 关闭弹窗 |

> 快捷键弹窗里还列了 `Ctrl/Cmd + F` 查找响应，目前只有「查找」按钮入口，快捷键尚未绑定。

## 开发

```bash
go build ./... && go vet ./...
go test ./...                 # 40+ 个用例：行为 + ui.NewTester + 磁盘 round-trip
go test -race ./...
gofmt -l .
go tool mygo vet .            # 检查存进结构体的 build 值、goroutine 捕获
```

测试分三层：`send`/`resolve`/`loadCollection` 的行为测试、`ui.NewTester` 驱动的无头界面测试、
`t.TempDir()` 写盘后重载的 round-trip 测试。发送类测试使用 `httptest` 或随机端口，
不占用固定的 2027。

真窗口验证（托盘、无边框拖动、图标、GPU 观感）会占用图形资源，按需手动执行：

```bash
go tool mygo dev .
```

## 构建 Windows 版

在 Linux / macOS / WSL 交叉编译（纯 Go，无需 cgo）：

```bash
bash scripts/build-windows.sh                  # amd64 + zip
bash scripts/build-windows.sh --arch arm64     # Windows on ARM
bash scripts/build-windows.sh --no-installer   # 不调用 NSIS
```

产物：

- `build/windows-amd64/api-doc-mygo.exe`：PE32+ GUI，图标 / 清单 / 版本资源由 mygo 写入；
- `build/dist/api-doc-mygo-<version>-windows-amd64.zip`：exe + `resources` 里的资源文件（含 NOTICE）；
- 装了 NSIS（`makensis`）时额外生成 `*-setup-*.exe` 与 `install.ps1`。

在 Windows 上直接构建：

```powershell
powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1
```

两个脚本都会设置 `GOWORK=off`，并使用 `go.mod` 里 pin 的 mygo 版本；没装 NSIS 时会跳过
安装包并提示（Linux 可安装发行版的 `nsis` 包）。不要用 `GOOS=windows go build` 绕过
mygo，否则图标、清单和版本资源会缺失。

## 项目结构

按功能域分组，命名与拆分规则见 [`doc/代码结构规范.md`](doc/代码结构规范.md)。

```text
main.go                 入口：参数、窗口选项、菜单、Mock 与托盘

# 应用外壳
app.go                  app 状态、根视图、状态栏、分栏
app_tabs.go             页签栏与页签动作（打开/关闭/拖拽/批量）
app_topbar.go           合并顶栏：品牌、集合/环境/搜索胶囊、主题与缩放
app_files.go            保存、另存为、重命名、删除、新建分组
app_palette.go          命令面板与命令表
app_actions.go          发送、Mock 开关等动作

# 模型与集合
model.go                请求/文档/集合/结果/页签模型
collection.go           集合加载、保存与查询（落盘唯一入口）
collection_request.go   请求的创建/重命名/删除/移动
collection_folder.go    分组的创建/克隆/移动/删除
collection_trash.go     回收站

# 请求与发送
client.go               变量替换与解析
client_send.go          HTTP/流式发送、响应读取、认证注入
client_assert.go        断言求值
httpclient.go / grpc_client.go / stream_client.go
url.go / urlhighlight.go / urlsync.go
runner.go               批量运行
format.go / fieldmap.go / images.go / cookies.go

# 文档与导出
docs.go / doc_assets.go / docgen.go / respdoc*.go
mdeditor.go             富文本 / 源码 / 预览（internal/mermaid）
markdown_html.go / pdf.go / export*.go
importexport.go / import_extra.go / share.go

# 同步
sync_binding.go / sync_engine.go
sync_payload.go / sync_payload_apply.go / sync_payload_find.go
sync_conflict.go / sync_index.go / watch.go

# MCP
mcp_server.go / mcp_tools.go / mcp_tools_args.go

# 视图与弹窗
view_*.go               一个文件画一块（树/请求/响应/概览/同步/MCP/…）
dialogs_*.go            一个弹窗族一个文件（设置的外壳与六个分区分开）

# 无 UI 状态的内部模块（不得反向 import 根包）
internal/mermaid/       Mermaid 解析、布局、Code hook、Painter 绘制
internal/jsonview/      JSON 格式化、tokenize、明暗主题 span
internal/fields/        JSON → 字段表；Field 类型
internal/iconbutton/    紧凑 SVG 图标按钮 + 图标资源
internal/explorer/      共享集合格式、旧 enabled 默认值与未知字段保留
internal/scripts/       goja 脚本与 JS 断言
internal/xmlview/       XML 响应着色
internal/settings/      设置结构与校验
internal/syncing/       同步线协议、口令/PAT 密文
internal/syncindex/     uid↔path 索引（sqlite）
internal/jobs/          后台任务队列
internal/mcp/           MCP 服务端实现
internal/secretbox/     本地密文
internal/grpcx/         gRPC 传输

# 构建
scripts/build-linux.sh     Linux tar.gz/deb/rpm
scripts/build-windows.sh   Linux/macOS/WSL 交叉编译 Windows 版
scripts/build-windows.ps1  Windows 原生 PowerShell 构建
```

## 相关资源

- MyGo 仓库：<https://github.com/egoist/mygo>
- MyGo 示例：`../mygo/examples`（相对本仓库的兄弟目录）
  （推荐 `gallery`、`code-editor`、`documents`、`notes`、`text-buffer`）
- MyGo 文档：`../mygo/docs/`（`architecture.md`、`ui/*.md`）、中文 `../mygo/docs-zh/`
- 项目内技能：`.agents/skills/mygo-maintenance/SKILL.md`、`.agents/skills/mygo-native-modules/SKILL.md`
- 姊妹项目：[api-doc-go](https://github.com/leihenshang/api-doc-go)（服务端 + Web）、
  [api-doc-go-client](https://github.com/leihenshang/api-doc-go-client)（Wails 客户端）

## 已知限制

- 环境变量值的修改、集合排序、请求历史、主题与行为开关只在内存中；集合目录、活动根、环境名
  与界面缩放比例会记忆。
- 记忆的目录失效时会被跳过；所有目录都不可用才回落到内置示例。
- 顶栏是融合还是系统标题栏由启动参数 `-titlebar hidden|default` 决定，运行中不能切换。
- 只处理 `info.type` 为空的 HTTP 请求；其它类型直接跳过。
- 断言只支持 `response.status`、`response.json.<路径>` 比较与 `body/text contains` 三类表达式。
- 响应正文最多读取 1 MiB；超大响应会被截断。
- 富文本 ⇄ Markdown 往返不保留代码块语言（`richtext` 组件限制）。
- Mermaid 是轻量子集，不是完整实现：不支持 `subgraph`、双向箭头、HTML 标签与主题指令；
  超长边标签不自动换行，复杂图可能出现边交叉；不支持时回退为代码块。
- 集合树暂不支持拖拽移动、多选与行内重命名；重命名走弹窗。
- `.secrets.yml` 只读合入，不会写回；文档图片、同步、导入导出尚未实现。
