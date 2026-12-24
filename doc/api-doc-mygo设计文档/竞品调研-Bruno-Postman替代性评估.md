# 竞品调研：能否替代 Bruno / Postman

> 日期：2026-12-06　对象：api-doc-mygo（MyGo 桌面版）
>
> 方法：以当前仓库功能与测试为准，逐项盘点请求、认证、脚本、Runner、协议、Mock、
> 文档、协作与导入导出；Bruno / Postman 按 2026-12 的公开产品能力对比。
> 未做两者逐版本实测，结论用于产品判断，不作为严格基准测试。

## 一、结论

| 问题 | 结论 |
|---|---|
| 能否替代 Bruno 的日常本地调试 | **大体可以，约 70% 场景** |
| 能否完全替代 Bruno | **不能**：OAuth2、GraphQL、完整脚本、`.bru` 双向往返缺失 |
| 能否替代 Postman 的本地调试 + 文档 | **可以** |
| 能否替代 Postman 作为团队 API 平台 | **不能**：协作、云 Mock、监控、认证生态与迁移能力差距明显 |

一句话定位：

> 当前项目是「本地优先的 API 调试 + 文档 + Mock + MCP」工具，
> 能覆盖 Bruno / Postman 的本地核心工作流，但尚不是平台级替代品。

## 二、能力矩阵

| 维度 | 当前项目 | Bruno | Postman |
|---|---|---|---|
| HTTP 请求、集合、环境、变量 | 强 | 强 | 强 |
| 本地优先 / Git 友好 | 强：OpenCollection YAML | 强：`.bru` | 偏云端 |
| 认证 | Basic / Bearer / API Key | OAuth2、Digest、NTLM、AWS 等 | 最全 |
| GraphQL | 不支持 | 支持 | 支持 |
| 脚本 | `bru.setVar/getVar/setEnvVar`，`console.log` 空实现 | 较完整 | `pm.*` 生态最完整 |
| 断言 | JS 布尔表达式；状态 / JSON 路径 / 正文 contains | 脚本测试 | `pm.test` + 断言库 |
| Runner / CLI | 顺序、失败即停、JUnit；`apidocctl` | CLI 成熟 | Newman、数据驱动、多 reporter |
| 协议 | HTTP、gRPC（unary/服务端流）、SSE、WebSocket | HTTP、gRPC、WS、SSE、GraphQL | 最全 |
| Mock | 本地按集合启停，动态字段、SSE/WS | 较弱 / 无云 Mock | 云端 Mock 强 |
| 文档 | Markdown、字段表、示例、HTML/PDF/OpenAPI | Markdown | 云端文档、公开分享 |
| 团队协作 | 自建服务端同步、冲突副本 | Git | 工作区、实时协作、评论、权限 |
| 导入 | Postman、OpenAPI、Insomnia、Bruno、OpenCollection | Bruno/Postman/OpenAPI | 最全 |
| 导出 | OpenAPI、Markdown、HTML、PDF | 以 `.bru` 为主 | Postman JSON、代码等 |
| AI / MCP | 41 个 MCP 工具，独有优势 | 无 | 有 AI，形态不同 |

## 三、已经能打的地方

1. **本地核心请求链路完整**
   `params / body / headers / auth / variables / scripts / assertions / docs` 十个分段；
   URL 与参数表双向同步；超时、重定向、TLS、代理、mTLS 都可配。

2. **协议面比多数轻量客户端宽**
   HTTP、SSE、WebSocket、gRPC 一元与服务端流；gRPC 支持 proto 编译缓存、
   metadata、TLS/mTLS、gzip、trailer 和 grpcurl 命令生成。

3. **Mock 与响应示例产品化**
   每个请求可保存多个命名响应示例，支持默认示例、重命名、删除和同步；
   本地 Mock 未指定时优先默认示例，其次最新 2xx。

4. **文档链路强**
   Markdown 源码/预览/分屏、Mermaid、响应字段表、OpenAPI 导出、
   可导航 HTML、PDF、只读分享。比 Bruno 的 Markdown 更完整，比 Postman 更适合离线交付。

5. **私有化与安全**
   变量敏感值 AES-256-GCM；自建服务端同步；PAT 本地封存；MCP 权限与审计。
   对不能把接口资产放公网的对象是明显优势。

6. **MCP 是差异化能力**
   41 个工具可让 AI 直接读写集合、发请求、跑 Runner。Bruno/Postman 没有同形态能力。

## 四、关键短板

### P0：不补就无法称为完整替代

1. **认证缺口**
   当前 `authTypes` 只有 `none / inherit / basic / bearer / apikey`。
   缺少 OAuth2/OIDC 授权码、PKCE、刷新令牌、Digest、NTLM、AWS SigV4。
   大量企业 API 会在第一步被挡住。

2. **没有 GraphQL**
   只能手写 POST JSON，没有 schema 加载、operation 选择、变量编辑和 introspection。

3. **脚本与断言生态弱**
   `bru.*` 只有三个方法，不能修改即将发出的请求，没有 `pm.*` 兼容层、
   常用断言库、文件/加密/环境操作；Runner 的 JUnit 是一个请求一个 case，
   不是一条断言一个 case。

4. **迁移单向**
   可导入 Postman / Bruno / Insomnia / OpenAPI / OpenCollection，
   但导出只有 OpenAPI / Markdown / HTML / PDF；**不能导回 Postman 或 `.bru`**。
   导入时脚本与断言不落盘，只给提示，迁移会丢测试资产。

### P1：影响团队采用

5. **协作是“同步”不是“协作”**
   没有工作区、实时协同、评论、变更审阅、公开文档、Monitors。
   同步还有本地删除不推断 tombstone 等边界。

6. **Runner 能力偏基础**
   GUI 有顺序、失败即停、停止、重跑失败；CLI 有 filter/retry/JUnit，
   但没有数据文件、迭代、并发、环境矩阵、多 reporter 生态。

7. **协议边界**
   gRPC 无客户端流/双向流；WebSocket 无子协议和二进制帧专门展示；
   WSS 只支持 InsecureSSL，不支持自定义 CA / 客户端证书。

### P2：平台化差距

8. 云 Mock、监控、API 设计/治理、负载测试、插件市场、账号与 SSO。
9. 公开 API 网络、团队目录、计费/配额等 Postman 平台能力。

## 五、适用判断

### 可以换掉 Bruno，如果

- 主要做 HTTP/JSON API 调试；
- 认证只用 Basic / Bearer / API Key；
- 不需要 GraphQL；
- 脚本只做设变量，不依赖完整 JS API；
- 接受以后不能导回 `.bru`，或愿意用 OpenAPI 作为交换格式。

### 不建议换掉 Postman，如果

- 团队依赖 Postman Cloud 的工作区、评论、公开文档；
- 使用 OAuth2/OIDC、AWS SigV4、Digest/NTLM；
- 使用 Monitors、云 Mock、Newman 数据驱动测试；
- 需要 Postman 生态和双向迁移。

### 最适合的场景

- 内网 / 私有化部署，接口资产不能上公网；
- 个人或 3–10 人小队，Git 管理集合；
- HTTP + gRPC + WebSocket + SSE 混合调试；
- 需要本地 Mock、响应示例、Markdown/PDF 接口文档；
- 希望 AI/MCP 参与接口调试与文档维护。

## 六、替代路线建议

| 优先级 | 事项 | 目标 |
|---|---|---|
| P0 | OAuth2/OIDC + 刷新令牌、Digest/NTLM/AWS SigV4 | 覆盖企业认证 |
| P0 | GraphQL（schema/operation/变量/introspection） | 覆盖现代 API |
| P0 | 脚本 API 扩展：修改请求、`pm.*` 兼容层、常用断言库 | 承接 Postman/Bruno 测试资产 |
| P0 | 导出 Postman v2 / Bruno，导入脚本与断言 | 双向迁移，降低锁定 |
| P1 | Runner 数据驱动、迭代、并发、多 reporter、逐断言 JUnit | CI 可用性 |
| P1 | 工作区/权限/评论/审阅 | 团队协作 |
| P2 | 云 Mock、监控、性能测试、gRPC 双向流 | 平台化 |

## 七、证据索引

- 请求类型与认证：`internal/app/view_request.go`（`bodyTypes`、`authTypes`）
- 脚本 API：`internal/scripts/scripts.go`
- 断言编辑器：`internal/app/view_request_respdoc.go`
- Runner / CLI：`internal/app/runner.go`、`cmd/apidocctl/main.go`
- 导入导出边界：`doc/api-doc-mygo测试记录/历史记录/导入导出格式测试报告.md`
- gRPC / WS / WSS 边界：`doc/api-doc-mygo测试记录/历史记录/grpc-ws-测试报告.md`
- 同步边界：`doc/api-doc-mygo测试记录/同步与冲突处理-测试用例.md`
- 功能总览：`README.md`

## 八、总体评分（10 分制，主观）

| 维度 | 分数 | 说明 |
|---|---|---|
| HTTP 核心调试 | 8.5 | 功能完整，细节到位 |
| 认证 | 4.0 | 只覆盖最基础的三种 |
| 脚本/断言 | 5.0 | 能用，但生态弱 |
| Runner/CI | 6.0 | 基础 CI 够用 |
| 协议 | 7.0 | HTTP/gRPC/WS/SSE 好，缺 GraphQL/双向流 |
| 文档 | 8.5 | Markdown/HTML/PDF/OpenAPI 完整 |
| Mock | 7.0 | 本地产品化好，无云 Mock |
| 协作 | 5.0 | 自建同步，不是实时协作 |
| 导入导出 | 6.5 | 导入广，导出与双向迁移不足 |
| **综合（对 Bruno）** | **7.0** | 本地日常可替代，高级能力不足 |
| **综合（对 Postman）** | **5.5** | 个人本地工作流可替代，平台能力差距大 |
