# W 增量能力

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 36 项：已完成 36 ｜ 部分完成 0 ｜ 未开始 0 ｜ 阻塞 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| W01 | 中英双语 i18n | 已完成 | `[已有]` 1308 条文案中英对照，中文原文即消息 id | P2 / A03/Q01 | `i18n.go` + `locale_en.go`：`T`/`Tf` 取词，缺项回退中文；设置「外观」加语言分段，写 `language`；`-lang` 覆盖；`static.sh` 跑缺 key/陈旧 key 检查 | 中英即时切换；无缺 key；弹窗/状态栏全覆盖 | `TestLanguageNormalization`/`TestTranslateSwitchesBothWays`/`TestNoMissingEnglishEntries`/`TestEnglishTableHasNoStaleKeys` |
| W02 | 内置中文字体/子集 | 已完成 | `[已有]` 内置 HarmonyOS Sans SC 子集（约 7600 字，1.8 MB） | P2 / A07 | 复用 Wails 客户端同一份 WOFF2 子集，还原为 TrueType 后 `go:embed`；启动 `ui.RegisterFont` + 主题 family；PDF 优先内置字体，生僻字回退系统 `.ttf` | 无方块字；PDF 不依赖系统字体；包体增量 ≈1.8 MB | `TestEmbeddedFontRegisters`/`TestEmbeddedFontCoversUIStrings`/`TestEmbeddedFontServesPDFWithoutSystemFont`；`internal/app/assets/HarmonyOS_Sans_SC_Regular.ttf` |
| W03 | 索引搜索/跨根搜索 | 已完成 | `[已有]` 命令面板跨根匹配名称/URL/方法/路径 | P2 / W09 | `internal/index` 建 URL/方法/路径索引；命令面板/树搜索复用；防抖 | 跨根命中 URL；输入最新结果胜出 | `TestPaletteSearchesURLAcrossRoots`；`TestSearchAllMatchesURLAndMethod` |
| W04 | 生成接口文档/下载 .md | 已完成 | `[已有]` 单请求与整集合生成，预览/复制/保存 | P1 / H03/E24 | 新 `view_docgen.go`：参数/体/字段/响应/示例章节；预览/编辑/复制/下载/覆盖/追加 | 生成内容与请求/响应字段一致 | `TestRequestDocMarkdown`/`TestCollectionDocGroupsByFolder`/`TestDocGenDialogWritesFile` |
| W05 | 只读分享链接浏览 | 已完成 | `[已有]` `/api/share/:token` → 内存树，只读详情面板 | P2 / P01 | `share.go`：链接解析（`/api/share/`、`/#/share/`、`?token=`）、32 MB 上限、分组树/请求/文档映射；`view_share.go`：只读详情、复制 cURL/URL、发送不写历史、刷新/关闭；树根显示「只读分享」徽标 | 不落盘、不入同步；发送结果只读展示 | `TestParseShareLink`/`TestFetchShareAndMapTree`/`TestShareRootIsReadOnly`/`TestSendSharedSkipsHistory`/`TestCloseShareDropsRoot` |
| W06 | 多同步源 | 已完成 | `[已有]` 一个目录可绑多个项目，源间游标/哈希独立 | P3 / P02/P03 | `syncBinding` 增 `id`/`sources`/`activeSource`：顶层字段镜像活动源（桌面端仍可读），`sources` 存全部；`addSyncSource`/`switchSyncSource`/`removeSyncSource`；面板加源选择、添加、移除；冲突副本写 `.conflicts/<源短ID>/` | 两源切换不串；冲突副本独立 | `TestSyncBindingMultiSourceRoundTrip`/`TestSyncSwitchKeepsCursorsApart`/`TestSyncRemoveSource`/`TestSyncBindingReadsDesktopFile`/`TestConflictCopiesStayPerSource`/`TestSyncPanelShowsSources` |
| W07 | PAT 加密 + OS keychain | 已完成 | `[已有]` `pat:v1:` 密文 + 本机 0600 密钥；旧明文自动迁移 | P2 / P04 | 新 `internal/patvault`；tokenEnc；keychain 优先、0600 回退；旧明文迁移 | 前端不回显；换机 TokenLocked | `internal/syncing/patvault.go`；`TestTokenLockedAcrossMachines`/`TestSyncBindSealsTokenAndPulls` |
| W08 | 外部文件监听 | 已完成 | `[已有]` mygo 递归监听 + 300ms 防抖 + 内容哈希抑制自写 | P1 / A04 | [MyGo] fsnotify 递归；300ms 防抖；自写指纹 400ms 抑制 | 外部改动回填/冲突；不自写循环 | `TestWatchIgnore`/`TestExternalChangeIsNew`；`-no-watch` 可关 |
| W09 | SQLite 索引/重建 | 已完成 | `[已有]` 索引含 path/name/url/method，事务重建 | P2 / A04 | 复用 P05 索引；增搜索字段；`RebuildIndex` | 1000 条可重建；搜索不读全树 | `TestSearchAllMatchesURLAndMethod`/`TestOldIndexMigratesSearchColumns`/`TestRebuildLookupAndSearch` |
| W10 | 发送取消 | 已完成 | `[已有]` 发送中可取消 | P1 / A05 | `context.WithCancel`；发送中按钮变取消；结果状态清理 | 取消后不覆盖新结果；可立即重发 | view_response.go:47「停止请求」/view_stream.go:31「停止流请求」；`go test ./...` |
| W11 | 历史按根隔离/详情 | 已完成 | `[已有]` JSONL 带 root，按根过滤 | P1 / J01/A03 | JSONL 加 root；详情快照；过滤/跳转；不改历史重放 | 切根只看到本根；跳转定位 | `TestHistoryScopedByRoot`/`TestHistoryRootRoundTrip`/`TestHistoryLocatesRequestInItsRoot` |
| W12 | 10MB 截断/二进制响应 | 已完成 | `[已有]` 10 MiB 上限 + 二进制 base64/原字节保存 | P1 / F01/F09 | 统一阈值（建议 10 MiB，保留 1 MiB 下限配置）；二进制 base64/保存 | 超限提示实际大小；二进制可保存 | `TestResponseTruncatesAtConfiguredCap`；`TestBinaryResponseKeepsRawBytes` |
| W13 | 响应内容类型/样例 | 已完成 | `[已有]` respdoc 段（与桌面客户端同形） | P1 / E24 | 请求模型加 `RespType`；响应区类型下拉/徽标/样例渲染 | 落盘/同步字段一致 | `TestRespDocRoundTrip`/`TestRespDocKeepsForeignFields`/`TestSaveResponseSample` |
| W14 | 响应字段生成/覆盖/必填 | 已完成 | `[已有]` 请求体/响应双向生成，覆盖可撤销 | P1 / E24/F02 | 从响应数据/本次响应生成；新增/覆盖；5 列；required | 覆盖只重建字段表；必填往返 | `TestDeriveFieldsFromResponse`；`TestDeriveFieldsRejectsBinary` |
| W15 | multipart 文件/100MB | 已完成 | `[已有]` 文件选择 + 单文件 100 MB 上限 | P1 / E06/A05 | 文件字段选择；普通文件限制；请求体示例 | 上传/超限/多文件用例 | `TestPickUploadPath`；`TestMultipartUploadSizeLimit` |
| W16 | gRPC schema/样例/trailers/grpcurl | 已完成 | `[已有]` 方法清单、header/trailer、grpcurl | P2 / M01–M06 | proto 导入/列表/缓存；样例/校验；metadata+trailers；grpcurl；服务器流 | unary/server stream；trailers 可见 | `TestLoadGRPCMethods`/`TestGrpcurlCommand`/`TestInvokeCapturesHeaderAndTrailer` |
| W17 | MCP 40 工具 | 已完成 | `[已有]` 40 个工具（含新增 save_doc_image 与多集合解析） | P2 / O01 | 在 O01 30 工具基础上补 10 | 工具清单 40；分组/只读可用 | `TestMCPToolRegistryAndCRUD`（断言 `mcpToolCount=40`）；`TestMCPWhitelistHidesUnapprovedRoot` |
| W18 | MCP 独立 stdio/HTTP | 已完成 | `[已有]` `cmd/mcpserver` 只读 stdio 服务 | P2 / O01 | 新 `cmd/mcpserver`；复用 server；`use_workspace` 会话目标 | 独立进程可 initialize/list/call | `cmd/mcpserver`；`TestServeStdioRoundTrip` |
| W19 | MCP 风险授权 | 已完成 | `[已有]` 拒绝/一次/15 分钟/始终，按工具组 | P2 / O05 | deny / 15min / always；倒计时；按工具组 | 15min 内不重复问；到期再问 | `TestMCPGrantScopes`；`mcpGrants`/`MCPAlwaysGroups` |
| W20 | MCP 审计增强 | 已完成 | `[已有]` 过滤/条数/导出/清空/2MB 轮转 | P2 / O06 | 过滤/实时/导出/清空/轮转；面板刷新 | 大量调用可筛；导出可读 | `mcpAuditSection`；`exportMCPAudit`；`auditRotateBytes` |
| W21 | MCP 文档能力 | 已完成 | `[已有]` 分段读/大纲/图片保存 | P2 / H06/O01 | 长文 outline/startLine/maxLines；图片保存；树行复制 MCP 指令 | 分段读不截断；图片同链路 | `TestMCPDocSlicingAndOutline`/`TestMCPSaveDocImage` |
| W22 | 生命周期元数据 | 已完成 | `[已有]` 草稿/已发布/已废弃徽标，只读保留 | P2 / A04/P02 | 请求 meta 扩展；状态徽标；同步三键只读/回推保护 | 保存/同步不丢；Web 状态可见 | `TestLifecycleBadgeAndPreserve`/`TestSyncLifecycleIsPullOnly` |
| W23 | 文档 seq/根 README | 已完成 | `[已有]` 根 README 为文档、子目录 README 排除、doc_seq 推送 | P2 / H01/P02 | 文档同层 seq；根 README 作为文档；子目录 README 仍排除；同步 `doc_seq` | 顺序同步；根 README 可打开 | `TestSubfolderReadmeExcludedRootReadmeKept`/`TestSyncPushesDocSeqAndDictionary` |
| W24 | defaults/globals 同步 | 已完成 | `[已有]` defaults 只读镜像 + globals 最低优先级 | P2 / P10/P08 | 项目 defaults 只读镜像；全局变量 globals.yml；变量优先级 | 队友同步后默认头/变量生效 | `TestSyncPullsDefaultsDictionaryAndGlobals`/`TestGlobalVariableRanksBelowEnvironment` |
| W25 | 字段字典同步 | 已完成 | `[已有]` `field_mappings.yml` 读写与推送 | P2 / P09 | 字段字典 UI；`field_mappings.yml`；同步 CRUD | 字段字典跨端一致 | `TestFieldMappingRoundTrip`/`TestSyncPullsDefaultsDictionaryAndGlobals` |
| W26 | 文档资源离线映射 | 已完成 | `[已有]` `/doc-assets/<hash>` 与相对路径都从本地 assets 解析 | P3 / H06/P02 | `doc_assets.go`：`docAssetPath`/`docImageLoader` 解析两种引用；拉取后 `downloadDocAssets` 补缺（`GET /api/file/<hash>`）；推送前 `uploadDocAssets` 上传并改写为 `/doc-assets/<hash>`，本地同步落 `assets/<hash>.<ext>`；编辑器预览接 `LoadImage` | 断网仍能看本地图片 | `TestDocAssetPathResolves`/`TestDocImageLoaderReadsLocalAssets`/`TestUploadDocAssetsRewritesAndCaches`/`TestDownloadDocAssetsFillsMissing`/`TestDocAssetHashesDeduplicates` |
| W27 | PDF/HTML 内嵌图片导出 | 已完成 | `[已有]` HTML 单文件内联图片 + A4 PDF（嵌入中文字体） | P1 / K07/K08 | `pdf.go`：fpdf + 系统 TrueType 字体探测（可设置 `pdfFont`）、CJK 按字符折行、标题/列表/表格/代码块/引用/图片；导出面板加 PDF；`docHTMLDocument` 继续负责 HTML | PDF 可打开；HTML 离线图片在 | `TestExportPDFWritesReadableFile`/`TestWrapBreaksChineseByCharacter`/`TestWrapKeepsEnglishWords`/`TestInlinePlainDropsMarkers`；`pdftoppm` 人工复核 |
| W28 | `clientctl init/list/send` | 已完成 | `[已有]` apidocctl 的 init/list/run/send | P2 / L07 | 新 cmd；init 初始化；list；send；退出码 | 三子命令可用；错误码正确 | `TestCmdInitAndSend`；`cmd/apidocctl` |
| W29 | 单实例启动 | 已完成 | `[已有]` | P1 / A02 | [MyGo] `RequestSingleInstanceLock` + `OnSecondInstance`；第二次启动恢复并聚焦首实例 | 双开不产生两个实例 | Xvfb 双开：第二实例 6ms 退出，首实例存活 |
| W30 | 页签保存全部/复制新建/状态码 | 已完成 | `[已有]` | P1 / D02/D05 | 保存全部（脏标签）、复制新建、响应状态码徽标 | 一次保存全部；复制不共享 ID | `TestSaveAllDirtyTabs`/`TestSaveAllSkipsScratchRequest`；`go test ./...` |
| W31 | JSON/XML 一键格式化 | 已完成 | `[已有]` 请求体/响应体格式化，可撤销/还原 | P1 / F02/F05 | 请求体/响应体格式化；保留撤销；XML 格式化 | 非法内容提示；格式化可撤销 | `TestFormatJSONAndXML`；`TestFormatRequestBodyIsUndoable`；`TestToggleResponseFormat` |
| W32 | 根徽标/启动收起 | 已完成 | `[已有]` `.sync.json` 徽标 + 启动全收起 | P1 / C01/P02 | 云端/只读徽标随 sync 绑定；启动全收起（会话态）；根本地不显示 | 徽标准确；重启不记忆展开 | `TestRootSyncBadge`/`TestStartupCollapsedAndSessionOnly` |
| W33 | 文档默认 split/只读 | 已完成 | `[已有]` mdEditorMode 设置，仅影响新开文档 | P1 / H03/H10 | 设置 `mdEditorMode`：preview/split/readonly；文档页签与请求文档共用 | 打开即按设置；临时切换不回写 | `TestMDEditorHonoursDefaultMode` |
| W34 | 字段表滚动/吸顶 | 已完成 | `[已有]` 表头吸顶 + 行区独立滚动 + 添加固定 | P1 / E07/E24 | 表头 sticky、行区滚动、底部新增固定 | 50 行可滚；表头不跑 | 字段表 240px 滚动区；`go test ./...` |
| W35 | E2E/质量门禁增强 | 已完成 | `[已有]` E2E 场景 + 截图基线 + 静态门禁 | P2 / R01–R04 | [MyGo] Go Tester 场景化；截图基线；i18n key/静态检查 | 主流程脚本化；门禁可重复 | `TestE2EOpenSendEditSave`/`TestGoldenScreens`/`scripts/static.sh`（i18n key 检查随 W01 落地） |
| W36 | 变量默认值语法 `{{name:默认}}` | 已完成 | `[已有]` | P2 / G07 | 解析默认段；未定义取默认且不算缺失；已定义忽略默认 | 三种分支用例；嵌套/循环不回归 | `TestResolveVariableDefaults`；`go test ./...` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
