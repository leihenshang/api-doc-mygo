# AGENTS.md

给 AI 编码助手的项目约定。改代码前读本页就能上手；细节在 `doc/` 下，用到再翻。

## 开工前必读

| 要做什么               | 先读                                                                        |
| ---------------------- | --------------------------------------------------------------------------- |
| 画或改任何界面         | [`ui设计/`](doc/api-doc-mygo设计文档/ui设计/README.md)，强制                |
| 用 MyGo 的 API         | [`操作手册/README.md`](doc/api-doc-mygo操作手册/README.md) 的「上游资料」   |
| 动代码前弄清规矩       | [`硬规则.md`](doc/api-doc-mygo操作手册/硬规则.md) 全文                      |
| 拿到一句话需求、不知道影响面 | [`需求到交付流程.md`](doc/api-doc-mygo操作手册/需求到交付流程.md)           |
| 跑门禁、看失败         | [`操作手册/README.md`](doc/api-doc-mygo操作手册/README.md) 的「门禁与检查」 |
| 日常怎么干活、踩过的坑 | [`操作手册/`](doc/api-doc-mygo操作手册/README.md)                           |
| 文档该放哪             | [`doc/README.md`](doc/README.md)                                            |

## 项目是什么

api-doc-go 桌面客户端的 MyGo 原生界面版。界面全部用 `github.com/egoist/mygo`
的 `ui` 包画（纯 Go、GPU 绘制、没有浏览器内核），读的是与桌面客户端同一套集合目录，
并真实发送 HTTP 请求。

目的不是做完整客户端，而是验证这套界面能不能用 mygo 撑起来：集合树、请求编辑器、
变量替换、发送与断言、JSON 响应、文档编辑、托盘、无边框标题栏。

- 独立 module，集合类型来自 `api-doc-go-share`，磁盘格式由 `internal/explorer` 统一负责。
- 没有打开任何集合时启动是正常路径，`demoCollection()` 加内置 Mock 让窗口有内容可画。
- 同步、MCP、导出的边界见「文件地图」与硬规则。

## 代码怎么写

简短、直接、够用就好。

- 不写防御式代码。内部调用链上的参数不必逐个判空，错误不必层层包装再返回一遍。
  只在该出错的地方出错：用户输入边界、磁盘与网络这类外部边界、确实可能为 nil 的指针。
- 不加冗余注释。函数名和变量名能说清的，不再复述一遍。
- 注释只说两件事：这段代码为什么存在，为什么这样做。不要逐行解释代码在做什么。
  一两句写完，写不完说明代码本身该拆了。
- 充分解耦、容易扩展。一个新功能应该加在新文件或新函数里，而不是往已有的长函数里继续堆
  `if`。改动前先想清楚这块该由谁负责，放错地方就会越改越乱。
- 拆分与依赖方向的具体阈值见 [`代码结构规范.md`](doc/api-doc-mygo设计文档/代码结构规范.md)。

## 文档怎么写

像跟一个不懂技术的普通人说话。

- 一句话能说清就别写一段。宁可少写，也不要为了显得完整而凑字数。
- 不用行话、黑话、不常见的缩写。不写「重构了 service 层」，写「把发请求那部分代码重新整理了一遍」。
  `Proto`、乐观锁、幂等、CRDT、RPO 这类词不要直接甩出来，必须先用普通话把意思讲清楚；
  确有必要提代码字段名或接口名时，用反引号标出并在第一次出现时解释中文含义
  （例：「上次看到的版本号（`base_rev`）」）。每个编辑本项目的 agent 都必须遵守这一条。
- 写方案或设计文档要能照着做：写清触发条件、具体参数和数值、步骤、边界、风险和可验证的验收标准，
  不要只写一句原则；没定下来的事明确标「待定」，不写成既成事实。
- 不用复杂样式。少用加粗、表格套表格、多层列表、箭头和一堆符号把版式堆满。
  文字本身清楚，比排版花哨重要。
- 文档只有最终形态，不留修改痕迹。不要写「相比上一版」「这次改成」「原来是 A 现在是 B」
  「与某个做法一致或不同于它」这类对比句。直接写最终要做成什么样，读者不需要知道改过几次。
- 同一个概念，全文档用同一个词，不要一会儿叫这个一会儿叫那个。
- 新文档按用途放进对应目录，不要堆在 `doc/` 根下。放哪见 [`doc/README.md`](doc/README.md)。

## 常用命令

```bash
bash scripts/check.sh --compile # 白名单路径的完成检查：只编译，不跑测试
bash scripts/check.sh          # 默认完成判定：全量门禁，按改动内容自动决定跑哪些检查
FORCE=1 bash scripts/check.sh  # 忽略缓存全量重跑（发布前 / CI / 刚 clone）
bash scripts/focus.sh 关键字    # 内循环只跑匹配用例（几秒，不是完成判定）
bash scripts/static.sh         # 只跑静态检查（格式、结构、文档一致性）
bash scripts/crossbuild.sh     # 三平台编译与 vet
go tool mygo vet .             # 检查存进结构体的 build 值、goroutine 捕获
go tool mygo dev .             # 热重载开发窗口
go tool mygo build .           # 打包到 build/
bash scripts/build-windows.sh  # Windows 产物（手写 go build 会丢图标与版本资源）
bash scripts/build-macos.sh    # macOS .app（默认 Intel，可 --arch arm64|universal）
```

门禁按改动碰到的路径分级，不用问人，也不看改动大小。默认跑全量（本机约 46 秒），
只有落在下面白名单里的改动才降档：

| 改动只落在 | 跑什么 |
|---|---|
| 文档、注释、不改行为的常量 | 不用跑门禁，通读确认前后规则一致即可 |
| `internal/fields`（唯一一个不碰磁盘、网络、界面，也不带并发的包） | `bash scripts/check.sh --compile` |
| 其它任何 `.go` 源码 | `bash scripts/check.sh` |
| 发布前、升级 mygo、动外部约定（集合目录格式、同步协议、MCP 工具名与参数、导出格式）、改平台相关代码与打包脚本 | `FORCE=1 CROSS=1 bash scripts/check.sh` |

下面这些包看着像纯计算，但不在白名单里，改了要跑全量：

- `internal/mermaid`、`internal/jsonview`、`internal/xmlview`、`internal/iconbutton`：import `mygo/ui`，会画到屏幕上，牵动截图基线。
- `internal/jobs`：带并发，要跑竞态检测。
- `internal/loadtest`、`internal/store`、`internal/send`、`internal/scripts`：碰磁盘、网络或执行用户脚本。

拿不准就往上取一档。`bash scripts/focus.sh 关键字` 只用于内循环，永远不算完成判定。

只改设计文档 / 规范 / README 不用跑门禁：static 组按全仓库哈希被触发，但只检查 Go 源码、
文案表和任务清单数字，读不到这些文档；改这类文档靠通读确认前后一致。失败怎么读、各自耗时，
全在 [`操作手册/README.md`](doc/api-doc-mygo操作手册/README.md) 的「门禁与检查」。

## 硬规则

违反了会 panic、丢数据或返工。这里只列最容易踩的几条，全文在
[`硬规则.md`](doc/api-doc-mygo操作手册/硬规则.md)（按界面、数据、发送、历史、MCP 分节）。
动到哪块就先看对应那节。

1. 文档页签的 `tab.Req` 是 nil，所有 HTTP 入口走 `activeRequestTab()`。
2. 绘制函数每帧重建，`ui.Element` 与各种 `Parts` 不能跨帧存；跨帧身份用 `c.Key(...)` 或 `.Bind()`。
3. 状态只在主线程改；发送在 goroutine，结果经 `a.win.Update(...)` 回来，`a.win` 为 nil 时内联执行。
4. 落盘格式只有一个真源，改字段必须同时改读与写，并补往返测试。
5. 集合格式只走 `internal/explorer`，界面代码不直接拼 YAML。
6. 交互元素必须有 `Label(...)`，它既是无障碍名称也是测试的查找键。
7. `T()` 文案要同步英文表；`internal/store`、`internal/send`、`internal/model` 也会产生用户可见文案。
8. MCP 与导出不得暴露真实目录路径，统一用 `internal/redact`。
9. 没有打开的集合是正常路径，不要改成报错退出。
10. 不要改 `.agents/skills/` 与 `.claude/skills/`，那是 `mygo install-skills` 从上游模板拷来的；本仓库自己的 skill 在 `skills/`。

## 文件地图

按域分组；命名、拆分阈值与依赖方向见 [`代码结构规范.md`](doc/api-doc-mygo设计文档/代码结构规范.md)。
加文件前先在这里找到它的域，找不到就是新域，先登记再写。

| 域         | 文件（相对 `internal/app/`，另有注明除外）                                                                                                                                                                                                                                         | 职责                                                                                          |
| ---------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| 入口       | 根 `main.go`                                                                                                                                                                                                                                                                       | 只调用 `internal/app.Main`                                                                    |
| 应用外壳   | `app.go`、`app_tabs.go`、`app_topbar.go`、`app_files.go`、`app_palette.go`、`app_actions.go`                                                                                                                                                                                       | 参数与窗口、`app` 状态、根视图、页签栏、顶栏、命令面板、保存与发送动作                        |
| 模型与集合 | `internal/model/*.go`、`model_aliases.go`、`internal/store/collection*.go`、`internal/store/docs.go`、`internal/store/import*.go`、`lifecycle.go`、`drafts.go`、`history.go`、`undo.go`、`find.go`、`find_view.go`、`find_ui.go`                                                   | 请求/文档/集合模型；集合 YAML 读写、请求与分组增删改、回收站、响应查找                        |
| 请求与发送 | `internal/send/client*.go`、`internal/send/httpclient.go`、`internal/send/stream_client.go`、`internal/send/cookies.go`、`internal/send/url.go`、`grpc_client.go`、`urlsync.go`、`urlhighlight.go`、`jsonhighlight.go`、`runner.go`、`format.go`、`images.go`、`fieldmap.go`       | 变量替换、HTTP/gRPC/SSE 发送、认证与断言、URL、批量运行、格式化、请求体与响应示例的 JSON 着色 |
| 文档与导出 | `internal/store/docs.go`、`internal/store/examples.go`、`internal/store/import*.go`、`doc_assets.go`、`doc_links.go`、`docgen.go`、`respdoc.go`、`respdoc_view.go`、`mdeditor.go`、`markdown_html.go`、`pdf.go`、`export.go`、`export_scope.go`、`share.go`                                        | 文档、接口文档、响应字段、编辑器、HTML/PDF、导入导出                                          |
| 同步       | `sync_binding.go`、`sync_engine.go`、`sync_payload*.go`、`sync_conflict.go`、`sync_index.go`、`watch.go`、`view_sync.go`                                                                                                                                                           | 单项目绑定、拉取/推送、冲突、索引、外部监听、同步面板                                         |
| MCP        | `mcp_server.go`、`mcp_tools*.go`、`mcp_docs*.go`、`view_mcp.go`                                                                                                                                                                                                                | 服务开关、鉴权、工具注册、MCP 面板                                                            |
| 视图       | `view_tree*.go`、`view_request*.go`、`view_response.go`、`view_overview.go`、`view_mock.go`、`view_runner.go`、`view_transfer.go`、`view_trash.go`、`view_welcome.go`、`view_codegen.go`、`view_cookies.go`、`view_fieldmap.go`、`view_grpc.go`、`view_stream.go`、`view_share.go` | 每个文件只画一块                                                                              |
| 弹窗       | `dialogs.go`、`dialogs_settings.go`、`dialogs_settings_panes.go`、`dialogs_env.go`、`dialogs_history.go`、`dialogs_palette.go`、`dialogs_collection.go`                                                                                                                            | 一个弹窗族一个文件                                                                            |
| 平台与外观 | `icons.go`、`native_experiment.go`、`ui_metrics.go`、`ui_controls.go`、`ui_stepper.go`、`ui_states.go`；`internal/i18n/*`                                                                                                                                                          | 图标、托盘、控件常量、共享状态、中英文案                                                      |
| 设置与记忆 | `settings.go`、`session.go`、`root_state.go`                                                                                                                                                                                                                                       | 设置读写、上次集合/根/环境/缩放                                                               |
| 示例与工具 | `mock.go`、`examples.go`、`codegen.go`、`update.go`                                                                                                                                                                                                                                | 内置示例、Mock、代码生成、更新检查                                                            |

数据流：根 `main` → `internal/app.Main` → `app` → `view_*`；`internal/store` 负责磁盘 ↔ 模型，
`internal/send` 负责网络；`internal/model`、`internal/store`、`internal/send`、`internal/i18n`
不依赖 app；`internal/*` 不能反向 import 根包。

## 集合目录格式

集合就是普通文件夹，文件即真相源。完整格式与变量优先级见
[`使用手册/集合目录格式.md`](doc/api-doc-mygo使用手册/集合目录格式.md)。

`loadCollection` 只接受 `info.type` 为空或 `http` 的请求文件；`.md` 是文档，其余 `.yml` 才按请求尝试。
集合格式是外部契约，改动要同步使用手册与桌面客户端。

## 测试约定

- 三层：行为（`send`/`resolve`/`loadCollection`）、界面（`ui.NewTester` + `Click`/`Type`）、
  磁盘往返（`t.TempDir()` 写盘 → 重载断言）。
- 界面断言前先 `tt.Frame()`；`tt.Find`/`tt.Click` 用 `Label` 文案，改文案会连带改测试。
- 发送测试用 `httptest` 或 `newMockServer("127.0.0.1:0")`，不要绑固定端口。
- 主题/颜色改动要同时覆盖明暗两套。
- 会话记忆相关用例用 `t.Setenv("XDG_CONFIG_HOME", t.TempDir())`，不读写真实用户配置目录。
- 真窗口（托盘、拖动、图标、GPU 观感）只在用户明确要求时验证，并说清验到哪一步。

## 与其它仓库的关系

| 仓库                | 关系                                                                     |
| ------------------- | ------------------------------------------------------------------------ |
| `api-doc-go`        | 服务端 + Web 前端，集合格式的最终定义方                                  |
| `api-doc-go-client` | Wails 桌面客户端，本项目的对照基线                                       |
| `api-doc-go-viva`   | Viva 原生 GPU 绘制验证版，树键/滚动/弹窗规范可互相参考                   |
| `api-doc-go-share`  | 共享集合文件类型，通过 `internal/explorer` 使用                          |
| `goja`              | 请求脚本与 JS 断言运行时，见 `internal/scripts`                          |
| `mygo`              | 上游框架，版本见 `go.mod`；本地源码在 `../mygo`（若存在），否则查 GitHub |

上游 mygo 的仓库内容只读参考，不要复制进本仓库。

## 提交前检查

1. 已按「门禁分级」跑完对应那一档：默认 `bash scripts/check.sh` 全绿，发布级 `FORCE=1 CROSS=1` 全绿；
2. 新增交互有 `Label`；改动需要跑全量门禁时，补一条能覆盖这次改动的用例；
3. 没有提交 `.mygo/`、`build/`、二进制、临时集合或截图；
4. 新增文件符合代码结构规范：有域前缀、单文件 ≤ 900 行、领域层不 import `internal/app`；
5. 新增注释都是「为什么」，没有逐行复述代码在做什么；
6. 改过的文档通读一遍：没有行话、没有对比句、同一个概念只用一个词。

## 协作纪律：阶段汇报与任务清单

适用于需要工具或多步完成的任务；简单问答不强行汇报。

### 阶段汇报

- 开工先用一两句话说明计划、步骤和预期。
- 每完成一个可验证阶段，或调用5到8轮工具，向用户做 2–4 行阶段总结：已完成什么、关键发现、风险或计划变化、下一步。
- 卡住、耗时超预期、方向改变或需要用户决定时，立即汇报，不等用户追问。
- 不得把关键进展只留到最终回复。

### 任务清单

- 需要 3 步以上或多次工具调用时，开始用 todo_write 建清单；每项必须可验证。
- 同一时刻只保留一个 in_progress；每完成一项，立即调用 todo_write 标 completed，再开始下一项。
- 计划变化时立即重写清单，替换或删除失效项，不保留过时的 in_progress。
- 只要本轮建过清单，给最终答复前必须最后调用一次 todo_write 收尾：
  完成项标 completed，放弃项删除；只有确实在等用户输入时才允许留 pending 并写明等待什么。
- todo 是进度账本，不是开场装饰；不能只在开头列一次。
