# MCP 模块代码审查

> 审查日期：2026-12-31
> 审查基线：git 工作树 `api-doc-mygo-worktree` 对应分支 `codex/request-form-dirty` 的提交 `99434bc`（已核对其 Git 暂存区无未提交入树的改动；尚未暂存的工作区本地修改不在本次范围内）。
> 审查范围：`internal/mcp/`（协议层）、`internal/app/mcp_*.go`（桌面内嵌 MCP 的 48 个工具与写权限/确认弹窗）、`cmd/mcpserver/main.go`（独立 stdio 进程）、`internal/store/`（保存与冲突检查）、`internal/send/client_assert.go` 与 `internal/scripts/`（断言求值）。
> 审查视角：外部 AI 客户端（Agent）通过 MCP 维护 API 接口、发送 HTTP 请求、读写 Markdown 文档时的实际表现。
> 验证口径：标「实测」的是把 `internal/mcp` 与 `internal/redact` 原样复制到临时模块跑 Go 测试探针跑出来的结果；标「代码确认」的是调用链与序列化行为可直接读码确定的；标「待实机验证」的是需要真实客户端超时或窗口环境配合才能最终确认的部分。实测命令与原始输出见文末「实测记录」。

## 一、结论与修复顺序

当前 MCP 的错误码、集合白名单、两层写开关、路径脱敏和审计轮转基础是好的，文档也有了 `version`（正文内容哈希）与 `expectedVersion`（上次读到的版本号，写入前比对用）机制。但在给 API 使用场景下，有 6 类问题会直接让调用方误判成功、写坏数据或让客户端拒收结果：

- 协议层：列表工具把 JSON 数组放进 `structuredContent`（工具结果里给程序读取的结构化字段），而服务端声明支持的 `2025-06-18` 协议要求它必须是对象；用户在确认弹窗点拒绝或超时后，返回的却是“成功”结果且不是 JSON。
- 内容正确性：工具 schema 给模型的断言示例写的是 `res.status == 200`，而脚本引擎只绑定了 `response` 这个变量，按示例写出的断言每次发送都会失败。
- 入参容错：服务端不校验 schema，字段名拼错（例如把请求体写成 `body`）会被静默忽略并返回 `updated: true`；`headers` 传成字符串会被当成空数组整体替换，直接清空原请求头。
- 写入一致性：多处写工具先改内存里的共享对象再写盘，写盘失败（包括外部程序刚改过文件被拒）不回滚内存，之后 `get_doc`/`get_request` 读到的是没存进磁盘的内容。
- 并发与定位：`upsert_request` 的 handler 读取 `collection` 参数，schema 却没声明它；接口匹配把查询串算进身份，改一个查询参数或漏传 `folder` 就会新建出重复接口；只传 `url` 新建出的接口名字全叫 `MCP Request`；请求写入没有版本检查，只读分享项可被改写。
- 上下文开销：发送响应最多回 1 MiB 正文、批量执行把所有请求的正文塞进一次结果、JSON 全部带两空格缩进输出，大集合一次调用就能超出模型上下文窗口。

建议按下面四批修，不要一次全改：

| 批次 | 范围 | 目标 |
|---|---|---|
| 第一批（先堵假成功与协议错误） | S1、S2、S3、S4、S5、S6 | 协议字段按版本合规、失败如实报错、示例断言可用、坏参数拒绝执行、写失败内存不变、超限请求给出明确提示 |
| 第二批（并发与接口定位） | M1、M2、M3、M4 | 多集合 upsert 定位正确、写入带版本检查与只读拦截、预览只读可用、文档局部可改且保留首尾空白 |
| 第三批（上下文与日常体验） | P1、M5、M6、M8 | 响应和列表默认限量截断、历史定位准确、Mock 不丢响应头、补齐 OpenAPI 导入导出与脚本/提取字段 |
| 第四批（统一入口与长期维护） | M7、P2、O1、O2 | stdio 与桌面共用一套工具实现、收敛工具 schema 开销、用测试钉住描述与字段一致、审计与弹窗摘要化 |

## 二、问题总览

| 编号 | 级别 | 问题一句话 | 主要位置 |
|---|---|---|---|
| S1 | 严重 | 数组写进 `structuredContent` 违反 2025-06-18 契约，旧协议仍带新字段，新版本请求回退到最老协议 | `internal/mcp/mcp.go:554-560,631-654,887-893` |
| S2 | 严重 | 写确认被拒/超时返回非 JSON 且不带 `isError`，模型会当成写入成功；超时预算贴近客户端超时 | `internal/mcp/mcp.go:411,605-613`、`internal/app/mcp_server.go:182,249-278` |
| S3 | 严重 | 断言 schema 示例教模型写 `res.status == 200`，引擎只认 `response`，写入的断言发送必失败 | `internal/app/mcp_tools.go:116-119`、`internal/send/client_assert.go:65-79`、`internal/scripts/scripts.go:49-57` |
| S4 | 严重 | 入参不做 schema 校验：拼错的键静默忽略却报 `updated:true`，`headers` 传非数组被清空 | `internal/app/mcp_tools_args.go:24-30,167-203,286-353`、`internal/mcp/mcp.go:615` |
| S5 | 严重 | 写盘失败不回滚内存中的请求/文档/环境对象，内存、界面、磁盘内容分裂 | `internal/app/mcp_tools_request.go:126-150`、`mcp_tools_args.go:292-308`、`mcp_tools_docs.go:82-85,107-110` |
| S6 | 严重 | 图片允许 4 MiB 但 base64 后约 5.33 MiB，超过 HTTP 4 MiB 上限；超限错误被吞成 `parse error` | `internal/app/mcp_tools.go:21`、`mcp_tools_docs.go:135`、`internal/mcp/mcp.go:514-525` |
| M1 | 中等 | `upsert_request` 漏声明 `collection`；查询串算进接口身份导致改参即新增；缺 `name` 默认叫 `MCP Request` | `internal/app/mcp_tools.go:134-149`、`mcp_upsert.go:34-55,136-160` |
| M2 | 中等 | 请求写入没有 `expectedVersion`；外部改盘冲突返回 `FAILED` 且无结构化新版本；`ReadOnly` 项可被改写 | `internal/app/mcp_tools_request.go:114-152`、`internal/store/docs.go:307-310`、`collection.go:614-617` |
| M3 | 中等 | 写工具里的 `dryRun` 预览被当真实写操作拦权限、弹确认框；只读隐藏工具报 `-32602` 不说明原因 | `internal/app/mcp_tools_request.go:52-113`、`internal/mcp/mcp.go:473-484,586-605` |
| M4 | 中等 | 文档写入路径不统一（有的裁首尾空白），`update_doc` 只能整篇替换且不返回新 `version`；行窗口越界行为误导 | `internal/app/mcp_tools_docs.go:82,89-113`、`mcp_tools_args.go:507-533` |
| M5 | 中等 | 历史工具下标契约自相矛盾、默认拉全量；环境敏感变量与 Cookie 明文整批回传 | `internal/app/mcp_tools_history.go:13-56`、`mcp_scope.go:19-30` |
| M6 | 中等 | `set_mock_route` 整体替换规则丢原响应头，读接口看不到响应头，`body` 首尾空白被裁 | `internal/app/mcp_tools_extra.go:103`、`mcp_tools_read.go:149-161` |
| M7 | 中等 | stdio `mcpserver` 与桌面同名工具 schema/返回键/id 规则不一致，无 `readOnlyHint`，文档快照过期 | `cmd/mcpserver/main.go:214-225,286-343` |
| M8 | 中等 | OpenAPI 导入导出未接入 MCP；脚本与提取规则无法读写；鉴权配置状态读取不全 | `internal/app/mcp_tools.go:99-122`、`mcp_tools_args.go:452-469`、`store_bridge.go:64-65` |
| P1 | 性能 | 单发/批量/历史响应体上限过大或不设限，列表/搜索/导出无分页，美化 JSON 与双份结果放大输出 | `internal/app/mcp_send.go:51-56`、`mcp_tools_send.go:38-70`、`mcp_tools_args.go:57-60` |
| P2 | 性能 | 48 个工具每次会话全量下发且嵌套 schema 重复展开；缺 `outputSchema`；描述语言中英混杂 | `internal/app/mcp_tools.go:72-120`、`internal/mcp/tool_listing.go:12-45` |
| O1 | 可维护 | 契约测试只查描述字数和固定关键词，钉不住“描述写的字段名与真实返回一致” | `internal/app/mcp_tools_contract_test.go:265-356`、`mcp_tools_read.go:85` |
| O2 | 可维护 | 确认弹窗序列化完整原始参数（含大正文/base64），`get_audit` 可一次倒出 500 条完整正文参数 | `internal/app/mcp_server.go:255-261`、`mcp_tools_history.go:57-62` |

---

## 三、严重问题详情

### S1 `structuredContent` 的字段形状与协议版本不兼容（实测）

位置：`internal/mcp/mcp.go:631-654`（`toolText` 与 `structuredPayload`）、`:554-560`（`initialize` 协商）、`:887-893`（`supportedProtocols`）；`internal/app/mcp_tools_read.go:37,64,120`、`mcp_tools_docs.go:25`、`mcp_tools_history.go:28`（顶层返回 JSON 数组的工具）。

现象：

1. 客户端用 `2025-06-18` 握手后，调用任何返回列表的工具，`content[0].text` 是 JSON 数组文本，`structuredContent` 也是顶层数组（实测输出 `list_structuredContent_is_array=true`）。但 `2025-06-18` 规范要求 `structuredContent` 必须是对象（`type: object`），数组形态在更晚的规范修订版才放开。按官方 schema 严格校验的客户端（例如 TypeScript SDK 的结果解析）会在工具结果处抛校验错误，模型拿不到列表内容。
2. 客户端用 `2024-11-05` 握手后，返回里依然带 `structuredContent`（实测 `negotiated=2024-11-05 has_structuredContent=true`）。`2024-11-05` 和 `2025-03-26` 的协议里根本没有这个字段，严格校验响应结构的客户端同样可能报错。
3. 客户端请求 `protocolVersion: "2025-11-25"` 时，服务端回的协议版本是 `"2024-11-05"`（实测确认）。服务端本地支持列表里明明有 `2025-06-18`，未知高版本却回退到了最低版本，会让只支持 `2025-03-26` 及以上版本的客户端拒绝继续会话。
4. `tools/list` 的 48 个工具没有任何一个声明 `outputSchema`（实测确认），客户端无法预先知道结构化返回的形状。

影响：在部分严格 MCP 客户端里，`list_collections`、`list_requests` 这类最基础的入口第一步就报错，整个 API 助手还没开始用就卡住。

修复建议：

- 所有 `structuredContent` 的值统一包成对象，列表类用稳定语义的键包裹，例如 `{"requests": [...]}`、`{"docs": [...]}`、`{"collections": [...]}`。同时保留 `content[0].text` 供只读文本的模型使用（`content[0].text` 可以直接放紧凑 JSON 或 Markdown 摘要，不再重复带缩进 JSON）。
- `Server` 记录本次握手协商出的 `protocolVersion`（每个连接/会话保存，或在 `callTool` 能拿到请求上下文时按请求处理）：只有协商为 `2025-06-18` 时才输出 `structuredContent`；协商为 `2024-11-05` 或 `2025-03-26` 时只输出 `content`。注意 `structuredContent` 顶层的对象约束按该版本执行。
- `initialize` 回退版本常量改为当前支持的最高版本（`"2025-06-18"`），不要写死 `"2024-11-05"`；若希望支持 `2025-11-25`，先核对该版本新增必填项（如结果里的新增要求）再放进 `supportedProtocols`。
- 给高频只读工具补 `outputSchema`（`Tool` 结构增加 `OutputSchema map[string]any`，在 `tool_listing.go` 输出）。

验收标准：

- 协议测试分别以 `2024-11-05`、`2025-03-26`、`2025-06-18` 和 `"2025-11-25"` 调用 `initialize` 与 `list_collections`：前两版的响应不含 `structuredContent`；后两版返回的协议版本不低于 `2025-06-18`，且 `structuredContent` 类型为对象。
- 用 `2025-06-18` 官方 JSON Schema 校验所有 `tools/call` 成功与失败返回，`outputSchema` 声明了的工具其 `structuredContent` 通过自身 schema 校验。

### S2 写确认被拒绝或超时后返回“成功”结果，且确认等待时间贴近客户端超时（实测 + 待实机验证）

位置：`internal/mcp/mcp.go:411`（`mcpInstructions` 声明失败规则）、`tool_listing.go:9`（每个工具描述前缀 `"JSON 输出；失败见 structuredContent.code。"`）、`mcp.go:605-613`（确认拒绝分支）、`internal/app/mcp_server.go:182`（`mcpConfirmTimeout = 60 * time.Second`）、`:249-278`（排队与超时）。

现象与影响：

- 实测用户拒绝或确认弹窗超时时，`result` 里没有 `isError`（`isError=<nil>`），没有 `structuredContent`，`content[0].text` 是纯文本 `"已拒绝写操作：工具名"`。这与每个工具描述开头承诺的“JSON 输出、失败看 `structuredContent.code`”以及 `instructions` 里的“失败时 `isError=true`”直接矛盾。模型看到 `isError` 为空，很容易接着告诉用户“已经改好了”。
- 模型根据确认框展示的原始参数格式（见 O2）也拿不到任何后续操作指引，不知道是被拒绝、超时还是工具坏了，可能马上重试再弹一次框，反复打扰用户。
- 待实机验证的风险：确认最长等 60 秒，而不少 MCP 客户端单次工具调用默认超时就是 60 秒。HTTP 请求处理没有接收 `r.Context()`（`callTool` 和 `tool.Handler` 都不传 context），`send_request` 里发送请求也用 `context.Background()`（`mcp_send.go:42`）。一旦客户端 60 秒先断开，用户在第 61 秒点“允许”，写入或 HTTP 发送仍然会在服务端执行完——客户端显示调用失败，副作用却已经发生。多个写请求同时来时还要排一个互斥锁（`mcp_server.go:250`），后面的请求共享同一个 60 秒 deadline，可能还没弹出对话框就直接超时。

修复建议：

- 确认被拒、超时分别返回明确的工具错误：复用 `toolError`，新增错误码 `CONSENT_DENIED`（用户在弹窗拒绝）和 `CONSENT_TIMEOUT`（确认等待超时），`isError: true`，`structuredContent` 里带 `code` 和中文说明（写明“本次未修改任何文件”），文本块也写清楚“未写入”。同步更新 `mcpInstructions` 的错误码列表和英文文案表。
- 把默认确认等待时间降到客户端默认超时以内：建议 `mcpConfirmTimeout` 改为 30 秒，允许设置里配置 15–120 秒；排队时间计入同一个预算是对的，但剩余时间不足 5 秒时直接返回 `CONSENT_TIMEOUT` 并说明“前一次确认占用了等待时间”。
- 在 `Server` 的调用链传入请求 `context.Context`：`handleMCP` 传 `r.Context()`，确认等待 `select` 增加 `ctx.Done()` 分支，客户端断开或收到 `notifications/cancelled` 时立刻关闭弹窗并中止后续写盘；HTTP 发送与批量执行改用可取消的 context。

验收标准：

- 模拟 `Confirm` 返回 `false` 和超时两路径，结果均为 `isError == true`、`structuredContent.code` 分别为 `CONSENT_DENIED` / `CONSENT_TIMEOUT`，且磁盘文件未变。
- 用 `httptest.NewRequest` 附加一个 50ms 后取消的 context 调用确认中的写工具，确认函数在 200ms 内退出且未调用 `tool.Handler`。

### S3 断言示例教模型写 `res.status`，运行时只绑定 `response`，按示例配置的断言必失败（代码确认）

位置：`internal/app/mcp_tools.go:116-119`（`assertions` 的 `expr` 描述写 `"断言表达式，如 res.status == 200"`）；`internal/app/mcp_payload_test.go:23,76-77`（测试数据同样写 `res.status == 200` 和 `res.body.id != ''`）；`internal/send/client_assert.go:65-79`（`EvalAssertion`）；`internal/scripts/scripts.go:49-57`（`EvalBool` 只 `vm.Set("response", ...)`）。

现象与影响：

- `EvalAssertion` 只把以 `response.status`、`response.body contains...`、`response.json.` 开头的表达式走快捷分支，其余表达式交给 `scripts.EvalBool`。
- `EvalBool` 创建的 JS 运行环境里只注册了变量 `response`（含 `status`、`body`、`json`、`headers`），没有 `res` 这个别名。于是 `res.status == 200` 执行时抛 `ReferenceError: res is not defined`，断言结果记为失败。
- 写入路径 `applyRequestArgs` → `mcpAssertions`（`mcp_tools_args.go:225-240`）完全不检查断言语法或变量名，照单全收并写进 YAML。模型按工具说明配置好断言，再调 `send_request` 验证接口，得到的是 `failed` 大于 0 和“`res is not defined`”的失败明细，然后模型大概率去改请求地址或怀疑服务端代码，而不是改断言写法。

修复建议：

- 把 `mcp_tools.go` 的示例改为 `"断言表达式，如 response.status === 200；也支持 response.json.data.id == 1、response.body contains \"ok\" 和基于 response 的 JS 表达式"`，不要在描述里写 `res`。
- 在 `applyRequestArgs` 收集断言时对表达式做一次快速校验：凡是以裸 `res.` 开头或包含 `\bres\.` 的表达式，返回 `INVALID_ARG`，错误信息里直接给出把 `res.` 换成 `response.` 的正确写法；其余 JS 表达式可用 `scripts` 的语法编译检查（不执行或传入空 response 试跑）拦住语法错误。
- 修改 `mcp_payload_test.go` 中的 `res.` 示例为 `response.` 写法，并新增测试真正调用 `EvaluateAssertions` 跑一遍 schema 描述里出现的所有示例表达式，要求全部通过。

验收标准：

- 按 schema 描述中的示例创建带断言的请求并发送 200 响应，`send_request` 返回 `failed == 0`、`passed >= 1`。
- 传入 `assertions: [{"expr": "res.status == 200"}]` 返回 `code == "INVALID_ARG"` 且原请求断言未被修改。

### S4 入参不做 schema 校验，错键静默忽略报成功、错类型静默清空数组（代码确认）

位置：`internal/app/mcp_tools_args.go:24-30`（`mcpSchema` 不写 `additionalProperties`）、`:167-203`（`mcpKVs`/`mcpKVsInherit`）、`:246-258`（`mcpRows`）、`:286-353`（`applyRequestArgs`）；`internal/mcp/mcp.go:615`（直接调 `tool.Handler(args)`，无入参校验）；`internal/app/mcp_tools_read.go:85`（`get_request` 描述写返回 `body` 字段，真实键是 `bodyType` 和 `bodyRaw`）。

现象与影响：

- 写工具不校验未知键。模型给 `update_request` 传 `{"id": "a.yml", "body": "{\"a\":1}"}`（工具描述和 stdio 版 `get_request` 都引导模型用 `body` 这个词），`applyRequestArgs` 只找 `bodyRaw`，把 `body` 直接忽略，然后照常保存并返回 `{"id":"...","updated":true}`。模型向用户汇报请求体已更新，磁盘文件完全没变。
- 数组参数类型传错会被静默当成空列表：`headers` 传了 `"X-Token: abc"`（字符串而不是数组），`mcpRows` 用反射判断不是 Slice 返回 `nil`，`mcpKVs` 据此返回空切片，`update_request` 把 `r.Headers` 整体替换成空列表并保存成功。原请求头被静默清空。
- 数组元素格式不对会被静默丢行：`mcpRows` 遇到不是 `map` 的元素直接跳过，`mcpKVsInherit` 遇到缺 `name` 的行也直接跳过。例如传两行请求头其中一行漏了 `name`，保存后那一行就无声消失，没有报错也没有计数提示。
- `applyRequestArgs` 里字符串字段用 `fmt.Sprint(v)` 强转，传数字、布尔、对象都会变成一段字符串写进 `name` 或 `url`；`method` 传小写 `"post"` 写盘时不统一成大写（`upsert_request` 匹配时转大写，写入文件时 `applyRequestArgs` 直接写原值）。

修复建议：

- 在 `internal/mcp` 的 `callTool` 进入 handler 之前加一层入参校验（实现 JSON Schema 子集即可：`type`、`required`、`properties`、`items`、`enum`、`additionalProperties`；或者引入轻量库并走 explorer/依赖登记流程）。写工具 schema 统一设 `additionalProperties: false`。
- 处理 `additionalProperties: false` 与“读回再写”的兼容：`get_request` 返回的只读字段 `uid`、`kind`、`grpc` 在 `update_request` 的 schema 里要么显式声明为“忽略不改”（handler 忽略并在描述写明），要么在 `get_request` 增加 `forUpdate: true` 只返回可写字段；推荐后者或前者的显式声明，二选一写进契约测试，保证 `get_request` 输出去掉只读标识后能直接传给 `update_request` 校验通过。
- `mcpRows`、`mcpKVs`、`mcpFields`、`mcpAssertions` 改为返回 `([]T, error)`：参数不是数组、元素不是对象、必填键（如 `name` 或 `expr`）缺失时返回 `INVALID_ARG` 并指明数组下标，绝不静默跳过。
- `applyRequestArgs` 在写任何字段之前先把所有入参类型校验完（含 `timeoutSec` 必须是正数），字符串字段类型不是 string 时返回 `INVALID_ARG`；写入 `r.Method` 时统一 `strings.ToUpper`；请求体支持 `bodyRaw` 并在描述中写明“原始请求体用 `bodyRaw`（json/text/raw 类型），表单用 `bodyForm`”。若模型传了 `body` 这类常见错名，错误信息里附一句“是否想传 `bodyRaw`”。

验收标准：

- `update_request` 传 `body` 或任意未知字段返回 `INVALID_ARG` 且磁盘不变；`headers` 传字符串、传 `[123]` 或传缺 `name` 的行均返回 `INVALID_ARG` 且原请求头不变。
- 对全部 48 个工具断言：合法 `get_request` 输出按上述约定处理后能作为 `update_request` 参数通过 schema 校验。

### S5 写盘失败不回滚内存，界面、后续读取与磁盘文件内容分裂（代码确认）

位置：`internal/app/mcp_tools_request.go:126-150`（`update_request`）、`mcp_tools_args.go:292-308`（`applyRequestArgs` 顺序写）、`mcp_upsert.go:187-198`（`upsert_request` 克隆快照只用于比较）、`mcp_tools_request.go:199-220`（`set_request_vars`）、`mcp_tools_docs.go:82-85,107-110`（`create_doc`/`update_doc`）、`mcp_tools_extra.go:48-51,103-106`（`update_environment`/`set_mock_route`）；对比 `mcp_docs_ext.go:157-165` 的 `saveDocContent` 已做回滚。

现象与影响：

- `update_request` 从 `mcpRequest` 拿到的是集合树里共享的 `*Request` 指针，直接对它调 `applyRequestArgs` 再 `saveRequest`。一旦 `saveRequest` 失败（例如 `SaveRequest` 发现磁盘文件哈希变了拒绝覆盖，`collection.go:614-617`），handler 直接 `return "", err`，不执行 `mcpReload`，也不把 `r` 恢复原值。但此时内存里的 `r.Name`、`r.URL`、`r.Headers` 已经是新值。
- 更细的一点：`applyRequestArgs` 先把 `name`、`url`、`bodyRaw` 等字段写进 `r`，到第 303 行才校验 `timeoutSec`。如果模型传了 `timeoutSec: "abc"`，工具返回 `INVALID_ARG` 错误，而内存里请求的名字和地址已经被改掉了一半。
- `update_request` 传了不同 `folder` 时流程是“先 `saveRequest` 落盘字段 → 再 `moveRequestFile` 移动”。如果目标目录已有同名文件导致移动失败，工具报错给模型，但字段修改其实已经落盘了，模型收到失败后重试会重复执行。
- `update_doc` 先把 `d.Content` 改掉再 `saveDoc`，失败后没有恢复 `d.Content`，随后 `get_doc` 读内存内容并计算 `version`，会返回刚才那次失败写入的正文和新哈希。用户界面里已打开且未标脏的文档页签虽然不会刷新，但集合树里共享对象已经脏了，后续界面操作可能把这份未确认的内容再次保存。
- `upsert_request` 虽然做了 `snap := r.Clone()`，但 `saveRequest` 失败时没有把 `snap` 写回 `r`。

修复建议：

- 统一规定：所有写工具只在克隆副本上修改（请求用 `rc := r.Clone()`，文档用 `dc := *d; dc.Content = newContent`，环境变量用 `append([]KV(nil), env.Vars...)`），所有参数校验和磁盘写入都在副本上完成；磁盘写成功后再把结果同步回共享对象（或直接调用统一的 `mcpReload` 从磁盘重新加载集合并替换指针）。
- `update_doc` 改用现成的 `a.saveDocContent(c, d, content)`，不要裸改 `d.Content`；`saveDocContent` 成功返回后同时刷新 `d.Content`（它现在函数内已经赋给了 `d.Content`）和调用方内存。
- 把 `update_request` 中“改字段 + 移动目录”的复合操作做顺序与事务保护：先在内存克隆上改好字段，再执行磁盘移动或字段保存；若移动与保存分成两步不可避免，某一步失败时返回明确的部分成功结果（`partial: true`，列出哪步成功哪步失败）并把内存恢复成磁盘真实状态（重新读取磁盘文件）。推荐先把 `folder` 移动放在字段保存之前做，这样移动失败时什么字段都不会写。

验收标准：

- 人为修改磁盘上的请求 YAML / 文档 `.md` 文件使其哈希变化后调用 `update_request` / `update_doc`，工具返回 `CONFLICT`（见 M2），随后 `get_request`/`get_doc` 返回的是磁盘上的最新内容，内存对象字段与磁盘一致。
- 传 `timeoutSec: "abc"` 和拼错字段触发校验失败后，内存 `r` 与写前 `reflect.DeepEqual` 完全一致。
- 移动到已有同名文件的目录失败时，原请求的字段与位置均未改变。

### S6 4 MiB 图片上限超过 HTTP 4 MiB 请求体上限，且超限请求报错被吞成 `parse error`（实测）

位置：`internal/app/mcp_tools.go:21`（`mcpMaxImageBytes = 4 << 20`）、`mcp_tools_docs.go:114-136`（工具描述宣称“解码后最大 4 MB”）、`internal/mcp/mcp.go:514-525`（HTTP 请求体上限 `4<<20` 且 `io.ReadAll` 错误被 `_` 丢弃）、`:846`（stdio 上限 `16<<20`）。

现象与影响（实测）：

- `save_doc_image` 参数 `data` 是 base64 字符串。4 MiB 原始图片经标准 base64 编码后体积是 5,592,408 字节（约 5.33 MiB），再加 JSON-RPC 参数外层结构，一个允许范围内的最大图片请求体约为 5,592,514 字节，而 HTTP `/mcp` 入口的 `http.MaxBytesReader` 上限是 4,194,304 字节（4 MiB）。实测发送解码后正好 4 MiB 的图片，HTTP 服务端返回状态码 `200`，body 是 `{"jsonrpc":"2.0","error":{"code":-32700,"message":"parse error"}}`。
- 反过来推算，在 4 MiB HTTP 限制下，扣掉外层 JSON 约 200 字节后，客户端真正能传的图片最大只有约 3.0 MiB（约 3,145,578 字节）。超过 3 MiB 的图片都会失败。
- 失败原因是 `io.ReadAll(http.MaxBytesReader(...))` 返回的错误被代码直接忽略，拿截断了一半的 JSON 去 `json.Unmarshal`，于是报 `-32700 parse error`。模型收到“parse error”会以为 JSON 格式拼错了，反复重发同一张超限图片，陷入无效重试。
- 文档 `update_doc`/`import_docs` 单次传超大 Markdown 正文超过 4 MiB 时也是同一个报错，模型完全无法得知真实原因是体积超限。

修复建议：

- `handleMCP` 检查 `io.ReadAll` 返回的错误：如果是 `*http.MaxBytesError`（或超出上限），直接返回 HTTP 状态码 `413 Request Entity Too Large`，并在 JSON-RPC 错误体或普通 JSON 错误体里写明 `message: "request body exceeds 4 MB limit"`（若是 JSON-RPC 错误，使用 `-32600` 并在 `message` 里写清体积上限），让客户端明确知道要分批或压缩内容。
- 统一图片大小口径，二选一：
  - 保持 HTTP 入口 4 MiB 请求上限不变，把 `mcpMaxImageBytes` 降为 `3 << 20`（3 MiB 解码字节），工具描述与错误提示同步写“最多 3 MB（base64 编码后约 4 MB）”；或
  - 把 HTTP 请求体上限提到 `12 << 20`（12 MiB）以覆盖 4 MiB 图片的 base64 开销，同时 `save_doc_image` 先根据 base64 字符串长度预判（`len(raw) > (mcpMaxImageBytes+2)/3*4 + 64` 直接返回 `INVALID_ARG`“图片解码后超过 4 MB”），不要等到 `DecodeString` 之后才检查。
- 写工具 handler 检查解码后的字节数时，错误码用 `INVALID_ARG`（现在 `mcp_tools_docs.go:136` 已经是 `errInvalidArg`，这一点是对的），并在工具描述里写清 HTTP 入口总请求体上限与建议分批大小（例如单篇文档正文建议不超过 1 MB，超了分章写入）。

验收标准：

- 协议测试发送超过 HTTP 请求体上限的 JSON：响应为 HTTP 413 且错误信息包含体积上限说明，不再是 `-32700 parse error`。
- 一张解码后正好 4 MiB（或调整后 3 MiB）的合法 PNG 按工具描述的最大值通过 HTTP MCP 保存成功；比上限大 1 字节的图片返回 `INVALID_ARG` 且错误信息直接写明大小上限。

---

## 四、中等问题详情

### M1 `upsert_request` 漏声明 `collection`、接口身份与默认命名不合理（代码确认）

位置：`internal/app/mcp_tools.go:52-67`（`upsert_request` 用 `deps.upsertProps`）、`:134-140`（`upsertProps` 删除 `collection`）、`:149`（`importItemSchema` 只要求 `url`）；`internal/app/mcp_tools_request.go:53-67`（handler 第 54 行读 `args["collection"]`）、`:68-113`（`import_requests`）；`internal/app/mcp_upsert.go:34-55`（按目录+方法+合并查询串的 URL 匹配）、`:136-160`（新建时默认 `r.Name = "MCP Request"`）；`internal/store/importexport.go:325-338`（文件名取 `r.Name` 冲突加 `-2`）；契约测试 `mcp_tools_contract_test.go:322-324`（只禁止 `id`，未要求 `collection`）。

现象与影响：

- 模型只能看 `tools/list` 的 schema 和描述决定传什么参数。`upsert_request` 描述只讲“目录+方法+URL”，schema 里连 `collection` 都没有，多集合打开时模型基本不会传 `collection`，结果接口写进了用户当前切换到的另一个集合（或该集合的某个分组）。而 handler 明明支持 `collection`，将来若按 S4 加 `additionalProperties: false`，模型误传 `collection` 还会被 schema 直接拒绝。
- `upsert_request` 的匹配键包含完整查询串（`?page=1`）。在 API 文档场景里，查询参数是接口的参数定义，不是另一个接口：同一接口 `?page=1` 改写成 `?page=2`，或调用方只传 `url`（没带查询串）而 `params` 给了新列表，匹配结果就会偏向新建。反过来，目标接口原本在某个分组里，调用方这次忘了传 `folder`（留空默认集合根），upsert 也会在根目录新建一份同名接口，留下重复数据。
- `upsert_request` 和 `import_requests` 的必填字段都只有 `url`（`name` 可选）。新建分支 `mcpUpsertOne` 默认把名字设成 `"MCP Request"`，再交给 `writeImportedRequest` 用名字生成文件名并加 `-2`、`-3` 后缀。模型批量导入接口时如果只给了 `method`/`url`/`body` 而漏写 `name`，落盘后会得到一排叫 `MCP Request` 和文件名 `MCP-Request-2.yml` 的接口，API 文档目录完全失去可读性。另外 `upsert_request` 匹配到 1 个接口进入更新分支时，调用方没传 `name` 也不会覆盖旧名字（这一点正常），但返回结果只有 `action` 和 `id`，模型不看回读就不知道建出来的接口叫什么名字。

修复建议：

- 在 `upsertProps` 中保留 `collection`（它本来就是 `upsert_request` handler 读取的合法参数），并在工具描述第一句写明“`collection` 指定目标集合，不传用当前集合；批量跨集合导入请按集合分开调用或逐条传 `collection`”。同步更新契约测试，加一条检查“handler 实际读取的公共参数（特别是 `collection`）必须在 schema 声明”。
- 调整接口匹配规则并写进工具描述（保留旧规则兼容可选参数）：
  - 增加可选参数 `matchBy`（枚举 `methodPath` / `methodUrl`，默认建议 `methodPath`）。`methodPath` 只取 URL 中 `?` 之前的部分（去掉尾部斜杠差异、`{{host}}` 前缀变量归一化后比较路径部分）加 `folder` 与大写 `method` 做身份；`methodUrl` 保留现在的含查询串匹配方式给确实把 `?action=list_network` 当不同接口用的场景。
  - 调用方未传 `folder` 时，先在全集合按「方法 + 路径」查：0 个在集合根新建，1 个更新原接口（不移动它所在目录），多个报 `CONFLICT` 并列出候选 `id`/`path` 要求显式传 `folder` 或 `id` 消歧。
- `name` 对新建分支设为必填（schema `required` 里加 `name`），或者提供确定的兜底命名（`method + 路径末段`，例如 `GET users`）并在返回 `name` 字段告知；建议 `upsert_request` 新建时必填 `name`（用 handler 判断 `matches==0 && name==""` 返回 `MISSING_ARG` 并提示“新建接口需要 name；仅改已有接口可先按 id 查询或补全 name”）——不过 upsert 语义下给稳定兜底名比让模型补参数更顺，建议用「`name` 省略时默认 `METHOD + 路径末段`，如 `GET users`，并在返回里带 `name`」，批量导入 `import_requests` 同样适用，保证目录名可读。选定一种写进描述即可，不要两种混用。
- 返回结构补充 `path`/`name`（现在只回 `id`），方便模型直接引用，不必再调一次 `list_requests` 查名字。

验收标准：

- 非当前集合传 `collection` 调 `upsert_request` 能命中指定集合；不传 `collection` 落到当前集合。
- 默认规则下先建 `GET /api/items?type=A`（目录 `商品`），再 upsert `GET /api/items` 且 `params` 为 `[{type:B}]` 且不带 `folder`，更新的是原接口而不是新建；构造两个同名接口时返回 `CONFLICT` 并列出两个 `id`。
- 只传 `method: "GET", url: ".../users"` 新建出的接口名称不为 `MCP Request`，且返回值里包含 `name` 与 `path`。

### M2 并发版本检查与只读保护不完整，外部冲突被标为 `FAILED`（代码确认）

位置：`internal/app/mcp_tools_request.go:114-152`（`update_request` 无版本参数）、`mcp_tools_extra.go:36-54`（`update_environment` 无版本参数）；`internal/store/docs.go:307-310` 与 `internal/store/collection.go:614-617`（外部修改返回普通 `fmt.Errorf`）；`internal/mcp/mcp.go:660-665`（非 `*ToolError` 一律映射 `code = FAILED`）；`mcp_access.go:178-216`（只检查 `mcpWritable` 与 `mcpReadOnly` 配置，不检查 `c.ReadOnly`/`r.ReadOnly`/`d.ReadOnly`）；`mcp_tools_docs.go:104-105` 与 `mcp_docs_ext.go:167-169`（`docVersionConflict` 只把当前版本拼在中文句子里）；`model/request.go:48,161`、`model/model.go:132`（`ReadOnly` 字段定义）。

现象与影响：

- 文档写入支持 `expectedVersion` 是好的，但 `expectedVersion` 是可选的（不传直接覆盖），而请求写入 `update_request`、环境写入 `update_environment` 完全没有版本参数。两个外部 Agent 同时改同一个接口的不同字段（一个改 headers、一个改 docs），后一个会把前一个的修改整体覆盖回旧值。
- 当外部编辑器、git 或另一个程序改了磁盘文件时，`SaveDoc`/`SaveRequest` 通过 `DiskHash` 比对拒绝覆盖（防丢数据本身有效），但返回的是普通 `fmt.Errorf`，MCP 层只能给出 `code: "FAILED"`。`docVersionConflict` 走 `CONFLICT` 但 `structuredContent` 里只有 `{code, message}`，当前最新版本哈希只嵌在中文句子“文档已被修改：当前版本 xxxx，请重新读取后再改”里，程序要做自动重读重试得去正则解析中文或再调一次 `get_doc`。
- 通过只读分享链接打开的集合里 `c.ReadOnly = true`、其中的请求 `r.ReadOnly = true`、文档 `d.ReadOnly = true`（模型字段注释明确写“can never be edited, saved”），但 MCP 的 `update_request`、`update_doc`、`upsert_doc`、`set_request_vars`、`set_mock_route` 都不检查这些 `ReadOnly` 标记，`SaveRequest`/`SaveDoc` 存储函数本身也不检查，会直接改写只读分享内容在本地缓存/目录里的文件。批量文档导入只在链接修复和 `deleteMissing` 删除时跳过了 `d.ReadOnly`（`mcp_docs_ext.go:491,508`），普通更新分支没跳过。

修复建议：

- 存储层把“文件已被其他程序修改”改成返回固定哨兵错误（`store.ErrExternalModified`）或自定义错误类型，MCP 错误转换处识别后统一返回 `errConflict`（`code: CONFLICT`），`structuredContent` 里除了 `code`、`message` 再附带 `currentVersion`（对当前磁盘正文/请求内容重算版本哈希）与 `expectedVersion`（本次提交带的版本值），方便程序直接读字段重试。
- `requestMap` 和 `list_requests` 增加 `version` 字段（对请求的核心内容字段算 SHA-256 前 16 位，与文档 `version` 同口径，命名、移动文件不改变该值），`update_request`、`upsert_request`、`set_request_vars` 增加可选 `expectedVersion`，不一致返回 `CONFLICT`。描述里写明“不传不做版本检查”。
- 在 `requireWritableCollection`（写包装器统一调用处）增加集合级只读判断：`c.ReadOnly` 为真时返回 `READ_ONLY`（原因 `share-read-only`），各工具定位到具体 `r`/`d` 后若 `r.ReadOnly` 或 `d.ReadOnly` 为真返回 `READ_ONLY` 并说明“来自只读分享，不能修改”。`import_requests` 逐条遇到只读项记为 `failed` 并给原因，`import_docs` 的更新/移动分支同样跳过或标失败，保持和 `deleteMissing` 一致的口径。

验收标准：

- 外部改盘后用 `update_doc` 和 `update_request` 写入均返回 `code == "CONFLICT"` 且 `structuredContent` 含 `currentVersion`，磁盘未被覆盖。
- 带 `ReadOnly=true` 的请求和文档调 `update_*` 返回 `READ_ONLY` 且内容不变。
- 两个客户端读同一 `version` 后先后带 `expectedVersion` 调 `update_request`，第一个成功、第二个返回 `CONFLICT`。

### M3 `dryRun` 预览挂在写工具上导致只读不可用、误弹确认框；被隐藏的写工具报错无原因（代码确认）

位置：`internal/app/mcp_tools_request.go:52-113`（`upsert_request(dryRun)` 和 `import_requests(dryRun)` 均经 `deps.write` 注册）、`mcp_tools_docs_batch.go:76-104`（`upsert_doc(dryRun)`）、`:156-180`（`restore_doc_batch(dryRun)`）；对比 `mcp_tools_docs_batch.go:126-140` 的 `preview_doc_import` 用 `deps.read` 注册；`internal/mcp/mcp.go:473-484`（`visibleLocked` 在 `s.ReadOnly` 时隐藏所有 `t.Write` 工具）、`:586-605`（不可见工具返回 RPC 错误 `-32602 tool not available`，可见写工具先跑 `Guard` 再跑 `Confirm`）；`internal/app/mcp_server.go:77`（`srv.ReadOnly = a.prefs.MCPReadOnly`）。

现象与影响：

- 项目里同时存在两种权限口径：`mcpWritable`（集合写开关）和 `prefs.MCPReadOnly`（服务端只读开关，直接过滤工具列表）。写工具上的 `dryRun: true` 本意是“只看看会改什么、不写盘”，但由于注册成了 `Write: true` 的工具，它同时受到四重限制：服务端只读模式下直接不出现在 `tools/list`；全局写开关没开时 `Guard` 返回 `READ_ONLY`；每集合只读时同样报 `READ_ONLY`；即使用户开了写权限，每次执行预览前还会弹一个“确认写入”对话框。模型只是想先预览一下导入结果让用户放心，反而触发一次写确认，用户体验和权限语义都很混乱。
- 文档批量导入专门加了只读 `preview_doc_import`（只读可用、不弹确认），请求批量导入 `import_requests` 却只有 `dryRun=true` 写路径，没有对应的只读 `preview_request_import`，模型容易忘了传 `dryRun` 就直接落盘。
- 当工具因 `ReadOnly`/`Groups`/`AllowTools` 过滤而不可见时，客户端调用它拿到的是 JSON-RPC 协议层错误 `-32602 tool not available: update_doc`，和“工具名字拼错了”完全无法区分。模型不知道是因为只读模式被禁用，只会反复换拼写重试。

修复建议：

- 沿用文档已有的 `preview_doc_import` 模式（它不动 `tool.Write` 的统一权限模型，最稳）：新增只读工具 `preview_request_import`（参数同 `import_requests` 但不需要 `dryRun`）和只读 `preview_restore_doc_batch`（参数同 `restore_doc_batch`，固定 `dryRun=true`）；写工具上的 `dryRun` 参数保留兼容，在描述里建议“预览优先用 `preview_*` 只读工具，不会弹确认框”。
- `callTool` 区分「工具不存在」和「工具存在但被当前模式隐藏」：前者返回 `-32602`；后者改为返回正常 JSON-RPC 结果 `toolError`（`isError: true`、`code: "READ_ONLY"`，说明“该工具被当前只读模式或工具分组配置禁用”），模型读到原因后就会停止重试或请用户调整开关。

验收标准：

- 关闭全局写开关且开启 `MCPReadOnly` 后，`preview_request_import` 与 `preview_doc_import` 仍在 `tools/list` 中，调用成功、返回计划动作且不写盘、不调用 `Confirm`。
- 只读模式下调用 `update_doc` 返回 `isError: true` 且 `structuredContent.code == "READ_ONLY"`（而非 `-32602`）。

### M4 文档写入路径不统一（首尾空白处理相反）、只能整篇替换且不返回新 `version`；读取返回形态不友好（代码确认）

位置：`internal/app/mcp_tools_docs.go:82,107`（`create_doc`/`update_doc` 用 `mcpArgString` 处理 `content`）、`:112`（返回 `{id, updated}`）、`:27-45`（`get_doc` 默认 `maxLines=0` 读全文）；`mcp_tools_args.go:32-37`（`mcpArgString` 内部 `strings.TrimSpace`）、`:507-533`（`docSlice` 行窗口与 `startLine > total` 处理）；`mcp_tools_docs_batch.go:34-44`（`rawContent` 保留原始字符串）与 `mcp_docs_ext.go:56-61,197`（`normalizeDocBody` 补末尾换行）。

现象与影响：

- 模型用 `update_doc` 写正文时，`mcpArgString` 会调用 `strings.TrimSpace`，把正文开头和结尾的空行、空格、缩进全部裁掉。例如 Markdown 末尾是一个缩进代码块或空行分隔时，尾部缩进被删掉；而用 `upsert_doc` 写同样内容走的是 `rawContent`（不做 `TrimSpace`）加 `normalizeDocBody`（只保证末尾有一个 `\n`），同一篇文档用两个工具写出来的正文不一样。`expectedVersion` 比对用的是写入后的正文哈希，之后模型用 `upsert_doc` 再提交原文时还会出现“没变”与“变了”判断不一致。
- `update_doc` 只支持整篇替换（工具描述还主动要求模型“请先 get_doc 读全文再改”）。改一份几百行接口文档里的一个参数说明，模型必须把整篇读回来再整篇生成，既消耗大量 token，又容易顺手改写没要求改动的表格格式和代码示例；成功后只返回 `{"id","updated":true}`，不带新的 `version` 和 `path`，模型紧接着改下一处还得再调一次 `get_doc` 拿版本号。
- 读取是按行切窗口（`startLine`/`maxLines`），写入却没有按行或按片段改的工具，读写粒度不对称。窗口读取还可能把三反引号代码块从中间切开，模型读到后半段不带开头的代码块，容易误判结构。`startLine` 传得比总行数还大时（`mcp_tools_args.go:520-522`），代码把它静默改成 `total`，返回最后一行内容且 `truncated: false`，调用方根本不知道自己传越界了。`outline: true` 分支（`docSlice` 第 513-516 行）只返回 `outline` 而没有 `content`/`startLine`/`endLine`/`truncated`，但工具描述（`mcp_tools_docs.go:27`）写的是统一返回这些字段。
- 读取返回形态：目前 `get_doc` 把 Markdown 正文塞进 JSON 的 `content` 字符串再整体序列化成文本。模型从 `content[0].text` 读到的是带 `\"`、`\\n` 转义符的 JSON 字符串，而不是直接可读的 Markdown 原文，文档越长、里面 JSON 示例越多，反斜杠和引号转义就越密，读起来费劲且更费 token。API 接口定义本身是键值结构，用 JSON 返回很合适；纯 Markdown 文档的正文则更适合直接以 Markdown 文本块返回。

修复建议：

- 统一正文处理：新增/抽出 `rawStringArg(args, "content")`（只校验是 string，不做 `TrimSpace`），`create_doc`、`update_doc`、`save_doc_image`（见 M6）与 `upsert_doc` 统一用它；写盘前统一调 `normalizeDocBody`（保证末尾恰好一个换行，与 `SaveDoc` 写盘行为一致），保证同一份正文从哪个工具写进去读出来都一致。
- 给 `update_doc`（或新增 `apply_doc_edits`）支持局部替换方式，三种互斥输入任选其一并在 schema 描述写清：
  - `oldText` + `newText`：精确字符串替换，要求 `oldText` 在正文里恰好出现 1 次（0 次报 `NOT_FOUND` 或 `INVALID_ARG`，多次报 `CONFLICT`/`AMBIGUOUS` 并返回出现次数与首处行号）；
  - `startLine` + `endLine` + `content`：按 1 起始的闭区间替换行（超出范围报 `INVALID_ARG`）；
  - 不传定位参数且传 `content` 时保持整篇替换兼容。
  内部统一走 `saveDocContent` 落盘并记编辑记录，成功后返回 `{id, path, version, updated, changedLines}`（`version` 用新正文的哈希），模型可以连续做多处修改而不用每步都全文重读。
- `docSlice`：`startLine > total` 且 `total > 0` 时返回 `INVALID_ARG`（写明总行数），或返回空 `content` 并标 `outOfRange: true`，不要静默重复最后一行；给 `get_doc` 设一个合理默认上限（例如 `maxLines` 不传时最多返回 400 行，并在返回里带 `nextStartLine` 供续读，`maxLines: 0` 显式表示读全文需在描述中讲清）；在 `content` 切片首尾落在代码块内部时返回 `inCodeFence: true` 提示模型缩小范围。`get_doc` 描述分别写清普通模式与 `outline: true` 模式各自返回哪些键。
- `get_doc` 的输出形态建议改为直接给 Markdown 文本：让工具 handler 支持返回非 JSON 文本（现在 `toolText` 已经支持非 JSON 字符串原样放进 `content[0].text`），`get_doc` 正文模式下 `content[0].text` 放干净的 Markdown 原文（首行可以放一行极短的元信息注释如 `<!-- doc:xxx version:ab12 start:1 end:200 total:500 truncated:true -->`），同时 `structuredContent` 保留 `{version, startLine, endLine, totalLines, truncated}` 结构化字段。这样只读 `content` 的模型直接读干净 Markdown，读结构化字段的客户端拿元数据，两全其美。

验收标准：

- 以空行、缩进空格开头/结尾的 Markdown 分别经 `create_doc`、`update_doc`、`upsert_doc` 写入，读回的 `content` 完全一致且都有单个末尾换行。
- 用 `oldText` 改一段 20 行的内容：唯一匹配时成功并返回新 `version`，重复匹配两次时报冲突且文件不变；改完不带 `content` 整篇也能立即用新 `version` 接着改下一处。
- `get_doc` 默认截断时返回 `truncated: true` 和下一页起始行，`content[0].text` 中正文不出现 JSON 字符串转义的 `\n` 序列。

### M5 历史工具下标对不上、默认拉全量；敏感变量与 Cookie 明文批量回传（代码确认）

位置：`internal/app/mcp_tools_history.go:13-43`（`list_history` 与 `get_history`）、`:44-56`（`list_cookies`）；`internal/app/mcp_scope.go:14-30`（`mcpHistoryRows` 过滤规则包含 `h.Root == ""`）；`internal/app/mcp_tools_read.go:129-148`（`get_environment` 明文返回 `secret` 变量）。

现象与影响：

- `list_history` 返回的每项只有 `method/url/status/at/...`，没有 `index` 也没有稳定 `id`；默认 `limit` 省略或 ≤0 时返回全部历史。`get_history` 工具描述写“`index` 是完整历史（旧→新）的下标，不是 list_history 结果里的下标”，但代码第 31 行用的是 `rows := a.mcpHistoryRows()`（按集合白名单过滤后的数组），`index` 作用在这个过滤后的数组上，既不是未过滤的 `a.history`，也不是某次 `list_history(limit=N)` 返回数组的下标。模型先调 `list_history` 拿到末尾 10 条，想查其中一条去调 `get_history(index=0)`，拿到的是过滤后全部历史里最早的那一条——完全答非所问，还可能把别的接口的历史响应当成当前调试接口的结果来分析。
- `mcpHistoryRows` 会把 `h.Root == ""`（来源不明的历史行）也放进可见列表（`mcp_scope.go:25` 注释解释是“避免看起来像丢数据”），与 `list_history`/`get_history` 描述里说的“只含已授权集合”不符。
- `get_environment` 把所有 `secret: true` 的环境变量以明文放进 `value` 返回。工具描述解释“Agent 发送请求需要取值”，但实际上 `send_request` 是在服务端进程里用 `a.envForCollection(c)` 替换变量的，模型根本不需要知道密码或 token 的明文。模型一旦调用 `get_environment`，所有密码和 token 就会进入第三方模型的上下文、可能被客户端记录到对话日志里。`list_cookies` 同样把 Cookie `Value` 明文全部返回。

修复建议：

- 给 `list_history` 每条记录返回定位字段：最小改动是返回该项在 `mcpHistoryRows()` 中的 `index`（从 0 开始）并改 `get_history` 描述为“`index` 为 `list_history` 返回项里的 `index` 字段值（按白名单过滤后的列表下标）”，同时把排序统一成新→旧（模型最关心刚发出的请求，返回项按新→旧排时 `index` 也同步按同一数组计算）；或者给历史行加稳定 `id`（时间戳+序号哈希）按 `id` 查询。两种选一种，`list_history` 返回的 `index`/`id` 必须直接就是 `get_history` 能用的入参。
- `list_history` 默认 `limit` 改为 20（上限 100，`limit <= 0` 时也夹到默认值而不是返回全部），增加可选 `collection` 参数按集合过滤。`get_history` 的 `body` 增加 `maxBodyChars` 参数（默认如 16384 字符）并返回 `truncated`。`list_history`/`get_history` 描述对无归属行统一口径：默认排除 `h.Root == ""` 的行，或返回里带 `originUnknown: true` 并在描述说明。
- `get_environment` 默认对 `secret: true` 的行把 `value` 返回为固定掩码（如 `"******"`）或不返回 `value` 只返回 `secret: true`，新增可选 `revealSecrets`（默认 `false`）在确实需要复制变量值时才返回明文，并在工具描述写明“发送请求由服务端自动替换变量，不需要先读明文”。`list_cookies` 增加 `includeValues`（默认 `false`，只回 `name/domain/path/expires` 等元数据）以减少会话 Cookie 泄露面。

验收标准：

- 构造至少 25 条不同 URL 的历史（含未授权集合和 `Root == ""` 的历史），调 `list_history` 默认返回不超过 20 条；取返回数组任意一项的 `index`（或 `id`）调 `get_history`，得到的 `url` 和 `at` 与该列表项完全一致。
- 未传 `revealSecrets` 时 `get_environment` 返回的 secret 变量不含明文值；调用 `send_request` 仍能把真实 secret 替换进请求并成功发送（用 `httptest` 服务验证收到的 Header）。

### M6 `set_mock_route` 丢原响应头，读取看不到响应头，`body` 被裁首尾空白（代码确认）

位置：`internal/app/mcp_tools_extra.go:74-108`（第 103 行 `r.Mock = &mockRule{Status: status, Body: mcpArgString(args, "body"), DelayMs: delay}`）、`mcp_tools_read.go:149-161`（`list_mock_routes` 只返回 `id/name/status/delayMs/body`）。

现象与影响：接口 Mock 常需要返回 `Content-Type: application/json`、`Set-Cookie` 等响应头。当前 `set_mock_route` 的 schema 没有 `headers` 参数，赋值时又新建整个 `mockRule` 结构体不带原 `Headers`——模型只是想改一下 Mock 的状态码或延迟，原有响应头就被清空了（虽然描述末尾括号提了“已有响应头不保留”，但模型很容易忽略这句；`list_mock_routes` 连现有响应头都看不到，模型也无从知道要保护什么）。另外 `body` 用 `mcpArgString` 读取会把 JSON/文本正文末尾的换行和空格裁掉，Mock 返回体字节数与模型设定不一致。

修复建议：

- `set_mock_route` schema 增加 `headers`（复用 `deps.kvList("Mock 响应头")`）和可选 `preserveHeaders`（默认 `true`）：传了 `headers` 就替换响应头（`enabled: true` 的行生效），没传 `headers` 时保留 `r.Mock.Headers` 原有值。`set_mock_route` 需要保留在只读权限管控之外吗？不需要，它仍是写工具，但要保持响应头不意外丢失。
- `list_mock_routes` 返回项增加 `headers`（以及 `enabled` 行字段一致）。
- `body` 改用 `rawStringArg`（见 M4）保留原始字符串，写入后返回 `{id, status, delayMs, headers}` 供确认。

验收标准：先建带 `Content-Type: application/json` 和 `X-Trace: 1` 的 Mock 规则，调 `set_mock_route` 只传 `status: 418`，重载集合后两个响应头仍在，`list_mock_routes` 能读出它们；`body` 末尾换行原样保留。

### M7 独立 stdio `mcpserver` 与桌面内嵌 MCP 同名工具契约不一致、快照过期、缺只读标注（代码确认）

位置：`cmd/mcpserver/main.go:214-225`（`tools()` 启动时一次性扫描到 `reqs`/`docs` 缓存，`tool()` 构造 `mcp.Tool` 只设 `Group: "read"` 不设 `ReadOnly: true`）、`:165-168`（`scanDocs` 跳过子目录的 `README.md`）、`:286-310`（stdio `get_request` 同名取第一个、返回 `body`/`bodyFields`/`body` 键）、`:325-343`（stdio `get_doc` 用启动时缓存的 `d.Content`）；`internal/mcp/tool_listing.go:27-29`（`readOnlyHint` 只由 `t.ReadOnly` 决定）；`internal/mcp/mcp.go:839-883`（`ServeStdio` 复用同一 `callTool`/`toolText`）。

现象与影响：本项目对外有两种接 MCP 的方式——桌面开 HTTP `/mcp` 和独立 `cmd/mcpserver` 进程走 stdio。它们工具名相同（`list_collections`、`list_requests`、`get_request`、`list_docs`、`get_doc` 等），但外部 Agent 用起来完全是两套规则：

1. `tools/list` 在 stdio 下没有任何 `readOnlyHint: true`（`tool()` 没设 `ReadOnly` 字段），宿主客户端无法自动识别这些是只读工具，有的宿主会因此每次调用都弹人工审批，拖慢读取速度。
2. 同名请求在 stdio 的 `get_request` 里按名称取第一个就 `break`（`:292`），而桌面版同名会报 `CONFLICT` 并列出候选。stdio 用错接口不会报错，返回的是另一个同名接口，Agent 可能照着错误的接口去写代码或发请求。
3. 入参 `id` 和返回字段键不同：stdio 的 `id` 是 `集合名/相对路径`（`:94`），桌面版 `r.ID` 是不带集合名前缀的集合内路径或 `meta.uid`（`request.go:6-8`）；stdio 的 `get_request` 返回 `body` 和 `bodyFields`，桌面版返回 `bodyRaw` 和 `fields`；stdio 的 `get_request` 也没有 `collection` 参数（桌面有）。Agent 在一个环境里拿到的 `id` 或字段名直接照搬到另一个环境会找不到对象或静默丢字段。
4. stdio 启动后永不重扫：`scanRequests`/`scanDocs` 只在启动时跑一次，文档 `Content` 也缓存了。桌面、git 或其他工具在 stdio 进程运行期间新增或修改了接口文档，`list_*` 看不到新接口，`get_doc` 读到的还是旧正文。另外 stdio 跳过了所有子目录里的 `README.md`，桌面版 `list_docs` 却会把它们列出来，两边看到的文档清单不一致。

修复建议：

- 长期正确做法（推荐一次做到位）：把工具定义与 handler 下沉到不依赖 `app` 的公共包（读取直接走 `internal/store` 的文件解析函数），桌面内嵌和 `cmd/mcpserver` 只是给同一组 handler 传不同的运行上下文（桌面传内存集合指针并触发重载/确认，stdio 传磁盘只读加载器）。这样同名工具天然共用一份 schema、一套定位规则、一种返回结构。
- 在完全合并之前，最小修复先做到“同名同契约”：
  - `cmd/mcpserver` 的 `tool()` 补上 `ReadOnly: true`。
  - `scanRequests`/`scanDocs` 抽成每次工具调用（或带 1 秒缓存）重新读取磁盘，`get_doc`/`get_request` 按文件路径实时读最新内容。
  - 去掉子目录 `README.md` 的特殊跳过（或桌面与 stdio 统一按 `frontmatter` 判定，不两边各一套）；`id` 统一用集合内相对路径（或 uid 优先、路径兜底），同名多匹配统一返回 `errAmbiguous`/`errConflict`（`ToolError` 带 `AMBIGUOUS` 码）并列出候选 `id`。
  - 对齐返回字段名（统一用 `bodyRaw`/`fields`，或提供别名并在文档固定主键名），`get_request` 支持 `collection` 参数。工具 handler 返回 `ToolError` 错误码（如 `NOT_FOUND`/`INVALID_ARG`），让 stdio 的 `structuredContent.code` 与 `mcpInstructions` 承诺一致。
- 契约测试增加一套对 stdio `tools(roots)` 和桌面 `a.mcpTools(...)` 的交叉比对：同名工具的 `InputSchema` 属性名集合、必需字段、`ReadOnly` 标记必须一致。

验收标准：

- stdio `tools/list` 全部工具带 `readOnlyHint: true`；同名工具的入参 schema 与桌面版一致。
- stdio 进程运行期间在集合目录里修改某篇 `.md` 正文或新建一篇 `.md`，随后 `get_doc`/`list_docs` 立即读到新内容；同名请求调 `get_request` 返回 `AMBIGUOUS` 而不是第一个匹配项。

### M8 OpenAPI 导入导出未接入 MCP，脚本/提取规则无法读写，鉴权状态读取不全（代码确认）

位置：`internal/app/mcp_tools.go:99-122`（`reqProps` 只有 HTTP 基础字段，无 `scriptPre`/`scriptPost`/`extract`）、`internal/app/mcp_tools_args.go:452-469`（`requestMap` 不输出 `ScriptPre`/`ScriptPost`/`Extract`）；`internal/store/collection.go:700,722`（`SaveRequest` 支持把 `script` 和 `extract` 落盘）；`internal/app/store_bridge.go:64-65`（`ImportOpenAPI`/`ExportOpenAPI` 已映射给界面用，但 MCP 未注册工具）；`internal/model/request_types.go:16-21`（`MCPAuthTypes = ["none","bearer","inherit"]` 为测试钉住的有意收窄）；`mcp_tools_args.go:459`（`requestMap` 只返回 `authType`）。

现象与影响：

- 项目本身支持导入 OpenAPI、导出 OpenAPI，但 MCP 没有暴露这两个入口。用户让外部 Agent“把这份 Swagger/OpenAPI 同步进集合”或“导出 OpenAPI 3.0 给我”，模型只能自己解析 OpenAPI 再逐接口拼装几十字段的 `import_requests`：路径参数、嵌套 schema、公共响应头、请求示例转换全靠模型手写容易错，token 消耗也很大；导出方向 MCP 只能给 Markdown 格式的 `export_markdown`。
- 典型 API 调试链路是“先调登录接口 → 用提取规则把返回里的 `token` 存成变量 → 后续请求自动带上”。`Request` 模型里有 `Extract`（响应提取规则）和 `ScriptPre`/`ScriptPost`（前后置脚本），存储层也支持保存，但 MCP 的 schema 和 `get_request` 返回里都没有它们：模型看不到已有接口配置的提取规则和脚本，用 `import_requests` 建接口也没法写提取规则，导入后用户发现界面里脚本或提取配置是空的。
- `MCPAuthTypes` 只提供 `none`/`bearer`/`inherit` 是项目有意收窄（避免模型只写了类型没写密码导致鉴权失效），不必推翻。问题在于 `get_request` 只返回 `authType`，比如一个接口是 `basic` 或 `apikey`（在界面配好的），返回里 `authType` 是 `"basic"`，模型不知道账号密码或 key 到底填没填；是 `inherit` 时模型也看不到继承自集合还是分组、继承的是什么类型的鉴权。模型很容易误判“接口还没配鉴权”，然后用 `authType: "bearer"` 把它覆盖掉，破坏用户原本配好的 basic 认证。

修复建议：

- 接入两个工具（沿用存储层现有函数，控制单次返回与落盘量）：
  - 只读 `export_openapi`：参数 `collection`、可选 `folder`、可选 `format`（若界面支持 OpenAPI 3.0 JSON/YAML 则对齐界面选项），返回 `{"format":"json","content":"..."}`，超过 2 MB 时提示缩小 `folder` 范围或导出到指定导出任务。
  - 写工具 `import_openapi`：参数 `collection`、必填 `content`（OpenAPI JSON/YAML 文本，单次限制如 2 MB，或走导入文件接口）、可选 `folder`（导入到指定分组下）、可选 `overwriteMode`（默认新建/跳过或调用存储层现有导入冲突策略，写清楚）、`preview` 由只读工具 `preview_openapi_import`（或只读参数）支持先看导入数量、分组结构、警告（`Warnings`）再落盘。落盘统一走 `SaveRequest` 与 `mcpReload` 保持写保护、审计与编辑记录。
- 在 `reqProps` 增加 `scriptPre`、`scriptPost`（字符串）、`extract`（数组，元素含 `name`、`json`/`header`/`status`，字段名与 `ExtractRule` 的 json tag 对齐），在 `applyRequestArgs` 和 `requestMap` 中读写这三个字段，`extract` 同样遵循“传了整体替换、非法行报错不静默跳过”（见 S4）。`create_request`/`update_request` 传了脚本或提取规则后用 `json.Valid`/脚本语法检查做一次轻量校验，报错定位到字段。
- 鉴权展示与防误覆盖：`get_request`（`requestMap`）增加非敏感的鉴权摘要字段 `authSummary`（说明 `authType`、`configured: true/false`、`key`/`in` 等非敏感参数名以及 `inherit` 来源如 `collection`/`folder`），不默认返回明文密码/token；同时在 `update_request` 描述里加一句“`authType` 与 `authToken` 不传则保持原鉴权设置不变；修改其他字段请勿顺带传 `authType`”。如果产品决定允许 MCP 设置 `apikey`/`basic`，新增一个结构化 `auth` 对象参数（含 `type/username/password/key/value/in`）比给平铺字段加枚举更清晰。

验收标准：

- 含 `script`/`assert`/`extract` 的请求通过 `get_request` 能看到提取规则和脚本；用 `update_request` 改 `summary` 不传脚本/提取字段时，落盘重载后原有脚本、提取规则和 `basic` 鉴权全部不变。
- 导出一个包含两级目录和请求体的集合为 OpenAPI，再用 `import_openapi` 导入到临时集合，接口数量与方法/路径/请求体字段一致，`preview` 路径不写任何文件。

---

## 五、性能与上下文开销详情

### P1 响应体、列表、搜索、导出默认返回量过大，美化 JSON 与双份内容放大体积（代码确认 + 样例测算）

位置：`internal/app/mcp_send.go:51-56`（单发 `body` 上限 1 MiB）、`mcp_tools_send.go:38-70`（`run_collection` 把所有请求含最多 1 MiB 正文的 `summary` 放进一个数组）、`mcp_tools_history.go:38`（`get_history` 的 `body` 不截断）；`mcp_tools_read.go:46-65,103-121,174-180`（`list_requests`/`search_requests`/`export_markdown` 无条数或大小上限）；`mcp_tools_args.go:57-60`（`mcpJSON` 使用 `json.MarshalIndent` 两空格缩进）、`:507-533`（`get_doc` 默认读全文）；`internal/mcp/mcp.go:631-640`（成功结果同时放 `content[].text` 字符串与 `structuredContent`）。

量化与影响：

- 单发 `send_request` 允许返回 1 MiB 正文：纯 JSON 或中文文本约合 25 万～80 万 token，已经超过多数模型的单次上下文容量。HTTP 传输层还没限制响应大小——`run_collection` 对集合里每个请求循环调 `a.mcpSend`，每条都可能带 1 MiB `body`；100 个请求平均返回 100 KB 就是约 10 MB 的 `summary` 数据，序列化后 HTTP 响应体达十几 MB（`content` 文本一份、`structuredContent` 再一份），不仅撑爆模型上下文，还会直接触发客户端自身的响应体上限报错，整个批量执行结果丢失。
- `run_collection` 的顺序执行没有整体时间预算（`context.Background()`），每个请求超时默认 20 秒（`硬规则.md` 第 26 条），100 个请求最坏要跑 2000 秒，而客户端在 60 秒左右就会超时放弃，剩下的请求还在后台继续往外发（见 S2 的 context 问题）。
- 本地用一份典型 `get_request` 返回样例测算：两空格缩进的 JSON 为 1842 字符，紧凑 JSON 为 1263 字符，仅缩进和换行就多出 45.8% 字符量。`content` 文本块里塞这串带缩进的 JSON，外层 JSON 序列化时还要把每个换行转义成 `\n`，线上传输字节进一步膨胀。
- `run_collection` 的 `folder` 过滤（`mcp_tools_send.go:54`）只匹配 `r.Folder` 恰好等于目标目录的请求，不包含子目录里的请求，但工具描述只写“可用 folder 只跑某个分组”，用户或模型选了一个父分组时会漏跑子目录接口而不自知（`list_requests` 的 `folder` 过滤同样只匹配当前这一层）。

修复建议：

- 收紧返回正文的默认值（参数可调大）：
  - `send_request` 增加 `maxBodyChars`（默认 16384 字符）与 `environment`（见下方补充），截断时返回 `truncated: true`、`bodyTotalBytes`；非文本类型响应（根据响应 `Content-Type` 判断 `image/*`、`application/octet-stream`、zip/pdf 等）不直接把二进制塞进字符串，返回 `binary: true`、`contentType`、`bytes` 和可选前 256 字节十六进制预览（`send` 结果若拿不到 `Content-Type` 则给发送返回结构补 header 摘要或按 `res` 已有字段判断）。
  - `run_collection` 默认只回摘要（`id/name/method/url/status/durationMs/passed/failed/failures/truncated` 及每条正文前 512 字符摘要或完全不带正文），新增 `includeBody: true` 与 `maxBodyChars`（设置 `includeBody` 时每条默认最多 2048 字符）才会带正文；单次最多执行 50 条（超过提示传 `folder` 或加 `limit`/`cursor` 分批执行），并增加可选 `folderRecursive`（或默认 `folder` 含子分组，描述写清）与整体时间预算 `totalTimeoutSec`（默认如 120 秒，超时停止并返回已完成的部分结果）。
  - `get_history` 的 `body` 默认截断到 16384 字符并提供 `maxBodyChars`。
- 列表/搜索/导出加分页与默认上限：`list_requests` 和 `search_requests` 返回 `{items: [...], total: N, truncated: bool, nextCursor: "..."}`（配合 S1 顶层对象），`limit` 默认 50、上限 200，支持 `folderRecursive` 参数（默认 `true` 更符合分组直觉，写进描述）；`search_requests` 空 `query` 时不要默认倒全部全文，返回前 `limit` 条并提示传更具体的词；`export_markdown` 增加可选 `folder`（导出指定分组）与 `maxChars`（默认 100000，超出截断并提示缩小范围），或返回导出保存路径由客户端自行读取。
- `mcpJSON` 改为紧凑序列化 `json.Marshal`（或仅在 `structuredContent` 给结构化值、`content[0].text` 给紧凑 JSON），消除缩进开销。`list_collections` 的 `listChanged` 能力字段与工具排序已按名字排序（`mcp.go:469`），保持排序稳定有利于客户端提示缓存命中。

补充（与 P1 同属发送体验）：`send_request` 没有 `environment` 参数，只能按当前界面选中的环境发送（`mcp_send.go:37` 用 `a.envForCollection(c)`）。模型想测测试环境或预发环境时，只能先用 `update_environment` 改环境变量再发送，这会改动用户共享的环境文件且影响并发的手工测试。建议给 `send_request` 增加可选 `environment`（环境名，本次发送临时使用该环境的变量副本，不修改当前选中环境、不写盘），用 `a.envForCollection(c)` 的同一份变量合并逻辑按指定环境名构造 `env` 传给 `send`。

验收标准：

- 本地 `httptest` 服务返回 2 MB JSON 文本，`send_request` 默认返回正文不超过 16384 字符且 `truncated=true`；`run_collection` 跑 20 个各返回 100 KB 的请求，默认结果总大小小于 100 KB。
- 指定非当前激活的 `environment` 调 `send_request`，目标服务器收到该环境变量的值，而界面当前激活环境不变、`environments/*.yml` 文件 mtime 不变。

### P2 48 个工具的 schema 每次会话全量下发、重复内联，缺 `outputSchema` 与统一语言（代码确认）

位置：`internal/app/mcp_tools.go:16,72-120`（`kvList` 返回同一个 `kvItem` map 被 `headers`、`params`、`bodyForm`、`vars`、`response.headers` 等多处内联复用，序列化时完整展开 5 次以上）；`internal/mcp/tool_listing.go:12-45`（只输出 `inputSchema`，不输出 `outputSchema`）；`mcp_tools.go:48`（属性描述走 `T()` 跟随界面语言），对比 `mcp_tools_read.go:13,85` 等工具描述全是硬编码中文（未包 `T()`）。

现象与影响：

- 每次客户端连接都会拉一次 `tools/list` 并常驻在模型系统上下文里。48 个工具中，`kvItem`（含 5 个字段描述）和 `fieldItem`（5 个字段描述）在同一份 JSON 里重复内联很多次；大量描述重复写“传数组即整体替换”。粗算这套 schema 占用约 1.5 万～2.5 万 token，即使用户只是让模型读一篇文档，也为用不到的 Mock、回收站、历史、环境写工具付了这笔固定上下文成本。
- `toolListing` 不输出 `outputSchema`，配合 S1 补齐结构化返回后，建议给工具声明输出 schema（客户端可做校验和字段映射）。
- 属性描述经过 `T()` 跟随界面中英文设置，而工具描述是写死的中文，英文界面下 `tools/list` 里同一工具的 `description` 是中文、`inputSchema.properties` 描述是英文，对英文优先的模型来说指令一致性变差。另外 `mcpResultContract`（`"JSON 输出；失败见 structuredContent.code。"`）在英文模式下也是硬编码中文拼在英文工具描述前。

修复建议：

- 控制工具默认暴露数量与重复文本：优先用工具自身的 `Group`/`MCPGroups` 配置把工具分成常用核心组（集合/请求/文档的增删改查与发送）和低频扩展组（Mock、回收站、历史、审计、批次），默认开启常用组并在 `initialize.instructions` 写明“还有环境、Mock、回收站等工具组可在设置中开启”（注意 `capabilities.tools.listChanged` 当前是 `false`，如果面板允许不改配置即时开关工具组，需同步重启服务或在开启后推送 `tools/list_changed` 并把 `listChanged` 置 `true`）。不建议为了少 schema 而做 `call_tool` 元工具代理，那会增加模型调用轮数，除非实测验证收益。
- 压缩 schema 描述文本：字段级共性说明集中到数组的 `description` 写一次，`items` 里不再重复长句；`mcpResultContract` 放进 `instructions` 一处说明即可（`instructions` 在 `initialize` 里已经返回了，每个工具描述再拼一遍前缀是 48 份重复开销），或保留极短统一后缀且跟随 `i18n` 英文表。
- 补齐英文词条：工具描述统一用 `T()`（把英文翻译加进 `internal/i18n/locale_en.go`），`TestNoMissingEnglishEntries` 门禁会自动检查漏翻。

验收标准：

- 压缩前后序列化 `tools/list` 的字节数下降明显（目标至少减少 30%），且 `TestMCPThroughServer`、契约测试全部通过。
- 英文语言环境下 `tools/list` 的工具描述和属性描述均为英文，不出现中英混杂。

---

## 六、可维护性问题详情

### O1 工具描述与真实返回字段漂移，现有契约测试拦不住（代码确认）

位置：`internal/app/mcp_tools_contract_test.go:265-356`（`TestMCPToolDescriptionsActionable` 只检查描述长度 ≥12 字和固定关键词；`TestMCPToolSchemasDeclareEnumsAndShapes` 只查少数字段的枚举与必填）；`internal/app/mcp_tools_read.go:85`（`get_request` 描述写返回含 `body`，`requestMap` 实际没有 `body` 键）；`mcp_tools_history.go:30`（`get_history` 描述写“完整历史下标”，实际是过滤后数组下标）。

现象与影响：本项目明确追求“模型看 schema 和描述就能一次调对”，但描述与实现没有机器校验的对应关系。`get_request` 描述里的 `body` 漂移后已经误导了模型传参方向（与 S4 叠加），现有测试只查描述里有没有某几个关键词，无法发现字段名写错或返回结构改了没改描述。

修复建议：

- 把契约测试从“包含关键词”升级为“结构断言”：为核心读写工具维护一张“期望返回字段集合”表（例如 `get_request` 必须含 `bodyType`、`bodyRaw` 等，明确不含 `body`），测试里直接调用 handler 拿到结果并 `json.Unmarshal` 后逐项比对。
- 同时加一条静态或半静态检查：工具描述和参数描述中出现的形如返回键名的词（或在 schema 顶层加一个可选 `x-returns` 字段列出返回字段名，仅用于测试校验，不进 `tools/list` 输出）与 handler 实际返回的键集合求差，测试里强制一致。
- `get_doc` 等有两种返回分支的工具，在 schema/描述里分别写清各分支字段，测试覆盖 `outline=true` 与普通两种分支。

验收标准：故意把 `requestMap` 里的 `bodyRaw` 改名为 `bodyData`（或改描述里的字段名），新增的结构断言测试立刻失败。

### O2 确认弹窗与审计把大参数原样倒出，可读性与上下文双重浪费（代码确认）

位置：`internal/app/mcp_server.go:255-261`（`confirmMCP` 对 `args` 做 `json.MarshalIndent` 全量展示）；`internal/mcp/mcp.go:104-117`（审计记录保留 `Args` 完整内容，`limit: 500`）、`:330-366`（`redactMap` 只脱敏敏感键名和路径，正文内容原样保留）；`internal/app/mcp_tools_history.go:57-62`（`get_audit` 默认 `limit<=0` 返回最近最多 500 条完整参数记录）。

现象与影响：

- 用户在桌面端处理 `create_doc`/`update_doc`/`save_doc_image` 的写确认弹窗时，弹窗文本框里塞的是完整参数 JSON：一篇 50 KB 的 Markdown 全是 `\n` 转义，一张 1 MB 图片是 1.4 MB 的 base64 长串，用户在弹窗里根本看不清模型到底要改哪个文件、改了什么内容，只能盲点允许或拒绝。
- `get_audit` 默认返回最多 500 条审计记录，每条都带着完整的 `content`（文档全文）或 `bodyRaw`（请求体）——虽然密码、token、Authorization 等值已被脱敏（这一点做得很好），但业务字段、文档正文全部一次性灌进模型上下文，既撑大上下文又暴露了本该只留在集合内的业务数据。

修复建议：

- 确认弹窗的展示文本与审计摘要分开生成：弹窗里显示工具中文标题、目标集合名、目标对象（请求/文档名称与路径）、变更摘要（如修改了哪些字段名、新增多少字符/图片大小 KB，正文类修改展示前后最多 20 行 diff 或首尾片段预览，图片只显示尺寸和字节数不显示 base64）；完整参数不放在弹窗长文本里。
- `AuditEntry` 记录参数时做体积封顶：超长字符串字段（如 `content`、`bodyRaw`、`data` 超过 2 KB）存为截断预览并附 `truncated: true`、原始字节数（`originalLen`），图片 `data` 直接存 `"[image base64, N bytes]"`。
- `get_audit` 默认 `limit` 改为 20（上限 100），返回时只带 `{time, tool, ok, error, durationMs, summary}`（或截断后的关键参数），需要看单条完整参数时再加专用参数按需读取。

验收标准：传 1 MB 图片调用写工具时，确认弹窗文本小于 2 KB 且不含 base64 串，审计 JSONL 单行小于 8 KB 且敏感字段仍脱敏；`get_audit` 默认返回不超过 20 条摘要。

---

## 七、建议的整体修复边界（与“Markdown 还是结构化”设计原则对齐）

综合上面的问题，这个项目的定位是 API 接口 + Markdown 文档的客户端，MCP 返回格式不用一刀切：

- 接口定义（`get_request`/`list_requests`/`export_openapi` 这类）本身就是键值结构，用结构化数据返回最合适：外层统一是对象（修正 S1 的数组 `structuredContent`），核心字段保持扁平稳定的 camelCase 键名（避免一会儿 `body` 一会儿 `bodyRaw`），并提供 `outputSchema` 方便客户端程序直接映射。`content[0].text` 放紧凑 JSON 即可，不要再放两空格缩进版本。
- Markdown 文档正文（`get_doc`）适合直接给模型干净的 Markdown 原文文本块，版本号、行范围、截断标记放在结构化字段（以及文本头一行简短注释）里；写入 `update_doc` 的参数仍用 JSON（`content` 是 Markdown 字符串，加上 `expectedVersion` 和局部替换定位），写回返回 `{id, version, updated}` 不带整篇正文。局部修改用 `oldText/newText` 或行区间替代整篇覆盖，解决长文档“改一段必须全文重写”的问题。
- 写入结果与错误信封保持统一：成功返回 JSON 对象（或 Markdown 正文 + 元数据对象），失败一律 `isError: true` + `structuredContent: {code, message, ...附加诊断字段}`（`currentVersion`、候选路径列表 `candidates`、字段错误 `field`），并保证旧版协议（`2024-11-05`、`2025-03-26`）下错误信息也能从 `content[0].text` 里直接读懂。
- 不要把内部存储结构（如磁盘 YAML 的 `Extra` 原始 map 或未脱敏的 `AuthToken`/`Secret` 字段）直接透传给模型；外部程序改文件、分享只读、只读模式这些约束都要在模型可见的返回值和错误码里有明确反馈。

## 八、实测记录与复核方式

### 1. 环境说明

- 审查读取源：分支 `codex/request-form-dirty`（提交 `99434bc80ca0ed07aa438ec737ab06364f973ea5`），通过仓库共享 `.git` 对象库 `git archive` / `git show` 导出到沙箱本地目录后阅读分析。
- 工作树暂存区核对：`git --git-dir=<repo>/.git --work-tree=...` 在 `GIT_INDEX_FILE` 指向 `.git/worktrees/api-doc-mygo-worktree/index` 副本的情况下执行 `git diff --cached --name-status 99434bc`，输出为空（无已暂存但未提交的差异）。
- 协议探针环境：沙箱自带 Go 版本为 `go1.24.4 linux/amd64`，仓库 `go.mod` 标的是 `go 1.27.4`。由于 `internal/mcp`（`mcp.go`、`tool_listing.go`）和 `internal/redact`（`redact.go`）只引用标准库，探针把它们原样复制到临时 module（`go.mod` 声明 `go 1.24`，只把 `redact` 的 import 路径改成临时模块名）后用 `GOTOOLCHAIN=local go test` 编译运行。探针没有修改仓库代码，运行结束不在仓库目录留下测试文件。

### 2. 协议探针实测输出（原样）

探针 `TestProbeProtocolContracts` 输出：

```text
PROBE1 negotiated=2025-06-18 list_structuredContent_is_array=true
PROBE2 negotiated=2024-11-05 has_structuredContent=true
PROBE3 requested=2025-11-25 responded=2024-11-05
PROBE4 confirm_refused isError=<nil> structuredContent=<nil> content_text=已拒绝写操作：write_item
PROBE5 tools=2 with_outputSchema=0
PROBE6 oversized_http_status=200 body={"jsonrpc":"2.0","error":{"code":-32700,"message":"parse error"}}
```

探针 `TestProbeOversizedImageBase64` 输出（发送解码后正好 4 MiB 的图片 base64）：

```text
IMAGE_PROBE request_bytes=5592514 http_limit=4194304
IMAGE_PROBE status=200 resp={"jsonrpc":"2.0","error":{"code":-32700,"message":"parse error"}}
```

两次测试运行结果均为 `PASS`（探针是断言当前实际行为并打印数值，因此 `PASS` 表示已复现报告中描述的现状，不代表这些现状正确）。

### 3. 其他量化测算复核

- base64 体积计算：4 MiB 二进制（4,194,304 字节）经标准 base64 编码后为 `ceil(4194304/3)*4 = 5,592,408` 字节，加上 JSON-RPC 字段名和外层信封约 106 字节，共 5,592,514 字节（实测一致），是 4 MiB（4,194,304 字节）HTTP 上限的 1.333 倍。
- 美化 JSON 开销测算：对含 4 个请求头、2 个查询参数、2 个请求体字段、断言和响应示例的典型请求对象用 Python `json.dumps` 分别按 `indent=2` 与紧凑分隔符序列化（`ensure_ascii=False`），结果为 1842 字符对 1263 字符，缩进版本多出约 45.8% 字符数。
- 其余标「代码确认」的条目均可在上面列出的文件与行号直接核对调用顺序（先改共享指针再保存、错误构造器返回类型、`vm.Set` 的变量名、schema map 的键集合），未在本沙箱编译整个 `internal/app` 界面程序（依赖 `mygo` GPU 界面框架与完整依赖缓存）。

---

## 九、核实与修复结果（2026-12-31）

核实结论：本文所列 S1–S6、M1–M8、P1、P2、O1、O2 各项问题经逐条读码与测试验证**均确实存在**，已按下列范围修复，并在 `internal/app/mcp_audit_20261231_test.go` 补了回归测试。

### 已修复

| 编号 | 修复内容 |
|---|---|
| S1 | `structuredContent` 顶层数组包成 `{"items":[...]}` 对象；只有协商到 `2025-06-18` 才输出该字段；未知/缺省协议版本回退到最新支持的 `2025-06-18` |
| S2 | 确认被拒返回 `isError=true` + `CONSENT_DENIED`，超时返回 `CONSENT_TIMEOUT`（新增 `Server.ConfirmErr`）；确认等待从 60s 降到 30s |
| S3 | 断言 schema 示例改为 `response.status === 200`；写入时拒绝 `res.` 别名并提示改用 `response.`（`INVALID_ARG`） |
| S4 | 协议层 `callTool` 增加入参 schema 校验（`type`/`required`/`enum`/`additionalProperties`/`items`），顶层工具 schema 设 `additionalProperties: false`；错键给出「是否想传 xxx」提示，类型不符返回 `INVALID_ARG` |
| S5 | `update_request`/`upsert_request`/`set_request_vars` 在克隆上修改，写盘成功才回写；`update_doc`/`create_doc` 走 `saveDocContent`（失败恢复正文）；`update_environment`/`set_mock_route`/`delete_mock_route` 失败恢复内存 |
| S6 | HTTP 请求体上限提到 12 MB；超限返回 HTTP 413 与体积说明（不再是 `-32700 parse error`） |
| M1 | `upsert_request` schema 补声明 `collection`（批量条目仍不声明） |
| M2 | 存储层「外部程序修改」改为 `store.ExternalModifiedError`，映射为 `CONFLICT` 并带当前版本；新增只读分享保护（集合/请求/文档 `ReadOnly` 时写工具返回 `READ_ONLY`） |
| M3 | 隐藏工具（只读模式/分组白名单）返回 `READ_ONLY` 工具错误而非 `-32602`；新增只读 `preview_request_import`（工具数 48→49） |
| M4 | `create_doc`/`update_doc` 改用不裁剪空白的参数并统一末尾换行；`update_doc` 返回新 `version`/`path`；`get_doc` 行窗口越界返回 `outOfRange` |
| M5 | `list_history` 返回 `index` 字段，`get_history` 按下标语义统一；`get_environment` 新增 `revealSecrets`（默认只回掩码） |
| M6 | `set_mock_route` 不传 `headers` 时保留原响应头，新增 `headers` 参数，`body` 不裁剪空白；`list_mock_routes` 返回 `headers` |
| M7 | stdio `mcpserver` 工具补 `ReadOnly: true`；每次调用实时重扫磁盘；`get_request`/`get_doc` 同名歧义返回 `AMBIGUOUS` |
| M8 | `get_request`/`update_request` 支持 `scriptPre`/`scriptPost`/`extract`；`get_request` 增加 `authSummary` |
| P1 | `send_request` 默认把响应体截断到 16384 字符（`maxBodyChars` 可调，上限 1 MB）；`run_collection` 默认只回摘要（`includeBody` 才带正文） |
| O2 | 审计记录对超长字符串参数截断为 2048 字节预览（base64 只记字节数） |

### 未在本轮改动（保留现状）

- P2（schema 体积、outputSchema、英文描述统一）与 O1（契约测试结构断言）属于体验与可维护性改进，范围较大，未在本轮修改；工具描述仍为中文（`T()` 跟随界面语言）。
- M7 的「stdio 与桌面共用一套工具实现」长期方案未做，本轮只做了最小修复（只读标注、实时扫描、同名歧义、错误码）。
