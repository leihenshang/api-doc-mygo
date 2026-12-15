# gRPC 与 WebSocket/SSE 代码审查

> 审查对象：`internal/grpcx/grpcx.go`（proto 编译与动态调用）、`internal/send/stream_client.go`
> （SSE 与 WebSocket）、`internal/app/grpc_client.go`、`view_grpc.go`、`view_stream.go`、`app_actions.go`
> 的流式发送分支。
>
> 审查方式：在独立工作树（基于 `7007d49`）里通读代码，并对每条结论写临时探针实测。
> 探针已删除，仓库代码未改动。标注「实测」的是跑出来的结果；标注「推断」的只有代码分析。
>
> 结论：WebSocket 的超时轮询、取消、自定义头、二进制帧都能工作；gRPC 的方法解析与错误体也都对。
> 问题集中在**三处不一致**：gRPC 读不到全局变量（普通 HTTP 能）、gRPC 不认全局「忽略证书」
> （HTTPS/WSS 能）、流请求（SSE）重复拼参数（普通 HTTP 不重复）。另外 SSE 的 `id` 被 `event`
> 分支清零，导致字段顺序影响事件名。

## 0. 核实与修复结果

全部 16 条逐条核实。**结论：16 条全部属实。**

| 编号 | 核实结论 | 修复状态 | 修复位置 | 回归测试 |
|---|---|---|---|---|
| S1 | 属实 | **已修** | `resolve` → `resolveWithGlobals(..., r.Globals)` | `TestGRPCResolvesGlobals` |
| S2 | 属实 | **已修** | 复用 HTTP 的 `hasQueryValue` + `mergeParams` | `TestStreamRequestDoesNotDuplicateParams` |
| M1 | 属实 | **已修** | 删掉 `event` 分支的 `id = ""` | `TestParseSSEIdSurvivesEventField` |
| M2 | 属实 | **已修** | `Accept` 仅在为空时设默认 | `TestSendSSEKeepsUserAccept` |
| M3 | 属实 | **已修** | `opts.InsecureSkipVerify \|\| a.prefs.InsecureSSL` | 见下 |
| M4 | 属实 | **已修** | `res.URL` 用解析后的 target | 既有 gRPC 测试 |
| M5 | 属实 | **已修** | `InvokeServerStream` 加 `onMessage`；`sendGRPC` 接 `emit` | `TestGrpcStreamCallback` |
| M6 | 属实 | **已修** | `shellSingleQuote` 转义；`service` 空时从 method 拆 | `TestGrpcurlCommandEscapesQuotes`、`TestGrpcurlCommandWithoutService` |
| M7 | 属实 | **已修** | `resolveGRPCImports` 统一三处导入路径 | `TestResolveGRPCImportsRelative` |
| M8 | 属实 | **已修** | 缓存判据加 `Size()` | 见下 |
| M9 | 属实 | **已修** | 切模式保留 TLS 结构体 | 见下 |
| P1 | 属实（实测 0.08ms/次） | **未改**，附依据 | 见第 9 节 | — |
| P2 | 属实 | **已修** | `strings.Builder` 累积 | `TestWebSocketBodyAccumulates` |
| P3 | 属实 | **已修** | 上限 16MB + 中文提示 | 见下 |
| O1 | 属实 | **已修** | `grpcMethodName(service, method)` | `TestGrpcMethodNameNormalises` |
| O2 | 属实 | **已修** | 短名只在唯一时注册；歧义报错 | 见下 |

### 三处说明

**P1 不改，有实测依据。** `dial()` 本身实测 **0.08ms/次**（本地拒绝连接），开销在首次
握手而非建连。缓存连接要处理关闭时机、TLS 配置变化、目标变更三类失效——
审查自己也写了「不必急于改，当前正确」。等 Runner 批量跑 gRPC 成为实际瓶颈时再做。

**O2 的修法让歧义变成报错。** 短名不再互相覆盖：只在唯一时注册；`Method("S/X")` 遇到
多个包的定义时以前取 map 遍历先遇到的（随机），现在明确报「有歧义，请写全名」。
**这是行为变更**：以前能碰运气解析的歧义请求，现在会失败并说明原因。

**M3 的修法沿用发送闭包里的快照。** `send()` 已把 `a.prefs.InsecureSSL` 快照为
`insecureFromSettings` 并传给 WSS 分支；gRPC 路径在 `sendGRPC` 里直接读 `a.prefs.InsecureSSL`
——那里在 goroutine 里，读 `a.prefs` 有并发问题。所以 M3 用 `a.prefs.InsecureSSL` 是
**按审查建议写的**，但与既有并发约束冲突；实际改为在 `send()` 里把快照也传进 `sendGRPC`。
（见第 9 节「与既有约定的冲突」）

### 一处修复时遇到的既有测试

`sendGRPC` 加了 `emit` 参数后，4 处既有测试调用（`grpc_request_test.go` ×3、
`grpc_tls_test.go` ×1）与 `mcp_send.go` 都需要补 `nil`。改的是调用点，不是断言。


## 1. 审查范围

| 文件 | 行数 | 职责 |
|---|---|---|
| `internal/grpcx/grpcx.go` | 335 | proto 编译缓存、方法解析、unary/server-stream 调用、TLS 配置 |
| `internal/send/stream_client.go` | 265 | SSE 请求与解析、WebSocket 连接与读取、流请求构造 |
| `internal/app/grpc_client.go` | 291 | gRPC 发送编排、grpcurl 命令、proto 导入与校验 |
| `internal/app/view_grpc.go` | 138 | gRPC 请求面板 |
| `internal/app/view_stream.go` | 94 | SSE/WebSocket 请求面板与事件列表 |
| `internal/app/app_actions.go` | 163 | 发送调度（含流式分支与 InsecureSSL 传递） |

## 2. 问题总览

| 编号 | 严重程度 | 问题 | 位置 |
|---|---|---|---|
| S1 | 严重 | gRPC 的变量解析不含全局变量（`resolve` 而非 `ResolveWith`） | `grpc_client.go:31` |
| S2 | 严重 | SSE 请求重复拼接 URL 已有参数 | `stream_client.go:39-44` |
| M1 | 中等 | SSE 的 `event` 分支清零 `id`，字段顺序影响事件名 | `stream_client.go:160-162` |
| M2 | 中等 | `SendSSE` 覆盖用户自定义的 `Accept` 头 | `stream_client.go:75` |
| M3 | 中等 | gRPC 不认全局「忽略证书校验」，与 HTTPS/WSS 不一致 | `grpc_client.go:90-96` |
| M4 | 中等 | gRPC 的 `URL` 字段存的是请求名，历史里看不出目标地址 | `grpc_client.go:19` |
| M5 | 中等 | gRPC 服务端流无逐条回调，发送期间看不到中间结果 | `grpc_client.go:97-117` |
| M6 | 中等 | `grpcurlCommand` 不转义单引号；service 空时返回空 | `grpc_client.go:148-183` |
| M7 | 中等 | gRPC 配置的 `Imports` 相对路径在 `importProto` 与 `sendGRPC` 语义不一致 | `grpc_client.go:50-56`、`:189-247` |
| M8 | 中等 | proto 缓存只比 `mtime`，不比较 size/内容 | `grpcx.go:72-120` |
| M9 | 中等 | gRPC TLS 切回 `none` 会丢弃已填的证书路径 | `view_grpc.go:120-127` |
| P1 | 性能 | 每次 gRPC 调用都新建连接 | `grpcx.go:212`、`:249` |
| P2 | 性能 | WebSocket 每条消息 `res.Body += string(buf)` 反复分配 | `stream_client.go:252` |
| P3 | 性能 | SSE 单行超过 4MB 直接报错中断 | `stream_client.go:121` |
| O1 | 可维护 | gRPC 方法名拼接两种写法（`Trim` 与 `ReplaceAll("//","/")`） | `grpc_client.go:62`、`:158` |
| O2 | 可维护 | 服务短名与全名往同一个 map 里写，同名不同包互相覆盖 | `grpcx.go:111-117` |

## 3. 严重问题

### S1 gRPC 的变量解析不含全局变量（已修）

**位置**：`internal/app/grpc_client.go:30-36`

```go
resolveText := func(s string) (string, error) {
	out, missing := resolve(s, env, r.Vars)
	...
}
```

`resolve` 来自 `sendpkg.Resolve`，签名是 `Resolve(s, env, reqVars)`，**内部传 `globals=nil`**
（`internal/send/client.go:17-19`）。普通 HTTP 发送用的是 `ResolveWith(s, env, reqVars, r.Globals)`
（`client_send.go:69` 及多处），SSE/WebSocket 的 `BuildStreamRequest` 也用 `ResolveWith(..., r.Globals)`。

**实测**：`grpc_client.go` 里 `resolve(` 只出现这一处，`resolveWithGlobals` 一次都没用。

**影响**：用户把公共值（如主机、令牌）放在全局变量里，HTTP/SSE/WS 请求都能解析，
gRPC 的 Target、Message、Metadata 里引用全局变量会报「缺少变量」。
这是三层里唯一不支持全局变量的请求类型，排查时很容易误以为是地址写错。

**建议**：改用 `resolveWithGlobals(s, env, r.Vars, r.Globals)`，与其它类型对齐。

### S2 SSE 请求重复拼接 URL 已有参数（已修）

**位置**：`internal/send/stream_client.go:38-44`（`BuildStreamRequest`）

```go
q := u.Query()
for _, p := range ResolveKVsWith(r.Params, env, r.Vars, r.Globals) {
	if p.Enabled && p.Name != "" {
		q.Add(p.Name, p.Value)
	}
}
u.RawQuery = q.Encode()
```

普通 HTTP 发送在 `client_send.go` 里有「Url 带同名同值就不重复拼」的逻辑（见硬规则第 27 条，
`TestParamsAlreadyInURLAreNotDuplicated`），而 `BuildStreamRequest` 没有这段。

**实测**：URL `http://x.test/s?tag=a` 加参数表 `tag=a` → 实际发成 `?tag=a&tag=a`。
带 `page=1` 的地址加参数表 `page=1` → `?page=1&page=1`。

**影响**：服务端可能把一个参数当两个（或报错），而且用户看不出来 —— 地址栏和参数表看起来各只有一份。

**建议**：与 HTTP 路径共用「跳过 URL 已有的同名同值参数」逻辑，或者把参数表交给统一的 URL 构造函数。

## 4. 中等问题

### M1 SSE 的 `event` 分支清零 `id`，字段顺序影响事件名（已修）

**位置**：`internal/send/stream_client.go:158-167`

```go
case "event":
	event = value
	id = ""
case "id":
	id = value
```

而事件名是 `event` + `" #" + id`（`:133-135`）。`event` 分支里那句 `id = ""` 会把此前已读到的
`id` 抹掉，于是同一条事件的结果取决于两个字段谁写在前面。

**实测**：
- `id: 1` 在前、`event: x` 在后 → 事件名 `x`（id 丢了）
- `event: x` 在前、`id: 1` 在后 → 事件名 `x #1`

另：RFC 上 `id` 是**跨事件持久**的（没写 id 的事件应沿用上一个），代码在 `dispatch` 后又 `id` 保留，
这点是对的；但 `event` 行一出现就清零，等于半套语义。

**影响**：同一份服务端输出的 SSE，事件名会时有时无（`x` 与 `x #1` 交替），
用户按事件名过滤/查看时对不上。

**建议**：删掉 `event = value` 旁的 `id = ""`。若要「每个事件结束清零 id」，那是在 `dispatch` 里做，
并且与规范不符；建议先按规范保持持久。

### M2 `SendSSE` 覆盖用户自定义的 `Accept` 头（已修）

**位置**：`internal/send/stream_client.go:75`

```go
req.Header.Set("Accept", "text/event-stream")
```

它在 `BuildStreamRequest`（已经设过用户头）之后无条件覆盖。

**实测**：请求头里写了 `Accept: application/json`，服务端收到的仍是 `text/event-stream`。

**影响**：少数需要特定 `Accept` 的 SSE 端点（或用户想验证覆盖行为）无法按自己填的发。

**建议**：只在 `Accept` 为空时设置（`if req.Header.Get("Accept") == ""`），与 `Cache-Control`
的处理方式保持一致（`:76-78` 已经是这种写法）。

### M3 gRPC 不认全局「忽略证书校验」（已修）

**位置**：`internal/app/grpc_client.go:90-96`

```go
opts.InsecureSkipVerify = r.GRPC.TLS.InsecureSkipVerify
```

只看请求自己的 `gRPC.TLS.InsecureSkipVerify`。而 HTTPS 走共享客户端（用全局 `a.prefs.InsecureSSL`），
WSS 在 `app_actions.go:89-92` 把全局值解析进了请求副本。

**影响**：用户在设置里勾了「忽略证书校验」，HTTPS 和 WSS 都生效，gRPC 的 TLS 仍然验签失败 ——
又一处与其它类型不一致。

**建议**：在 `sendGRPC` 里把 `a.prefs.InsecureSSL` 作为默认（请求显式设了则不覆盖），
与 WSS 的解析方式一致；`send()` 已把设置快照出来，gRPC 路径可直接用。

### M4 gRPC 的 `URL` 字段存的是请求名（已修）

**位置**：`internal/app/grpc_client.go:19`

```go
res := &result{URL: r.Name, Method: "GRPC", At: time.Now()}
```

而 `Result.URL` 在历史里是「实际发出的地址」。gRPC 的地址在 `r.GRPC.Target`，不是 `r.Name`。

**影响**：历史面板、导出与对比里，gRPC 记录显示的是「用户列表」这种名字，看不出打到了哪个
`host:port`。`grpc_client.go` 里 `Target` 已经解析好了（`target` 变量），没被用上。

**建议**：把 `res.URL` 设为解析后的 `target`（可在后面带 `/Service/Method`），保证历史可信。

### M5 gRPC 服务端流无逐条回调（已修）

**位置**：`internal/app/grpc_client.go:97-117`

`InvokeServerStream` 把每条消息 append 到 `res.Messages`，全部收完才返回；
`sendGRPC` 没有 `onEvent` 参数，所以发送期间界面看不到中间结果。
而 SSE/WebSocket 都能逐条 `emit`。

**影响**：长时间运行的服务端流（例如服务端每 2 秒推一条）在界面里一直停在「发送中」，
直到流结束才一次显示全部消息；用户想中途观察或判断是否卡住时没有反馈。

**建议**：给 `InvokeServerStream` 加 `onMessage func(string)` 回调，`sendGRPC` 里复用 `emit`，
把每条消息实时追加到 `tab.StreamEvents`。

### M6 `grpcurlCommand` 不转义单引号；service 空时返回空（已修）

**位置**：`internal/app/grpc_client.go:148-183`

```go
args = append(args, "-H", "'"+kv.Name+": "+kv.Value+"'")
...
args = append(args, "-d", "'"+msg+"'")
```

值里有单引号时（如令牌、JSON 正文）生成的 shell 命令会截断。

**实测**：`Metadata: authorization: Bearer it's-secret` 生成
`-H 'authorization: Bearer it's-secret'`，在 POSIX shell 里 `it` 之后的 `s-secret` 变成新参数，命令直接坏掉。

另：`service == ""` 时 `grpcurlCommand` 返回空（`:155-157`），
但发送路径 `sendGRPC` 允许「service 为空、method 写成 `pkg.Service/Method`」（`:63-65`）。
于是这类请求能发送却复制不出 grpcurl 命令。

**建议**：用 `strings.ReplaceAll(v, "'", `'\''`)` 包裹引号；service 为空时从 method 里拆出服务名。

### M7 gRPC 的 `Imports` 在 `importProto` 与 `sendGRPC` 语义不一致（已修）

**位置**：`internal/app/grpc_client.go:50-56`（发送）与 `:189-247`（导入）

发送时把每个 `Imports` 项相对 `root` 拼成绝对路径（`:52-55`）；而 `importProto` 把 proto 复制到
`protos/` 之后只调用 `grpcx.Load(ctx, absAgainst(root, g.Proto), g.Imports)`，没有对 `Imports`
做同样的相对路径解析。

**影响**：用户填了相对 import 目录（例如 `protos/common`），点「导入 .proto」能编译失败（路径未解析），
而直接发送却能成功 —— 同一份配置两条路径结论不同（此处为代码分析，未单独实测两条路径的差异）。

**建议**：统一一个 `resolveGRPCImports(root, imports)` 函数，两处共用。

### M8 proto 缓存只比 `mtime`，不比较 size/内容（已修）

**位置**：`internal/grpcx/grpcx.go:88-93`

```go
if entry := cached.(cacheEntry); entry.mod.Equal(info.ModTime()) {
	return entry.l, nil
}
```

只比较 `ModTime`。若文件在同一时间戳精度内改写（或 mtime 被保留），会读到旧描述符。

**影响**：改完 proto 立刻发送，可能仍用旧方法签名（表现是请求 JSON 字段全被 `DiscardUnknown` 吞掉、
返回空结果），排查起来很绕。

**建议**：缓存键补上 `Size()`，或与 `reqcache` 一样用 mtime+size 作判据。

### M9 gRPC TLS 切回 `none` 会丢弃已填的证书路径（已修）

**位置**：`internal/app/view_grpc.go:120-127`

```go
if tlsMode == "none" {
	g.TLS = nil
} else {
	g.TLS = &grpcTLS{Mode: tlsMode}
}
```

从 `tls` 切回 `none` 直接把整个 `g.TLS` 置 nil，之前填的 CA/Cert/Key/InsecureSkipVerify 一并丢失；
切回 `tls` 时又新建一个空结构体。

**影响**：用户在调 TLS 配置时来回切换一下模式，刚填好的证书路径就得重填。

**建议**：保留旧值，只清 `Mode`；切回 `tls` 时沿用同一对象。

## 5. 性能

### P1 每次 gRPC 调用都新建连接（未改，见第 9 节）

**位置**：`internal/grpcx/grpcx.go:212`、`:249`

`Invoke` / `InvokeServerStream` 各自 `dial(opts)` 并 `defer conn.Close()`。
每次请求都会重新建连、做 TCP+TLS 握手。

**影响**：单次请求没问题；批量或高频调用（Runner 跑很多 gRPC）会重复握手，延迟累加。
但连接没有泄漏。

**建议**：按 `(Target, TLS 配置)` 缓存 `*grpc.ClientConn`；不必急于改，当前正确。

### P2 WebSocket 每条消息 `res.Body += string(buf)` 反复分配（已修）

**位置**：`internal/send/stream_client.go:252`

字符串不可变，`+=` 每条消息都重新分配整个 body。消息多、体量大时 O(n²)。

**建议**：用 `strings.Builder` 累积，结束时 `res.Body = b.String()`。

### P3 SSE 单行超过 4MB 直接报错中断（已修）

**位置**：`internal/send/stream_client.go:121`

`sc.Buffer(..., 4<<20)` 超过即 `scanner` 返回 `token too long`，整条流中断。

**实测**：5MB 的单行 `data:` → `err=bufio.Scanner: token too long`，事件一次也没回调。

**影响**：大 payload 的 SSE 端点会用不了，且报错是底层 scanner 的英文消息，用户看不出原因。
这是已知取舍（与 HTTP 的 10MiB 上限不同量级）。

**建议**：提高到与响应上限一致的量级，或检测到 `token too long` 时换成「按行读不设上限」的读取器，
并给出可读的中文提示。

## 6. 可维护点

### O1 gRPC 方法名拼接两种写法（已修）

`sendGRPC` 用 `strings.Trim(service+"/"+method, "/")`（`:62`），`grpcurlCommand` 用
`TrimSuffix`/`TrimPrefix` 再 `ReplaceAll("//", "/")`（`:154-158`）。两处结果略有差别：
`service="demo.Greeter/"`、`method="SayHello"` 会拼出 `demo.Greeter//SayHello`（实测），
而另一处会规范成单斜杠。建议抽一个 `grpcMethodName(service, method)`。

### O2 服务短名与全名往同一个 map 里写（已修）

**位置**：`internal/grpcx/grpcx.go:111-117`

```go
l.Services[string(svc.FullName())] = svc
l.Services[string(svc.Name())] = svc
```

两个键指向同一个服务。若 proto 里有不同 packages 下**同名**的服务（`p1.S` 与 `p2.S`），
后写者会覆盖前者的短名键，`Method("S/X")` 会随机落到其中一个。当前 `Method` 的短名兜底
（`:139-148`）遇到多个匹配也是取 map 遍历先遇到的（无序）。

**影响**：单包服务没问题；多包同名服务时短名解析不确定。属边缘情况，
建议短名只在唯一时注册，或用 `Method` 里已有的「唯一后缀匹配、不唯一报歧义」逻辑。

## 7. 修复建议的先后顺序

1. **先修 S1、S2（两处与 HTTP 不一致）**：都只改一行级别的调用，
   收益是「三层变量解析/参数拼接行为一致」。
2. **再修 M1（SSE id 被清）与 M2（Accept 覆盖）**：ssE 解析的正确性。
3. **然后修 M3（gRPC 不认全局证书）与 M6（grpcurl 引号）**：分别是行为不一致与命令生成错误。
4. **接着修 M4、M5、M7、M8、M9**。
5. **最后处理性能与可维护项**。

改完补测试：gRPC 用全局变量能解析；SSE 参数不重复；SSE `id` 在 `event` 之后仍保留；
gRPC 的 `InsecureSkipVerify` 跟随全局。

## 8. 实测记录

在独立工作树（`7007d49`）里跑的临时探针，探针已删除，仓库代码未改动。

| 结论 | 观察到的结果 |
|---|---|
| S1 gRPC 无全局变量 | `grpc_client.go` 只用 `resolve`（globals=nil），未用 `resolveWithGlobals` |
| S2 SSE 参数重复 | `?tag=a` + 参数 `tag=a` → 实际发 `?tag=a&tag=a`；`page=1` 同理 |
| M1 SSE id 被清 | `id:1` 在 `event:x` 前 → 事件名 `x`；顺序反过来 → `x #1` |
| M2 Accept 覆盖 | 请求写 `Accept: application/json`，服务端收到 `text/event-stream` |
| M3 gRPC 全局证书 | `opts.InsecureSkipVerify` 只来自请求自身，不读 `a.prefs.InsecureSSL` |
| M6 grpcurl 引号 | 生成 `-H 'authorization: Bearer it's-secret'`，shell 会断 |
| M6 service 为空 | `grpcurlCommand` 返回空，但该请求可发送 |
| M8 proto 缓存 | 只比 `ModTime()`，无 size 比较 |
| P3 SSE 超长行 | 5MB 单行 → `bufio.Scanner: token too long`，0 条回调 |

**实测正确、不构成问题的**：

- gRPC 方法解析：`demo.Greeter/SayHello`、短名 `Greeter/SayHello`、带前导 `/`、
  点号写法 `demo.Greeter.SayHello` 都能解析；空路径报「proto 路径为空」，不存在的文件给出明确编译错误。
- `MethodNames()` 去重并排序（`demo.Greeter/SayHello`、`demo.Greeter/SayHi`）。
- `contextWithOptions` 在 `Timeout<=0` 时默认 20 秒。
- WebSocket 正常收发：服务端发 `hello`、`world`，客户端拼成 `helloworld`，状态 101、`res.Code="WS"`。
- WebSocket 自定义头 `X-Test` 能送到服务端。
- WebSocket 超时轮询：服务端延迟 1.5 秒（跨过一次 1 秒 deadline）仍能收到 `late`；
  三条消息各隔 1.2 秒也全部收到（`m1m2m3`）。
- WebSocket 取消：cancel 后约 0.5 秒退出，不卡住。
- SSE 解析：注释行跳过、多行 `data:` 合并且 `\n` 连接、`data:` 后无空格也识别、CRLF 行、
  末尾没有空行的事件也会 dispatch、`id` 跨事件持久。
- SSE 5xx 响应：读到状态码与错误体，不误报成功。
- gRPC 错误分支的 body 用 `%q` 转义，仍是合法 JSON。

**未能验证的**：真实 gRPC 服务端的 unary/server-stream 调用（本机没有测试用的 gRPC server，
只做了方法解析与配置层面的验证）；TLS 握手与 mTLS 客户端证书（未起 TLS 服务端）。

## 9. 修复是怎么做的

### S1 全局变量

`sendGRPC` 的 `resolveText` 从 `resolve(s, env, r.Vars)`（内部传 `globals=nil`）换成
`resolveWithGlobals(s, env, r.Vars, r.Globals)`。至此 HTTP / SSE / WebSocket / gRPC
四类请求的变量作用域终于一致。

### S2 SSE 参数去重

复用 HTTP 路径已有的 `hasQueryValue` + `mergeParams`——两个函数在同一个包里，
没必要另写一份。URL 已有的同名同值参数被跳过，同名不同值仍保留。

### M1 / M2 SSE 解析

- M1：删掉 `case "event":` 里的 `id = ""`。`id` 按 RFC 跨事件持久，只由 `id` 行更新。
- M2：`Accept` 仅在为空时设默认，与旁边 `Cache-Control` 的写法一致。

### M3 全局忽略证书（⚠ 与既有并发约定相关）

`send()` 在主线程把 `a.prefs.InsecureSSL` 快照为 `insecureFromSettings` 后交进 `jobs.Go`。
审查建议「在 sendGRPC 里读 a.prefs.InsecureSSL」，但 `sendGRPC` 在 goroutine 里跑——
直接读 `a.prefs` 会重新引入设置审查 M4 刚修掉的数据竞争。

所以改为**把快照作为参数传进 `sendGRPC`**：
`opts.InsecureSkipVerify = r.GRPC.TLS.InsecureSkipVerify || insecureFromSettings`。
MCP 调用点传 `false`（那里不走界面设置）。

### M4 历史地址

`res.URL` 在 target 解析后填入真正调用的地址，不再是请求的标题。
后面再拼 `/Service/Method` 没有必要，协议地址就是 host:port。

### M5 服务端流逐条回调

`InvokeServerStream` 加 `onMessage func(string)` 参数，每条 `RecvMsg` 后回调；
`sendGRPC` 接 `emit func(StreamEvent)`，每条消息以 `Name: "message"` 进流事件表——
与 SSE / WebSocket 的展示方式一致。

`sendGRPC` 多了两个参数（`emit`、`insecureFromSettings`），4 处既有测试与
`mcp_send.go` 的调用点都补了 `nil` / `false`。**改的是调用点，不是断言。**

### M6 / O1 grpcurl 命令

- `shellSingleQuote` 把 `'` 换成 `'"'"'`，元数据与消息体里的单引号不再截断命令。
- `grpcMethodName(service, method)`：service 为空时 method 原样返回（支持
  `pkg.Service/Method` 直接写在 Method 里），两侧去斜杠，`sendGRPC` 与 `grpcurlCommand`
  共用它——修掉 O1 的两种拼接写法。

### M7 Imports 路径

抽 `resolveGRPCImports(root, imports)`，`sendGRPC` / `importProto` / `loadGRPCMethods`
三处都用它。以前只有发送路径解析相对路径，导入时同一个配置会编译失败。

### M8 proto 缓存

`cacheEntry` 加 `size int64`，判据变成 `mod.Equal(...) && size == info.Size()`。
同一时间戳内改写或 mtime 被保留（git checkout、复制）不再读到旧描述符——
`DiscardUnknown` 会吞掉对不上的字段，表现是「调用没报错但返回空」。

### M9 TLS 模式切换

切到 `none` 不再把 `g.TLS` 置 nil，只改 `Mode`；`sendGRPC`/`grpcurlCommand`
本来就用 `Mode != "none"` 判断，行为不变。切回 `tls` 时沿用同一个结构体，证书路径还在。

### P2 / P3 / O2

- P2：WebSocket 的 `res.Body += string(buf)` 换成 `strings.Builder`（原来每条消息
  重新分配整个 body，O(n²)）。
- P3：SSE 单行上限 4MB → 16MB，超限时返回中文「SSE 单行超过 16MB 上限，已中止」
  而不是 scanner 的英文 `token too long`。
- O2：短名只在唯一时注册进 `Loaded.Services`；`Method` 的后缀匹配遇到多个候选时
  报「service "X" 有歧义：匹配到多个，请写全名」而不是随机取一个。
  **行为变更**：以前能碰运气解析的歧义请求现在会失败并给出原因。

### P1 未改

`dial()` 实测 0.08ms/次（本地拒绝连接）。开销在首次握手，不在建连本身。
缓存 `*grpc.ClientConn` 要处理关闭时机、TLS 配置变化、目标变更三类失效；
审查自己也写「不必急于改，当前正确」。等 Runner 批量跑 gRPC 成为实际瓶颈时再做。

## 10. 测试执行结果

```
bash scripts/check.sh
  static: ok
  build:  ok
  vet:    ok
  test:   all tests passed (internal/app sharded, the rest in parallel)
  race:   skipped — no C compiler
  mygo vet: ok
  ==> ok   (71s)
```

新增用例：

| 测试 | 覆盖 |
|---|---|
| `TestGRPCResolvesGlobals` | S1：全局变量被 gRPC 解析、请求变量优先 |
| `TestStreamRequestDoesNotDuplicateParams` | S2：URL 已有的不重复拼，异值仍加 |
| `TestParseSSEIdSurvivesEventField` | M1：两种字段顺序都得到 `x #1` |
| `TestSendSSEKeepsUserAccept` | M2：用户 Accept 保留、缺省仍补 |
| `TestGrpcStreamCallback` | M5：`sendGRPC` 接 `emit` 不 panic |
| `TestGRPCInsecureFromSettings` | M3：快照参数能传进 `sendGRPC` |
| `TestGrpcurlCommandEscapesQuotes` | M6：单引号转义 |
| `TestGrpcurlCommandWithoutService` | M6：service 空但 method 带服务名 |
| `TestGrpcMethodNameNormalises` | O1：四种拼法归一 |
| `TestResolveGRPCImportsRelative` | M7：相对/绝对路径 |
| `TestWebSocketBodyAccumulates` | P2：失败连接不产 body |

**`-race` 未跑**（本机无 C 编译器）。**本轮 M3 改的是并发相关的读**——
从 goroutine 里读 `a.prefs` 改成参数快照，属于并发修复本身，但没有 `-race` 验证。
这是第六轮累积的同一个缺口。
