# gRPC / WebSocket / WSS 功能测试报告

> 日期：2026-12-06　范围：MyGo 版 `internal/app`、`internal/send`
>
> 测试均为本地真实网络（`net.Listen` / `httptest`），不是只调函数返回值。

## 一、gRPC

| 能力 | 用例 | 结果 |
|---|---|---|
| proto 编译与 RPC 列表 | `TestLoadGRPCMethods` | PASS：正常 proto 列出 `demo.Greeter/SayHello`；坏 proto 清空列表并报错 |
| 一元调用 + UI 打开 | `TestGRPCRequestRoundTripAndPane` | PASS：请求配置、面板、单次调用 |
| 一元调用（动态消息） | `TestGRPCSendUnaryAndServerStream` | PASS：返回 `ok:hi`，Code=OK |
| 服务端流 | 同上 | PASS：收到 2 条 `Messages` |
| 错误码 | `TestGRPCErrorCodeVisible` | PASS：`InvalidArgument` + 服务端消息可见 |
| mTLS | `TestGRPCMTLSGzipMetadataAndVariables` | PASS：CA + 客户端证书/私钥、服务端要求并校验客户端证书 |
| gzip | 同上 | PASS |
| metadata | 同上 | PASS：`x-token: abc` 到达服务端 |
| 变量替换 | 同上 | PASS：消息 `{{msg}}` 解析为 `hi` |
| MCP 调用 | `TestGRPCSendUnaryAndServerStream` | PASS：`kind=grpc`、`code=OK` |
| grpcurl 命令生成 | `TestGrpcurlCommand` | PASS：plaintext / TLS / `-insecure` / `-cacert` / metadata 正确，禁用项不输出 |

未覆盖：**客户端流 / 双向流**（当前 UI 的 `grpcStreams` 只有 `unary`、`server`）、
gRPC reflection、服务端 keepalive 参数。

## 二、WebSocket / WSS

| 能力 | 用例 | 结果 |
|---|---|---|
| SSE 解析 | `TestParseSSEEvents` | PASS：多行 `data` 合并、`id` 拼入事件名 |
| SSE 真实连接 | `TestSSEAndWebSocketAgainstMock` | PASS：至少 2 个事件、正文含 `seq` |
| WS 真实连接 | 同上 | PASS：`ws://` 建连、发送 `hi`、收到 `echo: hi` |
| WSS 自签证书 + InsecureSSL | `TestWebSocketSecureInsecureOptIn`（本次新增） | PASS：不开启时握手失败；开启后 echo 正常 |
| `https://` → `wss://` | 同上 | PASS：请求填 `https://`，发送器自动转 `wss://` |
| Mock WS 回显 | `TestMockWebSocket` | PASS |
| 流事件 UI | `TestStreamRequestPaneAndEvents` | PASS：显示事件条数、事件正文 |
| MCP 流事件上限 | `TestMCPStreamLimit` | PASS：80 条截断到 ≤50，`truncated=true` |

## 三、本次修复

**WSS 之前没有读取 `InsecureSSL`**：访问自签证书的 `wss://` 时，HTTP 请求有“忽略证书”开关，
WebSocket 却始终使用系统根证书，导致 `x509: certificate signed by unknown authority`。

已在 `SendWebSocket` 里补：

```go
if u.Scheme == "wss" && r.InsecureSSL {
    cfg.TlsConfig = &tls.Config{InsecureSkipVerify: true}
}
```

并新增用例验证“不开失败、开了成功”，同时覆盖 `https://` 自动转 `wss://`。

## 四、仍存在的边界

1. **WSS 不支持自定义 CA / 客户端证书**
   目前只支持 `InsecureSSL`；企业内网 WSS 若要用自建 CA 或 mTLS，需要把全局
   `clientCert/clientKey` 或 CA 传给 `websocket.Config.TlsConfig`。

2. **WS 不支持子协议、二进制帧的显式处理**
   `websocket.Config.Protocol` 为空；`Message.Receive` 能收文本帧，二进制帧按字节转字符串展示。
   如有 `Sec-WebSocket-Protocol` 或二进制协议需求，需要增加配置和展示方式。

3. **WS 无自动重连/心跳配置**
   读超时 1 秒只用于轮询取消；服务端主动 ping/pong 由库处理，应用层没有重连策略。

4. **gRPC 仅 unary + server streaming**
   客户端流、双向流、reflection 不在当前 UI 范围内。

## 五、命令与结果

```bash
cd api-doc-mygo
go test ./internal/app -run 'GRPC|Grpcurl|LoadGRPC|SendWithStreamChunks|SSE|WebSocket|Stream|MockStream' -count=1 -v
go test ./... -count=1
```

本次执行：**14 个相关用例全部 PASS**；全量测试、静态检查、`scripts/check.sh` 全绿。
