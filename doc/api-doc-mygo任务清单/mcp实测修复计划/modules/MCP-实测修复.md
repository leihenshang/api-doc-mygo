# M MCP 工具契约与实测修复

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 9 项：已完成 9 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| M01 | 文档写入后必须可读 | 已完成 | `create_doc` 成功但 `list_docs`/`get_doc` 找不到 | P0 / — | 分组内只有「无 uid frontmatter」的 README 才当仓库说明隐藏；`DocHasFrontmatter` | 建完立刻可读，重载后仍在 | `TestMCPDocReadmeInFolderStaysVisible`；提交 `017108b` |
| M02 | 输入 JSON Schema 补全 | 已完成 | 数组 items 只写 object；读 `Name/Value`、写只认小写 | P0 / M01 | `kvItem`/`fieldItem` 显式声明元素键；`mcpLookup` 大小写都接受；空键名行跳过 | 读到结构可原样回写 | `TestMCPUpdateRequestAcceptsReadShape`；`TestMCPKVsSkipsBlankRows`；`017108b` |
| M03 | update_request 声明与实现一致 | 已完成 | schema 只有 id/collection，实际接受 headers | P0 / M02 | 抽出 `reqProps`：create required=`name`、update required=`id` | schema 列出全部可改字段 | `TestMCPUpdateRequestSchemaDeclaresFields`；`017108b` |
| M04 | 文档文件名规则 | 已完成 | `name:"readme.md"` 生成 `readme.md.md` | P1 / M01 | `store.TrimDocExt`，create 与 rename 共用 | 不出现双扩展名 | `TestMCPCreateDocStripsExtension`；`TestTrimDocExt`；`017108b` |
| M05 | 权限状态与即时列表 | 已完成 | `writable:false` 无原因；写后列表可能是旧树 | P1 / M01 | `reason`（global-write-off / collection-read-only）；`mcpReload` 改 `mygo.RunOnMain` 同步重载 | 写后立刻可见 | `TestMCPListCollectionsExplainsWritable`；`TestMCPRequestVisibleInFolderRightAfterCreate`；`017108b` |
| M06 | 批量与幂等导入 | 已完成 | 只有逐条 create，重复导入会堆重复接口 | P1 / M03 | `upsert_request`（目录+方法+URL 匹配，dryRun，内容相同判 unchanged）；`import_requests`（≤200 条，批量 + dryRun + 逐条错误不中断） | 同一份清单导两次，接口数不变 | `TestMCPUpsertCreatesThenUpdates`；`TestMCPUpsertDryRunWritesNothing`；`TestMCPImportRequestsBatchIsIdempotent`；`TestMCPImportRequestsKeepsGoingAfterOneFailure`；实测 18/18 |
| M07 | 精简回读 | 已完成 | `get_request` 只能全文 | P2 / M03 | `compact` 省略 bodyRaw/bodyForm/vars/docs，返回 `omitted` | 省略项可枚举 | `TestMCPGetRequestCompact`；`017108b` |
| M08 | 嵌套分组 ID 丢前缀 | 已完成 | `a/b/x.yml` 被读成 `b/x.yml`，create 返回的 id 读不回 | P0 / M01 | `LoadFolder(base,name,prefix,root)` 根显式传参、递归不变 | 创建返回的 path/id 能直接回读 | `TestNestedFolderIDsStayRootRelative`；`TestMCPNestedFolderRoundTrip`；`cee2e3a` |
| M09 | 响应字段：描述与能力 | 已完成 | `fields` 描述写「响应字段」但落的是请求体字段表；`respdoc` 无 MCP 面 | P0 / M02 | 描述改为请求体字段表；新增 `response` 对象读写 respdoc；打开请求默认落到有内容的那一页 | 写入后 UI「响应字段」能看到 | `TestMCPWritesResponseDoc`；`TestMCPBodyFieldsAndResponseFieldsAreSeparate`；`TestMCPUpdateResponseDocPartial`；`TestOpenRequestDefaultsToThePageWithContent` |

## 备注

- `mcpToolCount` 是工具数的唯一事实来源，加工具必须同时改常量、面板文案与文档。
- 证据填测试名、命令或提交号，不要只写“已完成”。
