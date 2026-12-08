# B 壳层与页面布局

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 19 项：已完成 19 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| B01 | 标题栏 44/拖动/窗口按钮 | 已完成 | `[已有]` `app.go`、`main.go` | P0 / — | [MyGo] 无边框策略；44 高；空白拖动 | 拖动、双击最大化、关闭正常；不遮挡系统按钮 | `TestTitleBarFusionOption` |
| B02 | 工具条品牌/集合/环境/搜索/分栏/主题 | 已完成 | `[已有]` `toolbar` | P0 / B03 | 分栏切换、集合菜单、搜索、设置/更多 | 所有入口可点；窄窗不溢出 | `TestTopbarCollectionChipAndPalette`；`TestRequestResponseVerticalSplit` |
| B03 | 集合切换/最近/新建/关闭 | 已完成 | `[已有]` `collectionChip`、`root_state.go` | P0 / C01 | 已开根、最近、新建、打开、关闭确认；filter/selected 每根快照 | 切根保留每根状态；关闭确认 | `TestPerRootFilterAndSelection`；`TestCloseCollectionNeedsConfirmation` |
| B04 | 环境下拉 | 已完成 | `[已有]` `envChip` | P0 / G04 | 每根环境；无环境显示“无环境” | 切环境立即影响变量替换 | `envChip` + `TestViewOpenRequestAndSend` |
| B05 | 全局搜索/命令面板入口 | 已完成 | `[已有]` `searchChip` | P1 / Q06 | 点击开 palette；`Cmd+K`；输入过滤 | 键盘/鼠标均可打开；空结果有提示 | `TestTopbarCollectionChipAndPalette` |
| B06 | 侧栏 260 + 分隔条 | 已完成 | `[已有]` `appSidebarWidth` + `SplitPercent` | P0 / B09 | [MyGo] 固定 260/最小 240；详情内分栏 | 拖到最小不压没内容；比例可记忆 | `ui_metrics.go`；`TestRequestResponseSplitDrag` |
| B07 | 页签条 37/38 + 概览固定 | 已完成 | `[已有]` `tabBar` + `overviewTab` | P0 / D01 | 详情列内；概览固定；条目标签 | 概览始终最左；标签不随树变窄 | `TestOverviewIsFixedTabAndActionsWork` |
| B08 | 概览页 | 已完成 | `[已有]` `view_overview.go` | P0 / B07 | 四卡 + 快捷动作 + 字段映射/同步状态区 | 数字与磁盘一致；动作可用 | `TestOverviewIsFixedTabAndActionsWork` |
| B09 | 详情页路由 | 已完成 | `[已有]` `workspace` | P0 / B07 | Overview / Request / Doc 分支；gRPC/Stream 后续 | 各分支切换不丢状态 | `TestOverviewIsFixedTabAndActionsWork`；`TestViewOpenRequestAndSend` |
| B10 | 请求页结构 | 已完成 | `[已有]` `requestPane` | P0 / E01/E02 | 标题/概述 + URL 栏 + 9 分段 + 响应 | 信息层级符合目标 | `TestViewOpenRequestAndSend`；`requestSections` |
| B11 | 响应区分栏 | 已完成 | `[已有]` 左右/上下 | P0 / F12 | [MyGo] 方向切换；`SplitVerticalPercent`；每 tab 记忆 | 两种方向都可用；最小 120 | `TestRequestResponseSplitDrag`；`TestRequestResponseVerticalSplit` |
| B12 | 状态栏 | 已完成 | `[已有]` `statusBar` + 占位面板 | P1 / J/Q | 历史/Cookie/回收站/MCP/同步/设置入口；未接入项明确说明依赖 | 每个入口可打开；状态实时 | `TestStatusBarEntriesAndPlaceholders`；占位说明 J/P 系列 |
| B13 | 无集合欢迎页 | 已完成 | `[已有]` `view_welcome.go` | P1 / B03 | 打开目录/使用示例/新建请求 | 无集合不闪退；可新建 | `TestWelcomeWithoutCollections` |
| B14 | Modal 外壳 | 已完成 | `[已有]` `appModal` | P0 / — | 统一宽度/最大高度；保留 `ui.Modal` 焦点与 Esc | 800×520 下 footer 不被遮；Esc 关闭 | `TestModalFooterAndEscapeAtSmallWindow` |
| B15 | 设置弹窗结构 | 已完成 | `[已有]` 左导航四分区（MCP 独立面板、同步属于集合） | P1 / Q01 | 左侧分区 + 右侧滚动表单；保存写 settings | 分区可切；修改持久化 | `TestSettingsSectionsSwitch`；`TestSettingsSectionsWithoutSyncPage` |
| B16 | 缩放/主题 | 已完成 | `[已有]` zoom/theme | P1 / A03 | 保留 90–200；补 80/125；明暗令牌全套 | 80/100/125 下无溢出；明暗截图 | `TestToggleThemeState`/`TestSettingsZoomOption`/`TestSettingsThemeAndTitlebarMode`；`testdata/golden/*` 32 张明暗截图 |
| B17 | 设计令牌/尺寸常量 | 已完成 | `[已有]` `ui_metrics.go` | P0 / — | 260/44/38/30/28/圆角常量 | 改一处全站生效；不再散写魔法数 | `ui_metrics.go` |
| B18 | 空/加载/错误态 | 已完成 | `[已有]` `ui_states.go` | P1 / B17 | 统一空/加载/错误助手 | 无内容不空白；错误可复制 | `TestEmptyWorkspaceState` |
| B19 | 焦点/键盘/无障碍 | 已完成 | `[已有]` Label、快捷键、Esc | P1 / Q09 | [MyGo] 按钮 Label；命令面板/发送快捷键；Esc 关闭 Modal | Tester 标签可点；键盘可完成主流程 | `TestKeyboardPaletteAndSendShortcuts`；`TestModalFooterAndEscapeAtSmallWindow` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
