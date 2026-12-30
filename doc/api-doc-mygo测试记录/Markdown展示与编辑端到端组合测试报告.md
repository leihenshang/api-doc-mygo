# Markdown 展示与编辑端到端组合测试报告

> 目标：穷尽 Markdown 展示与编辑的组合，端到端测试并修复所有问题，汇总报告到 doc。

## 1. 范围与方法

- **入口**：文档页签（`openDoc` / 集合树 / `newDocAt`）、请求编辑器「文档」分段、只读分享（文档与请求文档）、导出（Markdown / HTML / PDF、集合导出）、MCP 文档工具、编辑历史恢复、外部文件改动重载、同步刷新、移动与重命名（文档、分组）、设置（默认模式、同步滚动）。
- **展示**：源码视图（语法高亮、工具栏、状态栏统计）、预览视图（CommonMark / GFM 表格 / 任务列表 / 删除线 / 行内代码 / 斜体 / 粗体 / 链接安全 / 原始 HTML 转义 / Mermaid flowchart·sequence·pie 与不支持回退 / 图片相对与 `/doc-assets/`）、分屏视图（左源码右预览、滚动对齐、同步滚动开关、模式切换）。
- **编辑**：键盘输入、粘贴文本、粘贴图片（PNG → `assets/` → 相对链接）、工具栏（加粗/斜体/行内代码/代码块/链接/引用/列表/表格；有无选区；多行前缀）、撤销/重做、脏标记、自动保存、外部修改冲突、编辑历史恢复。
- **方法**：所有用例建真实磁盘集合（`*.md` + frontmatter + `assets/`），走真实入口与 `ui.Tester` 手势，断言界面展示（`Texts` / 无障碍名 / 底部状态栏）与磁盘真相一致。

测试文件：`internal/app/markdown_matrix_e2e_test.go`（30 个顶层用例、52 条目，含 22 个子测试）。

## 2. 用例矩阵（30 个用例 / 52 条目）

| 用例 | 覆盖组合 |
|---|---|
| `TestMDMatrix_ModesEdit` | 源码/预览/分屏 × 切换 × 编辑 × 保存 × 围栏语言保留 × 预览实时刷新 × 未保存标记 |
| `TestMDMatrix_FooterStats` | 状态栏行数/字数/未保存 × 源码编辑 × 保存 |
| `TestMDMatrix_PreviewReload` | 预览 × 内容重载 |
| `TestMDMatrix_ReloadKeepsMode/源码·预览·分屏` | 三模式 × reload × 保留用户模式 × 刷新视图 |
| `TestMDMatrix_ReloadKeepsClean` | reload/reset × 不误标脏 × onEdit 不被误触发 |
| `TestMDMatrix_ToolbarActions` | 有/无选区 × 加粗/斜体/链接/引用/列表/表格 × 多行前缀 × 一次撤销 × 保存 |
| `TestMDMatrix_PasteImage` | 剪贴板 PNG × 落盘 × 同图去重 × 文本粘贴 × 保存 × 预览 |
| `TestMDMatrix_TaskListAndTable` | 任务列表/表格/代码块 × 预览渲染 × 源码不被改写 |
| `TestMDMatrix_MermaidAndFallback` | flowchart/sequence/pie × 预览 × 源码围栏保留 |
| `TestMDMatrix_SplitScrollAlignment` | 分屏 × 滚动对齐 × 锚点 × 同步滚动开关 × 关闭/重新开启对齐 |
| `TestMDMatrix_UndoRedoAndDirty` | 源码输入 × 撤销 × 脏标记 × 保存 |
| `TestMDMatrix_SaveConflictAndAutoSave` | 外部修改 × 保存冲突拒绝 |
| `TestMDMatrix_EditHistoryRestore` | 分屏编辑 × 历史多版本 × 恢复旧版本 × 模式保留 × 恢复后继续保存（DiskHash） |
| `TestMDMatrix_RequestDocs` | 请求文档 × 预览（含 Mermaid）× 编辑/完成 × 外部替换文本域跟随 × 保存 |
| `TestMDMatrix_RequestDocsSignalReactivity` | 请求文档 × 空→有→空 × 占位/渲染实时跟随 |
| `TestMDMatrix_ShareMarkdown` | 只读分享文档 × Markdown 渲染（非原始文本）× 请求文档分段 |
| `TestMDMatrix_ExportFormats` | Markdown/HTML 导出 × 本地图片内联 × 代码/删除线/斜体/任务列表渲染 |
| `TestMDMatrix_MCPDocRoundTrip` | MCP create/update × 版本校验冲突 × 重新打开显示最新 |
| `TestMDMatrix_MoveAndRenameLinks` | 移动文档 × 打开的页签跟随 × 重命名文档/分组 × 相对链接改写 |
| `TestMDMatrix_ExternalChangeRefreshesTab` | 外部文件改动重载 × 已打开页签刷新 |
| `TestMDMatrix_ExportSafety` | 原始 HTML 转义 × javascript: 链接丢弃 × 安全链接保留 |
| `TestMDMatrix_LayoutMemoryAndSettings` | 模式/分屏比例记忆 × 默认模式只影响新开文档 |
| `TestMDMatrix_SyncScrollPersists` | 同步滚动开关 × 偏好写入 |
| `TestMDMatrix_DocTabUnderMultiRoot` | 多集合 × 各自页签/模式/内容互不串扰 |
| `TestMDMatrix_RequestDocsDownload` | 请求文档进入集合 Markdown 导出与接口文档生成 |
| `TestMDMatrix_HTMLRenderUnits`（19 子项） | 标题/引用/列表/有序/表格转义/围栏/未闭合围栏/行内代码保护/粗体/斜体/删除线/原始 HTML/危险链接/安全链接/安全图片/危险图片/任务列表 |
| `TestMDMatrix_PDFAndShortcutSaving` | Cmd+S 保存文档页签 |
| `TestMDMatrix_PDFExportMissingImage` | PDF 导出 × 缺失图片降级 × 仍出页 |
| `TestMDMatrix_PreviewImageLoader` | 预览图片 × `/doc-assets/` × 相对路径 × 越界拒绝 |
| `TestMDMatrix_CRLFPreserved` | CRLF 文档 × 编辑 × 保存保留行尾 |

## 3. 发现并修复的问题（19 项）

### 编辑核心

1. **分屏编辑预览不刷新**：`splitView` 的预览绑定 `e.code.Buffer.String()`（纯字符串快照），编辑器是保留视图；改为订阅 `e.code.Version()` 的函数读取，每帧随输入更新。
2. **分屏编辑页签不标记未保存**：分屏没有像源码视图那样注册 `ui.AfterFrame(e.syncFromBuffer)`；补上后分屏输入即同步 `source` 并触发 `onEdit`。
3. **`reload()` 后预览/源码仍是旧视图且把模式重置为默认**：`reload` 未重建当前模式视图、直接覆盖 `mode`；改为 bump `reloadGen` 并经 `DynamicOn` 以 `(mode, reloadGen)` 重建，且保留用户当前模式。
4. **`reload()` / `reset()` 后页签被误标为脏**：`syncedVersion` 未同步到新缓冲区版本，下一帧 `syncFromBuffer` 把版本变化误判为用户编辑；两处立即采纳版本。
5. **底部状态栏（行/字/未保存）不更新**：`docStatusBar` 文本建一次即静态；改为读取 `code.Version()`、`sourceSignal`、`dirtySignal` 的动态文本。
6. **CRLF 文档保存被改写为 LF**：`Buffer.String()` 规范化行尾；`currentSource` / `syncFromBuffer` / `switchMode` 改从 `Buffer.WriteTo` 读取原行尾。
7. **历史恢复后无法保存**：恢复路径只改 `Doc.Content` 与编辑器，未换新 `DiskHash`，下次保存被拒「外部修改」；改用 `applyDocToTab`（同步磁盘哈希、保留模式）。
8. **外部改动重载不刷新页签**：`applyWatchedReload` 只重载集合；补 `refreshAfterSync(cur)`，干净页签更新、脏页签弹覆盖提示。
9. **移动/重命名文档、移动/重命名分组后相对链接不修正**：新增 `docsMovedUnderFolder`、`rewriteDocLinksAfterMove`、`rewriteDocLinksOnDisk`，接入文档重命名、分组重命名（界面 + MCP）、分组拖拽（同根与跨根）；移动文档后干净页签跟随刷新。
10. **已打开文档被 MCP/外部更新后再次 `openDoc` 复用旧页签**：干净页签改为取树里最新内容（保留模式/分屏），脏页签保留本地编辑。
10b. **MCP 写入文档后已打开页签不刷新**：`refreshTabsAfterMCP` 只刷新请求页签；文档干净页签现同步刷新（`applyDocToTab` 保留查看模式），脏页签保留本地编辑。

### 展示与渲染

11. **请求「文档」分段图片不加载**：请求文档预览未设置 `LoadImage`；新增 `requestDocsOptions`（按集合资源解析，避免复制 `markdown.Options` 的 `sync.Map`）。
12. **请求文档空占位/预览不随同步撤销刷新**：占位判断与 `markdown.View` 原本只读一次；统一绑定 `req-docs` 持久信号，空占位也放进 `Dynamic`。
13. **只读分享文档与请求文档显示原始 Markdown**：改用 `markdown.View`（含 Mermaid）渲染。
14. **`markdownToHTML` 渲染缺陷**：行内代码里的 `**` 被粗体替换；缺删除线/斜体/任务列表；链接与图片目标含括号（被丢弃的 `javascript:alert(1)`）留下多余 `)`。修复：先用占位符提取行内代码再处理强调；补 `<del>`/`<em>`/任务列表复选框；正负括号平衡的一层正则。
15. **导出 HTML 空指针**：文档页签 `Req == nil`，导出 `.html` 时读 `t.Req.Root` 崩溃；改为按页签所属集合（`collectionOfDoc` / 当前集合）解析。
16. **导出 HTML 不内联 `/doc-assets/<hash>` 与子目录相对图片**：新增 `inlineDocImages`（复用 `docAssetPath`），文档导出与集合 HTML 导出统一使用。
17. **PDF 导出遇缺失/不可读图片整份失败**：`RegisterImageOptions` 失败后 fpdf 记录错误导致输出失败；先 `os.Stat` 检查并在 `pdf.Error() != nil` 时降级为替代文字。
18. **文档资源越界引用在 Windows 上未被拒绝**：`/etc/passwd` 经 `filepath.FromSlash` 在 Windows 无卷名，被拼到集合目录内；`docAssetPath` 增加对所有 `/`、`\` 开头引用的拒绝。

### 编辑能力

19. **粘贴图片能力丢失**：`attachPastedImage` 无调用点（富文本移除时一并删掉）；在 `mdEditor` 重新接入 `OnInput` 粘贴图片（剪贴板 PNG → `saveDocImage` 校验/去重/落盘 → 插入相对链接），并让 `attachPastedImage` 复用 `saveDocImage` 的图片字节校验。

## 4. 验证

- `go test ./internal/app/ -run 'TestMDMatrix_' -count=1`：30 个用例 / 52 条目全部通过。
- 相关回归：`TestDoc*`、`TestMD*`、`TestMarkdown*`、`TestShare*`、`TestExport*`、`TestHTML*`、`TestInline*`、`TestPasted*`、`TestSyncKeepsDirtyDocTab`、`TestRequestDocs*`、`TestMermaid*`、`TestEditHistory*`、`TestPDF*` 等全部通过。
- `go test ./internal/i18n/` 通过（新增词条 `已插入图片`、`插入图片失败：` 已补英文）。
- `bash scripts/static.sh` 通过；`go vet ./...` 通过；`gofmt` 干净。
- 全量 `go test ./internal/app/`：仅剩既有环境性失败（`TestGoldenScreens`、`TestSyncE2EDualDeviceScaffold`、`TestPullPerItemWriteFailureRetries`），与本次改动无关；此前 Windows 下失败的 `TestDocAssetPathResolves` 已随第 18 项修复转绿。

## 5. 变更文件

- `internal/app/mdeditor.go`、`mdeditor_source.go`：source/dirty 信号、reload 重建与模式保留、syncedVersion、状态栏、CRLF、粘贴图片接入。
- `internal/app/app_tabs.go`、`sync_tabs.go`、`edit_history_actions.go`、`watch.go`、`view_tree_drag.go`、`app_files.go`、`mcp_tools_folder.go`、`form_cells.go`：页签刷新、磁盘哈希、链接改写、外部改动刷新、请求文档表单同步。
- `internal/app/doc_links.go`：按目录映射批量修正相对链接。
- `internal/app/export.go`、`markdown_html.go`、`html_site.go`、`pdf.go`、`doc_assets.go`：HTML/PDF 导出、图片内联、渲染修复、越界拒绝。
- `internal/app/view_share.go`、`view_request_respdoc.go`、`mermaid_options.go`：分享与请求文档的 Markdown 渲染与图片加载。
- `internal/app/images.go`、`images_test.go`：粘贴图片校验复用。
- `internal/app/markdown_matrix_e2e_test.go`：新增 30 用例矩阵。
- `internal/i18n/locale_en.go`：新增英文词条。
- `CHANGELOG.md`、本报告。
