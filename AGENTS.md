# AGENTS.md

给 AI 编码助手的项目约定。改代码前先读本文件；涉及 MyGo 原生 UI 时，再读
[`.agents/skills/mygo-maintenance/SKILL.md`](.agents/skills/mygo-maintenance/SKILL.md)
（见「上游资料与 skills」）。**绘制或修改任何界面之前，必须先读
[`doc/api-doc-mygo设计文档/ui设计/`](doc/api-doc-mygo设计文档/ui设计/README.md) 下的 UI 规范**
（见「UI 规范」一节，强制）。

## 项目是什么

`api-doc-mygo` 是 api-doc-go 桌面客户端的 **MyGo 原生 UI 验证版**：界面全部由
`github.com/egoist/mygo` 的 `ui` 包（纯 Go、GPU 绘制、无 webview）重写，读取与桌面客户端
**同一套集合目录**（`opencollection.yml` + `folder.yml` + 请求 `.yml` + `environments/*.yml`
+ `docs/*.md`），并真实发送 HTTP 请求。

- 独立 module（`module api-doc-mygo`），依赖 `api-doc-go-share v0.15.3` 的集合类型；
  `internal/explorer` 统一负责磁盘格式、`enabled` 旧文件默认值与未知字段保留。
- 目的不是做完整客户端，而是验证 mygo 能否承载这套界面：集合树、九分段请求编辑器、
  `{{var}}` 替换、真实发送、断言、JSON 响应查看、MD 文档编辑、托盘与无边框标题栏。
- 没有集合启动是**正常路径**：`demoCollection()` + 内置 Mock 保证窗口有内容可画，不要改成报错退出。
- 同步（P 系列）走 `internal/syncing`（线协议客户端、口令/PAT 密文）与 `internal/syncindex`
  （uid↔path + name/url/method 的 sqlite 缓存）；引擎在 `sync_engine.go`/`sync_payload.go`，
  `.sync.json` 与桌面客户端同字段。落地 group/api/doc/环境变量/全局变量/defaults/字段字典；
  example 与文档资源不在范围内。
- 只读镜像：全局变量（globals.yml）、defaults（清单 defaults）、接口生命周期（meta.status/version/
  deprecated_at）都由服务端权威，客户端只拉不推；`saveRequest` 必须原样保留 meta 三键。
- 文档：`field_mappings.yml` 为项目字段字典（P09/W25）；`docgen.go` 从请求生成接口文档；
  `markdown_html.go` 负责 HTML 导出与图片内联（PDF 未做）。
- 外部改动：`watch.go` 监听当前根（`-no-watch` 关闭），按内容哈希区分自写与外部编辑。
- MCP：`cmd/mcpserver` 是只读 stdio 服务，与桌面端共用 `internal/mcp`；写操作只在桌面端，
  授权按工具组（一次/15 分钟/始终）。

## UI 规范（绘制或修改任何界面前，强制先读）

**任何 AI 在新增、重画、微调本项目的对话框、操作框、弹窗、页面、表格、控件、图标之前，
必须先完整读取下表中的规范，再动手。** 不许凭截图感觉改，也不许「照着上一个弹窗抄」——
上一个弹窗本身可能就是要修的对象。

| 场景 | 必读文件 |
|---|---|
| 对话框 / 操作框 / 弹窗（重命名、新建、导入导出、确认、设置、环境、历史、MCP） | [`doc/api-doc-mygo设计文档/ui设计/01-对话框与操作框设计规范.md`](doc/api-doc-mygo设计文档/ui设计/01-对话框与操作框设计规范.md) |
| 任何界面：页面骨架、表格、列表、控件、字体、颜色、图标、间距、视觉基线 | [`doc/api-doc-mygo设计文档/ui设计/02-MyGO通用UI基线规范.md`](doc/api-doc-mygo设计文档/ui设计/02-MyGO通用UI基线规范.md) |
| 分段切换控件（Segmented）的新增或改宽 | [`doc/api-doc-mygo设计文档/ui设计/03-分段切换控件使用备忘.md`](doc/api-doc-mygo设计文档/ui设计/03-分段切换控件使用备忘.md) |
| 目录、速查、维护规则 | [`doc/api-doc-mygo设计文档/ui设计/README.md`](doc/api-doc-mygo设计文档/ui设计/README.md) |

三条不可协商（完整条款见 `01` §2/§6/§7）：

1. **字段一列到底**：弹窗里的输入框、下拉、只读路径行一律 100% 字段宽，左右边缘对齐；
   不再写 `Width(240/280/320)`。
2. **动作只在动作栏**：主操作在底栏最右、取消在其左、同高、间距 8；正文里不出现全宽主色按钮。
3. **关闭只有一套语义**：X 常驻右上；表单底栏「取消 + 主操作」，只读面板底栏只有「关闭」。

执行约定：

- 颜色、字号、控件高度、间距**只从规范和主题 token 取**，不临场发明；实现时把数字落到
  `internal/app/ui_metrics.go` 常量，不在调用点写裸数字。
- **优先级：`ui设计/` 规范 > 模块实现规格 > HTML 原型 > 现有代码。** 与旧规格冲突时按此顺序，
  并在 `01 §14` 的差异表里留一条（写清旧口径、新口径、原因）。
- 规范没覆盖的新形态（新宽度档、新按钮层级、新反馈方式）**先补规范再写代码**；
  「待定」项落地前必须定稿。
- 改规范必须同步：根 `AGENTS.md`、[`doc/README.md`](doc/README.md)、
  `mygo版本ui优化/README.md`，以及 `skills/` 下三个 UI skill 的口径
  （`ui-to-native-delivery` / `native-ui-contract-test` / `html-visual-mock`）。
- 交付对话框改动时，附三样：规范条款编号、改前/改后截图（800×520 与 1440×900、明暗各一）、
  门禁命令结果。

## 上游资料与 skills（先查再猜 API）

| 资料 | 位置 |
|---|---|
| MyGo 仓库 | https://github.com/egoist/mygo |
| 本地源码（可选） | `../mygo`（兄弟目录，**若存在**则用它查源码与示例，最权威；不存在就只靠下面的远程渠道） |
| 英文文档 | 仓库内 `docs/`：`architecture.md` 必读；`ui/` 下 89 个 md（README + 各组件文档）；`ui/testing.md` 讲 `ui.Tester`。本地没有时看 GitHub 同路径 |
| 中文文档 | 仓库内 `docs-zh/`（不含 `architecture.md`，其余基本对应）。本地没有时看 GitHub 同路径 |
| 组件源码 | 本地 `../mygo/ui/`（若存在）；`go doc github.com/egoist/mygo/ui` 是权威清单，里面没有的符号就是不存在 |
| 技能 | 本仓库 `.agents/skills/mygo-maintenance/SKILL.md`、`.agents/skills/mygo-native-modules/SKILL.md` |

**获取上游资料的优先级**：`../mygo` 存在 → 用本地源码；不存在 → 读本仓库 `.agents/skills/`
里的两份 SKILL（涵盖 UI 生命周期、测试、迁移等要点）→ 再到 GitHub 仓库页看对应路径。

示例（本地 `../mygo` 存在时在 `../mygo/examples/` 下；不存在则到 GitHub 仓库的
`examples/` 目录看，其中与本项目最贴近的）：

- `gallery`：原生 UI 组件巡览
- `code-editor`：代码编辑器与 diff（本项目的 URL 高亮、MD 源码模式都用 `ui/editor`）
- `documents`：文档类应用骨架；`notes`、`markdown-chat`、`text-buffer`
- `tabs`、`context-menu`、`drag-drop`、`clipboard`、`frameless`、`menubar-native`、`todo`

### skills 与 doc 的现状（已确认）

- **有 skills**：`.agents/skills/` 下两个，各有 `SKILL.md` 与 `agents/openai.yaml`。
  `mygo-maintenance` 讲 UI 生命周期/身份绑定/线程/`ui.NewTester`/`go tool mygo vet`/升级迁移；
  `mygo-native-modules` 讲 Swift、Kotlin、Rust、Zig 原生模块——**本项目目前没有 `_native.go`
  或 `swift/`、`kotlin/`、`rust/`、`zig/` 目录，暂不涉及**，但保留技能不要删。
  这两个技能是上游 mygo 随版本拷贝进来的，**不要就地改**；升 mygo 后重新拷贝。
- **有项目级 UI 流程 skill**：本仓库 `skills/` 下三个，是**本仓库自己的、可改**：
  `ui-to-native-delivery`（UI 改动的 7 阶段交付流程，含给实现 AI 的规格模板）、
  `native-ui-contract-test`（语义/几何/视觉三层契约测试的写法与坑）、
  `html-visual-mock`（单文件 HTML 原型 + 浏览器验证）。
  **UI 相关的约定就落在这三个 skill 里**（控件高度口径、输入框轮廓、断言模式等），
  改约定必须同步它们，否则下次生成规格/测试会照旧结论走。
  ⚠️ 与上面 `.agents/skills/`（上游拷贝、只读）不是一回事，别混。
- **有 `doc/` 目录**：先读 [`doc/README.md`](doc/README.md)（文档导航，说明六个子目录各管什么）。
  `doc/api-doc-mygo任务清单/api-doc-mygo功能完善计划/` 是功能完善计划的唯一来源（总览、任务清单、
  19 个模块明细、验收与进度记录）；需要留设计记录时按模块放到该目录，**不要为一次性调查新建 md**。
  六个子目录按用途分开，**新文档必须归到其中一个，不要堆在 `doc/` 根下**：

  | 目录 | 放什么 |
  |---|---|
  | `api-doc-mygo使用手册/` | **怎么用**：命令行参数、打包、Mock 路由、集合目录格式、Mermaid 支持范围、界面与快捷键。根 README 只放亮点与功能清单，细节都在这 |
  | `api-doc-mygo设计文档/` | **技术架构**：设立目标、技术选型（对比过哪些、优劣、为什么选它）、架构方案、关键技术方案。要求说人话、不绕弯子，拿不准就标「待定」 |
  | `api-doc-mygo任务清单/` | **开发任务**：功能模块、优先级、里程碑、bug 修复。要能看出准备做什么 / 在做什么 / 完成了什么，任务必须有编号、状态、验收标准。其中 `日常调整/` 按天记用户一句话需求，见下方说明 |
  | `api-doc-mygo操作手册/` | **对 AI 的工作要求**：能做什么、不能做什么（含为什么）、踩过的坑（现象→根因→改法）。按日期 `YYYYMMDD.md`，**越用越厚** |
  | `api-doc-mygo测试记录/` | 测试结果与用例：`历史记录/` 放已完成的报告，`问题记录/` 放当次缺陷与结论 |
  | `api-doc-mygo优化记录/` | 性能优化与上游 issue（`内存占用分析与优化.md`、`代码解耦度评估与重构.md`、issue 草案） |

  三个核心目录的边界最容易混：**使用手册写「怎么操作」，设计文档写「当初为什么这么定」，
  操作手册写「以后别再这么干」，任务清单写「还没做 / 正在做 / 做完了」**。

  **用户一句话需求统一记到 `api-doc-mygo任务清单/日常调整/`**：一天一个文件
  （`YYYYMMDD.md`），同一天的新需求追加到当天文件，不要另建。每条只写三项固定字段：
  调整内容、是否完成、说明（完成也要写说明；没做完写原因，做完了但带来影响也写在这里）。
  写法要求：像跟不懂技术的普通人说话，不用行话和缩写，不堆砌符号，少甩文件路径。
  详细格式与示例见 [`doc/README.md`](doc/README.md) 的「日常调整」一节。

  ⚠️ `操作手册/` 需要**主动维护**：每次返工、每次被用户纠正，都要把结论写进当天的
  `YYYYMMDD.md`（不要指望 harness 自动记）；开工前先翻最近几条。过期的规则要删掉。

  移动或改名文档时，同步 `doc/README.md` 索引、根 `README.md` 与本文的链接，以及
  `internal/app/docgate_test.go` 里硬编码的路径，否则测试会失败。
- 上游 mygo 的仓库内容（`../mygo` 若存在）只读参考，不要复制进本仓库。
- `.mygo/dev/` 是 `go tool mygo dev` 的构建产物（已 gitignore），不要提交。

## 常用命令

```bash
# 若 go 不在 PATH，先把 Go 的 bin 目录加进 PATH

go build ./... && go vet ./... && go test ./...
bash scripts/check.sh            # 统一门禁：static 组 + go 组（build/vet/test/race/mygo vet 并行）
bash scripts/focus.sh CollectionMenu  # 内循环：只跑名字匹配的用例（≈4–12s，非完成判定）
FORCE=1 bash scripts/check.sh    # 忽略内容戳强制全跑（全冷 ≈48s，Windows ≈85s）
SKIP_RACE=1 bash scripts/check.sh  # 本地快跑：跳过 race（改代码 ≈46s → 25s），且不写戳
CROSS=1 bash scripts/check.sh --cross  # 额外跑三平台编译+vet（≈2min，CI 常开）
bash scripts/race.sh             # 只跑 race：internal/app 分 6 片并行，冷 ≈31s / 热 ≈12s
RACE_SHARDS=1 bash scripts/race.sh # 不分片，回到单次 go test -race -short ./...
bash scripts/test-all.sh         # 全量测试：internal/app 按测试名分片并行，其余包同时跑
bash scripts/shard-test.sh -- ./internal/app   # 只跑一个包，分片（SHARD_COUNT / SHARD_MAX 可调）
bash scripts/crossbuild.sh       # 三平台（linux/amd64、darwin/arm64+amd64、windows/amd64）编译+vet
bash scripts/crossbuild.sh linux # 只验一个平台
bash scripts/static.sh           # 只跑 gofmt/遗留标记/结构/文档一致性
go test -run TestGoldenScreens ./internal/app  # 只跑截图门禁（可走测试缓存）
UPDATE_GOLDEN=1 go test -run TestGoldenScreens ./internal/app  # 重建截图基线（需人工复核）
GOOS=windows GOARCH=amd64 go build ./...  # 交叉编译（sqlite 为纯 Go 实现）
# 或手动：gofmt -l . 应为空；格式化用 gofmt -w .
go tool mygo vet .   # 检查存进结构体的 build 值、goroutine 捕获（go.mod 里已 pin tool）
go tool mygo dev .   # 热重载开发窗口，产物在 .mygo/dev/<os>-<arch>/
go tool mygo build . # 打包到 build/
go test -race ./...  # 改动共享状态（app/tab）时

# 只跑界面/文档相关用例
go test -run 'TestView|TestDoc|TestURL|TestMD|TestMermaid' ./...

# Windows 交叉编译 + 打包（无 NSIS 时只出 exe/zip）
bash scripts/build-windows.sh
bash scripts/build-windows.sh --arch arm64
```

`go.work` 不入库：若父目录存在 `go.work` 且未 `use` 本模块，`go` 会报
`not one of the workspace modules`，此时用 `GOWORK=off` 或临时 `go work use .` 即可。

### 门禁怎么选（细节见 `doc/api-doc-mygo操作手册/门禁与检查.md`）

`check.sh` 按**改动内容**决定跑哪些检查，不用声明改动类型：

| 改了什么 | 跑什么 | 实测 |
|---|---|---|
| 文档 / README / 规范 | 只跑 static 组 | ~4s |
| Go 代码 / 修 bug / 重构 | static + go 组（test 分片，与 race 并行） | ~50s（Windows） |
| `testdata/golden/*.png` | go 组会重跑并比对基线 | ~50s |
| 什么都没改 | 两组都跳过 | ~0.3s |
| 加 `--cross` 或 `CROSS=1` | 上述 + 三平台编译与 vet | +~280s |

- 戳在 `.mygo/gate/`（gitignore），只在整组通过后写入；失败会清戳。
- 发布前、CI、刚 clone：`FORCE=1 bash scripts/check.sh`（全冷 ≈48s，Windows ≈85s）。
- `SKIP_RACE=1` 只用于立刻会再跑全量的场景；它不写 go 戳，下次仍会补跑。
- **没有 C 编译器**（gcc/cc/clang，Windows 默认就没有）时 `race.sh` 打印
  `race: no C compiler` 并以 78 退出：门禁仍算通过，但**不写 go 戳**，因为竞态检测
  这一项没有真的跑过。装一个编译器，或交给 CI。
- **三平台差异靠 `--cross` 兜底**：本机编译只证明当前平台能过，`//go:build` 写反、
  平台专属 syscall 都会漏到 CI 或用户那里。CI 里常开（`CROSS=1`），本地按需。

### 改动大小决定跑什么（内循环 vs 全量）

不必每次都等全量。按**改动的形状**分两档，判据是"这次改动能影响到的最大范围"，
不是行数本身——行数只是下面第 1 条的粗略信号。

**A 档：只跑对应用例（内循环）**，用 `bash scripts/focus.sh <模式>`，≈4–12s。

只有**同时满足**全部四条才算 A 档：

1. **总改动 ≤ 30 行**（含新增与删除，`git diff --numstat` 求和），且**只碰 1 个包**。
   30 行是统计出来的：最近 20 个提交里只有 3 个符合，A 档本就该是少数。
2. **不加/不改任何 `T("…")` 文案**。改文案必然牵动英文表和截图基线，
   实测把 `"集合菜单 "` 改成 `"集合操作菜单 "`，`TestEnglishTableHasNoStaleKeys`
   立刻红——那个门禁在 static 组，`focus.sh` 看不到。
3. **不碰 `internal/app` 的渲染路径与主题令牌**：`view_*.go`、`app_*.go` 里的布局、
   `styles/`、`ui_metrics.go` 的尺寸常量。这些会影响 `TestGoldenScreens`
   的 12 个屏幕 × 2 尺寸基线。
4. **不碰跨包契约**：`internal/model`、`internal/settings`、`share/`、
   `frontend/src/lib/ipc.ts` 对应的方法面。

**B 档：全量 `bash scripts/check.sh`**，≈50s。不属于 A 档的一律走这里。
典型的 B 档：新增/删除文件、改结构体字段、改函数签名、改 UI 布局或样式、
改 `T()` 文案、动 i18n 表、动 golden 基线、跨包重构、修并发/内存问题。

**为什么不是纯按 10 行切**：这个 repo 的小改动经常是"一行代码 + 一处文案 + 一张基线"，
行数在 10 以内但影响面跨 static / 截图 / i18n 三组。反过来，一个纯删除 200 行的
文件拆分在行数上超标，却可能只影响单一包。所以判据必须是"能影响到什么"，
而 30 行 + 单包 + 不碰文案/渲染/契约 是把它变成可判定条件的方式。

**A 档不是完成判定**：`focus.sh` 开头就会打印这一点。提交前必须跑 B 档；
`check.sh` 的内容戳会让"刚跑过全量、只改了文档"这类场景自动变快，所以
频繁跑全量的实际代价比 50s 小。

- **不要**只跑自己改的包就宣布完成；也不要为了快而跳过 static。

### 为什么 internal/app 要分片

`go test` 在包内串行执行测试，而 `internal/app` 有 521 个顶层测试、25k 行，
每个都会建一整个 app（`internal/app` 单包 ≈65s，其余包合计 ≈15s）。一个目录
只能产出一个测试二进制，所以只能按**测试名**切块并行：

- `scripts/test-all.sh`：`internal/app` 走 `shard-test.sh` 分片，其余包同时跑。
- `scripts/shard-test.sh`：通用分片器，`-run` 列表按包源码哈希缓存
  （`-list` 每次要重建 64MB 二进制，约 4–8s，不缓存会吃掉收益）。
- 分片边界取**连续块**而非轮流分配，包内声明的顺序得以保留。

实测（16 核 Windows，改一个文件后测试缓存失效）：串行 84s → 分片 58s。
冷跑上限仍受**编译**主导（`go clean -cache` 后全量编译 ≈141s），分片只作用于
执行阶段；想让冷跑更快，优先保住构建缓存，而不是加更多分片。

分片数默认 `min(核数, SHARD_MAX=4)`：Windows 上每个分片都要重新加载 64MB
二进制（约 3s），分得比核数还碎会得不偿失。`SHARD_COUNT` / `SHARD_MAX` 可覆盖。

### Windows 与 Linux 的差异（门禁已按平台放宽，不要改回去）

同一份代码在这两个平台上必然有差异，门禁按平台放宽的地方都带了注释，理由如下：

| 项目 | Linux | Windows | 处理 |
|---|---|---|---|
| `0600` / `0700` 权限断言 | 成立 | Windows 用 ACL，`Mode` 只带只读位，恒为 `0666` | 断言加 `runtime.GOOS != "windows"` 守卫，不跳过整条用例 |
| 截图基线 | 生成于此 | 字体 hinting 不同，品牌区文字差异 6–14% | `goldenToleranceFor(GOOS)`：Linux 2%，Windows 18%（布局回归仍会远超阈值） |
| 1000 文件加载耗时 | ~6s | 同机两次实测 5.8s / 14.1s（杀软过滤驱动） | `largeLoadBudget()`：Windows 3 倍，只放宽 I/O 预算，不跳过用例 |
| `-race` | 可用 | 需自装 MinGW | 缺编译器时降级并**不盖章** |

`XDG_CONFIG_HOME` 在 Windows 上原先被忽略（`os.UserConfigDir` 只读 `%AppData%`），
导致 `t.Setenv("XDG_CONFIG_HOME", …)` 的隔离全部失效——测试会读写真实用户配置。
现在统一走 `channel.ConfigDir()`，它在所有平台优先认 `XDG_CONFIG_HOME`（须为绝对路径）。

## 文件地图

按域分组；完整的命名、拆分阈值与依赖方向见 [`doc/api-doc-mygo设计文档/代码结构规范.md`](doc/api-doc-mygo设计文档/代码结构规范.md)。
加文件前先在这里找到它的域，找不到就是新域，先登记再写。

| 域 | 文件（相对 `internal/app/`，另有注明除外） | 职责 |
|---|---|---|
| 入口 | 根 `main.go` | 只调用 `internal/app.Main` |
| 应用外壳 | `app.go`、`app_tabs.go`、`app_topbar.go`、`app_files.go`、`app_palette.go`、`app_actions.go` | 参数与窗口、`app` 状态、根视图、页签栏、顶栏、命令面板、保存与发送动作 |
| 模型与集合 | `internal/model/*.go`、`model_aliases.go`、`internal/store/collection*.go`、`internal/store/docs.go`、`internal/store/import*.go`、`lifecycle.go`、`drafts.go`、`history.go`、`undo.go`、`find.go` | 请求/文档/集合模型；集合 YAML 读写、请求与分组增删改、回收站 |
| 请求与发送 | `internal/send/client*.go`、`internal/send/httpclient.go`、`internal/send/stream_client.go`、`internal/send/cookies.go`、`internal/send/url.go`、`grpc_client.go`、`urlsync.go`、`urlhighlight.go`、`runner.go`、`format.go`、`images.go`、`fieldmap.go` | 变量替换、HTTP/gRPC/SSE 发送、认证与断言、URL、批量运行、格式化 |
| 文档与导出 | `internal/store/docs.go`、`internal/store/examples.go`、`internal/store/import*.go`、`doc_assets.go`、`docgen.go`、`respdoc.go`、`respdoc_view.go`、`mdeditor.go`、`markdown_html.go`、`pdf.go`、`export.go`、`export_scope.go`、`share.go` | 文档、接口文档、响应字段、编辑器、HTML/PDF、导入导出 |
| 同步 | `sync_binding.go`、`sync_engine.go`、`sync_payload*.go`、`sync_conflict.go`、`sync_index.go`、`watch.go`、`view_sync.go` | 单项目绑定、拉取/推送、冲突、索引、外部监听、同步面板 |
| MCP | `mcp_server.go`、`mcp_tools.go`、`mcp_tools_args.go`、`view_mcp.go` | 服务开关、鉴权、工具注册、MCP 面板 |
| 视图 | `view_tree*.go`、`view_request*.go`、`view_response.go`、`view_overview.go`、`view_mock.go`、`view_runner.go`、`view_transfer.go`、`view_trash.go`、`view_welcome.go`、`view_codegen.go`、`view_cookies.go`、`view_fieldmap.go`、`view_grpc.go`、`view_stream.go`、`view_share.go` | 每个文件只画一块 |
| 弹窗 | `dialogs.go`、`dialogs_settings.go`、`dialogs_settings_panes.go`、`dialogs_env.go`、`dialogs_history.go`、`dialogs_palette.go`、`dialogs_collection.go` | 一个弹窗族一个文件 |
| 平台与外观 | `icons.go`、`native_experiment.go`、`ui_metrics.go`、`ui_controls.go`、`ui_stepper.go`、`ui_states.go`；`internal/i18n/*` | 图标、托盘、控件常量、共享状态、中英文案 |
| 设置与记忆 | `settings.go`、`session.go`、`root_state.go` | 设置读写、上次集合/根/环境/缩放 |
| 示例与工具 | `mock.go`、`examples.go`、`codegen.go`、`update.go` | 内置示例、Mock、代码生成、更新检查 |

数据流：根 `main` → `internal/app.Main` → `app` → `view_*`；`internal/store` 负责磁盘 ↔ 模型，`internal/send` 负责网络；
`internal/model`、`internal/store`、`internal/send`、`internal/i18n` 不依赖 app；`internal/*` 不能反向 import 根包
（根包由编译器拦，其余三条结构约束在 `scripts/static.sh` 的 import direction / file size / root is entry only）。

## 代码怎么写

简短、直接、够用就好。

- 不写防御式代码。内部调用链上的参数不必逐个判空，错误不必层层包装再返回一遍。
  只在该出错的地方出错：用户输入边界、磁盘与网络这类外部边界、确实可能为 nil 的指针。
- 不加冗余注释。函数名和变量名能说清的，不再复述一遍。
- 注释只说两件事：这段代码为什么存在，为什么这样做。不要逐行解释代码在做什么。
  一两句写完，写不完说明代码本身该拆了。
- 充分解耦、容易扩展。一个新功能应该加在新文件或新函数里，而不是往已有的长函数里继续堆
  `if`。改动前先想清楚这块该由谁负责，放错地方就会越改越乱。
- 拆分与依赖方向的具体阈值（单文件 900 行、领域层不 import `app` 等）见
  [`doc/api-doc-mygo设计文档/代码结构规范.md`](doc/api-doc-mygo设计文档/代码结构规范.md)。

## 文档怎么写

像跟一个不懂技术的普通人说话。

- 一句话能说清就别写一段。宁可少写，也不要为了显得完整而凑字数。
- 不用行话、黑话、缩写。不写「重构了 service 层」，写「把发请求那部分代码重新整理了一遍」。
  确有必要使用项目里的专有名称时，第一次出现要顺带解释一下。
- 不用复杂样式。少用加粗、表格套表格、多层列表、箭头和一堆符号把版式堆满。
  文字本身清楚，比排版花哨重要。
- 文档只有最终形态，不留修改痕迹。不要写「相比上一版」「这次改成」「原来是 A 现在是 B」
  「与某个做法一致或不同于它」这类对比句。直接写最终要做成什么样，读者不需要知道改过几次。
- 同一个概念，全文档用同一个词，不要一会儿叫这个一会儿叫那个。

## 硬规则（违反会 panic、丢数据或返工）

1. **文档页签的 `tab.Req` 是 nil**。所有 HTTP 入口必须走 `activeRequestTab()`（`send`、
   `saveAs` 已如此），不要直接 `activeTab().Req`，否则打开文档后点请求会崩。
2. **绘制函数每帧重建**：`ui.Element`、`TreeItemParts`、各种 `Parts` 都只能在当前这一遍构建里用。
   跨帧只存 `app`/`tab` 字段、`ui.Handle`、`ui.Context.Services()`；需要跨帧身份用
   `c.Key(...)`（同一父级内唯一）或 `.Bind(&handle)`。
3. **线程**：状态只在主线程改。发送在 goroutine，结果经 `a.win.Update(...)` 回到主线程；
   `a.win == nil`（`ui.Tester` 无窗口）时必须**内联执行**，否则测试观察不到结果。
4. **树键必须唯一**：统一走 `collectionKey(col)` / `folderKey(col, f)`（键里已带集合根目录），
   新增树节点不要手写 `"col:"+name` 或 `"folder:"+path`；`a.treeOpen` 的键必须与行键一致，
   否则折叠状态会串到同名分组。
5. **落盘格式只有一个真源**：`internal/store/collection.go` 的 `requestFile`（`http` / `body.fields` / `auth` /
   `vars.pre` / `script` / `assert` / `docs` / `settings`）与 `docs.go` 的 frontmatter
   （固定 `uid` / `name` / `seq`）。**改字段必须同时改读与写**，并补 round-trip 测试。
6. **文档保存前先同步当前模式**：`Md.currentSource()`（源码与分屏取 `code.Buffer`，预览取
   `source`）；文件名过 `safeFileName`，并拒绝 `/ \ : * ? " < > |`。保存位置默认 `docs/`，
   `"."` 表示集合根。`docs/` 在树里是**普通分组**（新建时 `docFolder="docs"`，先 `ensureFolder`
   再 `attachDoc`），不要再把 `docs/*.md` 摊到集合根。
7. **环境变量编辑会写盘**：界面「环境设置」的保存，以及 MCP `create_environment` /
   `update_environment` / `delete_environment`，都经 `store.SaveEnvironment` 写
   `environments/<环境>.yml`；敏感值用 `secretbox` 加密后写 `<环境>.secrets.yml`（没有敏感值时删掉该文件），
   加载集合时只读合入 `.secrets.yml`。本项目没有 `environment.set/remove` 工具，别照旧口径说「只改内存」。
8. **发送侧限制**：响应最多读 1 MiB；`body.type=json` 发送前必须能通过 `json.Valid`；超时默认
   20s；`insecureSsl` 只复制本次请求的 transport，不改全局。
9. **图标不要用字体符号**（`×`、`⋯` 在部分系统是豆腐块）：界面用 `ui.Icon` +
   `ui.MustParseSVG`；窗口/托盘图标必须 PNG，走 `appIconPNG` 栅格化，并清理 SVG 的
   `<!DOCTYPE>` 与编辑器属性（`t=`、`p-id=`）。
10. **交互元素要有 `Label(...)`**：它既是无障碍名称，也是 `ui.Tester` 的查找键
    （测试里 `tt.Click("发送")` 就靠这个）。
11. **顶栏只用主题令牌**：品牌区宽度 252 + 行 `Gap(8)` 正好对齐 260 的侧栏；集合/环境/搜索
    胶囊、主题/设置/更多图标都用 `t.Background/Surface/Border/TextMuted/Accent`，不要写死颜色，
    也不要忘了 `c.TitleBar()` 的 `bar.Left/Right` 内边距（否则压住原生窗口按钮）。
12. **已知不一致**：快捷键弹窗写了 `Ctrl/Cmd+F 查找响应`，但 `app.view` 只绑定了
    `Cmd|Shift+Enter`、`Cmd+S` 与 `Cmd+K`，查找只有按钮入口。补绑定或改文案，不要两边都留着。
13. **依赖边界**：集合格式只用 `internal/explorer` 暴露的 share 类型；UI 不直接拼 YAML。
    新依赖先写进 `go.mod` 并说明用途，不要绕开 explorer 再手写一套文件结构。
14. **重命名/删除只对磁盘集合**：`renameRequestFile` / `deleteRequestFile` / `renameDocFile` /
    `deleteDocFile` 改完磁盘要 `reloadCollection`，并用 `dropTabs` 关掉对应页签，别让旧 ID 的
    草稿继续指向已改名/已删除的文件；临时请求没有文件，只能另存为。
15. **集合记忆只在真 app 写**：`remember()` 受 `a.persist` 控制（只有 `main` 设为 true，测试不要设）；
    `session.json` 只存目录、环境名、活动根与缩放比例，不存请求内容；恢复时跳过加载失败的目录，
    全失败才回落内置示例（此时 `main` 不写记忆）；用户关掉最后一个磁盘集合时 `remember()` 会写空列表。
16. **缩放走 `Context.SetZoom`**：`a.zoom` 默认 1.1，`view()` 顶部每次 `c.SetZoom(a.zoom)`；不要靠放大
    字体/截图替代（会糊、会错位）。设置里的比例只有 `90%–200%` 档，改完要 `remember()`。
17. **Windows 产物走 mygo**：用 `bash scripts/build-windows.sh`（内部 `go tool mygo build
    -platform windows/<arch>`）。手写 `GOOS=windows go build` 会丢图标、清单与版本资源；没有
    `makensis` 时安装包会跳过，这是预期行为。
18. **标签栏的关闭/重排要延后**：`tabItem` 在构建循环里，不能直接改 `a.tabs`；把动作放进
    `a.tabAction`，等 `ScrollHorizontal` 的子项建完再执行。`a.tabScrollSeq` 要在执行待办前清空，
    这样新活动页签的 `ScrollIntoView` 会保留到下一帧。
19. **Mermaid 只走预览钩子，不引 JS/WebView**：所有 Markdown 预览（文档页签、请求「文档」分段）
    统一用 `newMermaidMarkdownOptions()` → `parseMermaid` → layout → `ui.Painter`。解析失败必须回退到
    `markdown.DefaultCodeBlock` 并显示原因，不能吞错或画半张图；扩展语法先补 `mermaid_test.go`。
    解析结果按源码存在 `mermaidCache`，源码编辑时不要绕开它逐帧重解析。
20. **纵向流里的 `Wrap()` 高度不可信**：父容器测量高度时还不知道宽度，`Wrap` 行按单行计算，
    真正换行的那部分会画在父容器预留的高度之外被裁（800×520 的分段标签就是这样切掉第二行）。
    需要换行时自己量：`c.MeasureText` 算宽 → 按可用宽分行 → 每行一个固定高度的 `Row`，
    并给容器 `Shrink(0)`，让下方可滚动区先让出空间。测量值比实际绘制窄约 6%，留 10% 余量。

21. **单行录入控件必须统一高度，且不能靠 `Height()` 压**：MyGo 三类控件默认高各不相同
    （`TextInput` 34.1 / `Select` 39.6 / `NumberInput` 的子按钮 30.8），同排必然参差。
    - 单行输入框用 `singleLineInput(c, &v)`（`ui_controls.go`），**禁止写 `.Height()`**：
      Height 是内容高语义，文字从 padding-top 起排，剩余空间全落到下方（实测墨迹偏 +4.2 DIP，
      对称 padding 只偏 +0.2）。高度由 `appControlPadY`（`ui_metrics.go`）推导，改
      `appControlHeight` 一处即全应用联动。
    - 下拉与按钮用 `.Height(appControlHeight)`。
    - 数字步进用 `a.numberStepper(...)`（`ui_stepper.go`），**不要用 `ui.NumberInput`**：后者内部是
      `Row(AlignItems:Center)` 包三个子件，外部 `Height()` 压不到子控件。
    - **例外（刻意的小尺寸，勿批处理统一）**：请求表格单元格（`Height(26)` + `FontSize(11.5)`）、
      请求概要行 `softField`、多行 `ui.TextArea`、URL 高亮编辑器（其 a11y bounds 是内部文本区）。
    - 门禁：`CTRLUI_GEOM_ENFORCE=1 go test . -run '^TestControlHeights$'` —— 查高度、同行基线、
      **文字墨迹是否居中**（只测高度抓不到"高度对但文字贴顶"的写法）。
    - **弹窗 footer / 面板工具行**的按钮用 `controlButton` / `controlPrimaryButton`；`ui.Button` 默认 39.6、
      `ui.PrimaryButton` 默认 37.4，直接并排会出现"主按钮比次按钮矮 2.2 DIP、低 1.1 DIP"。
    - **分段标签**用 `sectionTab(...)`，行高 `Height(appTabHeight)`（`appTabFrame = 37.4` 是实测外框）。
      不要用 `ui.Tabs`：它把标签钉在 41.8 且不可压；也不要给自绘 tab 加 `.Selected(true)`（会画成实心块
      盖住文字）或 `.Selectable()`（点击报 "is not the input target"，永不触发）。
      **窗口顶部标签条**用 `appTabFrame` 当行高、`appTabHeight` 当标签请求值，下划线画在标签本体上
      （画在外层 Row 上会让该标签缩 2 DIP、顶边高 1.1）。门禁含 `TestTabStripAlignment`。
    - **成组数据优先做成一张表**（Runner 是样例）：表头 + 行列对齐 + 行高一致，不要「左列表 + 右结果」
      两栏，没数据时右半张卡片会全空。`ui.Checkbox` 空标签只有 16 高，放表格里要 `.Padding(4)` 抬到 24。

22. **`T()` 不只出现在 UI 层**：`internal/store`、`internal/send`、`internal/model` 也调 `T()/Tf()` 产生
    面向用户的错误文案。加新文案必须同时补 `internal/i18n/locale_en.go`，否则英文用户会看到中文兜底。
    两个 i18n 门禁（`TestNoMissingEnglishEntries` / `TestEnglishTableHasNoStaleKeys`）**扫全模块**，
    不是只扫 `internal/app`：曾经只 glob `../app/*.go`，把 store/send/model 的 1368 个 key 当成不存在、
    又把 95 个在用 key 误判成 stale。改这两个测试时别把范围缩回去。

23. **弹窗按内容选宽度，空态也要有关闭入口**：`appModal` 默认 720（外框 792），单字段弹窗会
    大片留白。用 `appModalAt(c, &open, appDialogNarrow|Medium|Wide, body)` 三档（440/600/720）。
    任何「提前 return 的空态分支」都必须先画 footer —— 同步 / 回收站 / 文档生成曾因此一个按钮都没有。
    次要动作（关闭、完成）不要用 `controlPrimaryButton` 占主按钮位；查找弹窗现在的排法是
    `上一处 下一处 … 关闭`。
    空编辑器要给 `.Placeholder(...)`，否则灰块看起来像坏控件。
    **新增弹窗的宽度档、字段栅格、标题栏/动作栏、关闭语义一律按
    [`ui设计/01-对话框与操作框设计规范.md`](doc/api-doc-mygo设计文档/ui设计/01-对话框与操作框设计规范.md) 执行**，
    不要只照本条的三档宽度自行发挥。

24. **响应区是四个分页、三张表**：`正文 / 响应头 / Cookie / 断言`，顺序与计数由
    `respSectionLabels` + `respSectionCount` 决定。响应头、Cookie、断言共用一套表格口径
    （表头 28 高、`Surface` 底、行间 1px `Border.Alpha(.45)`、奇偶行斑马、首列固定宽）。
    状态行只放结果（状态 pill + 类型 chip + 耗时），动作一律 `iconbuttonGhost` 28×28，
    a11y 名（复制响应正文 / 查找响应 / 格式化响应正文）不能跟着可见文案改。
    逐条断言读 `Result.Assertions`，`Failures` 只留给 Runner 与历史摘要。

25. **改界面就要过视觉基线**：`testdata/golden/` 覆盖 24 个界面 × 4 张（800×520 / 1440×900 × 明暗）
    + 设置页 4 个分区 × 4 张，共 112 张，判据是 2% 像素容差。改完先
    `UPDATE_GOLDEN=1 go test ./internal/app -run TestGoldenScreens`，**再逐张打开看**
    （拍下坏布局的基线比没有基线更糟）。新增界面的写法与两个取数陷阱
    （Width/Height 都 ×1.1；被裁节点是 Offscreen、查越界不能跳过）见 `doc/api-doc-mygo任务清单/mygo版本ui优化/视觉基线清单.md`。

26. **图标要贴义，别拿「×」当删除**：`iconClose` 只用于「关闭 / 清除」，删除一律 `iconTrash`。
    菜单里的「当前项」用 `MenuItem.Checked(true)`（1.5 DIP 描边对勾），**不要**拼 `"● " + label` ——
    前缀会变成可访问名的一部分，而且框架的 Radio 标记是实心圆点，比勾选重得多。
    新增图标放 `internal/iconbutton/icons.go`（24×24、stroke 1.8、round 端点），再在 `app/icons.go` 起别名。

27. **加 MCP 工具必须过契约测试**（`internal/app/mcp_tools_contract_test.go`）：名字小写+下划线、
    有描述、分组在 read/write/send 内且 `Write` 与分组一致、schema 是 object 且 required ⊆ properties、
    空参数不 panic 且成功时返回 JSON（`export_markdown` 除外）。**有副作用的工具（含 send_request /
    run_collection）必须调 `requireWritable()`** —— 少了这一步，关掉「集合写入」的 MCP 仍能发请求。
    新增工具同时要改 `mcpToolCount` 与面板文案，计数由测试守着。

28. **地址栏与参数表双向跟随（`syncURLAndParams`）**：两个指纹 `paramsSig`（启用的行）与
    `urlSig`（query 编码结果），谁变了就朝另一侧同步，同步后各自重算，所以不会来回触发。
    - 参数表变了 → `syncParamsToURL`；地址栏变了 → `syncURLToParams`（按名字保留说明文字）
    - 边界：上一帧 URL 有 query、这一帧没有 → 视为用户删掉参数（清表）；两帧都没有 query →
      不动参数表（文件里参数表与 URL 是分开保存的，改路径不该清空它）
    - 首次画帧只播种；若此时参数表为空而 URL 带 query，则把 query 导入参数表 —— 否则之后
      加一行会把原有 query 冲掉
    - 因此**没有**「URL → 参数 / 参数 → URL」按钮，别再往回加

29. **历史记录必须答得出「谁 / 什么时候 / 通过什么方式 / 做了什么 / 报错 / 汇总」**：
    `Result` 的 `Actor`（用户 / MCP 客户端）、`Channel`（界面 / MCP / 批量）、`Action`（发送请求 /
    批量运行 N 个请求）、`Digest`（一句话结果）由 `stampHistory` 补齐，`At` 是时间，`Err` 是报错。
    **单发写一条，批量只写一条汇总**（`batchResult`，逐次结果进 `Body` 且截断到 32 KB）——
    批量若逐条写历史，50 个请求会把列表冲掉。老记录没有这些字段，界面上显示「未记录」而不是猜。

30. **历史里的 URL 与参数**：单发记「实际发出的 URL」（变量已解析、参数已拼接）和参数表
    （`Result.Params/ParamsTotal/ParamsTrunc`）；批量记**各请求 URL 拼接成的一行一条**（最多 50 条 /
    16 KB，超出写「另有 N 个地址未记录」），参数表留空 —— 参数已在各自 URL 里。
    记录端由 `send` 调 `CapParams` 封顶（200 行 / 64 KB），显示端值单行 + Tooltip，别把大参数塞进历史文件。

31. **发送时参数不能重复拼**：界面会把参数同步进 URL，所以 `send` 追加参数前先看 URL 里
    是否已有同名同值（解码后比较），有就跳过 —— 否则会发出 `?page=2&page=2`。
    同名不同值仍各自保留（`tag=a` + 表里的 `tag=b` → 两个都在）。
    见 `internal/send/api_basic_test.go` 的 `TestParamsAlreadyInURLAreNotDuplicated`。

32. **MCP 多集合的解析与权限**：`mcpCollection` 按名字/目录/目录名匹配，**出现多个匹配一律报歧义**
    （不按「当前集合优先」猜 —— 同名集合会让同一个调用在不同时刻落到不同集合）。想要当前集合就
    **不传 `collection`**。权限分三层：`mcpRoots`（可见，影响 list/get）、`mcpWritable`（全局写开关）、
    `mcpReadOnly`（逐集合只读，存进 config 的 `readOnly`）。两层写校验都在 `write(...)` 包装器里做，
    新工具自动带上，别在 handler 里再漏一次。`list_collections` 每条带 `writable` 告诉 agent 能不能写。

33. **断言表达式只有四种写法**：`response.status === 200`（也接受 `==`/`>=`/`!=`）、
    `response.body contains "x"`（`response.text` 同义）、`response.json.a.b == 1`。
    其余一律丢给脚本引擎（bare 标识符如 `status == 200` 会报 ReferenceError 而不是通过），
    所以写断言不要凭直觉用裸名字。语法表见 `internal/send/api_basic_test.go` 的 `TestAssertionSyntax`。
    界面上的提示文案必须与引擎一致（曾写「可引用 res 与 bru」，而求值时只绑定 response）。

34. **集合树的三条口径**：
    - 启动时全部分支折叠（`collapseAtStartup`，展开状态只在本会话有效，不写入磁盘）
    - **搜索时命中的分支自动展开**，但只在当帧生效、不改 `treeOpen` —— 清空搜索必须回到
      用户原来的折叠状态。早先搜索不展开，折叠状态下的命中全藏在文件夹里，树看起来是空的
    - 重命名撞上已有名字要报错并保留两份（`RenameRequestFile` 的 `已存在` 分支），不能覆盖
    测试在 `internal/app/tree_func_test.go`；界面点菜单项要用 `tt.ChooseMenuItem`（菜单不在
    无障碍树里），弹窗确认按钮的可访问名是「确认+动作」，与工具栏同名按钮区分。

35. **Mock 的两层分工**：底栏的「Mock」项**打开总览**（不是 toggleMock —— 早先绑的是启停，
    点一下以为在看设置，结果把服务关了；状态点只负责显示是否在跑）。总览是**分组总览** —— 服务启停 + 所有集合按「已启用 / 未启用」分组、
    每行只有开关与请求数（`mockRootsByState` / `mockPanelGroup`）；空分组不画。同名集合的标签
    要用 `mockPanelLabel` 补目录名区分，否则开关与可访问名都指不清是哪一个。规则、延迟、响应体与路由预览在集合概览页的「Mock 设置」（`mockCollectionDialog`）里编辑，
    因为那些属于该集合。**清空 `Request.Mock` 保存时必须 `delete(rf.Extra, "mock")`** ——
    `SaveRequest` 的 Extra 继承自磁盘旧文件，只写不删会让「清除规则」重载后复活（respdoc 一直是这么做的）。

36. **同步与 Mock 同构的两层分工**：底栏「同步」打开**总览**（`syncPanel`），只列每个集合的
    开关 + 绑定状态（分组同 Mock：已启用 / 未启用）；服务器、项目、模式、令牌与执行按钮在
    集合概览的「同步设置」（`syncDialog`）里。关掉开关是真停：`autoSyncTick` 先看
    `syncRootEnabled`，详情页的执行按钮同时禁用，树徽标改为「同步已暂停」。
    **全局设置里没有同步页**（`settingsSectionLabels` 只有 外观/网络/本地/关于）——同步属于集合。

37. **字体只有一套**：界面与 PDF 共用 `internal/app/assets/HarmonyOS_Sans_SC_Regular.ttf`
    （HarmonyOS Sans SC 子集，约 7600 字，1.8 MB），由 `ui.RegisterFont` 注册、`applyUIFont`
    设为根字体；**不要按控件改 family**（`monospace` 的代码/编辑区除外）。子集缺生僻字时由
    系统字体回退；新增界面文案若含生僻字，`TestEmbeddedFontCoversUIStrings` 会先红。

38. **主布局是活动栏 + Split，不是写死宽度**：最左是固定 40 DIP 的活动栏（只有「集合 / 工具」），
    集合树与右侧工作区由 `ui.Split` 的 1 DIP 分隔条分开，树宽存 `a.sidebarWidth`（默认 190，
    范围 160–480，双击复位）；默认「40 + 190」比旧版 260 左栏更窄，把空间还给内容。品牌栏宽是
    `appActivityWidth + sidebarWidth - 8`（低于 236 时隐藏版本徽标），请求面板的可用宽度也按两者之和算。
    **不要再写死 `appSidebarWidth` 布局、另画竖线，或把工具塞进集合树**；工具列表必须
    `Justify(ui.Start)` 左对齐，图标 16/14、活动按钮 32×30。

39. **本地数据目录与端口走 `internal/channel`**：正式版 `api-doc-mygo`、开发版 `api-doc-mygo-dev`
    各有配置目录、默认 Mock（2027/2028）和 MCP（3010/3011）端口；窗口状态键、Cookie、会话、历史、
    草稿、MCP 配置和托盘 ID 也按通道分开。**不要再写死 `api-doc-mygo` 配置路径或 2027/3010 端口**，
    否则两版同机运行会互相读写配置或抢监听。新装默认 `MockEnabled=false`、`MCPEnabled=false`。
    通道识别还包括 `MYGO_ENV=development`（`mygo dev` 自动设置）；开发版版本号统一由
    `channel.Version` 追加 `-dev`，品牌名保持 `api-doc-mygo`，不要另写一套。

40. **PowerShell 脚本固定 UTF-8 with BOM + CRLF**：Windows PowerShell 5.1 在无 BOM 时按
    ANSI 代码页解析，中文会吞掉引号并报 `ParserError`。`scripts/build-windows.ps1` 由
    `TestWindowsBuildScriptEncoding` 守住，编辑器另存时不要去掉 BOM 或改成 LF。

## 集合目录格式（外部契约，改动要同步文档）

```text
<root>/opencollection.yml            info.name + opencollection 版本（缺这个文件即不是集合）
<root>/folder.yml                    根目录显示名（可选）
<root>/<分组>/folder.yml             info.name / info.type=folder / info.seq
<root>/<分组>/<请求>.yml             info.name / type=http / seq，加上 http、auth、
                                     vars.pre-request、script、assert、docs、settings
<root>/environments/<env>.yml        vars[]（name / value / description / enabled）
<root>/environments/<env>.secrets.yml  secrets{name: value}（加载时合入环境，不写回）
<root>/docs/*.md                     文档（frontmatter uid/name/seq + 正文）
<root>/assets/                       跳过，不当作分组
```

`loadCollection` 只接受 `info.type` 为空或 `http` 的请求文件；`.md` 是文档，其余 `.yml` 才按请求尝试。

## 测试约定

- 三层：行为（`send`/`resolve`/`loadCollection`）、UI（`ui.NewTester` + `Click`/`Type`/`RightClick`）、
  磁盘 round-trip（`t.TempDir()` 写盘 → 重载断言）。
- UI 断言前先 `tt.Frame()`；`tt.Find`/`tt.Click` 用的是 `Label` 文案，改文案会连带改测试。
- 发送测试用 `httptest` 或 `newMockServer("127.0.0.1:0")`，**不要绑固定 2027**（本机可能已被占用）。
- 主题/颜色相关改动要同时覆盖 light 与 dark（参考 `theme_test.go`）。
- 会话记忆相关用例用 `t.Setenv("XDG_CONFIG_HOME", t.TempDir())`，不要读写真实用户配置目录。
- 改完跑 `gofmt -l .`、`go vet ./...`、`go test ./...`、`go tool mygo vet .`。
- 真窗口（托盘、无边框拖动、窗口图标、GPU 观感）**只在用户明确要求时**验证，并如实说明
  验到哪一步：单测 / 无头 Tester / 真窗口，三者不要混着说。

## 与其它仓库的关系

| 仓库 | 关系 |
|---|---|
| `api-doc-go` | 服务端 + Web 前端，集合格式的最终定义方 |
| `api-doc-go-client` | Wails 桌面客户端，本项目的对照基线 |
| `api-doc-go-viva` | Viva 原生 GPU 绘制验证版，树键/滚动/弹窗规范可互相参考 |
| `api-doc-go-share` | 共享集合文件类型；本项目通过 `internal/explorer` 使用 v0.15.3 |
| `goja` | 请求脚本与 JS 断言运行时，见 `internal/scripts` |
| `mygo` | 上游框架，v0.11.1（见 `go.mod`）；本地源码/示例/文档在 `../mygo`（若存在），否则查 GitHub 与 `.agents/skills/` |

## 提交前检查清单

1. `gofmt -l .` 为空；
2. `go build ./... && go vet ./... && go test ./...` 通过；
3. `go tool mygo vet .` 无告警；
4. 新增交互有 `Label` 与至少一条测试；
5. 没有提交 `.mygo/`、`build/`、`api-doc-mygo` 二进制、临时集合或截图；
6. 两处 skills 别混：`.agents/skills/` 是上游 mygo 拷来的，**只读、不要改**；
   `skills/` 是本仓库自己的 UI 流程 skill，**改了 UI 约定必须同步更新它**；
7. 新增/拆分文件符合 [`doc/api-doc-mygo设计文档/代码结构规范.md`](doc/api-doc-mygo设计文档/代码结构规范.md)：有域前缀、单文件 ≤ 900 行、
   领域层不 import `internal/app`（`bash scripts/static.sh` 的 import direction / file size / root is entry only 三段）。
   注意该规范 §4 有张「谁在守这些约束」表：**不 import 根包是编译器保证的，别再加检查**；
   领域层不 import `app` 则是 `static.sh` 兜底 —— 编译器只拦导入环，不拦方向。
8. 新增的注释都是「为什么」，没有逐行复述代码在做什么；
9. 改过的文档通读一遍：没有行话、没有对比句（「原来是 A 现在是 B」「与 X 一致」）、
   同一个概念只用一个词。
