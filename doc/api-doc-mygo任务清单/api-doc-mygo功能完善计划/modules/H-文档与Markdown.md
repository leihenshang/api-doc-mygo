# H 文档与 Markdown

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 13 项：已完成 13 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| H01 | 文档树条目/MD 角标 | 已完成 | `[已有]` | P0 / C03 | 保留；子目录 README 排除 | 文档可打开/搜索 | `TestSubfolderReadmeExcludedRootReadmeKept`/`TestViewCreateDocFromTree` |
| H02 | 新建文档 | 已完成 | `[已有]` | P0 / C09 | 默认 `docs/`；默认名；重名 `-2` | 文件 frontmatter 正确 | `TestCreateDocRoundTrip`/`TestCreateDocInFolder`/`TestCreateDocRejectsBadName` |
| H03 | 文档预览/编辑 | 已完成 | `[已有]` 源码/预览/分屏（富文本视图已移除） | P0 / B09 | 补左源码右预览；文档页与请求文档各自可用；富文本因不保留围栏语言、会洗掉 mermaid 而整体移除 | 两种入口行为一致 | `doc_export_test.go`；`splitView`；`internal/app/mdeditor.go` |
| H04 | 源码编辑器 | 已完成 | `[已有]` 源码编辑器 | P1 / H03 | 行号/当前行/选区/滚动/语法高亮由 editor 提供 | 编辑/滚动/复制正常 | `sourceView`；`go test ./...` |
| H05 | 编辑工具栏 | 已完成 | `[已有]` 源码工具栏 | P1 / H04 | B/I/行内代码/代码块/链接/引用/列表/表格；单次 Edit 撤销 | 有/无选区插入正确；一次撤销 | `TestDocSourceToolbarUndo` |
| H06 | 图片粘贴 | 已完成 | `[已有]` PNG → assets | P2 / H04 | 位图 sha256 前 4 字节命名；同图去重；插入相对链接 | 同图去重；预览显示 | `TestPastedImageDedupAndRelativeLink`；`images.go` |
| H07 | Mermaid | 已完成 | `[已有]` flowchart/sequence/pie | P1 / H03 | 补 pie 解析与原生绘制；失败回退代码块 | flowchart/pie/sequence 可用 | `TestParsePie`；`TestMermaidPiePreview` |
| H08 | 预览选区/行号 | 已完成 | `[已有]` 行数/复制预览 | P2 / H03 | 状态栏文档 N 行；复制预览纯文本 | 行数正确；复制可用 | `docStatusBar`；`TestDocSplitSourceAndHTMLExport` |
| H09 | 保存/脏/自动保存/冲突 | 已完成 | `[已有]` 保存/脏/自动保存/冲突 | P1 / E20 | 同一 saveDoc 路径；自动保存；SHA-256 冲突 | 自动保存/冲突可验证 | `TestDocAutoSaveAndConflict` |
| H10 | 文档分屏记忆 | 已完成 | `[已有]` 文档模式/分屏记忆 | P1 / A03 | 每文档模式+分屏比例写入 session，重开恢复 | 重开保持 | `TestDocLayoutRestoredByID` |
| H11 | 重命名/删除/回收站 | 已完成 | `[已有]` 重命名/删除 | P0 / C12 | 删除改回收站；标签同步 | 恢复后标签可重开 | `TestRenameAndDeleteRequestFile`/`TestTrashRestoreOriginAndDelete`/`TestMultiSelectDeleteToTrash` |
| H12 | Markdown 主题 | 已完成 | `[已有]` | P0 / B16 | 主题色/代码块/表格；明暗 | 明暗截图；链接/代码可读 | `TestDocTabRendersMermaid`/`TestMermaidPreviewFallbackAndA11y`/`TestMDDemoMermaidRenders` |
| H13 | 导出文档 | 已完成 | `[已有]` 导出 Markdown/HTML | P1 / K | 导出当前 source；`.html` 转义包裹 | 导出内容与 source 一致 | `TestDocSplitSourceAndHTMLExport`；`exportDoc` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
