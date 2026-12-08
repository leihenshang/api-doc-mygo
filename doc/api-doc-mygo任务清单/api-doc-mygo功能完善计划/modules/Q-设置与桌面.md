# Q 设置、交互与桌面

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 11 项：已完成 11 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| Q01 | 设置四分区 | 已完成 | `[已有]` 四分区设置；MCP 独立面板、同步属于集合 | P1 / B15 | 外观/网络/本地/关于；Settings 36 字段覆盖；左导航；MCP 从设置窗移出（状态栏面板），同步不再有全局页（底栏总览 + 集合概览「同步设置」） | 36 字段可改可存；分区可切 | `TestSettingsSectionsSwitch`；`TestSettingsSectionsWithoutSyncPage` |
| Q02 | 主题 | 已完成 | `[已有]` 系统/浅/深 | P0 / B16 | 保留；启动/运行切换 | 明暗全页检查 | `TestToggleThemeState`/`TestSettingsThemeAndTitlebarMode`/`TestURLHighlightFollowsTheme` |
| Q03 | 缩放 80/90/100/110/125 | 已完成 | `[已有]` 80–200 | P1 / A03 | [MyGo] 保留 80–200；持久化；重排 | 五档无溢出 | `TestSettingsZoomOption`；`go test ./...` |
| Q04 | 分栏设置 | 已完成 | `[已有]` 左右/上下分栏与文档分屏 | P1 / B11/H10 | 左右分栏即时应用；文档分屏比例；settings + session 持久化 | 重启保持 | `TestSplitSettingsApplyImmediately`；`TestDocSplitSourceAndHTMLExport` |
| Q05 | 状态栏入口 | 已完成 | `[已有]` 状态栏入口 | P1 / B12 | 历史/环境/Cookie/回收站/MCP/同步/行号/设置逐项可开 | 每个入口可打开 | `TestStatusBarEntriesOpenTheirPanels`；`TestStatusBarLineNumbersToggle` |
| Q06 | 命令面板 | 已完成 | `[已有]` 命令面板 | P1 / B05 | 请求/文档/命令分组；输入过滤；↑↓ 选择；Enter 执行；快捷键提示 | 键盘全流程 | `TestCommandPaletteArrowAndEnter` |
| Q07 | 快捷键全集 | 已完成 | `[已有]` 快捷键全集 | P1 / Q06 | S/Enter/K/N/W/,/Z/Shift+Z/F 均有实际动作 | 每条都有实际动作 | `TestGlobalShortcutsForNewCloseSettingsFind`；`TestKeyboardPaletteAndSendShortcuts` |
| Q08 | 托盘/关闭到托盘/启动最大化 | 已完成 | `[已有]` 托盘/关闭到托盘/启动最大化 | P1 / A03 | 关闭到托盘、托盘菜单恢复、启动最大化策略；无托盘时允许退出 | 关闭不退出可恢复 | `TestWindowStartAndClosePolicy`；`handleWindowClose` |
| Q09 | 无障碍/提示 | 已完成 | `[已有]` 无障碍标签 | P1 / B19 | 按钮 Label、Tooltip、树行标签、设置分区与对话框标题 | Tester 可按标签操作 | `TestTreeRowsHaveAccessibleLabels`；`go test ./...` |
| Q10 | 键盘导航/焦点 | 已完成 | `[已有]` 键盘导航 | P2 / Q09 | 命令面板 ↑↓/Enter、弹窗 Esc、全局快捷键；树行可聚焦 | 不鼠标可完成主流程 | `TestCommandPaletteArrowAndEnter`；`TestKeyboardPaletteAndSendShortcuts` |
| Q11 | 关于/更新/许可 | 已完成 | `[已有]` 关于/更新/许可 | P2 / P07 | 版本、仓库、许可入口；更新源未配置时明确提示；复制仓库/许可路径 | 信息准确；无网不崩 | `TestAboutDialogShowsUpdateAndLicense`；`TestAboutCheckUpdatesWithoutFeed` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
