# api-doc-mygo

用 [MyGo](https://github.com/egoist/mygo) 的原生 UI（纯 Go 绘制，**不用 webview**）实现的
**api-doc-go 桌面客户端验证版**。它读取与正式客户端相同的集合目录，真实发请求、跑断言，
并顺带验证托盘、无边框标题栏、主题切换、Markdown 编辑等桌面能力。

> 定位：技术可行性验证，不是替代品。环境变量修改、历史记录等都只存在内存里，也没有同步、
> 导入导出、Web 详情等完整客户端功能。

## 功能

- **集合树**：多根同时打开、按名称/顺序排序、过滤请求、右键与 `⋯` 菜单、刷新、在文件管理器中打开。
- **请求编辑器**：参数、请求体、请求头、认证、响应字段、变量、脚本、断言、文档 九分段。
- **变量**：`{{var}}` 请求级变量优先、其次环境变量；地址栏做行内高亮，hover 显示值与来源。
- **真实发送**：`none/json/text/form` 请求体、Query 参数、Basic / Bearer / API Key（header 或 query）、
  请求级超时与 `insecureSsl`。
- **断言**：`response.status`、`response.json.<路径>` 比较、`response.body/text contains`，
  发送后即时判定。
- **响应查看**：状态/耗时/大小、JSON 缩进与主题感知着色、响应头、断言明细、原始正文切换。
- **Markdown 文档**：集合内 `.md`（`uid/name/seq` frontmatter）新建、编辑、保存；
  富文本 / 源码 / 预览三模式共用一个源码真相源。
- **桌面集成**：深浅色主题跟随或强制切换、系统托盘、SVG 图标栅格化为窗口/托盘图标、
  标题栏与应用工具栏融合、可拖动分栏。
- **开箱即用**：无参数启动会载入内置示例集合，并自动在 `127.0.0.1:2027` 起一个本地 Mock 服务。

## 快速开始

前置：Go **1.27.4**（见 `go.mod`），依赖 `github.com/egoist/mygo` **v0.11.1**，首次构建会自动下载。

运行方式二选一：一次性运行用 `go run .`；日常开发用 MyGo 工具（热重载、打包）。

```bash
# 直接运行（内置示例集合 + 本地 Mock）
go run .

# 打开磁盘集合，选中 dev 环境
go run . -collection /path/to/collection -env dev

# 多根集合
go run . -collection ./col-a,./col-b

# 单独体验 Markdown 编辑器实验窗口
go run . -md-editor -md-mode preview
```

热重载与打包（`go.mod` 已用 `tool` 指令 pin 了 mygo 的版本）：

```bash
# 已安装 mygo 命令时直接用工具
# 安装：go install github.com/egoist/mygo/cmd/mygo@v0.11.1
# 二进制默认在 $(go env GOPATH)/bin，确认它在 PATH 里
mygo dev .              # 热重载开发窗口，产物在 .mygo/dev/<os>-<arch>/
mygo build .            # 打包到 build/

# 没装 mygo 命令时，用 go tool 调 go.mod 里 pin 的同一版本
go tool mygo dev .
go tool mygo build .
```

### 命令行参数

| 参数 | 默认 | 说明 |
|---|---|---|
| `-collection` | 空 | 集合目录，多个用逗号分隔；留空使用内置示例集合 |
| `-env` | 空 | 启动时选中的环境名（集合里存在该环境才生效） |
| `-no-mock` | `false` | 不自动启动内置 Mock 服务 |
| `-md-editor` | `false` | 打开 MD 编辑器独立实验窗口（不加载集合） |
| `-md-mode` | `rich` | 实验窗口初始模式：`rich` / `source` / `preview` |
| `-url-highlight` | `true` | 地址栏使用可编辑的 `{{var}}` 行内高亮组件 |
| `-theme` | 空 | `dark` / `light` / `system`，留空跟随系统 |
| `-tray` | `true` | 启动时添加系统托盘图标 |
| `-titlebar` | `hidden` | `hidden` 顶栏与应用工具栏融合；`default` 用系统标题栏 |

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

- **顶部工具栏**：新建请求 / 新建文档 / 打开集合 / 变量高亮开关 / 主题切换 / 环境 / Mock / 历史 /
  托盘 / 快捷键。顶栏同时是窗口拖动区。
- **左侧集合树**：集合 → 分组 → 请求与文档；底部可切换排序。
- **页签区**：请求与文档共用页签，`●` 表示未保存。
- **请求区 / 响应区**：中间分隔条可拖动，宽度比例会保持。
- **底部状态栏**：操作结果、错误、Mock 状态、当前环境变量数量。

### 快捷键

| 快捷键 | 作用 |
|---|---|
| `Ctrl/Cmd + Shift + Enter` | 发送当前请求 |
| `Ctrl/Cmd + S` | 保存当前请求 / 文档 |
| `Esc` | 关闭弹窗 |

> 快捷键弹窗里还列了 `Ctrl/Cmd + F` 查找响应，目前只有「查找」按钮入口，快捷键尚未绑定。

## 开发

```bash
go build ./... && go vet ./...
go test ./...                 # 约 40 个用例：行为 + ui.NewTester + 磁盘 round-trip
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

## 项目结构

```text
main.go                 入口：参数、窗口选项、菜单、Mock 与托盘
app.go                  应用状态与主视图
model.go                请求/文档/集合/结果/页签模型
collection.go           集合 YAML 读取与写回
client.go               变量替换、HTTP 发送、认证、断言
docs.go                 Markdown 文档（frontmatter）读写
mock.go                 内置示例集合 + 本地 Mock
view_tree.go            集合树与菜单
view_request.go         九分段请求编辑器
view_response.go        响应查看
dialogs.go              各类弹窗
mdeditor.go             富文本 / 源码 / 预览编辑器
urlhighlight.go         地址栏 {{var}} 高亮
jsonview.go             JSON 缩进与着色
fields.go               请求体 JSON → 字段表
iconbutton.go           SVG 图标按钮
native_experiment.go    SVG→PNG 图标、托盘、窗口图标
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

- 环境变量修改、集合排序、请求历史都只在内存中，刷新或重启后丢失。
- 只处理 `info.type` 为空的 HTTP 请求；其它类型直接跳过。
- 断言只支持 `response.status`、`response.json.<路径>` 比较与 `body/text contains` 三类表达式。
- 响应正文最多读取 1 MiB；超大响应会被截断。
- 富文本 ⇄ Markdown 往返不保留代码块语言（`richtext` 组件限制）。
- `.secrets.yml` 只读合入，不会写回；文档图片、同步、导入导出尚未实现。
