# R 工程、打包与验收

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 9 项：已完成 9 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| R01 | 无头 UI 测试 | 已完成 | `[已有]` 340 个用例 / 108 个测试文件 | P0 / — | 每域新增；点击/输入/右键/拖拽 | 新增交互都有用例 | 340 个 `Test*`；点击/输入/右键已有，本轮补手势级拖拽 `TestTreeDragGestureMovesRequest`/`TestTreeDragOntoSameFolderIsNoop`、语言切换 `TestUILanguageSwitchesInPlace`、分享对话框 `TestShareDialogLoadsLinkThroughUI`、单项目绑定面板 `TestSyncPanelHasNoMultiSourceUI` |
| R02 | 磁盘 round-trip | 已完成 | `[已有]` 全部写操作保留未知字段 | P0 / A04 | 所有写操作：保存/移动/重命名/回收站/导入 | 未知字段不丢 | `TestWriteOpsPreserveUnknownFields`（保存→重命名→移动→回收站→还原逐项校验 4 个未知键）、`TestImportKeepsExistingUnknownFields`、`TestSaveKeepsUnknownCollectionFields`、`TestCollectionSavePreservesUnknownAndLegacyFields` |
| R03 | 静态门禁 | 已完成 | `[已有]` 全绿，0 告警 | P0 / — | gofmt/build/vet/test/race/mygo vet | 全绿，0 告警 | `scripts/check.sh` 全绿：static（含 i18n 缺 key/陈旧 key）、build、vet、test、e2e、race、mygo vet；本轮实测 1m20s 无告警 |
| R04 | 明暗/尺寸截图 | 已完成 | `[已有]` 8 页 × 2 尺寸 × 明暗 = 32 张 | P1 / B16 | 每页 800×520、1440×900 明暗 | 无溢出/错位 | `testdata/golden/*.png` 32 张（welcome/overview/request/response/settings/sync/history/mcp × compact/wide × light/dark）；`TestGoldenScreens` 2% 容差；`UPDATE_GOLDEN=1` 重生成 |
| R05 | 大数据/性能 | 已完成 | `[已有]` 1000 条目/1MB JSON/30 标签 | P2 / Q | 300/1000 条目、1MB JSON、30 标签 | 操作不卡；无每帧重 parse | `TestLargeCollectionStaysResponsive`（加载 1000 请求 562ms/预算 8s；首帧 0.5ms；二帧不慢于首帧 3×）、`TestFormatLargeJSON`（1MB 11ms）、`TestManyTabsStayResponsive`（30 标签页切 tab 0.4ms）；`BenchmarkLoadCollection`/`BenchmarkTreeFrame`/`BenchmarkFormatJSON1MB` |
| R06 | Linux/Windows 打包 | 已完成 | `[已有]` Linux deb/rpm/tar.gz + Windows amd64/arm64 | P2 / A09 | deb/NSIS/zip；图标/版本 | 安装包可启动 | `scripts/build-linux.sh`：exe 37.4MB、deb/rpm/tar.gz 各 15.1MB，deb 的 `Exec=/opt/api-doc-mygo/api-doc-mygo`，`ldd` 无缺失库，实机启动成功（GPU 不可用回退 llvmpipe）；`scripts/build-windows.sh`：amd64 38.7MB + zip、arm64 35.5MB |
| R07 | 资源/图标一致性 | 已完成 | `[已有]` 源图与产物同源 | P2 / A07 | 图标/窗口/托盘/安装包同源 | 无缺图/模糊 | `TestAppIconIsUsable`（icon.png ≥256、icon-dev.png ≥128、正方形）、`TestBuildIconsMatchResources`（build/*/icon.png 与 resources/icon.png 逐字节一致） |
| R08 | 文档/许可更新 | 已完成 | `[已有]` NOTICE 覆盖全部 import | P2 / A10 | 功能清单、迁移状态、第三方 NOTICE | 文档与代码一致 | `TestThirdPartyNoticesCoverImports`（扫描全部非测试 import，8 个直接依赖逐条核对）、`TestNoticeEntriesExistInGoMod`（反向防过时）；本轮补齐 goja/fpdf/protocompile/grpc/protobuf/sqlite |
| R09 | 全量一致性审计 | 已完成 | `[已有]` 248 条状态与证据已核对 | P3 / 全部 | 逐条核对 A–Q；未完成项需批准 | 清单 100% 状态明确 | 脚本核对 248 行：238 已完成 / 7 部分完成 / 2 未开始 / 1 阻塞；24 条「已完成但证据写基线」逐条补上测试名；`TestDocsConsistency` 守住计数一致 |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
