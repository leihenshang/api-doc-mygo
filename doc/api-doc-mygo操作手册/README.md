# api-doc-mygo 操作手册

> 给在本仓库工作的人和 AI：怎么做、不能怎么做、为什么。
> 开工前读本页；被纠正或返工后，把结论写进当天 `YYYYMMDD.md`，稳定规则回填 `硬规则.md` 或本页。

## 开工前（5 分钟）

1. `git status --short`、`git log -5 --oneline`：看清上一轮改动，别覆盖未提交内容。
2. 读根 `AGENTS.md`，动代码前看 [`硬规则.md`](硬规则.md) 里相关的几节；涉及界面再读
   `ui设计/01-对话框与操作框设计规范.md`、`02-MyGO通用UI基线规范.md` 和
   `.agents/skills/mygo-maintenance/SKILL.md`。
3. 代码落点看 [`代码结构规范.md`](../api-doc-mygo设计文档/代码结构规范.md)，
   查上游 API 看本页「[上游资料](#上游资料与-skills)」，
   门禁怎么跑看本页「[门禁与检查](#门禁与检查)」。
   拿到的是一句话需求时，先按 [`需求到交付流程.md`](需求到交付流程.md) 写五行改动卡再动手。
4. 翻本目录最新的 `YYYYMMDD.md`（最近踩过的坑）；需求有歧义先看源码与测试，再问，不猜。
5. 事实优先级：**源码 > 测试 > 规格文档 > 注释 > 记忆**。文档与代码冲突时先查源码。

## 文档分工

| 文件 | 管什么 |
|---|---|
| `README.md` | 本页：开工流程、文档分工、门禁与检查、上游资料、提交前检查 |
| [`硬规则.md`](硬规则.md) | 会 panic / 丢数据 / 返工的硬约束全文（界面、数据、发送、历史、MCP、其它） |
| [`需求到交付流程.md`](需求到交付流程.md) | 一句话需求怎么变成不弄坏旧功能的改动：五行改动卡、什么时候先写方案、什么时候算完成 |
| 主题命名的复盘文件 | 当天的坑与修正（现象 → 根因 → 改法 → 验证），文件名说清讲什么 |

## 提交前检查

- [ ] `git status` 只包含本次改动；`gofmt` 已跑
- [ ] 已按「门禁分级」跑完对应那一档：默认 `bash scripts/check.sh` 全绿，发布级 `FORCE=1 CROSS=1` 全绿
- [ ] 新增/删除的 `T()` 词条已同步；新增 UI 控件有 `Label`
- [ ] 改布局已人工看过 golden PNG，只更新受影响的基线
- [ ] 改持久化已补 round-trip；改共享状态已跑 `-race`
- [ ] 提交信息说明「改了什么 + 为什么」，不要只写「优化」

---

## 门禁与检查

> 跑哪一档由改动碰到的路径决定，不用问人，也不看改动大小。默认全量，只有白名单路径降档。

### 门禁分级

默认跑 `bash scripts/check.sh`（本机约 46 秒）。只有改动**只**落在下面白名单里才降档；
只要有一个文件不在白名单里，就按最严的那一档跑。拿不准往上取一档。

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

`bash scripts/focus.sh 关键字` 只用于内循环，永远不算完成判定。

### 一条命令，两组检查

```bash
bash scripts/check.sh --compile  # 白名单路径的完成检查：只编译，不跑测试
bash scripts/check.sh            # 默认完成判定：全量，改了什么查什么
FORCE=1 bash scripts/check.sh    # 发布前 / CI / 刚 clone：忽略内容戳，全量重跑
SKIP_RACE=1 bash scripts/check.sh # 赶时间：跳 race，且不写 go 戳
bash scripts/static.sh           # 只跑静态组
bash scripts/focus.sh <模式>     # 内循环，非完成判定
```

`check.sh` 用内容哈希戳（`.mygo/gate/`，已 gitignore）记住上次全绿时的内容，没变就跳过并打印
`==> ... (unchanged since last green run)`。哈希里混入 `go version`，换 Go 版本也会重跑。

| 组 | 查什么 | 重跑条件 |
|---|---|---|
| static | gofmt、TODO/FIXME、import 方向、900 行上限、根目录只放入口、i18n 两级门禁、文档数字一致 | 任一被跟踪文件变化（含文档） |
| go | build、test（含 E2E 与截图基线）、race、mygo vet（内部先跑一遍 `go vet ./...`）、设置分区基线 | Go 源码、`go.mod`/`go.sum`、`testdata/`、`scripts/` 变化 |

五步并行：build、test、race、mygo vet、settings golden 互不依赖；失败只打印失败那一步的日志尾部。
`go vet` 不单列一步，它已经在 `mygo vet` 里。

### 按改动选命令

| 你要做的事 | 命令 | 本机实测（12 核） |
|---|---|---|
| 没改，只确认还绿 | `bash scripts/check.sh` | 0.3s |
| 改设计文档 / 规范 / README | 不用跑门禁 | 通读确认前后规则一致即可 |
| 改任务清单或中英文案 | `bash scripts/check.sh` | 3.8s（static 的数字与文案检查真会读这些文件） |
| 只改 `internal/fields` | `bash scripts/check.sh --compile` | 几秒（只确认编译通过） |
| 改任何其它 Go 代码 / 修 bug / 重构 | `bash scripts/check.sh` | 46s（test 与 race 并行） |
| 发布前、升级 mygo、动外部约定 | `FORCE=1 CROSS=1 bash scripts/check.sh` | 全量加三平台编译与 vet，冷约 2 分钟 |
| 只改一张截图基线 | `bash scripts/check.sh` | 重跑 go 组并比对 PNG |
| 小改动边改边试 | `bash scripts/focus.sh CollectionMenu` | 4–12s（**非完成判定**） |
| 本地快跑 | `SKIP_RACE=1 bash scripts/check.sh` | 25s（不写戳，下次补） |
| 只跑 race | `bash scripts/race.sh` | 冷 31s / 热 12s |
| 只跑截图基线 | `go test -run TestGoldenScreens ./internal/app` | 命中缓存 1.5s |
| 重建基线 | `UPDATE_GOLDEN=1 go test -run TestGoldenScreens ./internal/app` | 8s，**必须人工看 PNG** |
| 只跑设置分区基线 | `SETTINGS_GOLDEN=1 go test -count=1 -run TestSettingsSectionGolden ./internal/app` | 约 4s |
| 重建设置分区基线 | `SETTINGS_GOLDEN_UPDATE=1 go test -run TestSettingsSectionGolden ./internal/app` | 约 8s，**必须人工看 PNG** |

### 截图基线对照表

`testdata/golden/` 共 108 张：27 个场景 × 2 个窗口尺寸（800×520、1440×900）× 明暗两套。
改界面之前先查这张表，只重录受影响的场景；重录后必须人工看 PNG。

前 23 个场景定义在 `internal/app/golden_test.go` 的 `goldenCases()`，共 92 张，`go test` 默认会校验。
后 4 个是设置页的四个分区，定义在 `internal/app/dialogs_settings_golden_test.go` 的
`settingsGoldenSections`，共 16 张；`TestSettingsSectionGolden` 自己默认跳过，
由 `scripts/check.sh` 的 `settings golden` 一步带 `SETTINGS_GOLDEN=1` 校验。

| 场景 | 打开什么 | 主要覆盖 |
|---|---|---|
| `welcome` | 没有打开集合 | `view_welcome.go` |
| `overview` | 集合概览 | `view_overview.go` |
| `request` | 请求编辑页 | `view_request*.go`、`table_cells.go` |
| `response` | 发送后的响应区 | `view_response*.go` |
| `find` | 响应查找条 | `find_ui.go`、`view_response.go` |
| `bulk` | 批量编辑 | `view_request_bulk.go` |
| `docgen` | 接口文档生成 | `docgen.go`、`view_request_respdoc.go` |
| `settings` | 设置窗默认页 | `dialogs_settings*.go` |
| `settings-appearance`、`settings-network`、`settings-local`、`settings-about` | 设置窗四个分区 | `dialogs_settings_panes.go` |
| `sync` | 同步面板 | `view_sync*.go` |
| `history`、`history-batch` | 历史弹窗两种选中 | `dialogs_history*.go` |
| `mcp` | MCP 面板 | `view_mcp.go` |
| `env` | 环境管理 | `dialogs_env.go` |
| `runner` | 批量运行 | `view_runner.go` |
| `trash` | 回收站 | `view_trash.go` |
| `transfer` | 导入导出 | `view_transfer.go` |
| `mock`、`mock-settings` | Mock 面板与集合级 Mock 设置 | `view_mock.go` |
| `cookiejar` | Cookie 罐 | `view_cookies.go` |
| `share` | 分享链接 | `view_share.go` |
| `palette` | 命令面板 | `app_palette.go`、`dialogs_palette.go` |
| `about`、`shortcuts` | 关于与快捷键 | `dialogs_settings_panes.go`、`dialogs.go` |

### 改设计文档不用跑门禁

static 组会被任何文件变化触发，是因为它按全仓库内容算哈希；但「触发重跑」不等于「检查覆盖了改动」。
它实际读的只有三类文件：`.go` 源码（gofmt、残留标记、包结构、行数）、`internal/i18n/locale_en.go`
与源码里的 `T("…")` 文案、任务清单目录下的数字和「当前建议」。

设计文档、规范、操作手册、README 都不在里面。改这些文件跑门禁，结果只说明代码没被带坏，
不能说明文档写对了；验证方式是通读全文，确认前后规则不打架、旧说法已删干净。

只有两种文档改动要跑 static：改了任务清单目录里的数字或建议段落，或改了界面文案
（含英文表）。这两种会真的被上面那些检查读到。

`focus.sh` 用 `-run` 跑匹配用例，把内循环从 ~46s 压到 ~12s，但看不见 static 与跨包影响。
所以它只用于边改边试，不是完成判定；完成判定按上面的「门禁分级」。

判据是「能影响到什么」，不是行数：`一行代码 + 一处文案 + 一张基线` 行数很短但横跨三组；
纯删除的大文件可能只影响一个包。`focus.sh` 自己会打印「这不是完成判定」，
遇到模式写错导致 0 个用例时以退出码 2 报错（`go test` 此时返回 0）。

### 两个容易误解的点

- **截图基线不需要 `-count=1`**：Go 测试缓存会哈希测试读过的文件；改一张 PNG 缓存即失效。
  基线检查已并回 `go test ./...`，不再单列（单列每跑一次白付 7s）。
- **分组由内容决定，不由人声明**：`check.sh` 不提供 `--ui`/`--fix` 参数，标签打错就漏检；
  跑哪一档按「门禁分级」的路径表判断，不由改动大小决定，也不由谁要求决定。

### 失败时怎么读输出

| 输出 | 含义 | 先看哪 |
|---|---|---|
| `==> static failed` | gofmt / 标记 / 结构 / i18n / 文档数字有一项不过 | 具体报错行；i18n 会列缺哪些词条 |
| `==> build failed` | 编译不过（含测试文件） | 报错的文件:行 |
| `==> test failed` | 用例失败（含 E2E 与截图基线） | 日志尾部 40 行；基线会写 `x% of pixels differ` 或尺寸不符 |
| `==> race failed` → `race shard N (tests a-b) failed` | 竞态失败，N 是分片号、`a-b` 是该片用例名区间 | 该片日志，用 `-run` 复现单条 |
| `==> settings golden failed` | 设置页四个分区的 16 张基线有一张不符 | 日志里的场景名；对照本页「截图基线对照表」判断是哪个分区 |
| `==> mygo vet failed` | `go vet ./...` 或 mygo 的界面模型检查有告警 | 日志里的文件:行；界面模型的告警会写清是哪一类写法 |
| `(unchanged since last green run)` | 与上次全绿内容一致，跳过 | 想强制重跑用 `FORCE=1` |

失败不会留下绿戳：失败的 go 组会删掉 `.mygo/gate/go`，下次一定重跑。

### 戳怎么工作

- 位置 `.mygo/gate/{static,go,race-tests}`，已 gitignore；内容是文件哈希 + Go 版本，
  `race-tests` 另存 `internal/app` 用例清单。
- 只在整组通过后写；`SKIP_RACE=1` 不写 go 戳；删目录、换分支、改文件都会重跑。
- 新克隆没有戳，第一次必然全跑——这是期望行为，CI 也一样。戳不校验字体、时区、工具链，换环境用 `FORCE=1`。

### 新增检查 / 用例怎么接入

| 加了什么 | 要不要动手 | 说明 |
|---|---|---|
| 新测试用例 | 不用 | `go test ./...` 自动带上；race 分片从 `go test -list` 取名单 |
| 截图基线场景 | 不用 | 加到 `goldenCases()`，`UPDATE_GOLDEN=1` 生成并人工复核 |
| 设置页分区基线 | 要 | 加到 `settingsGoldenSections`，`SETTINGS_GOLDEN_UPDATE=1` 生成并人工复核；`check.sh` 的 `settings golden` 一步自动带上 |
| 新的静态规则 | 要 | 写进 `scripts/static.sh`，并在上方「一条命令，两组检查」的表里登记 |
| 新的 Go 目录/包 | 不用 | 文件行数门禁覆盖全部非测试源文件 |
| 新的并发代码 | 要 | 补一条能在 `-race` 下暴露问题的用例 |

### 已知取舍

- race 分片默认 6（按 `nproc` 收敛，`RACE_SHARDS` 可覆盖）；`shard-test.sh` 默认 `min(核数, 4)`。
  分得太碎会因重复加载 64MB 测试二进制变慢；`go test -list` 清单按源码哈希缓存。
- test 步不再分片：再省 ~8s 但失败日志会碎裂，而这一步最需要可读输出。
- `SKIP_RACE=1` 只用于「马上会再跑全量」的场景，不能长期掩盖问题。
- 上面耗时都是本机 12 核实测；改门禁后重新测一遍再改数字。

---

## 上游资料与 skills

用 MyGo 的 API 之前先查这里，别凭印象猜。猜错的 API 编译不过还算轻的，猜对了名字但语义不对，
要等跑起来才发现。

### 到哪查

| 资料 | 位置 |
|---|---|
| MyGo 仓库 | https://github.com/egoist/mygo |
| 本地源码 | `../mygo`（兄弟目录）。存在就用它，最权威 |
| 英文文档 | 仓库内 `docs/`：`architecture.md` 必读；`ui/` 下各组件文档；`ui/testing.md` 讲 `ui.Tester` |
| 中文文档 | 仓库内 `docs-zh/`（不含 `architecture.md`，其余基本对应） |
| 组件清单 | `go doc github.com/egoist/mygo/ui`。里面没有的符号就是不存在，不用再试 |

查的顺序：本地 `../mygo` 存在就用本地源码；不存在就读 `.agents/skills/` 里的两份技能；
再不够就到 GitHub 仓库看对应路径。

### 示例

本地 `../mygo` 存在时在 `../mygo/examples/` 下，否则到 GitHub 的 `examples/` 看。
与本项目最贴近的几个：

- `gallery`：原生界面组件巡览，认控件从这开始
- `code-editor`：代码编辑器与 diff。本项目的地址栏高亮、文档源码模式都用 `ui/editor`
- `documents`：文档类应用骨架；同类的还有 `notes`、`markdown-chat`、`text-buffer`
- `tabs`、`context-menu`、`drag-drop`、`clipboard`、`frameless`、`menubar-native`、`todo`

### 两处 skills 不要混

`.agents/skills/` 是上游 mygo 随版本拷进来的，只读，不要就地改。升级 mygo 后重新拷贝。
里面两个：`mygo-maintenance` 讲界面生命周期、身份绑定、线程、`ui.NewTester`、`go tool mygo vet`、
升级迁移；`mygo-native-modules` 讲原生模块——本项目目前没有任何原生模块目录，暂时用不上，但保留着别删。

`skills/` 是本仓库自己的，可以改。里面三个：`ui-to-native-delivery`（界面改动的交付流程与规格模板）、
`native-ui-contract-test`（语义/几何/视觉三层契约测试怎么写）、`html-visual-mock`（单文件 HTML 原型）。
界面相关的约定就落在这三个里，改了约定要同步它们，否则下次生成规格和测试会照旧结论走。
