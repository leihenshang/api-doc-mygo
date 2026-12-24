# mygo 客户端移除应用级全局变量（保留环境/集合/分组/请求级）分析及交付报告

**日期**：2026-12-24
**工作流**：工作流 1 · 综合代码审查（含架构影响评估、测试覆盖评估与实施验证）
**参与成员**：Cody（代码审查师）、Tessa（测试专家）；主理人 甄宇航 汇编
**代码仓库**：`/home/zq-deepin/my-project/api-doc-go/api-doc-mygo`（改动未提交）

---

## 📌 TL;DR（执行摘要，3-5 行）

- 整体结论：mygo 客户端的应用级全局变量（`globals.yml` / `Request.Globals` / `Collection.Globals` / 解析 globals 层 / UI 入口 / MCP `get_globals,set_globals` / 同步 `scope=3` 处理）已完整移除；**保留请求、分组、集合、环境四级变量**，优先级为 `请求 > 分组 > 集合 > 环境 > 内置 > 默认值`。
- 严重度分布：🔴严重 0 项 / 🟠高 0 项 / 🟡中 0 项 / 🟢低 2 项（均已处理或归档说明）。
- 阻塞 / 非阻塞：无阻塞项；Cody 实现复核 PASS，Tessa 独立回归验证 PASS；`FORCE=1 bash scripts/check.sh` 全绿（888 测试 / race / `mygo vet` / static）。
- 主要改动：删除 4 个实现/测试文件，改造 model/store/send/app/sync/MCP/i18n/CLI/import-export 共 30+ 文件；env、mcp 共 8 张基线重录；README/用户手册/代码规范/同步设计文档同步更新。

---

## 🎯 核心结论卡片

| 项目 | 内容 |
|------|------|
| 整体评级 | 🟢 通过（可交付） |
| 阻塞项数量 | 0 |
| 关键行动项 | 4 条 |
| 建议下一步 | 复核 diff 后提交；同步关闭旧全局相关任务项/后续可选清理历史任务文档 |

---

## 🧹 分析结论：可移除 / 必须保留 / 兼容处理

### A. 可整块移除（已删）

| 模块 | 文件 / 符号 | 说明 |
|------|-------------|------|
| 全局变量存储 | `internal/store/globals.go`（`GlobalsPath`、`LoadGlobalsFromDisk`、`SaveGlobals`、`UpsertGlobal`） | 只为应用级全局变量服务，无其他调用方 |
| 全局变量动作 | `internal/app/globals_actions.go`（`reloadGlobals`、`globalValue`） | 环境弹窗「刷新」与悬停来源使用，移除后无调用 |
| 模型字段 | `internal/model/request.go`：`Request.Globals`、`Collection.Globals` 及 `Clone` 赋值 | 非磁盘请求字段，只做镜像传递 |
| 变量解析层 | `internal/send/client.go`：`ResolveWith`、`ResolveKVsWith`、`resolveValueWith`、`scopeLayers.globals`、`ResolveWithScopes/ResolveKVsWithScopes/ResolveForRequest/ResolveKVsForRequest` 的 `globals` 参数 | 保留 `Resolve > ResolveWithScopes > ...`，现为请求 > 分组 > 集合 > 环境 > 内置 |
| UI | `dialogs_env.go` 的 `envGlobals` 块与调用；`status_bar.go` 的 `HasGlobals` 与底栏「全局变量」入口 | 环境弹窗/状态栏不再出现全局变量 |
| 同步 | `sync_payload_apply.go` 的 `scope=3` upsert 分支与全局删除分支；`sync_deletes.go` 的 `col.Globals` live 判断与 `recordMissingGlobalDeletes`；`sync_engine.go` 调用；`sync_delete_helpers.go` 的 `deleteGlobalVariableForSync` | 旧服务端 `scope=3` 条目安全跳过 |
| MCP | `mcp_tools.go` 的 `get_globals`、`set_globals`；`mcpToolCount` 43 → **41** | 不再暴露写入/读取全局变量工具 |
| i18n | `locale_en.go` 11 个仅属于全局变量的 key | 静态 i18n stale 检查必需 |
| 测试 | `globals_test.go`、`globals_misc_test.go`（拆分保留 `readme_lifecycle_test.go` 两个无关用例） | 替换为 `globals_removed_test.go` 回归 |

### B. 必须保留（不变）

- **变量层级功能**：请求变量（`Request.Vars`）、分组变量（`Folder.Settings.Vars` / `Request.FolderVars`）、集合变量（`Collection.Settings.Vars` / `Request.CollectionVars`）、环境变量（`Environment.Vars/Secrets`）；解析、悬停、补全、发送（HTTP/SSE/WS/gRPC）与代码生成均保留四层链路。
- **共享契约兼容**：`GlobalCursor`（`model/sync_binding.go`、`syncing.State`、`sync_poll.go`、`sync_pull.go`）、`pending_global_count`、`syncapi`/`varx` 不升包不改；旧 `.sync.json` 与旧服务端仍可正常轮询/拉取。
- **误报保留**：TLS「跟随全局」/「全局：校验」设置、MCP 写开关 `mcpWritable`/`global-write-off`、集合诊断中的兼容字段，均不是应用级变量。

### C. 兼容决策（旧数据/旧服务端）

| 场景 | 行为 |
|------|------|
| 旧集合根目录存在 `globals.yml/yaml` | 加载时忽略（不读、**不删原文件**、不成为请求；`collection.go:444-451`）；子目录同名请求仍是正常请求 |
| 旧服务端拉取 `scope=3` upsert / delete | upsert `Skipped++` 不写盘不记跟踪；delete `scope=3` 或 `uid` 无冒号时清 pending/`clearDeletedRecord` 后跳过，不误删环境变量 |
| 旧待删/跟踪记录 | `pushDeletes` 跳过无冒号 `variable` 待删并清 `Pushed`/`Revs`/pending；`sync_deletes.go`/`sync_push.go` 保留 `global:` 标记清理兼容 |
| 根 `globals.yml` 明文/密文旧文件 | raw 导出与目录导入/ZIP 导入不再复制；`packageSkipNormalize` 仅对根级忽略，嵌套同名请求正常归一化（新 UID） |
| 无 `EnvUID` 的变量（scope=1/2 项目通用变量） | 守卫 `p.EnvUID == ""` 跳过：客户端没有该存储桶，旧代码可能误匹配空 UID 环境；带环境变量（`EnvUID` 非空）不受影响 |
| `GlobalCursor` | 保留兼容字段与同步游标推进逻辑；服务端恒 0 时无影响，旧服务端前进时触发一次拉取且 scope=3 被跳过，不死循环 |

---

## 🔍 审查发现与修复（按严重度排序）

| # | 严重度 | 类别 | 位置 | 问题 / 发现 | 处理 | 来源 |
|---|--------|------|------|-------------|------|------|
| 1 | 🟡中 | 导入白名单 | `store/import_package.go:234` | 误删 `globals.yml/yaml` 白名单会让旧包根全局文件被规范化成请求并写 `meta.uid: request-*` | 恢复根级白名单并仅根级忽略；嵌套 `sub/globals.yml` 正常请求仍归一化新 UID；补 store 测试 | Cody |
| 2 | 🟡中 | 加载器 | `store/collection.go:449-454` | 旧根 `globals.yml` 的 `info.type` 为空会被当作 http 请求加载成假请求 | `folderPath==""` 时按文件名跳过 `globals.yml/yaml`（保留原文件），补 `TestNestedRequestNamedGlobalsStillLoads` 与加载回归 | Cody |
| 3 | 🟡中 | 同步 | `sync_payload_apply.go:449,531` | 仅 `rep.Skipped++` 会残留旧待删/跟踪键，旧 `scope=3`/脏数据可能被当成环境变量或后续误推删除 | 旧删除分支先 `dropPendingDelete` + `clearDeletedRecord` 再 skip；`pushDeletes` 过滤并清旧 global pending；加 `EnvUID==""` 守卫；补 `TestStaleGlobalRecordDoesNotPushDelete` | Cody / Tessa |
| 4 | 🟢低 | i18n | `locale_en.go` | 移除调用后 11 条英文变 stale，静态门禁会挂 | 删除 11 key；`TestEnglishTableHasNoStaleKeys` / `TestNoMissingEnglishEntries` 通过 | Tessa |
| 5 | 🟢低 | 文档 | `同步与冲突处理.md`、`同步与冲突处理-实现细节.md`、`README.md`、`集合目录格式.md`、`代码结构规范.md`、竞品调研 | 活跃设计文档仍把全局变量写成现役能力；MCP 工具数 42/40 | 已按移除后口径更新（旧 scope=3/GlobalCursor 标兼容；工具数统一 41；四级优先级）；历史任务/测试记录归档保留 | Cody / Tessa |

> 说明：历史任务清单与历史审核/测试记录仍保留旧功能文字与旧测试名（归档性质）；不影响构建与 docgate 数字校验，未做大规模改写。

---

## 🏗️ 架构影响评估

- 变量解析链从 6 层收敛为 4 层（请求 > 分组 > 集合 > 环境 > 内置 > 默认值），无新增状态与持久化格式；所有发送入口（HTTP/SSE/WS/gRPC/代码生成/curl 导出）统一走 `ResolveWithScopes` 5 参数版本。
- 数据模型去除纯运行时镜像字段 `Globals`，集合磁盘格式不变（旧 `globals.yml` 留盘但不加载）；同步增量/轮询的数据结构不变，`GlobalCursor` 作为兼容游标保留。
- MCP 工具数 43 → 41，`mcpToolCount` 仍为唯一事实来源，面板文案随常量自动更新。
- 导入导出与 CLI 扫描统一忽略根级旧 `globals.yml/yaml`，嵌套同名合法请求不受影响。

---

## 🧪 测试覆盖评估

- 删除/改写的测试：`env_review_test.go`（旧 `globals.yml` 不参与发送/悬停、请求>环境）；`scope_vars_test.go`（四层顺序与发送）；`grpc_review_test.go`（分层解析）；`urlhighlight_test.go`（env→缺失→request）；`bugfix_20261215_test.go`（SSE env/request）；`sync_test.go`（defaults Applied=1/Skipped=1、不写 globals.yml）；`sync_delete_propagation_test.go`（env/变量/空组删除保留，新增旧 `global:` pending 不推送清理）；`skill_status_env_reload_test.go`（状态栏/环境弹窗无全局入口）；`globals_removed_test.go`（旧文件加载忽略、不成为请求、弹窗/状态栏无泄漏、MCP 41 无旧工具、嵌套同名请求正常）；`store/import_package_test.go`（raw 导出/目录/ZIP 导入跳过根 globals、嵌套同名请求归一化新 UID）。
- Golden：仅 `env-{compact,wide}-{light,dark}.png` 与 `mcp-{compact,wide}-{light,dark}.png` 8 张更新并人工查看（环境弹窗无全局变量块，MCP 面板显示 41 个工具）；其它基线未动。
- 门禁：`FORCE=1 bash scripts/check.sh` 全绿：static ok / build ok / vet ok / test 全分片通过 / race **888 tests** / `mygo vet` ok（约 77s）。
- 独立验证（Tessa）：四层解析/悬停/补全/发送、环境弹窗交互（新增/删除/敏感/排序/保存）、MCP 41 与旧名 JSON-RPC 报错 `-32602`、MCP 环境 CRUD、同步 scope=3/老 pending/旧 state 三种响应、导入导出嵌套同名、`.sync.json` 旧字段均通过；无阻塞项。

---

## ✅ 行动清单（按优先级排序）

| # | 行动 | 负责角色 | 紧急度 | 预期完成 |
|---|------|---------|--------|---------|
| 1 | 复核 `git diff` 后提交：删除的 4 个文件已 `git rm` 暂存，其余修改/新增 `globals_removed_test.go`、`readme_lifecycle_test.go`、`import_package_test.go` 与 8 张 golden 待加入 | 开发负责人 | P0 | 本次提交 |
| 2 | 提交说明注明旧 `globals.yml`、旧 `scope=3`、旧 `GlobalCursor`/`global:` 兼容策略与 41 个 MCP 工具 | 开发负责人 | P0 | 本次提交 |
| 3 | 真机冒烟：四层变量发送/悬停、环境弹窗 CRUD、MCP `tools/list` 41、旧集合目录含 `globals.yml` 打开无报错且文件保留 | 测试/QA | P0 | 发版前 |
| 4 | 可选清理：历史任务清单/测试记录中旧功能与旧测试名归档标注；后续若需要支持项目通用/请求级变量同步再单独设计存储桶 | 文档/架构 | P2 | 后续排期 |

---

## ⚠️ 待完善 / 已知局限

- 历史任务清单与旧审核/测试记录仍包含全局变量旧描述和旧测试名（归档，不影响功能与门禁）。
- 旧 `scope=1/2` 但 `EnvUID=""` 的变量（服务端项目通用变量/请求级变量同步）客户端仍无对应存储桶，统一跳过（与移除前有效行为一致，现加明确守卫避免误写空 UID 环境）。
- 旧版本遗留在 `.sync-deletes.json`/`Pushed`/`Revs` 的 `global` 记录只在下一轮同步时清理；本地旧 `globals.yml/yaml` 保留不主动删除（避免用户数据意外丢失），但不再读取/导出/导入。

---

## 📚 数据来源 & 成员产出索引

- Cody（代码审查师）：可移除/需改造/需保留清单、实现复核与文档/兼容风险复核（含 `EnvUID` 服务端契约确认、导入白名单/加载器/legacy delete 缺口）。
- Tessa（测试专家）：11 个测试文件逐项处置盘点、测试矩阵与静态门禁映射；独立回归实测通过（探针全部删除，无残留）。
- 主理人甄宇航（工程督导）落地代码：`internal/model/request.go`、`model.go`、`store/collection.go`、`store/import_package.go`、`store/export_raw.go`、`app/dialogs_env.go`、`app/status_bar.go`、`app/sync_payload_apply.go`、`app/sync_deletes.go`、`app/sync_delete_helpers.go`、`app/sync_push.go`、`app/sync_engine.go`、`app/mcp_tools.go`、`app/view_request.go`、`app/view_codegen.go`、`app/grpc_client.go`、`app/send_bridge.go`、`app/store_bridge.go`、`send/client.go`、`send/client_send.go`、`send/stream_client.go`、`i18n/locale_en.go`、`cmd/apidocctl/main.go`、`cmd/mcpserver/main.go`；测试 `globals_removed_test.go`、`readme_lifecycle_test.go`、`import_package_test.go` 及 9 个改写测试；文档 README/集合目录格式/结构规范/同步两篇设计文档/竞品调研/待移除文档执行状态；`testdata/golden/{env,mcp}-*.png` 8 张。

---

> 本报告由工程保障团队 AI 协作生成，关键决策请由人类工程负责人复核。
