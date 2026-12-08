# P 同步、更新、全局、字段映射、公共参数

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 11 项：已完成 11 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| P01 | 同步协议客户端 | 已完成 | `[已有]` `/api/meta`、`state`、`changes`、`snapshot`、`push` 客户端 | P3 / D1 | 移植；能力协商/拉/推/上传 | 与测试服务联调 | `internal/syncing/client.go`；`TestSyncPullAndPush`（协议级 mock 服务端） |
| P02 | 同步引擎 | 已完成 | `[已有]` 拉/推/镜像，脏检测与游标续传 | P3 / P01/A04 | 移植；auto/manual/mirror | 一轮拉/推正确 | `sync_engine.go`/`sync_payload.go`；`TestSyncPullAndPush`/`TestAutoSyncRespectsMode`/`TestSyncMirrorNeverPushes` |
| P03 | 绑定/设备/模式 | 已完成 | `[已有]` `.sync.json` 与桌面客户端同字段，PAT 密文 | P3 / P02 | `.sync.json`；device_id；模式 | 绑定可重开 | `TestSyncBindingReloads`/`TestSyncBindSealsTokenAndPulls` |
| P04 | 口令/secret 同步 | 已完成 | `[已有]` PBKDF2+AES-GCM，口令 0600，密文 `enc:v1:` | P3 / P02/G03 | KDF + AES；passphrase 0600 | 服务端只存密文 | `internal/syncing/secret.go`/`patvault.go`；`TestSyncSecretVariable` |
| P05 | SQLite 索引 | 已完成 | `[已有]` modernc sqlite，uid↔path，重建按钮 | P3 / P02 | modernc sqlite；uid↔path | Windows 交叉编译；索引重建 | `internal/syncindex`；`TestRebuildLookupAndSearch`/`TestSyncIndexRebuild`；`GOOS=windows go build ./...` |
| P06 | 同步 UI/状态/日志 | 已完成 | `[已有]` 绑定表单、运行按钮、报告卡、日志、口令 | P3 / P02 | 设置分区 + 状态栏 + 报告卡 | 可绑定/同步/解绑 | `view_sync.go`；`TestSyncPanelUI` |
| P07 | 检查更新 | 已完成 | `[已有]` GitHub releases 版本比较 + 打开发布页 | P2 / A03 | [MyGo] GitHub releases；只打开发布页 | 设置仓库/版本比较 | `update.go`；`TestCheckUpdatesFindsNewerRelease`/`TestCompareVersions`/`TestUpdateRepoSlug` |
| P08 | 全局变量 | 已完成 | `[已有]` globals.yml 只读镜像，最低优先级，可刷新 | P2 / P01 | 服务端只读镜像；底栏弹窗 | 可查看/刷新 | `TestGlobalVariableRanksBelowEnvironment`/`TestReloadGlobalsPicksUpExternalEdit`/`TestSecretGlobalMaskedInUI` |
| P09 | 字段映射 | 已完成 | `[已有]` 项目级 field_mappings.yml + 概览入口 | P2 / A04 | 概览页入口；项目级映射；保存 | 映射往返 | `TestFieldMappingRoundTrip`/`TestFieldMapDialogSavesAndRejectsDuplicate`/`TestOverviewFieldMappingEntry` |
| P10 | 公共参数 | 已完成 | `[已有]` 新建请求带出清单默认头/认证 | P1 / E08 | 清单 defaults；请求 inherit | 新请求带默认 | `TestNewRequestSeedsCollectionDefaults` |
| P11 | 未知字段/版本兼容 | 已完成 | `[已有]` 顶层 Extra + 嵌套未知字段深合并 + 版本识别 | P0 / A04 | 保留未知 YAML/字段；版本迁移 | 旧/新文件互读 | `TestWriteRequestKeepsNestedUnknownFields`/`TestManifestVersionCompat`/`TestCollectionVersionCompat` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
