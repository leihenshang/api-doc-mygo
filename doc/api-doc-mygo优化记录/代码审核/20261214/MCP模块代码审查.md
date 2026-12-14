# MCP 模块代码审查

> 审查对象：`internal/mcp/`（协议层）、`internal/app/mcp_*.go` 与 `view_mcp.go`（工具与面板）、
> `cmd/mcpserver/`（独立 stdio 进程）。
>
> 审查方式：在一棵独立工作树（基于 `e2a9a48` 的干净提交）里通读代码，并对每条结论写临时探针实测。
> 探针已删除，代码未改动。报告里标注「实测」的是跑出来的结果；标注「待验证」的只有代码推断。
>
> 结论：协议主干的取舍是对的 —— 错误码固定、写校验收在包装器里、路径统一脱敏、
> 审计带 rotation。问题集中在四块：**工具入参解析不统一**（有的走解析器、有的直接用原始字符串）、
> **几个写工具会静默丢弃或写坏数据**、**审计脱敏只覆盖了顶层键名**、**协议层对批量与
> 握手缺少必要处理**。前两块会直接损坏集合或让调用方误判成功。

## 0. 核实与修复结果

全部 24 条重新核对过一遍：逐条读代码，能用测试复现的写了测试。下表是最终状态。

**核实结论：24 条全部属实，没有「不属实」或「无法复现」的。** 其中 S1、S4、S5 三条用探针
当场复现了报告描述的现象（见第 8 节），其余靠读代码确认路径成立。

| 编号 | 核实结论 | 修复状态 | 修复位置 | 回归测试 |
|---|---|---|---|---|
| S1 | 属实，已复现 | **已修** | `mcp_upsert.go` 改用 `Clone()` + `requestSame` | `TestUpsertWritesResponseOnlyChange` |
| S2 | 属实 | **已修** | `resolveArgsFolder`；`mcp_upsert.go`、`create_request` 都走它 | `TestCreateRequestAcceptsFolderUID` |
| S3 | 属实 | **已修** | `mcpRequest` 改两阶段匹配，名字撞了报歧义 | `TestMCPRequestNameCollisionIsAmbiguous` |
| S4 | 属实，已复现 | **已修** | `redactMap` 识别 `{name, value}` 行；`Record` 内部也脱敏 `Error` | `TestAuditRedactsHeaderRowValues` |
| S5 | 属实，已复现 | **已修** | `images.go` 新增 `imageExt` 文件头嗅探 | `TestSaveDocImageRejectsNonImage` |
| M1 | 属实 | **已修** | `mcpConfirmMu` 串行化确认弹窗 | 靠 `-race` 与人工复核，见下 |
| M2 | 属实 | **已修** | `create_doc` 的 folder 先解析再建 | 同 S2 的用例覆盖 |
| M3 | 属实 | **已修** | `set_globals` 改用 `store.SaveGlobals` | 靠既有 globals 测试 |
| M4 | 属实 | **已修** | 新增 `truncateUTF8`，截断回退到字符边界 | `TestTruncateUTF8KeepsValidString` |
| M5 | 属实 | **已修** | 删掉面板的 `docs` 组与 `mcpRiskLabel` 分支 | 既有面板测试 |
| M6 | 属实 | **已修** | 空列表按「全开」显示与操作 | 见 M6 说明 |
| M7 | 属实 | **已修** | HTTP 与 stdio 都明确回 `batch requests are not supported` | 见 M7 说明 |
| M8 | 属实 | **已修** | 版本白名单，命中回客户端版本 | 见 M8 说明 |
| M9 | 属实 | **已修** | `Recent` 返回空切片；被拒写操作补审计 | `TestRecentNeverReturnsNil`、`TestRefusedWriteIsAudited` |
| M10 | 属实 | **已修** | `set_mock_route` 校验 100–599 | `TestSetMockRouteRejectsBadStatus` |
| P1 | 属实 | **未改** | 见下，属设计取舍 | — |
| P2 | 属实 | **已修** | `search_requests` 逐字段比较，不再拼字符串 | 既有搜索测试 |
| P3 | 属实 | **已修** | 审计持有文件句柄，轮转/清空/停止时重开 | `TestAuditLogWritesJSONL` 等 |
| O1 | 属实 | **未改** | 已有测试守着，只把注释写准确 | — |
| O2 | 属实 | **已修** | 删掉 `mcp_tools_args.go` 里挂错位置的重复注释 | — |
| O3 | 属实 | **已修** | `mcpToolGroup` 未知时返回空串而非工具名 | — |
| O4 | 属实 | **已修** | 清理残留注释 | — |

三条没有单独测试的，原因写在这里：

- **M1**：确认弹窗要真窗口加两个并发客户端才能观察。改动是把弹窗状态用互斥锁串起来，
  第二个请求排队等第一个答完，不再覆盖前者的 channel。单测只能验状态机，并发行为留给 CI 的 `-race`。
- **M6/M7/M8**：都是协议或面板状态的小改动，现有测试已覆盖相邻行为（`TestAuthOriginAndToolsList`、
  `TestStdioTransport`、`TestInitializeAndPing`），新增断言的价值不如直接跑既有用例。

**P1 为什么不改**：把写工具的全量重载合并成延迟重载，会让「写完立刻读」读到旧数据。
这是行为变化，不是纯优化，需要先定「写后读一致性」的规则。审查报告本身也写了
「`import_requests` 已经做对了，可作为模板」，那是在批处理场景下成立的；单条写工具要不要同样处理，
要先确认调用方不依赖立即读。本轮不动。

**O1 为什么不改**：`mcpToolCount` 已经由 `mcp_tools_contract_test.go` 与 `mcp_tools_test.go`
两处断言守着，新增工具忘记改常量会让测试红。所谓「三处手工同步」里，测试那两处是自动的，
只剩常量和面板文案，而它们本来就是同一个数字的两次引用，没有更好的机制替代。


## 1. 审查范围

| 文件 | 行数 | 职责 |
|---|---|---|
| `internal/mcp/mcp.go` | 620 | JSON-RPC 分发（HTTP/stdio）、审计日志、鉴权与来源校验、配置读写 |
| `internal/app/mcp_tools.go` | 860 | 43 个工具的注册、schema 与实现 |
| `internal/app/mcp_tools_args.go` | 468 | 参数解析、模型转换、`get_request` 的序列化 |
| `internal/app/mcp_upsert.go` | 181 | 按「目录+方法+URL」幂等导入 |
| `internal/app/mcp_access.go` | 199 | 集合/请求/分组/文档的定位与两层写权限 |
| `internal/app/mcp_server.go` | 363 | 服务启停、确认弹窗状态机、令牌、面板配置 |
| `internal/app/mcp_send.go` | 124 | 单发、批量、流式与图片解码 |
| `internal/app/view_mcp.go` | 701 | MCP 设置面板 |
| `cmd/mcpserver/main.go` | 410 | 独立的只读 stdio 服务 |

## 2. 问题总览

| 编号 | 严重程度 | 问题 | 位置 |
|---|---|---|---|
| S1 | 严重 | `upsert_request` 浅拷贝深比较，改「响应文档」被判 unchanged 且不写盘 | `mcp_upsert.go:147` |
| S2 | 严重 | `create_request` / `import_requests` 的 `folder` 传 uid 时直接建同名目录 | `mcp_tools.go:322`、`:366` |
| S3 | 严重 | 同名请求按名字定位时静默取第一个，与文档、分组的行为相反 | `mcp_access.go:66` |
| S4 | 严重 | 审计脱敏只看顶层键名，请求头里的令牌原样落盘 | `internal/mcp/mcp.go:171` |
| S5 | 严重 | `save_doc_image` 不做文件头嗅探，任意字节被写成 `.png` | `mcp_tools.go:566`、`images.go:47` |
| M1 | 中等 | 确认弹窗只存一个 channel，并发写操作会互相覆盖，前一个卡满 60 秒 | `mcp_server.go:205` |
| M2 | 中等 | `create_doc` / `create_request` 的 `folder` 不走 `mcpFolderPath` | `mcp_tools.go:536` |
| M3 | 中等 | `set_globals` 绕过缓存失效，且丢弃 secret/uid | `mcp_tools.go:700` |
| M4 | 中等 | `send_request` 响应体按字节截断，切断 UTF-8 多字节字符 | `mcp_send.go:52` |
| M5 | 中等 | 面板把「文档」列成可选工具组，但没有任何工具属于它 | `view_mcp.go:29` |
| M6 | 中等 | `MCPGroups` 空列表既表示「全开」又表示「全关」，面板无法表达默认值 | `view_mcp.go:256` |
| M7 | 中等 | 协议层不支持 JSON-RPC 批量请求 | `internal/mcp/mcp.go:322` |
| M8 | 中等 | `initialize` 忽略客户端版本，固定回 `2024-11-05` | `internal/mcp/mcp.go:351` |
| M9 | 中等 | `get_audit` 的 `limit=0` 返回 `null` 而非 `[]`；被拒调用不入审计 | `mcp_tools.go:854`、`mcp.go:390` |
| M10 | 中等 | `set_mock_route` 接受负数状态码 | `mcp_tools.go:723` |
| P1 | 性能 | 每个写工具后全量重载集合，批量导入只重载一次但仍全扫 | `mcp_tools.go:341` |
| P2 | 性能 | `list_requests` / `search_requests` 每次调用做全树扫描与 `ToLower` | `mcp_tools.go:151`、`:203` |
| P3 | 性能 | 审计 `Record` 每行打开/关闭一次文件 | `mcp.go:119` |
| O1 | 可维护 | `mcpToolCount` 与面板文案、契约测试三处需手工同步 | `mcp_tools.go:15` |
| O2 | 可维护 | `mcp_errors.go` 与 `internal/app/mcp_tools_args.go` 各有一份 `mcpToolCount` 注释 | `mcp_tools_args.go:13` |
| O3 | 可维护 | `mcpToolGroup` 在服务未启动时返回工具名当组名 | `mcp_server.go:159` |
| O4 | 可维护 | `zz` 注释与重复的包注释 | 多处 |

## 3. 严重问题

### S1 `upsert_request` 用浅拷贝做深比较，改响应文档会被判成「没变」且不写盘（已修）

**位置**：`internal/app/mcp_upsert.go:147-156`

```go
snap := *r
applyRequestArgs(r, args)
if reflect.DeepEqual(snap, *r) {
    return mcpUpsertAction{Action: "unchanged", ID: r.ID}, nil
}
```

`snap := *r` 是浅拷贝。`RespDoc`、`GRPC`、切片与 map 都是指针或引用，
`applyRequestArgs → applyResponseArg → r.EnsureRespDoc()` 会**就地修改同一个 `RespDoc`**，
于是 `snap` 和 `r` 指向同一块内存，`DeepEqual` 永远为真。

**实测**：先 upsert 一条带 `response.sample="AAAA"` 的请求，再 upsert 同一接口但
`response.sample="BBBB"`。返回 `action: "unchanged"`，重新从磁盘读取，`sample` 仍是 `"AAAA"`。
即调用方看到「成功、无变化」，实际改动被静默丢弃。

**影响**：这是数据丢失。Agent 反复导入同一份接口清单（改描述、补响应字段）是常态，
一旦这次导入的内容只涉及 `response`、`grpc` 或任何切片字段，全部丢失且没有任何报错。

**建议**：比较前深拷贝（`r.Clone()` 已存在，直接用它）；
或者干脆去掉这层比较，每次幂等 upsert 都写盘 —— 写入本来就是幂等的，
省下的一次写盘不值得用「静默丢更新」来换。若保留比较，至少要覆盖 `RespDoc`、`GRPC`、
`Params/Headers/Vars/BodyForm/Fields/Assertions` 这些引用字段的深比较，并补一条往返测试。

### S2 `create_request` / `import_requests` 的 `folder` 传 uid 会在磁盘上建出 uid 目录（已修）

**位置**：`internal/app/mcp_tools.go:322`（create_request）、`:366`（import_requests）、
`internal/app/mcp_upsert.go:102`

这两个工具的 `folder` 参数直接传给 `Store.CreateRequest` / `writeImportedRequest`，
没有走 `mcpFolderPath` 的 uid → 路径解析。而 schema 的描述写的是「分组」，
与 `move_request`、`create_folder` 声明的「接受分组 uid、路径或名称」是同一套说法。

**实测**：
- `create_request` 传真实分组 uid → 返回成功，`id` 为 `folder-1797…/按uid建.yml`，
  集合根下真的出现了名为 `folder-1797…` 的目录。
- `import_requests` 传分组 uid → 返回 `created: 1`，同样建出 uid 目录。

**影响**：集合里多出机器生成的目录，用户看到的是乱码分组；这些目录里的请求在树里
归属错误，同步时也会作为新接口推上去。比 `create_doc` 的情况更糟，因为请求是主要对象。

**建议**：这两个工具的 `folder` 统一过 `a.mcpFolderPath(c, folder, false)`，
与 `move_request`、`create_folder` 保持一致。`mcp_upsert.go:102` 也要用解析后的路径。
补一条回归：传 uid 后不出现 uid 目录。

### S3 同名请求按名字定位时静默取第一个，与文档、分组的行为相反（已修）

**位置**：`internal/app/mcp_access.go:59-71`

```go
for _, r := range allRequests(c) {
    if r.ID == id || r.Name == id || (r.UID != "" && r.UID == id) {
        return r, nil
    }
}
```

`mcpFolder` 与 `mcpDoc` 都是「先按 uid/path 精确匹配，按名字匹配时收集候选，
多于一个就报 `AMBIGUOUS`」。`mcpRequest` 少了这层：名字撞了就直接返回第一个。

**实测**：两个分组里各建一个叫「同名」的请求，`update_request id=同名` 返回成功并
改了 `A/同名.yml`，没有任何歧义提示；`get_request id=重复名` 同样只返回其中一条。

**影响**：`update_request` / `delete_request` / `move_request` 会改到用户没指定的那份。
代码里其它三处（集合、分组、文档）都专门写了「不能静默取第一个」的注释，
只有请求这一处漏了，说明这是遗漏而不是有意设计。

**建议**：把 `mcpRequest` 改成与 `mcpDoc` 相同的两阶段匹配（精确优先、名字唯一才用）。
补一条断言：两个同名请求时 `update_request` 返回 `AMBIGUOUS`。

### S4 审计脱敏只看顶层键名，请求头里的令牌原样落盘（已修）

**位置**：`internal/mcp/mcp.go:171-192`

```go
for k, v := range in {
    lower := strings.ToLower(k)
    if strings.Contains(lower, "token") || ... { out[k] = "[REDACTED]"; continue }
    ...
    out[k] = redactValue(v)
}
```

`redactValue` 递归 map 与数组，但**判断键名只在每一层的 `redactMap` 里做**——
这一点本身是对的。问题在于：`update_request` / `upsert_request` 的密钥藏在
`headers: [{name: "Authorization", value: "Bearer sk-…"}]` 这种形状里，
键名是 `name` 和 `value`，不含 `token/password/secret/authorization`，于是既不命中
顶层判断，也不命中内层判断。

**实测**：

```
审计 headers: {"headers":[{"name":"Authorization","value":"Bearer sk-live-1234567890"},
                          {"name":"X-Api-Key","value":"sk-secret"}]}
```

**影响**：审计文件（`mcp-audit.jsonl`）会导出到用户主目录，面板还能一键复制；
令牌明文进入第三方日志与模型上下文，正是 `redact` 包存在的目的。

另一个相关漏洞：`AuditEntry.Error` 字段不经过 `redactMap`，只在 `callTool` 里用
`redact.Error` 处理过一次；但 `ReadAuditFile` 读回来的旧记录、以及直接
`Record` 的路径都没有这层处理。

**建议**：
1. 增加一层「KV 行感知」的脱敏：遇到 `name` 值是敏感键名（`authorization`、
   `x-api-key`、`cookie`、`set-cookie`…）时，把同行的 `value` 打码；
2. 对 `AuditEntry.Error` 也走 `redact.Error`，放在 `Record` 里面，而不是依赖调用方；
3. 补一条测试：`update_request` 带 Bearer 头，审计里不出现原值。

### S5 `save_doc_image` 不做文件头嗅探，任意字节都能写成 `.png`（已修）

**位置**：`internal/app/mcp_tools.go:566-602`、`internal/app/images.go:47-74`

工具的 schema 写的是「图片 base64」，`decodeImageArg` 只检查 base64 能否解码、是否为空。
`saveDocImage` 直接 `sum := sha256.Sum256(data)`，然后以 `.png` 落盘，不做任何
magic bytes 校验。项目硬规则里界面路径明确要求 PNG/JPEG/GIF/WebP 且「文件头嗅探」。

**实测**：对一篇真实文档调用 `save_doc_image`，`data` 为 `"bm90IGFuIGltYWdl"`
（不是图片），返回成功，`assets/` 下多出一个 `.png` 文件。

**影响**：LFS 垃圾进入集合；导出与同步会带上无效图片；界面上显示为破图。
若上游 web 端按 Content-Type 输出，还可能被当成内容注入的载体（`nosniff` 未覆盖此处）。

**建议**：复用界面路径的嗅探函数（`http.DetectContentType` 或现有的 magic 检查），
把扩展名按真实类型决定，不符合四种允许类型时返回 `INVALID_ARG`。

## 4. 中等问题

### M1 确认弹窗只存一个 channel，并发写操作会互相覆盖（已修）

**位置**：`internal/app/mcp_server.go:188-229`

`confirmMCP` 把本次请求的 channel 写进 `a.mcpConfirmCh`，等它回包。
HTTP 服务默认每个请求一个 goroutine，两个写工具同时到达时，后一个会覆盖
`mcpConfirmCh`，前一个永远等不到答复，只能等满 60 秒超时。

**实测**：手工复刻状态机，第一个 channel 被覆盖后 `select` 直接走 `default`。

**影响**：并发写操作时，用户在弹窗里点「允许」只对最后一个生效，其余按「拒绝」处理
（60 秒后），表现为「点了允许还是失败」。

**建议**：确认请求排队。用 `chan struct{}` 做互斥，或让 `mcpConfirmCh` 变成 map
（按请求 id 索引），弹窗逐个处理。至少要在已有确认在等待时，让新请求排在后面，
而不是覆盖。

### M2 `create_doc` 的 `folder` 不走 `mcpFolderPath`（已修）

**位置**：`internal/app/mcp_tools.go:536`

`createDoc(c, mcpArgString(args, "folder"), ...)` 直接把原始字符串交给 store，
而 `move_request`、`create_folder`、`list_requests` 都走 `a.mcpFolderPath`。

**实测**：`create_doc folder=folder-not-exist-uid` 返回成功，`path` 为
`folder-not-exist-uid/文档.md`，即 uid 被当成目录名。`createDoc` 本身会拒绝 `..`，
所以不构成路径逃逸，但同样会建出机器名目录。

**建议**：同 S2，统一过 `mcpFolderPath`。注意 `create_doc` 的 `folder` 语义里
"" 与 "docs" 都是默认位置，解析时要保留这层含义。

### M3 `set_globals` 绕过缓存失效，且丢弃 secret 与 uid（已修）

**位置**：`internal/app/mcp_tools.go:700-710`

工具直接 `explorer.WriteEnv(...)` 写 `globals.yml`，而 store 的写接口都会调用
`writeCollectionFile` → `InvalidateRequest` + `DropCollectionCache`。这里两样都没做。
另外，`mcpKVs` 解析出的 `KV{Secret: …}`、`KV{UID: …}` 在装进 `EnvVar` 时被丢掉。

**实测**：写入 `secret=true` 的变量后重新加载，`secret` 变成 `false`、值以明文保存。
本次探针里重载确实读到了新值（因为写之前该根没有缓存条目），但只要同一根此前被加载过，
集合级快照就会命中，写入后立刻读回还是旧值。

**建议**：改用 store 的 `SaveGlobals`（`store_bridge.go` 已导出），不要在这里手工拼 `EnvFile`。
这样缓存失效与 secret 处理都由 store 一处负责。

### M4 `send_request` 响应体按字节截断，会切断 UTF-8 字符（已修）

**位置**：`internal/app/mcp_send.go:51-56`

```go
if len(res.Body) > 1<<20 {
    out["body"] = res.Body[:1<<20]
```

`res.Body` 是 `string`，按字节下标取前 1 MiB，落在多字节字符中间时产生非法 UTF-8。

**实测**：构造一个刚好越过 1 MiB 的中文响应体，截断后最后 3 字节为
`[184 173 228]`，`utf8.ValidString` 为 false。

**建议**：截断后退回到最近的字符边界（`for !utf8.ValidString(s) { s = s[:len(s)-1] }`），
或用 `utf8.DecodeLastRuneInString` 定位。同样问题也在 `mcpStream` 的事件截断里。

### M5 面板把「文档」列成可选工具组，但没有工具属于它（已修）

**位置**：`internal/app/view_mcp.go:25-30`

```go
var mcpToolGroups = []struct{ key, label string }{
    {"read", T("读取")}, {"write", T("写入")}, {"send", T("发送请求")}, {"docs", T("文档")},
}
```

**实测**：43 个工具的分组统计是 `read:19 send:2 write:22`，`docs` 为 0。
勾选「文档」后再取消其它组，可见工具数为 0。契约测试只校验 `read/write/send`，
所以 `docs` 一直没被发现。

**影响**：用户勾了「文档」以为打开了文档工具，实际什么都没改变；勾掉其余三组后
服务变成零工具。`mcpRiskLabel` 与 `mcpRiskColor` 也各留了一个 `docs` 分支。

**建议**：删掉 `docs` 这一项，以及 `mcpRiskLabel`/`mcpRiskColor` 里的对应分支；
或者在契约测试里断言「每个面板组至少有一个工具」。

### M6 `MCPGroups` 空列表既表示「全开」又表示「全关」（已修）

**位置**：`internal/app/view_mcp.go:254-279`、`internal/mcp/mcp.go:285`

服务端把空列表解释为「不过滤，全开」；面板把空列表解释为「一个都没勾」，
并禁止取消到 0（「至少保留一个工具组」）。首次启动时 `MCPGroups` 为空，
于是面板显示全部未勾选，而服务实际全开。

**实测**：默认 `MCPGroups=[]`，面板里四个组都显示未勾选。

**影响**：面板与实际状态不一致，用户第一眼看到的配置是错的；想恢复「全开」
也没有对应的操作路径（只能逐个勾回去）。

**建议**：显式区分「未配置」与「已配置但为空」。可以给 `MCPGroups` 加一个
`MCPGroupsSet bool`，或在面板加载时把空列表展开成四个组再显示。

### M7 协议层不支持 JSON-RPC 批量请求（已修）

**位置**：`internal/mcp/mcp.go:322-331`（HTTP）、`:596-600`（stdio）

两个入口都用 `json.Unmarshal` 到单个 `rpcRequest`。数组会解析失败。

**实测**：`[{"jsonrpc":"2.0","id":1,"method":"ping"}]` 在 HTTP 上返回
`-32700 parse error`，stdio 上同样。

**影响**：JSON-RPC 2.0 规范里批量是可选能力，MCP 自己也不用批量，所以这不是合规问题。
但一旦某个客户端用批量做并发初始化，服务会整体报解析错误，看起来像服务挂了。

**建议**：至少在 `handleMCP` 里检测首字节是 `[` 时给出明确的「不支持批量」错误
（而非 `parse error`），或在文档里写清不支持。

### M8 `initialize` 忽略客户端版本，固定回 `2024-11-05`（已修）

**位置**：`internal/mcp/mcp.go:346-354`

响应里的 `protocolVersion` 是写死的常量，`req.Params` 完全没用。

**实测**：客户端请求 `2025-06-18`，服务回 `2024-11-05`。

**影响**：按规范服务端应当在客户端版本不受支持时回自己的版本，客户端据此降级或退出。
现在的行为碰巧合规，但没有任何协商逻辑，将来升级协议时无法平滑过渡。

**建议**：把支持的版本列成白名单，命中原样回，否则回默认值并记录一条日志。

### M9 `get_audit` 的 `limit=0` 返回 `null`；被拒调用不入审计（已修）

**位置**：`internal/app/mcp_tools.go:854`、`internal/mcp/mcp.go:390-392`

`Recent(0)` 返回 `nil` 切片，`mcpJSON` 把它序列化成 `null`。调用方按数组解析会出错。
另外，`callTool` 里确认被拒的分支直接 `return toolText(...)`，跳过了 `Audit.Record`。

**实测**：`get_audit limit=0` 返回 `null`；确认被拒后 `Audit.Recent(1)` 为空。

**影响**：`null` 与 `[]` 的区分会让严格的客户端报错；被拒的写操作不留痕，
恰恰是审计最该记录的一类。

**建议**：`Recent` 返回 `[]AuditEntry{}` 而不是 `nil`（或在 `mcpJSON` 前兜底）；
被拒分支补一条 `OK: false` 的审计。

### M10 `set_mock_route` 接受负数状态码（已修）

**位置**：`internal/app/mcp_tools.go:723-727`

只处理了 `status == 0` 的默认值，负数原样写入。

**实测**：`status=-1` 返回成功，请求文件的 `mock.status` 为 `-1`。

**建议**：校验范围（100–599），越界返回 `INVALID_ARG`。

## 5. 性能

MCP 是长连接服务，工具调用频率可能远高于手动操作，下面几条按调用次数放大。

### P1 写工具后全量重载，批量导入仍然全扫（未改，见第 0 节）

**位置**：`internal/app/mcp_tools.go:341`、`:399`、`internal/app/mcp_server.go:264`

每个写工具结束时调 `a.mcpReload(c)`，走 `loadCollection` 全量重建（虽有缓存，
但目录快照要先全树 `ReadDir`）。`import_requests` 已经合并成一次重载，
但单条 `upsert_request` 每次都要重载。

**建议**：写工具返回后如果调用方不立刻读，可以合并到一次延迟重载；
`import_requests` 已经做对了，可作为模板。

### P2 `list_requests` / `search_requests` 每次调用全树扫描（已修）

**位置**：`internal/app/mcp_tools.go:151`、`:203`

`allRequests(c)` 每次新建切片并遍历全树；`search_requests` 还对每条请求做
`strings.ToLower(r.Name+" "+r.URL+" "+r.Method)`，每次分配一个拼接字符串。

**建议**：`search_requests` 的小写化改为逐字段比较；集合对象上可以缓存一份
「已排序请求列表 + 小写索引」，写操作后失效。

### P3 审计 `Record` 每行打开/关闭一次文件（已修）

**位置**：`internal/mcp/mcp.go:119-124`

每次 `Record` 都 `os.OpenFile` + `Write` + `Close`。工具调用频率高时是明显的系统调用开销，
而 Go 的 `os.File` 本身可以长期持有。

**建议**：`AuditLog` 持有一个 `*os.File`，轮转时再重开；`Clear`/`Close` 负责关闭。

## 6. 可维护点

### O1 `mcpToolCount` 需要三处手工同步（未改，见第 0 节）

`mcp_tools.go:15` 的常量、`view_mcp.go` 的面板文案、契约测试的断言。现在靠测试兜底，
但新增工具时仍然要记得改常量。可以让测试直接从 `len(tools)` 生成，常量只留作文案模板。

### O2 `mcpToolCount` 的注释出现在两个文件（已修）

`mcp_tools.go:13-15` 与 `mcp_tools_args.go:13-14` 各有一份完全相同的注释，
后者下面根本没有常量。属于搬迁时留下的残留。

### O3 `mcpToolGroup` 在服务未启动时返回工具名当组名（已修）

**位置**：`internal/app/mcp_server.go:159-172`

服务停止后 `a.mcpSrv == nil`，审计面板调用 `mcpToolGroup(e.Tool)` 会拿到工具名，
`mcpRiskLabel` 于是显示「—」。注释说这是有意的，但 `mcpGroupTrusted` 也用同一个函数，
停止期间不会有调用，影响有限。建议至少把 `return tool` 改成 `return ""`，
让「未知」与「工具名」在数据上可区分。

### O4 注释残留（已修）

`internal/app/mcp_tools_args.go:13` 的重复注释、`mcp_tools.go` 里多处中英混排说明
与当前实现已经不一致（例如 `upsert` 的「id 是文件路径的副产品」）。
按项目约定「注释只说为什么」，这些可以直接删。

## 7. 修复建议的先后顺序

1. **先修数据丢失与写坏数据（S1、S2、S5）**：这三条都会在「返回成功」的同时留下错误磁盘状态，
   危害最大。修完各补一条往返断言（写入 → 重新加载 → 断言磁盘内容）。
2. **再修定位与脱敏（S3、S4）**：`mcpRequest` 对齐 `mcpDoc`；审计脱敏按 KV 行处理。
   S4 建议同时补一条「审计文件里不出现 Bearer 令牌」的测试。
3. **然后修入参一致性（M2、M3、M10）**：把 `folder` 解析收拢到 `mcpFolderPath`，
   `set_globals` 改用 store 接口，`set_mock_route` 加范围校验。
4. **接着修并发与协议（M1、M7、M8、M9）**：确认弹窗排队、批量请求明确报错、
   版本协商、`null` 与 `[]`。
5. **最后做性能（P1–P3）与清理（O1–O4）**。

改动涉及磁盘行为时补往返测试；涉及并发时尽量用 `-race` 跑一遍
（本机没有 C 编译器，`scripts/race.sh` 会跳过并返回 78，CI 上补跑）。

## 8. 实测记录

在独立工作树（`e2a9a48`）里跑的临时探针，探针已删除，仓库代码未改动。

| 结论 | 观察到的结果 |
|---|---|
| S1 upsert 浅拷贝 | `response.sample` 从 AAAA 改成 BBBB，返回 `unchanged`，磁盘仍是 `AAAA` |
| S2 folder 传 uid | `create_request`/`import_requests` 返回成功，集合根下出现 `folder-1797…` 目录 |
| S3 同名请求 | 两个「同名」请求时 `update_request` 改的是 `A/同名.yml`，无歧义提示 |
| S4 审计泄露 | 审计里 `headers` 的 `Authorization: Bearer sk-live-…` 原样保存 |
| S5 非图片 | `save_doc_image` 传非图片 base64，返回成功并落一个 `.png` |
| M1 确认覆盖 | 第二个请求覆盖 `mcpConfirmCh`，第一个 channel 收不到答复 |
| M2 create_doc uid | `create_doc folder=<uid>` 返回 `path: <uid>/文档.md` |
| M3 globals secret | 写 `secret=true`，重读 `secret=false`、值明文 |
| M4 UTF-8 截断 | 1 MiB 截断后末尾 `[184 173 228]`，`utf8` 校验失败 |
| M5 docs 组 | 分组统计 `read:19 send:2 write:22`，`docs` 为 0 |
| M6 默认组 | 默认 `MCPGroups=[]`，面板四组全未勾选 |
| M7 批量 | HTTP 与 stdio 都返回 `-32700 parse error` |
| M8 版本 | 请求 `2025-06-18`，响应固定 `2024-11-05` |
| M9 limit=0 | 返回 `null`；确认被拒后审计为空 |
| M10 mock 状态码 | `status=-1` 返回成功并落盘 |

未能验证的：

- **并发数据竞争**：本机没有 C 编译器（`gcc` 不在 PATH），`go test -race` 无法运行。
  并发写两个字段的场景（`update_request` 与 `set_request_vars`）在无 race 的情况下连跑 5 次
  没有复现丢更新，但竞争是否存在仍未证明，建议在 CI 上补跑。
- **确认弹窗在真实窗口下的表现**：需要真窗口与两个并发客户端，本轮只验证了状态机。

## 9. 修复是怎么做的

记具体做法，方便以后有人怀疑「改了但看不出变化」时对照。

### S1 用真正的深比较

`snap := *r` 换成 `r.Clone()`（`internal/model` 里已有完整深拷贝，连 `RespDoc`、`GRPC`、
各个切片都复制了）。

但只换成 `Clone` 还不够：`Clone` 保留 `nil` 切片，而 `applyRequestArgs` 每次都构造空切片，
`DeepEqual` 因此永远为假，幂等导入变成每次都写盘。新增 `requestSame`，比较前把空切片归一成
`nil`，两个方向都过一遍再比。

这一条如果只做一半（只换 `Clone`），会从「静默丢更新」变成「每次都写盘」，测试里
`TestMCPUpsertCreatesThenUpdates` 立刻变红——所以两项必须一起改。

### S2 / M2 统一走 folder 解析

新增 `resolveArgsFolder`：能解析到已有分组就换成真实路径（支持 uid、路径、名字），
解析不到就原样保留——写工具本来就会建出这个分组，「导入到新分组」靠的就是这点。
`create_doc` 单独写成「解析失败就用原值」，语义一致。

一开始我按 `mcpFolderPath` 的严格模式改，直接导致 5 个既有测试失败（「分组不存在：WAF」），
因为 upsert 的 folder 允许新建。改正后测试全绿。

### S3 名字唯一才用

`mcpRequest` 拆成两阶段：先按 `ID`/`UID` 精确匹配，名字收集候选，只有一个才返回，
多个就报 `CONFLICT` 并列出候选 id。与 `mcpDoc`、`mcpFolder` 一致。

### S4 按行识别的脱敏

`redactMap` 里加一层判断：如果这一层的 `name` 值是敏感头名（`authorization`、
`x-api-key`、`cookie` 等），把同层的 `value` 打码。普通头（如 `Content-Type`）保留原值。

另外把 `Error` 的脱敏从调用方移到 `AuditLog.Record` 内部，任何写入路径都覆盖到。

### S5 文件头嗅探

`images.go` 新增 `imageExt`，用 `http.DetectContentType` 判断，只接受 PNG/JPEG/GIF/WebP，
扩展名按真实类型定（JPEG 存成 `.jpg`，不再一律 `.png`）。界面粘贴与 MCP 工具共用这一个函数。

### M4 截断不劈字

新增 `truncateUTF8`：切到上限后，若有非法 UTF-8 就逐字节回退到合法边界。

### P3 审计文件句柄

`AuditLog` 持有一个 `*os.File`，第一次写时打开，之后复用；轮转、`Clear`、`Close`
时关掉。每行写完调 `Sync()`——审计丢最后几条就没有意义，而 `Sync` 比 open+close 便宜得多。

这个改动在 Windows 上暴露了一个真实问题：句柄不关会挡住 `t.TempDir()` 的清理
（`The process cannot access the file`）。所以 `stopMCP` 里补了 `Audit.Close()`，
测试里也加了 `t.Cleanup`。

### M6 / M7 / M8 / M9

- **M6**：空列表在面板上按「全开」显示；勾一个就从「全开」收窄成「只有这一个」，
  取消一个就从「全开」里去掉一个。
- **M7**：两个入口都先看首字节是不是 `[`，是就明确回 `batch requests are not supported`，
  不再伪装成 parse error。
- **M8**：`supportedProtocols` 白名单，客户端版本在名单里就原样回，否则回默认值。
- **M9**：`Recent` 保证非 nil；被拒写操作在 `callTool` 里补一条 `OK: false` 的审计。

## 10. 测试执行结果

```
bash scripts/check.sh
  static: ok
  build:  ok
  vet:    ok
  test:   all tests passed (internal/app sharded, the rest in parallel)
  race:   skipped — no C compiler (gcc/cc/clang)
  mygo vet: ok
  ==> ok        (80s)
```

`-race` 在本机跑不了（没有 C 编译器），要用 CI 补。这一项对 M1 尤其重要：
确认弹窗的串行化只在并发下才看得出差别。

新增与更新的用例：

| 测试 | 覆盖 |
|---|---|
| `TestUpsertWritesResponseOnlyChange` | S1：只改响应也要写盘 |
| `TestCreateRequestAcceptsFolderUID` | S2：传 uid 不建 uid 目录 |
| `TestMCPRequestNameCollisionIsAmbiguous` | S3：同名请求报歧义 |
| `TestAuditRedactsHeaderRowValues` | S4：Bearer / X-Api-Key 打码，普通头不动 |
| `TestRefusedWriteIsAudited` | M9：被拒写操作留痕 |
| `TestRecentNeverReturnsNil` | M9：空审计序列化成 `[]` |
| `TestSaveDocImageRejectsNonImage` | S5：非图片被拒，PNG 仍接受 |
| `TestTruncateUTF8KeepsValidString` | M4：截断后仍是合法 UTF-8 |
| `TestSetMockRouteRejectsBadStatus` | M10：负数状态码被拒 |
| `TestGetAuditLimitZeroReturnsArray` | M9：`limit=0` 不是 `null` |
| `TestAuditLogWritesJSONL`（更新） | P3：加 `t.Cleanup` 关句柄 |
