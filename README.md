# api-doc-mygo

用 [MyGo](https://github.com/egoist/mygo) 的原生 UI（纯 Go 绘制，**不用 webview**）实现的
**api-doc-go 桌面客户端**。读取与正式客户端相同的集合目录，真实发请求、跑断言，
并提供文档、Mock、Runner、MCP、同步与导入导出等完整工作流。

> 一句话：**没有浏览器内核的 Postman 替代品** —— 启动快、内存小、集合就是磁盘上的 YAML。

## 平台支持

| 平台 | 状态 |
|---|---|
| Linux | ✅ 实测可用（deb / rpm / tar.gz 打包，见[使用手册](doc/api-doc-mygo使用手册/运行与构建.md)） |
| Windows | ✅ 实测可用（amd64 / arm64 + NSIS 安装包，可交叉编译） |
| macOS | ⚠️ 可交叉构建 `.app`（`scripts/build-macos.sh`，支持 Intel / Apple Silicon / universal），无 macOS 开发环境，**未实机验证** |

> 当前项目是**桌面版本**，以上为真实实测结论；macOS 的 `.app` 仅在 Linux 上完成编译与
> 打包验证，签名、公证与实机运行需在 macOS 环境验证后才可提升状态。

## 亮点

- **纯原生绘制**：Go + MyGo，无 Electron / 无 WebView，单个二进制，冷启动快。
- **文件即真相源**：集合就是普通文件夹，YAML 可读可 diff 可 git 托管，格式与正式客户端互通。
- **完整工作流**：请求 → 断言 → Runner → CLI，另有 MCP 41 个工具与双向同步。
- **离线可用**：文档、Mock、历史、Cookie 全在本地；内置字体，不依赖系统。

## 功能

| 模块 | 一句话 |
|---|---|
| 集合树 | 多根同时打开，拖拽移动、Ctrl 多选、回收站可恢复 |
| 请求编辑 | 十个分段（参数/体/头/认证/响应字段/变量/脚本/断言/文档/设置） |
| 变量与环境 | 四级优先级（请求 > 分组 > 集合 > 环境），敏感值 AES-256-GCM 加密打码 |
| 真实发送 | HTTP/SSE/WebSocket/gRPC，支持代理、mTLS、重定向与超时 |
| 压力测试 | 单接口并发压测：成功率、每秒完成数与延迟分位，本地测试历史，JSON/TXT 导出 |
| 响应区 | 正文/头/Cookie/断言四分段，JSON 树形展开，1–200 MiB 可调 |
| 断言 | `response.status`、`response.json.<路径>`、`body contains` |
| Markdown 文档 | 源码/预览/分屏，Mermaid 原生绘制，导出 MD/HTML/PDF |
| 本地 Mock | 按集合启停，动态路由、桩规则、SSE/WebSocket |
| Runner 与 CLI | 批量执行、JUnit 输出；`apidocctl` 提供 `init/list/run/send` |
| MCP | 41 个工具，白名单、只读、风险授权、审计日志 |
| 响应示例 | 一个请求存多个命名示例，Mock 优先返回默认示例 |
| 同步 | 拉取/推送、游标续传、冲突副本，PAT 本机密文封存 |
| 导入导出 | Postman / OpenAPI / Insomnia / Bruno / OpenCollection |
| 历史与恢复 | 请求历史、Cookie Jar、回收站、草稿恢复 |
| 只读分享 | 解析分享链接为内存树，不落盘、不入同步 |
| 设置与桌面 | 中英双语、80%–200% 缩放、托盘、无边框、命令面板 |

## Mermaid

支持 flowchart 与 sequenceDiagram 的**刻意收敛子集**（分组、边标签、alt/loop 框等），
不支持的语法保留代码块并说明原因，绝不画半张图。
完整语法范围见 [Mermaid 支持范围](doc/api-doc-mygo使用手册/Mermaid支持范围.md)。

## 快速开始

前置：Go **1.27.4**，依赖 `github.com/egoist/mygo` **v1.0.0-beta.20**（首次构建自动下载）。

```bash
go run .                              # 内置示例集合 + 本地 Mock
go run . -collection /path -env dev   # 打开磁盘集合
go tool mygo dev .                    # 热重载开发窗口
go tool mygo build .                  # 打包到 build/
```

命令行参数、打包、Windows 交叉编译、Mock 路由、集合格式与快捷键的完整说明见
[**使用手册**](doc/api-doc-mygo使用手册/README.md)。

## 文档

| 我想… | 看 |
|---|---|
| 知道怎么用（参数、Mock、集合格式、快捷键） | [使用手册](doc/api-doc-mygo使用手册/README.md) |
| 理解技术选型与架构决策 | [设计文档](doc/api-doc-mygo设计文档/) |
| 查任务进度 | [任务清单](doc/api-doc-mygo任务清单/) |
| 查性能与上游 issue | [优化记录](doc/api-doc-mygo优化记录/) |
| 全部文档的索引 | [doc/README.md](doc/README.md) |

## 开发

```bash
bash scripts/check.sh          # 门禁：static + build/vet/test/race/mygo vet（按改动分组，未变即跳过）
go test ./...                  # 行为 + ui.NewTester + 磁盘 round-trip + 截图基线
go tool mygo vet .             # 检查存进结构体的 build 值、goroutine 捕获
```

`check.sh` 按改动内容分组跑（改文档只跑静态检查，改代码才跑 test/race），
规则、耗时与失败读法见 [操作手册「门禁与检查」](doc/api-doc-mygo操作手册/README.md#门禁与检查)。

测试分三层：`send`/`resolve`/`loadCollection` 的行为测试、`ui.NewTester` 驱动的无头界面测试、
`t.TempDir()` 写盘后重载的 round-trip 测试。发送类测试用 `httptest` 或随机端口，不占 2027。

真窗口验证（托盘、无边框拖动、图标、GPU 观感）会占用图形资源，按需手动执行 `go tool mygo dev .`。

命名与拆分规则见 [代码结构规范](doc/api-doc-mygo设计文档/代码结构规范.md)。

## 已知限制

- **文档编辑器只有源码 / 预览 / 分屏**：mygo 的 `richtext` 不保存围栏代码块语言，
  往返会把 ```` ```mermaid ```` 洗成 ```` ``` ````，因此富文本整体移除，也失去「粘贴截图插文档」。
- **内存**：Markdown 渲染开销与 block 数成正比（框架不做视口虚拟化，实测 mygo 1.0 下
  200KB 文档约 166MB，切换文档可回收约 69%）。详见[内存占用分析与优化](doc/api-doc-mygo优化记录/内存占用分析与优化.md)。
- **Mermaid 是轻量子集**：不支持双向箭头、HTML 标签；跨组边会穿过组框；超长标签不换行。
- **PDF 字体**：内置 HarmonyOS Sans SC 子集约 7600 字，生僻字回退系统 TrueType。
- **同步**：删除不自动推断为 tombstone；一次只跑活动源；PAT 未接 OS keychain，换机需重填。
- **响应上限**：默认 10 MiB，可在设置里调到 1–200 MiB，超限截断并提示。
- **不做多窗口与原地自动升级**：更新只做检查并打开发布页。

## 相关资源

- MyGo 仓库：<https://github.com/egoist/mygo>
- MyGo 示例与文档：若本地存在兄弟目录 `../mygo`，直接看 `../mygo/examples` 与
  `../mygo/docs`（推荐示例 `gallery`、`code-editor`、`documents`、`notes`）；
  不存在则到 GitHub 仓库页的 `examples/` 与 `docs/` 目录查看
- 项目内技能：`.agents/skills/mygo-skills/SKILL.md`（`.claude/skills/` 有同一份）；它让 agent
  用 `go tool mygo skills` 读取当前固定版本的 MyGo 指导，而不是拷贝那份指导本身
- 姊妹项目：[api-doc-go](https://github.com/leihenshang/api-doc-go)、
  [api-doc-go-client](https://github.com/leihenshang/api-doc-go-client)
