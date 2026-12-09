# api-doc-mygo 操作手册

> 适用对象：在本仓库工作的 AI 编码助手。
> 这不是用户功能说明，也不是设计文档。这里只回答三件事：**怎么做、不能怎么做、为什么**。
>
> 开工前先读本页；被用户纠正、返工、踩坑后，把结论写进当天的 `YYYYMMDD.md`，并在这里补稳定规则。

## 0. 先看哪里

| 想确认 | 先读 |
|---|---|
| 项目边界、功能、常用命令 | 根 `README.md` |
| AI 编码约定、硬规则、文件地图 | 根 `AGENTS.md` |
| 代码该放哪、依赖方向、文件上限 | `doc/api-doc-mygo设计文档/代码结构规范.md` |
| 任务做到哪、验收标准 | `doc/api-doc-mygo任务清单/` |
| UI 视觉与几何契约 | `doc/api-doc-mygo任务清单/mygo版本ui优化/` |
| 门禁跑什么、戳怎么算、失败怎么读 | `门禁与检查.md` |
| 最近踩过的坑 | 本目录最新的 `YYYYMMDD.md` |

**事实优先级**：源码 > 测试 > 规格文档 > 注释 > 记忆。文档与代码冲突时，先查源码，再决定改哪边；不要把文档当成事实。

## 1. 开工检查（5 分钟）

1. `git status --short`：确认工作区是否干净，是否有上一轮未提交的改动。
2. `git log -5 --oneline`：确认当前基线和最近改动。
3. 读 `AGENTS.md` 的「硬规则」；涉及 UI 时再读 `.agents/skills/mygo-maintenance/SKILL.md`。
4. 涉及布局/视觉时，先打开对应模块的 HTML 原型和实现规格，不要凭截图猜字段。
5. 需求有歧义时，先核对现有实现和测试，再问；不要靠猜实现一个新交互。

## 2. 命令与门禁

本目录是独立 module；若父目录 `go.work` 未 `use` 本模块，命令前加 `GOWORK=off`。

```bash
# 快速编译/测试
go build ./...
go test ./...

# 提交前必须跑（未改动的组会按内容戳跳过；细节见 门禁与检查.md）
bash scripts/check.sh
FORCE=1 bash scripts/check.sh   # 忽略戳，强制全跑

# 只跑静态门禁（gofmt、import 方向、文件大小、i18n、文档一致性）
bash scripts/static.sh

# 只跑 UI/截图相关
go test -run 'TestView|TestGoldenScreens' -count=1 ./internal/app

# 重建截图基线（先人工看 PNG，再提交）
UPDATE_GOLDEN=1 go test -run TestGoldenScreens ./internal/app

# 改了共享状态/并发时（分片并行，截图基线在 -short 下跳过）
bash scripts/race.sh
RACE_SHARDS=1 bash scripts/race.sh   # 不分片，单次 go test -race -short ./...

# 本地快跑：跳过 race，热缓存约 38s → 24s
SKIP_RACE=1 bash scripts/check.sh
```

`check.sh` 分两组，各自用内容哈希戳（`.mygo/gate/`）记忆上一次全绿的状态：

| 组 | 内容 | 什么时候重跑 | 实测 |
|---|---|---|---|
| static | gofmt、遗留标记、结构、i18n、文档一致性 | 任一文件变了 | 仅改文档 ≈4s |
| go | build、vet、test（含 E2E 与截图基线）、race、mygo vet | Go 源码/go.mod/testdata/scripts 变了 | 改代码 ≈46s（test 与 race 并行） |

没改动时整条门禁 ≈0.3s。改代码时 `FORCE=1` 可无视戳强制全跑。

截图基线**不需要** `-count=1`：Go 的测试缓存会哈希测试读到的文件，改一张 `testdata/golden/*.png` 就会让缓存失效并重跑（实测：改 PNG 后立刻 FAIL）。所以 `golden` 已并回 `test`，不再单列。

## 3. 代码落点

```text
main.go                 只调用 internal/app.Main
internal/app            UI 单包：app/tab、view_*、dialogs_*、动作
internal/model          无 UI 的领域值
internal/store          集合/文档/环境/示例/导入导出的磁盘读写
internal/send           HTTP/SSE/WebSocket、变量替换、断言
internal/grpcx          gRPC 传输与 proto 编译
internal/i18n           中英词条
internal/explorer       集合磁盘格式与未知字段保留
internal/settings       设置字段、路径、原子写
```

硬约束：

- 根目录只能有 `main.go` 和根级测试。
- `internal/app` 保持单包，不把单个视图拆成独立包。
- `internal/model/store/send/i18n` 不 import `internal/app`。
- 单文件 ≤ 900 行；超过先按职责拆文件，不要先拆包。
- 新文件用域前缀：`app_`、`view_`、`dialogs_`、`sync_`、`mcp_`，禁止 `utils/common/helpers/misc`。

新增功能的落点顺序：

1. 领域值 → `internal/model`
2. 磁盘读写 → `internal/store`
3. 视图 → `internal/app/view_xxx.go`
4. 动作 → `app_actions.go` 或对应域
5. 弹窗 → `dialogs_xxx.go` + `a.xxxOpen`
6. 测试 → 同包；结构测试放根级
7. 同步更新 `README.md`、`AGENTS.md`、`doc/README.md` 中受影响的索引

## 4. UI 改动流程

### 4.1 先定事实，再改代码

- 截图里的控件，必须回到源码确认 Label、绑定字段、取值范围。
- 没有标签的控件，查 `view_*` / `dialogs_*`，不要按位置猜含义。
- 涉及布局时，先看现有几何测试和 golden 基线，确认哪些是契约、哪些只是实现细节。

### 4.2 原生 UI 不是 Web

- 单位是 DIP，不是 px；颜色、边框、圆角优先用 `c.Theme()` 的 token。
- 不把 HTML/CSS 直接翻译成 Go DSL；HTML 只作视觉参考。
- 跨帧只存 `app`/`tab` 字段、`ui.Handle`、`Context.Services()`；`ui.Element`、`TreeItemParts` 等只在当前构建帧有效。
- 需要跨帧身份用 `c.Key(...)`（同一父级内唯一）或 `.Bind(&handle)`。
- 交互元素必须有 `Label(...)`：它既是无障碍名称，也是 `ui.Tester` 的查找键。

### 4.3 菜单与浮层

- 树行、工具栏里的菜单按钮，**不要因为 hover 状态变化而销毁宿主节点**。宿主节点消失，菜单会跟着消失。
- 可滚动区域里的树行菜单优先用系统菜单（`b.Menu(...)`），或用常驻节点 + 透明/忽略输入来控制显隐；不要每帧条件渲染 `if row.Hovered() { rowMoreButton(...) }`。
- 弹出菜单里的动作必须能通过 `ui.Tester` 的 `ChooseMenuItem` 触发，新增菜单项要补测试。
- 新增协议/类型入口时，检查所有入口是否一致：标签栏 `+` 菜单、集合右键、分组右键、命令面板、概览页；漏一个就会出现「这里能建、那里不能建」。

### 4.4 测试三层

| 层 | 作用 | 典型 |
|---|---|---|
| 语义 | 控件、文案、字段存在与显隐 | `TestView...`、`Test...Spec` |
| 几何 | 相对位置、尺寸、对齐、行高 | `view_*_geometry_test.go` |
| 像素 | 截图基线，防漂移 | `testdata/golden/*.png` |

规则：

- 几何断言用**相对关系**（A 在 B 上方、同一行中心对齐），不要写死绝对 px。
- 像素基线只能防漂移，不能证明当前正确。顺序必须是：语义 → 几何 → 人工看 PNG → 再生成基线。
- 改布局后先跑 `TestGoldenScreens` 看差异比例；只更新受影响的基线，不要把全部 96 张一起重写。
- 更新基线前用 `ViewImage` 看至少一张亮色、一张暗色、一张 compact，确认不是把错误锁死。
- 测试里找不到元素时，先检查 `Label` 和可见区域，不要直接把断言删掉。

### 4.5 i18n

- 所有界面文案走 `T("…")`。
- 新增中文必须补 `internal/i18n/locale_en.go`；删除 UI 文案后同步删旧词条。
- `TestNoMissingEnglishEntries` 和 `TestEnglishTableHasNoStaleKeys` 都会让 `static.sh` 失败。
- 不要为了过测试保留不再使用的词条。

## 5. 数据与协议红线

### 5.1 落盘只有一个真源

- 请求/集合/文档/环境的读写集中在 `internal/store` 与 `internal/explorer`。
- 改字段必须同时改**读和写**，并补 round-trip 测试。
- 未知字段必须保留；不要为了新功能重写整个 YAML。
- 文档 frontmatter 固定 `uid/name/seq`；`docs/` 是普通分组，不要把文档摊到集合根。
- 请求/分组/文档改名或删除后，必须 `reloadCollection` 并关掉对应页签；不要留下指向旧 ID 的 tab。

### 5.2 页签与异步

- 文档页签的 `tab.Req` 是 `nil`。所有 HTTP 入口走 `activeRequestTab()`，不要直接 `activeTab().Req`。
- 状态只在主线程改；发送在 goroutine，结果用 `a.win.Update(...)` 回主线程。
- `a.win == nil`（`ui.Tester`）时必须内联执行，否则测试看不到结果。
- 请求结果按 `tab.Seq` 回写，不按切片下标；页签可能已被关闭/重排。

### 5.3 变量与证书

- 变量优先级：请求变量 > 环境变量 > 全局变量；`{{name:默认}}` 的空默认值不算缺失。
- 请求的 `InsecureSSL` 是 `*bool`：`nil` = 跟随全局，`true` = 忽略校验。**不要把它退回普通 bool**；`false` 旧值按跟随全局处理。
- 全局忽略证书校验对 HTTPS/SSE 走共享客户端，对 WSS 在发送时解析；不要在 HTTP 路径上把全局开关复制成每请求 transport，否则会丢代理/mTLS。
- 环境变量编辑只在内存，刷新集合会重载；不要声称已持久化。

### 5.4 gRPC / 流式

- gRPC 的 proto 路径相对集合根；导入 `.proto` 时复制到 `protos/`，保持相对路径可迁移。
- 导入只复制主 proto；额外 `import` 目录仍由用户填写，不要假装自动收集依赖。
- gRPC 没有 HTTP URL，对应的是 Target + Service/Method；导入 proto 生成的是 Service/Method 与方法清单。
- 新增协议类型（gRPC/WebSocket/SSE）必须同时补：创建入口、标签角标、编辑器分支、保存时 `kind` 落盘、测试。
- 流式请求的 URL 不能被连接/保存按钮挤成几个字符；操作按钮另起一行或让 URL 独占宽度。

## 6. 常见任务配方

### 新增一个请求类型入口

1. `newScratchKind(kind)` / `newRequestInFolderKind(folder, kind)` 支持该 kind。
2. 标签栏 `+` 菜单、集合菜单、分组菜单、命令面板、概览页全部补入口。
3. `tabTag` 补角标（gRPC/WS/SSE），不要落回 `GET`。
4. `view_*` 补编辑器分支；保存时写 `kind`。
5. 测试：临时新建、分组落盘、标签角标、编辑器可见。

### 新增一个表格列/列宽

- 列宽状态放在 `tab`（每 tab/每表独立），不要放全局；槽位是 `表key:列slot`。
- **表头与表体必须用同一条列链**：`tableCols(c, widths, cols, 0, cell)`。
  表头格子用 `tableHeadCell`，表体格子用 `tableBodyCell` + `kvFieldFill`。
  两边各画一套 Row/Gap 就是错位的来源。
- **列分隔线不画在格子上**：表头格子不再自带右边框，边界就是 split 的分隔条
  ——指针压上去才由框架画一条 accent 线（`handle.Draw`，`div.paintFn == nil`
  时生效，所以这条链必须 `SplitGap(0)`）。静止时表格只有标签和输入框。
- 列规格用 `tableCol`：`def` 是 DIP 宽（拖出来是固定像素），`pct` 是占剩余空间的
  百分比（窗口变窄时整表等比收缩，最后一列不会被挤成一条缝）。一列只能用一种。
- 最后一列不设宽度，它吃掉剩下的空间；因此想让中间某列吸收剩余宽度，
  就把它后面的列改成 `pct`。
- `SplitLimits` 的最小值别贪大：面板只有 250–350 DIP 时，两个大最小值加起来
  会把分隔条钳死，表现就是「拖不动」。当前取值 50–60 起步。
- 补拖动测试：拖分隔条 → `tableColWidth` 变化 → 输入框宽度跟随；
  再补一条「表头标签 x ≈ 输入框 x」，错位靠它兜住；再加一条像素检查
  「静止时边界上没有 accent 线、hover 时才有」（`TestColumnRuleShowsOnlyOnHover`），
  否则很容易被某次样式改动悄悄加回一条常驻竖线。

### 改响应区

- 状态行只放结果与示例切换；分段行放正文/响应头/Cookie/断言 + 行尾动作。
- 未发送默认只显示空态，不自动展示文档样例。
- 有历史响应时显示「响应历史」切换；发送/重发时清空 `exampleName/exampleUID`。
- 切换示例/历史后要恢复分段与操作行；不要把 `tab.Res` 指向已失效对象。

### 改持久化字段

1. 改 model。
2. 改 store 读 + 写。
3. 补 round-trip 与未知字段保留测试。
4. 检查同步 payload / 导入导出 / MCP 是否需要同步字段。
5. 跑 `scripts/check.sh`。

## 7. 提交前检查

- [ ] `git status` 只包含本次改动
- [ ] `gofmt` 已跑
- [ ] `bash scripts/check.sh` 全绿
- [ ] 新增/删除的 `T()` 词条已同步
- [ ] 新增 UI 控件有 `Label`
- [ ] 改布局已看 golden PNG，只更新受影响基线
- [ ] 改持久化已补 round-trip
- [ ] 改共享状态已跑 `-race`
- [ ] 提交信息说明「改了什么 + 为什么」，不要只写「优化」

## 8. 禁止清单

- 禁止只跑单个测试就宣布完成。
- 禁止为了让测试变绿而删断言、放宽容差或无条件重建全部 golden。
- 禁止在 `internal/model/store/send/i18n` 里 import `internal/app`。
- 禁止把实现代码放回仓库根目录。
- 禁止直接改 `internal/explorer` 之外的 YAML 拼接逻辑。
- 禁止在文档页签上直接解引用 `tab.Req`。
- 禁止在每帧构建里保存 `ui.Element`/`Parts` 到 app 字段。
- 禁止把 HTML/CSS 直接翻译成 MyGo DSL。
- 禁止删除用户数据、历史、草稿、回收站内容而不确认。
