# D 标签

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 10 项：已完成 10 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| D01 | 固定概览标签 | 已完成 | `[已有]` | P0 / B08 | 最左固定概览，点击回 overview | 始终存在；切回不丢标签 | `TestOverviewIsFixedTabAndActionsWork` |
| D02 | 条目标签/活动/脏点 | 已完成 | `[已有]` | P0 / — | 保留；文档/请求状态各自 | 脏点随保存消失 | `TestResponseStaysWithItsTab`/`TestTabBarAddAndCloseLeft`/`TestE2ECancelSendKeepsTabUsable` |
| D03 | 每根标签快照 | 已完成 | `[已有]` `rootUI` | P0 / C17 | 每根保存 tabs/active/overview；切根恢复 | 切根后标签集合一致 | `TestPerRootTabsAndOverview` |
| D04 | 关闭/脏确认 | 已完成 | `[已有]` | P0 / J06 | 单标签/批量关闭未保存确认 | 未保存不静默丢失 | `TestDirtyTabCloseNeedsConfirmation` |
| D05 | 标签右键 | 已完成 | `[已有]` | P0 / — | 关闭/其他/左右/全部、复制请求路径、左右移 | 菜单项按位置禁用 | `TestTabContextMenuCloseOthers`/`TestTabDragReorder` |
| D06 | 溢出箭头/⋯ 列表 | 已完成 | `[已有]` | P1 / D03 | 左右箭头 + 标签下拉 + 关闭其他/全部 | 10+ 标签可全部到达 | `TestDuplicateTabTitlesAndOverflowList` |
| D07 | 拖拽排序 | 已完成 | `[已有]` | P0 / D03 | 保留；修复每根/活动索引 | 拖动后顺序持久；活动不变 | `TestTabDragReorder`/`TestTreeDragGestureMovesRequest`/`TestReorderRequestWritesSeq` |
| D08 | 临时请求/另存为 | 已完成 | `[已有]` | P0 / E21 | 保留；保存后关闭临时标签 | 不落盘；另存后文件正确 | `TestSaveAllSkipsScratchRequest` |
| D09 | 同名标签序号/宽度 | 已完成 | `[已有]` | P1 / D02 | 同名加 `·1/2`；最大宽 230；tooltip | 多个临时请求可区分 | `TestDuplicateTabTitlesAndOverflowList` |
| D10 | 每标签快照/响应 | 已完成 | `[已有]` | P0 / — | 请求/文档/响应/页签各自保存 | 切回不串结果 | `TestResponseStaysWithItsTab`/`TestTabBarAddAndCloseLeft`/`TestE2ECancelSendKeepsTabUsable` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
