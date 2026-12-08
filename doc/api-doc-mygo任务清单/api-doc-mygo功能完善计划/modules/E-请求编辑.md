# E 请求编辑

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 24 项：已完成 24 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| E01 | 请求标题/概述 | 已完成 | `[已有]` `requestTitle` | P0 / B10 | 名称/概述内联编辑；保存写回 info.name/summary | 名称/概述修改后保存往返 | `requestTitle`；`TestRequestTitleAndKVReorder`；`go test ./...` |
| E02 | URL 栏/更多菜单/发送 | 已完成 | `[已有]` URL 栏 + 更多菜单 | P0 / B10 | 方法/地址/保存/另存/更多/发送；更多含代码生成、cURL、请求设置、撤销 | 窄窗输入框可收缩；更多菜单项可用 | `requestPane`；`go test ./...` |
| E03 | 变量 chips（已移除） | 已完成 | `[已有]` `varChips` | P1 / G07 | URL 下方不再显示变量/值；变量统一在「变量」分段编辑，URL 内保留变量高亮与悬浮 | 请求头更紧凑 | `TestRequestHeaderHasNoVariableChips` |
| E04 | 变量悬停/URL 补全 | 已完成 | `[已有]` hover + 自动补全 | P1 / G08 | 悬停值/来源；输入 `{{` 后按前缀列出请求变量、环境变量、内置变量；Tab/Enter 接受 | 未定义提示；补全可用 | `urlCompletionItems`；`TestURLCompletions`；`go test ./...` |
| E05 | 参数/请求头表 | 已完成 | `[已有]` 可编辑行 + 上下移 + 列宽拖动 | P0 / A04 | 启用、名称、值、说明、删除、上下移；表头可拖动调整名称/值列宽（参数、请求头、表单、字段表同一套）；保存保持顺序 | 移动后 YAML 顺序改变；拖动后输入框跟随 | `kvTable`/`fieldTable`；`TestTableNameColumnResize`；`TestFieldTableNameColumnResize`；`go test ./...` |
| E06 | 请求体类型 | 已完成 | `[已有]` none/json/text/raw/form/multipart | P0 / A05 | raw 原文、multipart 文本/文件路径；表单字段落盘 | 各类型 httptest 收到正确 body | `TestSendRawFormMultipart`；`go test ./...` |
| E07 | 请求体字段表 | 已完成 | `[已有]` 可编辑字段表 | P0 / E06 | 五列编辑、增删、从 JSON 生成；保存往返 | 编辑/生成/保存往返 | `fieldTable`；`go test ./...` |
| E08 | 认证 | 已完成 | `[已有]` inherit + 集合 defaults | P0 / P10 | inherit 继承集合公共认证；请求显式类型覆盖；公共请求头合并 | inherit 生效；覆盖优先级正确 | `TestCollectionDefaultsAndInheritAuth`；`go test ./...` |
| E09 | 请求级变量 | 已完成 | `[已有]` | P0 / G05 | 保留；pre-request 语义；覆盖环境 | 请求变量优先 | `TestResolveEnvAndRequestVars`/`TestGlobalVariableRanksBelowEnvironment` |
| E10 | 前置/后置脚本 | 已完成 | `[已有]` goja 前置/后置脚本 | P1 / A05/G09 | `bru.setVar/getVar/setEnvVar`；后置读取 response；5s 中断 | 脚本改变量/读响应；超时中止 | `internal/scripts`；`TestRunSetsVariablesAndReadsResponse`；`TestRunTimeout`；`TestPreScriptAndJSAssertion` |
| E11 | 断言编辑/示例 | 已完成 | `[已有]` 表达式 + JS 断言 | P1 / G10 | 示例一键填充；已知表达式直判；其余走 goja `response.*`；失败明细最多 5 条 | 单发即判定；JS 断言可用 | `assertEditor`；`TestPreScriptAndJSAssertion`；`go test ./...` |
| E12 | 请求文档 | 已完成 | `[已有]` 编辑/预览 | P1 / H | 复用 `view_docs.go`；Mermaid | 编辑/预览/保存 | `TestMCPDocSlicingAndOutline`/`TestRequestDocsPreviewMermaid`/`TestExportSelectionFiltersRequestsAndDocs` |
| E13 | 请求级设置 | 已完成 | `[已有]` 请求设置弹窗 | P0 / A05 | 超时/最大重定向/跟随/TLS/URL 编码；证书校验为「跟随全局 / 忽略校验」，nil 不写文件；HTTP 用全局客户端，WSS 解析全局值 | 显式 opt-in 优先；全局开关生效 | `TestRequestInsecureSSLFollowsGlobal`/`TestRequestInsecureSSLOverride`；`go test ./...` |
| E14 | 公共参数 | 已完成 | `[已有]` 集合 defaults + 新请求继承 | P1 / E08 | 读取 defaults 请求头/认证；新临时请求带入默认头并 inherit 认证；请求可覆盖 | 新请求自动带默认；可覆盖 | `applyCollectionDefaults`；`newScratch`；`TestCollectionDefaultsAndInheritAuth` |
| E15 | 代理/mTLS/全局 TLS | 已完成 | `[已有]` settings.proxy/clientCert/clientKey/insecureSsl | P1 / A05 | 全局代理、mTLS、TLS 与 Cookie jar；设置保存后重建客户端 | 代理/证书路径生效；错误提示 | `TestHTTPClientRedirectAndProxySettings`；`TestHTTPClientKeepsCookies` |
| E16 | cURL 导入/导出 | 已完成 | `[已有]` cURL 导入/导出 | P1 / E05 | 地址栏更多菜单导出/导入；支持 -X/-H/-d/-u | 常见 Chrome/Postman cURL 往返 | `TestCurlRoundTrip`；`go test ./...` |
| E17 | 代码生成 | 已完成 | `[已有]` 代码生成 | P1 / E05 | curl/fetch/axios/Go/Python；复制 | 生成内容与当前草稿一致 | `TestCodeSnippetLanguages`；`go test ./...` |
| E18 | URL↔参数同步/格式化 | 已完成 | `[已有]` URL↔参数同步 | P1 / E05 | 从 URL 导入 query；把启用参数写回 URL；保留已有 query | 改一处另一处同步；编码可控 | `TestURLParamSyncAndBuiltins`；`go test ./...` |
| E19 | 请求撤销/重做 | 已完成 | `[已有]` 请求撤销/重做 | P1 / E05 | 整份草稿快照；400ms 合并；栈 50；菜单与 Cmd+Z | 撤销/重做作用于请求草稿 | `TestUndoRedoAndAutoSave`；`go test ./...` |
| E20 | 自动保存/冲突 | 已完成 | `[已有]` 自动保存 + 哈希冲突 | P1 / A03 | 停笔后按 AutoSaveSec 保存；同一 saveTab 路径；保存前比对磁盘 SHA-256 | 自动保存与 Ctrl+S 字节一致；外部修改拒绝覆盖 | `TestUndoRedoAndAutoSave`；冲突用例；`go test ./...` |
| E21 | 临时请求/另存为 | 已完成 | `[已有]` | P0 / D08 | 保留；标签名序号；保存后关闭 | 临时不落盘；另存正确 | `TestSaveAllSkipsScratchRequest` |
| E22 | 变量替换扩展 | 已完成 | `[已有]` 内置变量 + 默认值 | P0 / A05 | `$uuid/$timestamp/$isoTimestamp/$randomInt`；值内二次解析；缺变量点名 | 内置变量与缺变量用例 | `TestURLParamSyncAndBuiltins`；`go test ./...` |
| E23 | 未知字段/文件往返 | 已完成 | `[已有]` explorer 保留未知字段 | P0 / A04 | 保留 meta/settings/未知 YAML；原子写 | RT：保存后 diff 仅预期字段 | `TestCollectionSavePreservesUnknownAndLegacyFields`；`go test ./...` |
| E24 | 响应字段表编辑 | 已完成 | `[已有]` 可编辑字段表 | P0 / E07 | 五列编辑、必填/示例/说明；保存往返 | 编辑/保存往返 | `fieldTable`；`go test ./...` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
