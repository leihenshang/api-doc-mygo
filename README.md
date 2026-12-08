# api-doc-mygo

用 [MyGo](https://github.com/egoist/mygo) 的原生 UI（纯 Go 绘制，**不用 webview**）实现的
**api-doc-go 桌面客户端**。它读取与正式客户端相同的集合目录，真实发请求、跑断言，
并提供文档、Mock、Runner、MCP、同步与导入导出等完整工作流。

> 定位：与正式客户端共用集合目录与数据格式的桌面实现，功能覆盖集合、请求、文档、环境、
> Mock、Runner、gRPC/流、MCP、同步、导入导出与只读分享；不包含 Web 端详情与原地自动升级，
> 差异集中在「已知限制」。

## 功能

- **集合树**：多根同时打开；方法与文档徽标、层级连接线、选中/悬停高亮；按 `seq` 排序
  （A→Z / Z→A）、过滤保留祖先、折叠态搜索可命中；拖拽移动、Ctrl 多选批量删除、
  行内 `⋯` 菜单（打开/重命名/删除）与右键菜单；删除进回收站可恢复。
- **请求编辑器**：参数、请求体、请求头、认证、响应字段、变量、脚本、断言、文档、请求设置
  十个分段；地址栏与参数表双向自动跟随；cURL 复制与代码生成；请求设置含超时、重定向、
  TLS、代理等。
- **变量与环境**：请求变量 > 环境变量 > 全局变量；支持 `{{name:默认}}`；敏感值 AES-256-GCM
  加密、界面打码；环境管理为左列表 + 右变量表。
- **真实发送**：`none/json/text/form/multipart` 请求体、Basic / Bearer / API Key、
  代理、mTLS、重定向与超时开关；证书校验默认跟随全局（全局忽略对 HTTPS/SSE/WSS 生效），
  请求可单独选择忽略。
- **响应区**：正文 / 响应头 / Cookie / 断言四分段；状态行 pill、三张同款表格；正文格式化、
  行号、查找、1–200 MiB 可调上限、二进制按 base64 展示并可保存原始字节。
- **断言**：`response.status`、`response.json.<路径>` 比较、`response.body/text contains`；
  单发逐条结果，Runner 里给通过数与失败摘要。
- **Markdown 文档**：集合内 `.md` 新建/编辑/保存（`uid/name/seq` frontmatter）；
  源码 / 预览 / 分屏共用一份源码；Mermaid 原生绘制；自动保存与哈希冲突；图片落 `assets/`
  去重；导出 Markdown / HTML 单文件 / PDF。
- **本地 Mock**：按集合启停，动态路由、请求级桩规则、字段表合成 JSON、SSE/WebSocket；
  底栏总览管开关，集合概览管路由与规则。
- **Runner 与 CLI**：批量顺序/失败即停/停止/重跑失败，JUnit 输出；`apidocctl`
  提供 `init / list / run / send`，退出码 0/1/2。
- **协议**：gRPC（proto 编译缓存、metadata、unary/服务端流、TLS/mTLS/gzip、trailer、grpcurl）、
  SSE、WebSocket。
- **MCP**：HTTP JSON-RPC 服务 40 个工具；按集合白名单与逐集合只读；风险授权
  （拒绝/一次/15 分钟/始终）；审计日志可筛选、导出、轮转；另有只读 stdio 独立服务。
- **响应示例**：一个请求可保存多个命名示例（含备注、可重命名/删除/设为默认），本地 `examples/` 存储并参与同步；Mock 未指定时优先返回默认示例，其次最新 2xx。
- **响应**：JSON 以浏览器式树形展示，对象/数组左侧三角可逐节点展开/收起；原文切换、查找与折叠预设保留。
- **布局**：左侧「集合 / 工具」活动栏；集合树可拖拽调宽（200–520 DIP，双击复位；宽度写入设置），
  工具栏含 JSON 格式化、URL/Base64、时间戳、UUID、SHA-256 等本地工具；请求/响应分栏独立记忆。
- **同步**：绑定项目后拉取/推送（游标续传、冲突副本、单项目绑定；换绑先解绑）；变量密文同步；
  SQLite 索引；同步是每个集合的事（底栏总览 + 集合概览的「同步设置」）。
- **导入导出**：Postman v2、OpenAPI、Insomnia、Bruno、OpenCollection 目录包；
  导出 Markdown / 可导航 HTML（左侧集合树、右侧内容区、单文件离线）/ PDF / OpenAPI，
  可按分组勾选请求与文档。
- **历史与恢复**：请求历史 JSONL（来源/方式/操作/汇总/实际 URL/参数表、对比上一条）；
  Cookie Jar；回收站；未开启自动保存时写草稿并可恢复。
- **只读分享**：解析 `/api/share/` 链接为内存树，只读详情、复制与真实发送，
  不落盘、不入同步、不写历史。
- **内置字体**：随包嵌入 HarmonyOS Sans SC 子集（约 7600 字，与 Wails 客户端同一份），
  界面不依赖系统字体、不再出现方块字；PDF 优先用它，生僻字回退系统 TrueType。
- **设置与桌面**：外观 / 网络 / 本地 / 关于四个分区（MCP 独立面板）；中英双语；
  80%–200% 缩放（默认 125%）；托盘、无边框标题栏、单实例、快捷键、命令面板。
- **集合记忆与开箱即用**：上次集合目录、活动根、环境与缩放写入配置目录，下次启动恢复；
  无参数启动时首次使用内置示例；Mock/MCP 默认关闭，需在 Mock 总览或设置里手动开启。
目录失效会跳过，全部不可用才回退示例。
- **竞品评估**：见 [`doc/api-doc-mygo设计文档/竞品调研-Bruno-Postman替代性评估.md`](doc/api-doc-mygo设计文档/竞品调研-Bruno-Postman替代性评估.md)。
- **工程**：`scripts/check.sh` 串起 gofmt/build/vet/test/race/static/e2e；
  Linux（tar.gz/deb/rpm/PKGBUILD）与 Windows（amd64/arm64 + NSIS）打包。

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
  `A --> B & C` 多目标；`<br/>` 换行；反向边从图的外侧绕行；
  `subgraph id["标题"]`（或裸标题）分组框，可嵌套；组内可写 `direction` 单独定向，
  每个组作为独立子图布局、组与组按盒子排列，边也可以指向组名（`R -.查找.-> SET`）。
- **sequenceDiagram**：`participant/actor`、`->>`、`-->>`、`->`、`-->`、`-x` 等消息、
  `Note over/left of/right of`、`alt/else`、`loop/opt/par/critical/break/rect` 框。

不支持时**不画半张图**：保留原始代码块，并在上方显示「Mermaid 渲染失败：原因」。目前明确不支持
双向箭头 `<-->`、HTML 标签；`classDef/style/click/direction` 这类纯样式指令会被忽略，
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
GOWORK=off mygo dev .              # 热重载开发窗口：自动走开发通道（独立配置目录、Mock 2028/MCP 3011、版本号 -dev）
GOWORK=off mygo build .            # 打包到 build/

# 没装 mygo 命令时，用 go tool 调 go.mod 里 pin 的同一版本
GOWORK=off go tool mygo dev .
GOWORK=off go tool mygo build .
```

`mygo dev` 会设置 `MYGO_ENV=development`，应用据此自动使用开发配置目录与
`v0.1.1-dev` 版本标识；正式包不受影响。

正式版与开发版共存（独立包名、配置目录、端口）：

```bash
bash scripts/build-linux.sh          # 正式版 deb
bash scripts/build-linux.sh --dev    # 开发版 deb，可同时安装
```

完整说明见 [`doc/api-doc-mygo设计文档/发布与开发版共存.md`](doc/api-doc-mygo设计文档/发布与开发版共存.md)。

### 命令行参数

| 参数 | 默认 | 说明 |
|---|---|---|
| `-collection` | 空 | 集合目录，多个用逗号分隔；留空使用内置示例集合 |
| `-env` | 空 | 启动时选中的环境名（集合里存在该环境才生效） |
| `-no-mock` | `false` | 强制不自动启动 Mock（即使设置里已开启） |
| `-no-watch` | `false` | 不监听集合目录的外部改动 |
| `-md-editor` | `false` | 打开 MD 编辑器独立实验窗口（不加载集合） |
| `-md-mode` | `split` | 实验窗口初始模式：`source` / `preview` / `split`（预览含 Mermaid 图表） |
| `-url-highlight` | `true` | 地址栏使用可编辑的 `{{var}}` 行内高亮组件 |
| `-theme` | 空 | `dark` / `light` / `system`，留空跟随系统 |
| `-tray` | `true` | 启动时添加系统托盘图标 |
| `-titlebar` | `hidden` | `hidden` 顶栏与应用工具栏融合；`default` 用系统标题栏 |
| `-lang` | 空 | 界面语言：`zh` / `en`，留空沿用设置 |
| `-panel` | 空 | `mcp` 启动 MCP 设置面板 |

### 内置 Mock

内置示例集合默认监听 `127.0.0.1:2027`，**新装默认不启动**；用底栏「Mock」总览或设置里的开关启动，
`-no-mock` 可强制不自动启动；
其他集合各自在概览「Mock 设置」里启停，并可编辑路由与请求级桩规则。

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
  中间集合切换、环境切换、搜索（`Ctrl/Cmd+K`），右侧主题、设置、更多（新建请求/文档、
  打开集合、Mock、同步、历史、托盘、快捷键、关于）。顶栏同时是窗口拖动区。
- **左侧集合树**：集合 → 分组 → 请求与文档；头部可切换排序；拖拽移动、Ctrl 多选、
  行内 `⋯` 菜单；删除进回收站。
- **页签区**：请求与文档共用页签；方法色标 / `MD` 前缀、未保存圆点、选中下划线；
  行内关闭、`+` 新建请求；右键可关闭当前 / 其他 / 左侧 / 右侧 / 全部，请求可复制新建；
  支持横向滚动、活动页签自动滚入视野与拖拽排序。
- **请求区 / 响应区**：中间分隔条可拖动，宽度比例会保持；请求区十个分段，
  响应区正文 / 响应头 / Cookie / 断言四分段。
- **底部状态栏**：左侧操作结果与 Mock 状态；右侧「请求历史 / 同步 / Mock / MCP /
  Cookie / 回收站」以及当前集合的「N 个请求 · M 个环境」和「已保存 HH:mm」。

### 快捷键

| 快捷键 | 作用 |
|---|---|
| `Ctrl/Cmd + Shift + Enter` | 发送当前请求 |
| `Ctrl/Cmd + S` | 保存当前请求 / 文档 |
| `Ctrl/Cmd + K` | 打开命令面板（请求 / 文档 / 命令） |
| `Ctrl/Cmd + F` | 在响应中查找 |
| `Esc` | 关闭弹窗 |

## 开发

```bash
go build ./... && go vet ./...
go test ./...                 # 行为 + ui.NewTester + 磁盘 round-trip + 截图基线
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

`build-windows.ps1` 固定保存为 **UTF-8 with BOM + CRLF**：Windows PowerShell 5.1 在无 BOM 时
会按系统 ANSI 代码页读中文，引号会被吞掉并报 `ParserError`；编辑器另存时不要去掉 BOM。

两个脚本都会设置 `GOWORK=off`，并使用 `go.mod` 里 pin 的 mygo 版本；没装 NSIS 时会跳过
安装包并提示（Linux 可安装发行版的 `nsis` 包）。不要用 `GOOS=windows go build` 绕过
mygo，否则图标、清单和版本资源会缺失。

## 项目结构

按功能域分组，命名与拆分规则见 [`doc/api-doc-mygo设计文档/代码结构规范.md`](doc/api-doc-mygo设计文档/代码结构规范.md)。

```text
main.go                    入口：只调用 internal/app.Main

internal/app/              app 状态、窗口、顶栏、页签、视图、弹窗、动作
  app*.go                 应用外壳与页面动作
  view_*.go               一个文件画一块
  dialogs_*.go            一个弹窗族一个文件
  runner.go / grpc_client.go  批量运行与 gRPC 编排
  sync_*.go / mcp_*.go    同步与 MCP
  testdata 仍指向上级 testdata

internal/model/            无 UI 领域值：Request/Result/环境/文档/集合
internal/store/            集合读写、文档、导入导出、环境/全局变量、示例
internal/send/             HTTP/SSE/WebSocket、断言、变量替换、Cookie、URL
internal/i18n/             中英词条与语言切换

internal/explorer/         集合格式、未知字段保留
internal/settings/         设置结构、路径、原子写
internal/mermaid/          Mermaid 解析与绘制
internal/jsonview/         JSON 格式化与着色
internal/xmlview/          XML 着色
internal/fields/           JSON → 字段表
internal/iconbutton/       紧凑图标按钮
internal/scripts/          goja 脚本与断言
internal/syncing/          同步线协议
internal/syncindex/        同步索引
internal/jobs/             后台任务
internal/secretbox/        本地密文
internal/grpcx/            gRPC 传输
internal/mcp/              MCP 服务端

cmd/apidocctl/             CLI
cmd/mcpserver/             只读 stdio MCP
testdata/golden/           截图基线
resources/                 发布图标
scripts/                   构建、检查脚本
doc/                       文档（导航见 doc/README.md）
  api-doc-mygo设计文档/      技术架构：目标、技术选型、架构与关键技术方案
  api-doc-mygo任务清单/      开发任务：功能模块、优先级、里程碑、bug 修复
  api-doc-mygo操作手册/      对 AI 的工作要求：能做/不能做、踩过的坑
  api-doc-mygo测试记录/      测试结果与用例（历史记录/、问题记录/）
  api-doc-mygo优化记录/      性能优化与上游 issue 记录
```

### 数据流

```text
main.go
  → internal/app.Main
  → app（唯一状态容器）
  → view_* / dialogs_* 绘制
  → internal/store 落盘、internal/send 发送
  → sync_* / mcp_* 协议与工具
```

`internal/app` 仍是单包，因为视图共享 `*app`；`internal/model`、`internal/store`、`internal/send`、`internal/i18n` 不反向 import app。

## 相关资源

- MyGo 仓库：<https://github.com/egoist/mygo>
- MyGo 示例：`../mygo/examples`（相对本仓库的兄弟目录）
  （推荐 `gallery`、`code-editor`、`documents`、`notes`、`text-buffer`）
- MyGo 文档：`../mygo/docs/`（`architecture.md`、`ui/*.md`）、中文 `../mygo/docs-zh/`
- 项目内技能：`.agents/skills/mygo-maintenance/SKILL.md`、`.agents/skills/mygo-native-modules/SKILL.md`
- 姊妹项目：[api-doc-go](https://github.com/leihenshang/api-doc-go)（服务端 + Web）、
  [api-doc-go-client](https://github.com/leihenshang/api-doc-go-client)（Wails 客户端）

## 已知限制

- **文档编辑器只有源码 / 预览 / 分屏**：mygo 的 `richtext` 不保存围栏代码块语言，
  「富文本 → Markdown」会把 ```` ```mermaid ```` 洗成 ```` ``` ````，因此富文本整体移除，
  也一并失去了「粘贴截图插入文档」；图片仍可通过资源文件与 Markdown 语法引用。
- **内存**：Markdown 渲染的开销与 block 数成正比（框架不做视口虚拟化，实测 mygo 1.0 下 200KB 文档
  约 166MB，约 850× 源码；切换文档可回收约 69%）；响应体已改为按需解析、切标签释放派生视图，
  取舍与待上游支持的部分见 [`doc/api-doc-mygo优化记录/内存占用分析与优化.md`](doc/api-doc-mygo优化记录/内存占用分析与优化.md)。
- **Mermaid 是轻量子集**：不支持双向箭头、HTML 标签与主题指令；`subgraph` 作为独立子图布局
  （组内方向生效、组框互不重叠），但跨组的边从节点直接连到对方节点或组框，会穿过框边；
  超长标签不自动换行，复杂图可能出现边交叉；不支持时回退为代码块并说明原因。
- **PDF 字体**：内置 HarmonyOS Sans SC 子集覆盖约 7600 个常用字，导出不再依赖系统字体；
  生僻字（如「龘」）回退系统 TrueType，系统也没有时明确报出缺字。`pdfFont` 仍可指定第三方 `.ttf`。
- **同步**：删除不自动推断为 tombstone；一次同步只跑活动源；PAT 用本机 0600 密钥封存
  （未接 OS keychain），换机后需重填；冲突写 `.conflicts/<源>/`。
- **MCP**：桌面端 HTTP 服务可写，`cmd/mcpserver` 独立 stdio 服务只读；
  风险授权、审计与逐集合只读在桌面端生效。
- **分享根**：只读、不落盘、不入同步，发送不写历史。
- **文档资源**：只处理 Markdown 图片语法与 `/doc-assets/<hash>`，单文件 10 MB；
  远程图片与 HTML `<img>` 不改写。
- **响应上限**：默认 10 MiB，可在设置里调到 1–200 MiB；超限截断并提示实际大小。
- **集合格式**：只处理 `info.type` 为空的 HTTP 请求；2.x 清单可读，但概览会提示版本警告。
- **不做多窗口与原地自动升级**：更新只做检查并打开发布页。
- 记忆的目录失效时会被跳过；所有目录都不可用才回落到内置示例。
