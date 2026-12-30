# MCP 端到端组合测试报告

> 日期：2026-12-29　范围：`api-doc-mygo` 的 MCP 服务（`internal/mcp` 协议层 +
> `internal/app/mcp_*.go` 的 48 个工具）。
>
> 用例文件：`internal/app/mcp_matrix_e2e_test.go`（27 个 `TestMCP*Matrix` 用例、70 个子测试）。
> 每个用例都走真实 JSON-RPC（HTTP handler 或 stdio），断言返回结构、错误码、磁盘副作用，
> 不依赖前一条用例留下的状态。

## 一、组合矩阵

覆盖维度：

- **协议层**：HTTP 方法（GET/PUT/DELETE/PATCH）× 路径（`/mcp`、`/healthz`、未知路径） ×
  鉴权（无头、空 Bearer、错令牌、缺前缀、大小写、尾空格） × Origin（空白名单、命中、未命中、
  通配 `*`） × JSON-RPC 结构（非法 JSON、批量数组、缺 jsonrpc、版本错、缺 method、未知方法、
  缺 name、未知工具） × 协议版本协商（3 个已知版本 + 未知回退默认） × 通知（202 无响应） ×
  stdio 传输（通知无响应、字符串 id 回显、未知工具错误）。
- **授权层**：全局写开关（开/关）× 集合只读 × 集合白名单（读/写两半）× 工具白名单 ×
  分组白名单（read/write/send）× 写确认（关闭、无窗口拒绝、分组信任、15 分钟授权、永久信任、
  过期失效、拒绝不落信任）× 只读模式隐藏写工具且 tools/call 拒绝。
- **工具域**：
  - 请求工具 × 位置（根/一级/嵌套/按 uid 的父分组）× 引用方式（路径/名称/uid） × 创建 →
    列表 → 按分组过滤 → 更新（单字段、空数组清空、id/uid 不可改、folder 移动、查询串与参数表
    同步） → 移动（同根不同名、自动建目录、冲突拒绝） → 删除入回收站 → 恢复。
  - 分组工具：创建（name、parent、完整 path、重复路径幂等） → 重命名（uid/路径/名称） →
    删除 → 恢复 → 重名创建/改名冲突拒绝 → 深层改名后旧路径失效。
  - 文档工具：创建（自动补 .md、同名拒绝） → 读取（全文/行切片/大纲/compact） → 更新
    （expectedVersion 冲突返回 CONFLICT 且不写入） → 图片保存（base64、非图片拒绝） →
    列表摘要 → 删除 → 恢复。
  - 文档批量：upsert_doc（created/unchanged/updated/dryRun）、import_docs（created +
    failed 混合、批次号、批次恢复）、move_doc（移动 + 相对链接修正）、check_doc_links
    （坏链接报 1 个，外部链接与代码块忽略）。
  - 请求批量：upsert_request（created/unchanged/updated/dryRun）、import_requests（部分失败
    不中断、空数组报 MISSING_ARG）。
  - 环境（创建/读取/更新 secret 沿用/删除最后一个报 CONFLICT）、Mock 规则（默认 200、
    越界状态码与延迟拒绝、删除）、发送与批量执行（单发返回 status/body 并写历史、批量汇总、
    不存在的分组报错）。
  - 回收站：请求/文档/分组删除后恢复、非法 entry（`../`、绝对路径、子目录、空）拒绝。
  - 侧数据：历史与 Cookie 按白名单收窄、get_history 下标越界报 NOT_FOUND、get_audit
    服务未启动报 CONFLICT、export_markdown 纯文本。
- **错误码矩阵**：18 个工具分支的 `MISSING_ARG` / `INVALID_ARG` / `NOT_FOUND` / `CONFLICT`
  稳定；17 个写工具在写开关关闭时在确认之前被 Guard 拒绝（不弹窗）。
- **全量过一遍**：48 个工具都经真实 JSON-RPC 调用一次（空参数），返回 `result`（成功或
  `isError` + `structuredContent.code`），不返回 JSON-RPC 错误也不 panic；每次调用写一条审计。

合计 97 个测试条目（27 顶层 + 70 子测试）全部通过：

```bash
go test ./internal/app/ -run 'TestMCPThroughServerErrorShape|TestMCP.*Matrix' -count=1
# ok  	api-doc-mygo/internal/app	13.3s
```

## 二、发现并修复的问题

### 1. `create_folder` / `rename_folder` 返回的 `uid` 为空

- **现象**：`create_folder`、`rename_folder` 创建或改名后返回 `{"uid": ""}`，调用方拿不到
  可用于后续调用的分组编号。原因是工具先 `mcpReload(c)` 把集合对象替换成新加载的对象，随后
  仍用旧的 `c` 指针查分组（旧树里没有刚创建的分组）。
- **位置**：`internal/app/mcp_tools_folder.go` 三处 `folderResult(c, …)`。
- **修复**：重载后通过 `a.collectionByDir(c.Dir)` 取当前集合再查分组；`folderResult` 对空集合
  做保护。
- **回归**：`TestMCPFolderMatrix`、`TestMCPRequestLocationMatrix`。

### 2. `update_request` 传 `folder` 只改内存字段，不移动磁盘文件

- **现象**：`update_request` 的 schema 承诺「传 folder 会移动文件」，但实现只有
  `applyRequestArgs` 改 `r.Folder` 再 `saveRequest`；文件仍在旧目录，列表回读时归属不变。
- **位置**：`internal/app/mcp_tools_request.go` `update_request`。
- **修复**：记录旧目录，应用参数后若目录变化则调用 `moveRequestFile` 落盘（缺失目录按路径
  创建）；`id` 随移动后的路径更新。
- **回归**：`TestMCPRequestUpdateMatrix`（folder移动子测试）。

### 3. `set_request_vars` 漏传 `vars` 时静默清空请求变量

- **现象**：`vars` 在 schema 里是必填，但调用时省略 `vars` 会把请求级变量清空并返回
  `count: 0`，而不是报 `MISSING_ARG`。
- **位置**：`internal/app/mcp_tools_request.go` `set_request_vars`。
- **修复**：缺少 `vars` 键时返回 `errMissingArg("缺少 vars")`；英文词条已同步
  （`internal/i18n/locale_en.go`）。
- **回归**：`TestMCPErrorCodeMatrix`（`set_request_vars/MISSING_ARG`）。

### 4. `create_doc` 同名冲突错误码是普通失败而不是 `CONFLICT`

- **现象**：文档同名时 `create_doc` 返回 store 的普通错误（`文档 "x" 已存在`），经 JSON-RPC
  落到 `structuredContent.code = FAILED`，客户端无法与参数错误区分。
- **位置**：`internal/app/mcp_tools_docs.go` `create_doc`。
- **修复**：捕获同名冲突并转成 `errConflict`，返回码稳定为 `CONFLICT`。
- **回归**：`TestMCPErrorCodeMatrix`（`create_doc/CONFLICT`）。

## 三、与本次改动无关的既有失败

全量 `bash scripts/test-all.sh` 仍记录环境性失败，改动前后一致（详见集合树测试报告）：
`TestGoldenScreens`（5 个子用例，Linux 截图基线在 Windows 字体下偏差超 18%）、
`TestDocAssetPathResolves`（Windows 路径判定）、`TestSyncE2EDualDeviceScaffold`（缺示例目录）、
`TestPullPerItemWriteFailureRetries`。

## 四、验证命令

```bash
go test ./internal/app/ -run 'TestMCPThroughServerErrorShape|TestMCP.*Matrix' -count=1  # 组合矩阵
go test ./internal/app/ -run 'TestMCP|TestMcp|TestRedact|TestGetAudit|TestSetMockRoute' -count=1
go test ./internal/mcp/ -count=1
bash scripts/static.sh          # 格式/结构/i18n/文档一致性
go tool mygo vet .
```
