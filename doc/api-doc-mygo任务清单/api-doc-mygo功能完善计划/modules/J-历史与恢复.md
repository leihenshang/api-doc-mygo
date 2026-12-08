# J 历史、Cookie、回收站、草稿

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 11 项：已完成 11 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| J01 | 请求历史 | 已完成 | `[已有]` JSONL 300 | P1 / A03/A05 | 历史 JSONL 持久化 300 条；过滤/详情/回到请求/清空 | 重启仍在；上限正确 | `TestHistoryJSONLLimitAndReload`；`history.go` |
| J02 | Cookie Jar | 已完成 | `[已有]` 持久化共享 Cookie Jar | P1 / A05/A03 | 进程共享；`cookies.json` 0600；NoCookiePersist 可关 | 登录后请求带会话；可关 | `TestCookieJarPersistsAndMatches`；`cookies.go` |
| J03 | Cookie 面板 | 已完成 | `[已有]` Cookie 面板 | P1 / J02 | 域/名/值/路径；删除/清空确认 | 删除后请求不带 | `TestCookieJarPersistsAndMatches`；`view_cookies.go` |
| J04 | 回收站 | 已完成 | `[已有]` 回收站恢复 | P1 / A04 | `.trash` + `.origin`；列表/恢复/彻底/清空 | 恢复路径正确；二次确认 | `TestTrashRestoreOriginAndDelete`；`view_trash.go` |
| J05 | 自动保存 | 已完成 | `[已有]` 自动保存 | P1 / A03/A04 | 停笔按 AutoSaveSec；请求与文档同 saveTab | 自动保存与 Ctrl+S 同路径 | `TestUndoRedoAndAutoSave`；`TestDocAutoSaveAndConflict` |
| J06 | 草稿 | 已完成 | `[已有]` request 草稿 | P1 / A03 | 关闭自动保存时写 drafts/，0600 原子；打开请求恢复 | 重开可捡回；保存后删 | `TestDraftSaveRestoreAndCleanup`；`drafts.go` |
| J07 | 冲突保护 | 已完成 | `[已有]` 哈希冲突保护 | P1 / J05 | 打开哈希 vs 保存前哈希；拒绝覆盖 | 外部改后不静默覆盖 | `TestUndoRedoAndAutoSave`；`TestDocAutoSaveAndConflict` |
| J08 | 撤销/重做 | 已完成 | `[已有]` 请求撤销/重做 | P1 / E19 | 400ms 合并；栈 50；跨标签独立 | 连续输入合并；跨页签不串 | `TestUndoRedoAndAutoSave` |
| J09 | 脏标签关闭确认 | 已完成 | `[已有]` 脏标签关闭确认 | P1 / D04 | 单标签确认；批量提示 | 取消不丢；确认才关 | `TestCloseTab...`；`go test ./...` |
| J10 | 状态栏入口 | 已完成 | `[已有]` 历史/环境/Cookie/回收站/MCP/同步/设置 | P1 / B12 | 各入口打开对应面板；同步提供状态检查与设置入口 | 每个入口可用 | `TestStatusBarEntriesOpenTheirPanels`；`statusbar_entries_test.go` |
| J11 | 草稿清理 | 已完成 | `[已有]` 草稿清理 | P1 / J06 | saveTab 成功后删除对应草稿 | 无残留草稿 | `TestDraftSaveRestoreAndCleanup`；`deleteDraft` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
