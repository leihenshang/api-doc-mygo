# api-doc-mygo 三方向优化任务清单

**日期**：2026-12-27
**场景**：代码分析（运行效率 / 安全 / 可扩展性优化任务清单，结合 mygo beta.17 maintenance skill）
**参与成员**：安全官（安全）+ 调查员（运行效率）+ 产品评审员（可扩展性）
**代码基线**：`api-doc-mygo` HEAD `99e018e`（`github.com/egoist/mygo v1.0.0-beta.17`，Go 1.27.4）
**详细信息清单**：`doc/api-doc-mygo优化记录/代码审核/20261227/三方向优化任务清单.md`

---

## 📌 TL;DR（执行摘要）

- 整体结论：🟡 条件通过——现有功能可用，但存在 2 条应立即修的效率/扩展性问题和 10 条近期应修的 P1，其中 3 条是真实安全缺口。
- 共 21 条经代码核实的优化项：**P0 2 条 / P1 10 条 / P2 9 条**（运行效率 7、安全 7、可扩展性 7）。
- 最影响用户的两条：① 共享后台队列只有 2 个槽，被 SSE/WebSocket 长连接占满后，第三个请求发不出去、文件监听重载和周期同步探测全部排队；② 安全三项：Cookie 跨域注入、文档图片引用越出集合目录并可被同步上传、MCP 令牌由时间戳生成且空令牌放行。
- 每条都有 `文件:行号`、代码事实、改法与验证方式；旧审核中已修复的条目均已核对，未重复列入。

---

## 🎯 核心结论卡片

| 项目 | 内容 |
|------|------|
| Go / No-Go | 🟡 条件 Go（分析完成，进入排期修复） |
| 严重度分布 | 🔴 P0 ×2 / 🟠 P1 ×10 / 🟡 P2 ×9 |
| 方向分布 | 运行效率 7 条、安全 7 条、可扩展性 7 条 |
| 关键行动项 | 21 条（P0 立即 2 条、P1 近期 10 条、P2 排期 9 条） |
| 建议负责人 | 运行效率/安全 → 发送与服务端边界、编辑器；可扩展性 → `internal/app` 结构整理 |

---

## 1. 各成员核心结论

### 🔧 调查员（运行效率）

- 核心判断：主线程阻塞与每帧重复拷贝是主要浪费。最严重的是 `jobs.New(2)` 共享队列被 SSE/WebSocket 长连接占满（实测第三个任务不启动）；其次是 JSON 编辑器每帧把整段正文 `Buffer.String()` 复制一遍（约 27µs/200KB 每帧）、文档分屏滚动每帧复制三遍正文、历史记录在主线程序列化整段响应正文且 4MiB 读取截断会导致后续历史静默丢失、导入导出整段 IO 在主线程同步跑。
- 关键建议：长连接用单独队列；编辑器同步改用 `Buffer.Version()`（`mdeditor` 已是正确写法）；历史正文截断并把序列化移出主线程；导入导出搬进后台队列；查找缓存小写正文与匹配结果；同步索引移出主线程。
- 复核情况：已核对 20261214 审核的 10 余项性能旧条目，均已修复或属有意保留，未重复列入。另附两条范围外线索（`trackUndo` 仅在根部视图调用一次；文档分屏预览构建期取字符串）已交回主理人单列。

### 🛡️ 安全官（OWASP Top 10 + STRIDE）

- 核心判断：总体边界设计合理（MCP 常量时间比较与 Origin 限制、导出路径脱敏、导入包路径检查、Mock 掩码等都已在位），但有三处真实缺口：`CookieJar` 不校验 `Set-Cookie` 的 Domain 是否匹配请求主机、Cookie Path 前缀比较无边界（探针实测跨站注入成功）；文档图片引用可指向集合目录外的任意文件，预览会读取、同步推送会把它上传并留副本；MCP 访问令牌由 `time.Now().UnixNano()` 生成且 `Token` 为空时 `authorized` 直接放行。
- 关键建议：Cookie 入库时按 RFC 6265 做域匹配、按路径段比较；`docAssetPath` 统一过 `redact.Under` 并校验 hash；令牌改 `crypto/rand`、空令牌拒绝；另补流式响应总字节上限（SSE/WebSocket 无 10MiB 上限）、诊断包对 YAML 冲突副本与 `{name,value}` 行脱敏、通道隔离四处硬编码目录名改走 `channel.AppDir()`、拒绝 https→http 降级重定向。
- 复核情况：20261214 审核中的安全条目（MCP S4/S5/M1/M10、Mock M4/M5/S3、导出越界检查）均已修复；Mock、gRPC、goja 脚本、zip 导入导出逐条看过，未发现可证的新缺口。

### 🔍 产品评审员（可扩展性）

- 核心判断：最紧迫的是 `mcp_tools.go:29` 的 `mcpTools` 单函数 764 行、文件 792/900 行，只剩 108 行配额（约 4–5 个工具）就会撞 `scripts/static.sh` 硬上限；另有五个文件贴着 900 行上限（`mdeditor.go`、`app_tabs.go` 各 889 行）。`settings_form.go` 的 seed 与 sync 是两段 40 行重复代码，新增一个设置要手改 7 处且漏改静默失效；请求方法、请求体类型、鉴权方式、`AuthIn`、`Kind` 的取值清单分散在 validate / 界面 / MCP 三份手写清单里，没有联动测试。
- 关键建议：按工具域拆分 `mcpTools`（输出顺序原本就按 Name 排序，拆分不改行为）；`seedSettingsForm` 改为调用 `syncSettingsForm`；把类型清单收回 `internal/model` 作为单一真源并补联动测试；趁现在对贴线文件做纯搬动拆分；再处理 `history.jsonl` 双向手写字段映射与导出格式 7 处散落分派（`default` 会把未知格式静默导成 Markdown ZIP）。
- 复核情况：settings / explorer / `.sync.json` 的未知字段保留、`.conflicts` 基线单结构体直读写均已确认；mygo 自查清单与 20261214 十份审查的状态条目均已修，未重复列出。

---

## 2. 综合优化发现（去重合并后按严重度排序）

| # | 优先级 | 方向 | 位置 | 问题 | 建议 | 来源成员 |
|---|--------|------|------|------|------|---------|
| 1 | P0 | 运行效率 | `internal/app/app.go:496`、`internal/app/app_actions.go:128`、`internal/jobs/queue.go:23-32`、`internal/send/stream_client.go:74/195`、`internal/app/watch.go:135`、`internal/app/sync_poll.go:195/442` | `jobs.New(2)` 共享队列被 SSE/WebSocket 长连接占满，第三个请求发不出，文件监听重载与周期同步探测全部排队（实测第三个任务不启动） | 流式发送用独立队列（照 `syncJobs` 写法），或长连接建连后交还槽位 | 调查员 |
| 2 | P0 | 可扩展性 | `internal/app/mcp_tools.go:29`（792/900 行，函数 764 行） | 41 个工具注册在单个 764 行函数里，剩余 108 行只够再添 4–5 个工具，逼近 `static.sh` 硬上限，违反新功能放新函数的约定 | 按域拆文件（请求/读取/文档/历史/管理），每个文件一个返回 `[]mcp.Tool` 的薄函数，`mcpTools` 只保留共用闭包与汇总（输出顺序不变） | 产品评审员 |
| 3 | P1 | 安全 | `internal/send/cookies.go:88-148` | `SetCookies` 不校验 Domain 是否匹配请求主机、`Cookies` 路径前缀比较无边界；探针实测可跨站注入 Cookie，`/api` 的 Cookie 发往 `/apiv2`（A01/A07） | 按 RFC 6265 做域匹配，不匹配丢弃；路径按段比较；补单测 | 安全官 |
| 4 | P1 | 安全 | `internal/app/doc_assets.go:42-74`、`:78-93`、`:167-220` | 文档图片引用可用 `../` 或绝对路径指向集合目录外文件，预览会读，同步推送会上传并写入 `assets/`（A01/A05） | `docAssetPath` 统一过 `redact.Under`；`/doc-assets/` 校验 64 位 hex hash；去掉绝对路径直通 | 安全官 |
| 5 | P1 | 安全 | `internal/app/mcp_server.go:121-125`、`internal/store/import_extra.go:393-396`、`internal/mcp/mcp.go:668-678` | MCP 令牌是 `mcp_` + 纳秒时间戳（可预测）；`authorized` 在 `Token == ""` 时返回 true（fail-open） | `crypto/rand` 32 字节生成令牌；空令牌拒绝；补单测 | 安全官 |
| 6 | P1 | 运行效率 | `internal/app/jsonhighlight.go:56`、`:147` | `ui.AfterFrame` 每帧调用 `sync`，其第一行 `Buffer.String()` 复制整段正文（193KB≈27µs/帧、989KB≈90–99µs/帧） | 先比较 `Buffer.Version()`，不变直接返回；变才取 `String()` | 调查员 |
| 7 | P1 | 运行效率 | `internal/app/mdeditor.go:593`、`:641`、`:751`、`:767` | 分屏滚动每帧 3 次全文 `Buffer.String()` + 1 次全文计数 + 1 次全文比较（200KB 文档约 600KB/帧） | `lineCount` 用 `Buffer.LineCount()`；`blockAtLine` 用 `Buffer.Version()` 缓存；滚动只做二分 | 调查员 |
| 8 | P1 | 运行效率 | `internal/app/history.go:19`、`:85`、`:97-98`、`:152-177`、`:515`；`internal/app/app_actions.go:118` | 主线程 `json.Marshal` 整段响应体并写文件（890KB≈2.6–4.4ms/3.1MB）；300 条完整正文常驻；`Scanner` 4MiB 且不查 `sc.Err()`，一条 >4MiB 记录会让其后历史下次启动全部丢失 | `Body` 截断后落盘；序列化与追加写移入后台队列；读取跳过长行并检查 `sc.Err()` | 调查员 |
| 9 | P1 | 运行效率 | `internal/app/view_transfer.go:319-331`、`:350`、`:429`、`:458`、`:534/553` | 导入、导出（含导入后整库冷重载）全部在主线程同步执行，无进度无取消（1000 请求冷加载本机 370ms，Windows 历史值 5.8–14s） | 主体放进 `a.jobs.Go`，参数先快照，结果经 `a.win.Update` 回主线程 | 调查员 |
| 10 | P1 | 可扩展性 | `internal/app/settings_form.go:122`、`:166` | `seedSettingsForm` 与 `syncSettingsForm` 两段 40 行除一处条件外完全相同；新增设置手改 7 处，漏 sync 不镜像、漏 watch 不落盘且都不报错 | `seedSettingsForm` 改为调用 `syncSettingsForm` 并补一行 `pdfStatus` 初始化 | 产品评审员 |
| 11 | P1 | 可扩展性 | `internal/store/validate.go:16/21/25/29/56`、`internal/app/view_request.go:22/24/26`、`internal/app/mcp_tools.go:84/88/91`、`internal/app/view_request_panes.go:441`、`internal/app/scope_state.go:287` | 请求方法/请求体/鉴权/`AuthIn`/`Kind` 的合法值在 store、界面、MCP 各写一份，无联动测试；新增认证类型要改 6 处，`Kind` 字面量散在 11 个文件 29 处 | 清单收回 `internal/model` 五个切片，validate / 界面 / MCP enum 都引用同一份，补跨包联动测试 | 产品评审员 |
| 12 | P1 | 可扩展性 | `internal/app/mdeditor.go` 889、`internal/app/app_tabs.go` 889、`internal/app/dialogs_history.go` 883、`internal/app/view_sync.go` 863、`internal/app/sync_payload_apply.go` 862 | 五个文件贴住 900 行硬上限（剩 11/11/17/37/38 行），近期单次改动已超剩余配额（mdeditor 曾 +68 行），下一次功能改动会撞门禁 | 趁现在纯搬动拆分：`app_tabs` 拆页签栏与关闭逻辑；`mdeditor` 拆源码工具与分屏滚动 | 产品评审员 |
| 13 | P2 | 安全 | `internal/send/stream_client.go:109-126`、`:253-280`；`internal/app/app_actions.go:68-76` | SSE/WebSocket 累积无总字节上限（HTTP 有 10MiB），WS 无超时，UI `StreamEvents` 无限增长（A04/STRIDE-D） | 加流式总字节上限并置 `Truncated`；`StreamEvents` 限条数（如 2000） | 安全官 |
| 14 | P2 | 安全 | `internal/app/sync_diag.go:221-226`、`:282-330`、`:368`；`internal/app/sync_conflict.go:116-128` | 诊断包对 YAML 冲突副本只做三条正则脱敏，`diagSensitiveKey` 无 `api-key`，也不按 `{name,value}` 行识别，`X-Api-Key` 等原样进包（A09），接受诊断包的人会拿到密钥 | 对齐 MCP 行感知脱敏；YAML 副本按行扫描敏感头；补敏感词与兜底正则 | 安全官 |
| 15 | P2 | 安全 | `internal/secretbox/secretbox.go:24-30`、`internal/syncing/patvault.go:29-35`、`internal/syncing/secret.go:38-41`、`internal/syncindex/index.go:42-48` | 四处目录名硬编码 `api-doc-mygo`，dev 与 release 共用 `secrets.key` / `pat.key` / `sync-passphrase` / 索引（违反硬规则 23；A05） | 改用 `channel.AppDir()`；补通道路径测试 | 安全官 |
| 16 | P2 | 安全 | `internal/send/client_send.go:252-266`、`internal/send/httpclient.go:70-74` | 跟随重定向用默认行为，同主机 https→http 降级时 `Authorization` 不被剥离（A02） | `CheckRedirect` 阻止 https→http 降级并提示 | 安全官 |
| 17 | P2 | 运行效率 | `internal/app/find.go:13-49`、`internal/app/view_response.go:125`、`internal/app/find_ui.go:98-99`、`internal/app/app_state.go:231` | 查找每次按键 `ToLower` 整段正文（890KB≈1.7–1.9ms/945KB 分配），一次按键算 2–3 遍 | 按正文版本缓存小写正文；复用同一份匹配结果 | 调查员 |
| 18 | P2 | 运行效率 | `internal/app/view_sync.go:610`、`:648-676`；`internal/app/sync_payload.go:23-32` | 点同步时主线程做整库哈希 + sqlite 索引重建（1000 条约 7.6ms） | `refreshIndex` 移进后台 `run`；手动重建按钮保留主线程 | 调查员 |
| 19 | P2 | 可扩展性 | `internal/app/history.go:21`、`:85`、`:515` | `history.jsonl` 28 字段的读写映射是两份手写清单，无往返穷举测试；漏读静默零值、漏写被 `omitempty` 丢掉 | 抽 `historyEntry.result()` 与 `toHistoryEntry` 并排；加反射驱动的对称性往返测试 | 产品评审员 |
| 20 | P2 | 可扩展性 | `internal/app/view_transfer.go:26-31`、`:37-44`、`:46-81`、`:283-296`、`:458-520`、`:504` | 6 种导出格式的行为散在 7 处，`default` 静默兜成 Markdown ZIP，新增格式漏改一处产物就错 | 每种格式收成一条表项（id/标签/说明/生成/保存后处理），未知格式报错 | 产品评审员 |
| 21 | P2 | 可扩展性 | `internal/mermaid/mermaid_layout.go:107`；`internal/app/tools_random.go:15-49` | `layoutFlowchart` 565 行；随机工具 iota、`alphabet()`、标签表三份要同步且无测试 | 动 mermaid 时按阶段拆函数；随机工具改表驱动并补测试 | 产品评审员 |

> 去重说明：三位成员各自方向内的候选已全部核对过代码；没有跨方向重复项。各条详细事实、改法与验证方式见 `三方向优化任务清单.md`。

---

## ✅ 行动清单（至少 3 条具体可执行项）

| # | 行动 | 负责方 | 紧急度 | 期望完成 |
|---|------|--------|--------|---------|
| 1 | 给流式发送拆独立队列（`streamJobs`）或让长连接交还槽位，补「两个长连接占位时第三个请求可发出」回归测试（R1） | 运行效率 | P0 | 立即 |
| 2 | 按域拆分 `mcpTools`（输出顺序不变），`mcpToolCount` 与既有 MCP 测试保持通过（X1） | 可扩展性 | P0 | 立即 |
| 3 | 修 Cookie 域/路径校验、文档图片路径越界、MCP 令牌随机化与空令牌拒绝，各补单测（S1–S3） | 安全 | P1 | 本周 |
| 4 | 编辑器每帧复制改 `Buffer.Version()` / `Buffer.LineCount()`（R2、R3） | 运行效率 | P1 | 近期 |
| 5 | 历史正文截断 + 后台序列化 + 读取不因超长行中断；导入导出移入后台队列（R4、R5） | 运行效率 | P1 | 近期 |
| 6 | 合并设置表单 seed/sync、收拢类型清单到 `model`、拆分贴线文件（X2–X4） | 可扩展性 | P1 | 近期 |
| 7 | P2 九条按方向排期：流式上限/诊断脱敏/通道隔离/重定向降级；查找缓存/同步索引；历史映射/导出表驱动/顺手整理 | 各方向 | P2 | 排期 |

执行时注意：每项完成后按项目门禁分级验证——改数据映射、持久化、发送核心等属复杂功能，完成后先询问是否跑全量测试；局部小改只做编译检查。

---

## ⚠️ 待完善 / 已知局限

- 本次只做代码分析与任务清单，**没有修改任何业务代码**；每条「验证」列写的是建议补的测试或命令，尚未执行。
- 实测数字来自 Linux 本机临时探针（探针在 `.tmp/gstack-audit/probe/`，未进版本库）；Windows 上的耗时引用的是项目既有测试记录的历史值，未在 Windows 重新实测。
- 安全审计覆盖了 MCP、Mock、同步、加密、导入导出、发送、gRPC、脚本、落盘、分享与更新；未做依赖版本的联网 CVE 核查，也未做三平台真机渗透测试。
- 两条范围外线索未计入任务清单，建议单独立项确认：① `trackUndo` 只在 `app.go:546` 根部视图调用一次（视图只运行一次），窗口打开后的编辑可能不再进撤销栈；② `mdeditor.go:611` 分屏预览在构建期取 `Buffer.String()`，左侧输入后预览是否更新需真窗口复核。
- 20261214 审核的安全项已全部修复、性能项多数已修复；`saveSettings` 每次整写并 `Sync`、环境变量弹窗未用虚拟列表属于历史评估后的有意保留，未列入。

---

## 📚 成员产出索引

- 安全官（gstack-security-officer）原始产出：`.tmp/gstack-audit/security.md`
- 调查员（gstack-investigator）原始产出：`.tmp/gstack-audit/efficiency.md`
- 产品评审员（gstack-product-reviewer）原始产出：`.tmp/gstack-audit/scalability.md`
- 详细信息与改法（项目文档）：`doc/api-doc-mygo优化记录/代码审核/20261227/三方向优化任务清单.md`
- 探针源码（仅本地复现用，未入库）：`.tmp/gstack-audit/probe/main.go`

---

> 本报告由软件工坊 AI 协作生成，关键决策请由工程负责人复核。
