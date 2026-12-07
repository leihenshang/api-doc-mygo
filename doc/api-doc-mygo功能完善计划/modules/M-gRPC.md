# M gRPC

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 7 项：已完成 7 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| M01 | gRPC 请求类型/角标/入口 | 已完成 | `[已有]` kind: grpc + GRPC 角标 | P2 / A04 | 请求 Kind/GRPC 配置落盘；树显示 GRPC；标签栏 + 菜单、集合/分组右键、命令面板、概览均提供新建 gRPC 请求；支持导入 `.proto` 并自动填 Service/Method | 新建入口可见；导入后方法可用；打开/保存/树显示 | `TestTabAddCreatesGRPCRequest`/`TestNewGRPCRequestInFolder`/`TestImportProtoFillsGRPCMethod`/`TestGRPCRequestRoundTripAndPane` |
| M02 | proto 编译/缓存 | 已完成 | `[已有]` protocompile + 缓存 | P2 / M01 | 运行时编译；按路径与 modtime 缓存，文件变更失效 | 无 protoc 可编译 | `TestLoadCachesAndInvalidates`；`TestLoadAndInvokeUnaryAndStream` |
| M03 | 元数据/消息编辑 | 已完成 | `[已有]` 元数据表 + protojson | P2 / M02 | metadata kvEditor；请求消息文本；`{{变量}}` 解析 | 变量替换后发出 | `TestGRPCMTLSGzipMetadataAndVariables` |
| M04 | unary/服务器流 | 已完成 | `[已有]` unary/server stream + 停止 | P2 / M03 | grpcx.Invoke/InvokeServerStream；发送可取消 | 两种调用有结果 | `TestGRPCSendUnaryAndServerStream`；`view_response.go` 停止按钮 |
| M05 | TLS/mTLS/gzip/变量 | 已完成 | `[已有]` TLS/mTLS/CA/gzip | P2 / M04 | CA/客户端证书/私钥；gzip；metadata；变量 | 本地测试服务通过 | `TestGRPCMTLSGzipMetadataAndVariables` |
| M06 | 状态/protojson 响应 | 已完成 | `[已有]` Code/Body/Duration | P2 / M04 | gRPC code 徽标；protojson 正文；错误码仍展示 JSON | 错误码也可见 | `TestGRPCErrorCodeVisible`；`view_response.go` |
| M07 | MCP gRPC 工具 | 已完成 | `[已有]` send_request/get_request 支持 gRPC | P2 / O/M04 | MCP send_request 按 Kind 调度；get_request 返回 grpc 配置 | MCP 调用可返回 | `TestGRPCSendUnaryAndServerStream` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
