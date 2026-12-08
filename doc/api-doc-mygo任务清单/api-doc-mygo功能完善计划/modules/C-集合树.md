# C 集合树

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 19 项：已完成 19 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| C01 | 多集合根 | 已完成 | `[已有]` `rootUI` | P0 / A04 | 每根独立环境/过滤/选中/标签/概览快照 | 两根同名条目互不串；切根恢复 | `TestPerRootTabsAndOverview` |
| C02 | 嵌套分组/空目录/引导线 | 已完成 | `[已有]` | P0 / — | 保留；空目录也显示 | 空目录可新建子项 | `TestCreateRequestInFolder`/`TestRenameAndTrashFolder`/`TestMoveFolderAcrossCollections`/`TestSubfolderReadmeExcludedRootReadmeKept` |
| C03 | 方法/MD 角标 | 已完成 | `[已有]` | P0 / — | 保留方法色；文档 MD | 明暗可读；长名称省略 | `TestLifecycleBadgeAndPreserve`/`TestRootSyncBadge` |
| C04 | 排序 seq/名称升/降 | 已完成 | `[已有]` 三态 | P0 / A03 | 按根持久化；名称排序禁用拖拽 | 顺序与磁盘一致；重启保持 | `TestReorderRequestWritesSeq`/`TestTreeEntriesOrderAndFilter`/`TestTabBySeqAfterReorderAndClose` |
| C05 | 过滤保留祖先/展开命中 | 已完成 | `[已有]` | P0 / — | 保留；文档参与计数 | 只命中文档时分组不消失 | `TestPerRootFilterAndSelection`/`TestTreeEntriesOrderAndFilter` |
| C06 | 根行更多菜单 | 已完成 | `[已有]` | P0 / B03 | 新建请求/文档/分组；刷新/展开/折叠；打开目录；关闭确认 | 菜单动作全可用 | `TestCollectionContextMenu`；`TestCloseCollectionNeedsConfirmation` |
| C07 | 分组右键 | 已完成 | `[已有]` | P0 / C09/C11/C12 | 新建请求/子分组；克隆；重命名；删除到回收站；打开目录 | 每项有落盘结果 | `TestCreateRequestInFolder`；`TestRenameAndTrashFolder`；克隆测试 |
| C08 | 条目右键 | 已完成 | `[已有]` | P0 / — | 打开/重命名/删除；文档同样 | 重命名后标签/选中跟随 | `TestCollectionContextMenu`/`TestTabContextMenuCloseOthers` |
| C09 | 新建请求/文档/分组 | 已完成 | `[已有]` 基础 | P0 / A04 | 名称校验、重名 `-2`、分组 seq；新建后选中/展开 | 文件内容/目录正确；重名不覆盖 | `TestCreateRequestInFolder`/`TestCreateDocInFolder`/`TestViewCreateDocFromTree`/`TestCreateDocRejectsBadName` |
| C10 | 重命名请求/文档/分组 | 已完成 | `[已有]` 请求/文档；分组? | P0 / C09 | 请求/文档改文件+info.name；分组只改 folder.yml name | 标签/树/选中路径同步 | `TestRenameAndDeleteRequestFile`/`TestRenameDocFile`/`TestRenameAndTrashFolder` |
| C11 | 克隆分组 | 已完成 | `[已有]` `cloneFolder` | P1 / C07 | 深拷贝子树、换新 uid、重名 `-2` | 克隆后两树独立；文件 uid 全换 | `TestCloneFolderDeepCopiesAndRenewsUIDs` |
| C12 | 删除到回收站 | 已完成 | `[已有]` `.trash` | P1 / A04 | 删除移动到 `.trash/<时间戳>-<名>`；提供 `restoreFromTrash` | 可恢复；不丢内容 | `TestDeleteMovesToTrashAndCanRestore` |
| C13 | 拖动条目排序/移入分组 | 已完成 | `[已有]` | P0 / C09 | 拖入分组/根；拖到目标行前重排 seq | 拖入/排序磁盘结果正确 | `TestReorderRequestWritesSeq`；`TestMoveDocFileAndTabRemap` |
| C14 | 拖动分组/跨根移动 | 已完成 | `[已有]` | P0 / C13 | 移动目录；跨根重扫；同名拒绝；remap 标签 | 跨根后计数正确；标签路径更新 | `TestMoveFolderAcrossCollections` |
| C15 | 拖拽悬停展开 | 已完成 | `[已有]` 600ms | P1 / C13 | `dragHover/dragLeave`；只展开不落盘 | 停 0.6s 展开；移走取消 | `TestDragHoverExpandsAfterDelay` |
| C16 | 路径/键 remap | 已完成 | `[已有]` | P0 / C14 | 移动/删除后同步 tabs/req/selected | 不出现幽灵标签/错文件 | `TestMoveDocFileAndTabRemap`；`deleteRequest` dropTabs |
| C17 | 每根环境/过滤/选中/滚动 | 已完成 | `[已有]` `rootUI` | P0 / C01 | 根快照：filter/selected/tabs/active/overview；环境映射 | 切根后过滤词/选中/标签不串 | `TestPerRootTabsAndOverview`；`TestPerRootFilterAndSelection` |
| C18 | 打开所在目录 | 已完成 | `[已有]` | P1 / C07 | 根/分组/请求/文档菜单；平台命令 | Linux/Windows 可用；失败有提示 | `TestOpenContainingDir`；`openPath` 可注入 |
| C19 | 树键盘导航/多选 | 已完成 | `[已有]` TreeBase + 多选 | P2 / Q09 | TreeBase 上下/左右/回车；Cmd/Shift 多选；批量移回收站 | 键盘可展开/打开；多选批量删除 | `TestMultiSelectDeleteToTrash` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
