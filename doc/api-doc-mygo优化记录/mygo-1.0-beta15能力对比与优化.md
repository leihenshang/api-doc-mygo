# mygo 1.0 beta.15 优化任务清单

> 日期：2026-12-23
> 基线：`github.com/egoist/mygo v0.11.1`
> 现用版本：`github.com/egoist/mygo v1.0.0-beta.15`
> 范围：`api-doc-mygo` 的界面与交互实现

mygo 1.0 的界面只构建一次，状态放在信号里，控件与样式直接跟随信号更新，只有真正变化的区域重画。本清单把升级 beta.15 后已经落地的改动和仍可继续做的优化按任务列出：`[x]` 表示已完成并有测试或门禁覆盖，`[ ]` 表示待办。处理待办时按条目里的文件位置与验收方式检查，改完运行文末的门禁命令。

## 一、升级与基础收口

- [x] 依赖改为远程 `github.com/egoist/mygo v1.0.0-beta.15`，`go.mod` 不保留本地 `replace`，`go.sum` 同步更新。
- [x] 清理迁移遗留的 801 条 `TODO(mygo 1.0)` 注释。
- [x] `mygo vet` 清零：构建时需要主题对象的地方改用 `ui.Untrack(c.Theme)`，一次性读取改用 `Peek`，消除视图体内写信号与绑定内新建信号。
- [x] 并发同步的状态与绑定写入加锁保护（`syncBumpMu`、`syncBindingMu` 等），竞态测试通过。
- [x] 92 张截图基线按 beta.15 重录，`TestGoldenScreens` 与设置分区基线保持通过。
- [x] 新增交互控件都有 `Label` 与至少一条测试；测试使用 `ui.Tester` 虚拟时钟，不依赖固定等待。

## 二、视图构建与局部重建

- [x] 弹窗与面板的打开状态全部改为信号（`ui.Dialog`、`ui.Popover` 跟随信号开关），不再靠每帧读取普通布尔字段。
- [x] 历史弹窗改用 `historyRev` 版本信号：点击历史行、修改过滤词或切换集合范围只重建头部计数、列表与详情，过滤输入框与输入焦点保留。
- [x] 历史过滤输入框直接绑定 `historyFilterSignal`，历史列表用 `ui.For` 按记录唯一键复用行；`TestHistorySelectionAndFilterRedraw` 覆盖选中与过滤。
- [x] 同步侧栏删除每帧状态指纹扫描，完全由 `syncRev` 版本信号驱动；待删除、冲突副本、可撤销覆盖列表改为 `ui.For`，按 UID 或记录 ID 复用行。
- [x] 设置弹窗分区切换由 `settingsSectionSignal` 驱动，只重建内容区。
- [x] `uiBridge` 裁剪为仍需兼容的少量状态：表格列宽映射、环境选中项、外观与语言、忽略证书校验提示、设置页打开时的表单同步；其余状态由 setter 或信号直接维护。
- [x] 工作区、标签栏与侧栏已拆成独立版本信号（`app.go`、`app_state.go`、`app_workspace.go`、`app_tabs.go`）：`sidebarKey` 跟 `sidebarRev+syncRev`、`tabBarKey` 跟 `tabBarRev`、`workspaceKey` 跟 `workspaceRev` 与活动栏信号；`uiBump()` 保留为三区全 bump 兜底，按影响收窄调用点（树展开/折叠、树工具栏、选中的行改为只 bump 侧栏；保存只 bump 侧栏与标签栏；标签重排只 bump 标签栏；复制标签、分屏切换、概览设置展开 bump 工作区；导航/跨区状态保留全 bump）。概览「同步」卡片单独 `DynamicOn(syncRevSignal)`。测试：`TestTreeFoldDoesNotRebuildWorkspace`、`TestSaveDoesNotRebuildWorkspace`、`TestMoveTabKeepsWorkspaceFocus`、`TestDuplicateTabUpdatesStripAndWorkspace`、`TestSyncStateDoesNotRebuildWorkspace`、`TestOverviewSyncCardFollowsSyncRev`（用 URL 输入框焦点与显示断言验证未重建）。
- [x] 排查剩余仍靠整块重建的面板（同步侧栏、MCP、Mock 等）是否还有每帧扫描或大范围重建，按收益改为局部信号。审计结论：同步侧栏由 `syncRev` 驱动且区块列表在 `Dynamic(syncRev)` 内，无每帧扫描；Mock 面板/集合弹窗用 `mockRevision` 的 `DynamicOn`，规则编辑器按需重建；MCP 弹窗在打开时构建、控件绑定持久表单信号、审计表为 `ui.List` 虚拟列表，未设每帧扫描或整面板版本信号（审计条目在重开/重建时读取，属可接受）；集合树为原生 `ui.TreeBase`（行虚拟化、展开集合由 `ui.WatchFunc` 差异写回）；`view_tree_native.go` 只在过滤信号变化时重建行；概览除同步卡片外跟 `uiRev`。全局 `ui.AfterFrame` 只剩 `uiBridge`（少量兼容映射的字段比对）与 `urlParamsTick`（只对活动请求算一次 URL/参数签名），仍是按需开销。

## 三、状态样式与事件

- [x] 清理 25 处迁移遗留的 `if false` 旧式悬停/按下占位分支，改为 `s.Hover`、`s.Pressed`、`s.Focused`、`s.Disabled` 等原生状态样式，覆盖请求区、标签栏、集合树与 JSON 树、同步与冲突、Mock/MCP/环境变量、概览与状态栏。
- [x] 指针、滚轮、拖拽事件改用原生回调：页签条横向滚轮、JSON 编辑器拖高度、表格列宽拖拽、集合树拖拽、图片与文件拖入。
- [x] 树行操作按钮与 JSON 节点展开三角用 `OnHover` 信号驱动悬停显示与可点击状态，箭头旋转与根节点引导线跟随 `TreeRow.Expanded()`。
- [x] `view_request_panes.go` 的 `fieldTable` 行悬停与删除按钮仍使用构建期布尔 `hovered := false`，改为 `OnHover` 信号与原生状态样式，并补操作按钮可点击的测试。
- [x] 按需评估输入法控制：`TextInput(v).InputMethod(on)` 与 `TextArea(v).InputMethod(on)` 目前未使用，若自绘编辑器需要声明不启用输入法再接入。评估结论：普通 `ui.TextInput`/`ui.TextArea` 默认走平台输入法，无需声明；自绘代码编辑器（`ui/editor`）自带 `TextInputClient` 与输入法合成桥接（`editor.State` 的输入法回调），接入 `InputMethod(false)` 反而会禁用其自带合成；当前没有需要关闭输入法的自绘控件，故不接入。

## 四、表单与模型信号化

- [x] 查找条「区分大小写」「正则」与搜索范围改为直接绑定信号：`findCase`、`findRegex` 为 `ui.Signal[bool]`，`findScope` 为保存 `body`、`headers`、`all` 的 `ui.Signal[string]`；范围下拉用 `ui.SelectNamed` 显示当前语言文案，响应区重建键包含这三项，勾选或切换后命中数与高亮即时刷新（`TestFindOptionsDriveMatches`）。
- [x] 响应工具栏「原文」开关绑定 `tab.rawSignal()`，示例区「树形」开关绑定 `tab.respSampleTreeOnSignal()`，用 `ui.Switch` 直接绑定并在变化时调用 setter（`TestResponseRawSwitchBindsSignal`、`TestRespSampleTreeSwitchBindsSignal`）。
- [x] 编辑器行号 `lineNumbers` 改为 `ui.Signal[bool]`，设置页直接绑定，请求体与响应示例编辑器所在分区跟随信号重建，响应代码区按当前值显示行号（`TestLineNumbersSettingBindsEditors`、`TestLineNumbersSettingShowsSignalState`）。
- [x] 设置页新增 `settings_form.go`：每个控件一个持久信号，`openSettings` 从偏好、界面缩放、主题来源与语言播种，`restoreSettings` 回滚后重新播种，`uiBridge` 在对话框打开时同步外部写入；外观、网络、本地三页的复选框、开关、文本输入、下拉、分段与信号步进器全部直接绑定，缩放、主题、Markdown 默认模式在事件处理中应用（`TestSettingsFormControlsWriteThrough`、`TestSettingsFormRollsBackOnClose`、`TestSettingsFormSaveKeepsEdits`、`TestSettingsFormFollowsExternalPrefsWrite`、`TestSettingsFormLanguageSwitch`）。
- [x] 新增信号版步进器 `numberStepperSignal`：输入缓冲按 key 保留，模型值变化时重排文本，加减按钮禁用态跟随信号；PDF 字体状态行在播种与输入变化时计算并由绑定显示。
- [x] 请求参数、请求头、变量、表单、响应头、stream、gRPC metadata 与内联 scope 表的单元格改为持久信号（`table_cells.go`）：按 `KV.UID` 或位置键管理行，快照判断外部变更，按行键写回模型，行版本 `WatchFunc` 对账并更新 `ui.For` 行代次；批量编辑后补 `touchRows` 并给内联 scope 表补独立行版本信号（`table_cells_test.go` 六个用例）。
- [x] 环境变量表单元格改为应用级持久信号（`envCells`，按环境归属，构建时清理已删除环境），按环境与变量 UID 持有；敏感值掩码与字段切换直接跟随该行信号（`TestEnvTableCellsFollowModelAndSecret`）。
- [x] 响应字段表（`doc.Params`）、断言表（`Req.Assertions`）与请求体字段表（`fieldTable`）仍通过 `kvFieldFill`、`kvField` 的兼容封装读写；迁移到与请求参数表格相同的持久单元格信号，覆盖编辑、增删、外部模型变化后不串行且焦点保留。
- [x] gRPC、MCP、Mock、scope 脚本与认证等页面的控件改为持久表单信号或直接绑定信号并补齐测试（`form_cells.go` / `form_cells_test.go`）：gRPC、MCP、Mock、scope、请求页、同步、导出/导入、代码生成、工具、对话框均已迁移；`mdeditor.go` 的编辑模式分段与「显示提示」改用信号绑定，`dialogs_collection.go` 的目标集合/目标分组改为信号 + 局部修订信号驱动重画；旧 `numberStepper`/`compactSegmented` 调用点（请求设置、同步探测间隔、冲突保留天数、随机长度、编辑模式）全部迁到信号版；旧的 `ui_compat.go` 指针 helper 与 `ui_controls.go`/`ui_stepper.go` 旧包装已删除，`ui_compat.go` 只保留 `appInput` 链式包装。
- [x] 环境「环境名」输入仍使用 `singleLineInput`，迁到环境表单信号，与变量表保持一致。
- [x] 环境与请求模型本身仍是普通结构体字段（磁盘、同步与后台共享），由界面信号层写回；`ui.Store`/`ui.Reconcile` 试点选在 Runner 模型：`runnerRecords` 改为零值可用的 `ui.Store[[]runnerRecord]`，`startRunner` 用 `Update` 清零与追加，批量装配/替换经 `setRunnerRecords` 使用 `ui.Reconcile`（键为请求 ID，草稿按名称），运行态 `runnerRunning/Stopped/Total/Done` 合并为一个 `ui.Signal[runnerRun]`；Runner 弹窗的工具栏、汇总、失败明细与表格改为跟随 Store/Signal 实时刷新（`runner_store_test.go` 覆盖单条追加只重绘行与局部 Made 增量、批量替换、运行/停止状态切换）。持久化模型未改 Store，避免连同步与磁盘读写一起改。
- [x] 撤销/重做替换当前请求对象后不会主动 `touchRows`，表格要等下一次重建或行版本变化才跟随；在 `undoActive`、`redoActive` 中补行版本更新并加表格用例。
- [x] 其它页面若新增直接写 `a.prefs` 的入口，需按设置页的方式同步表单信号（或统一通过 setter 管理）。

## 五、列表、表格与树

- [x] 集合树改用原生 `ui.TreeBase`：根是集合，子节点是分组、请求与文档；节点带稳定 key，展开状态由 `ui.Set[string]` 驱动，搜索时的临时展开不写入 `treeOpen`；保留缩进、引导线、箭头、悬停操作、右键菜单、拖拽排序/移动与选中高亮；虚拟化只建可见行（`view_tree_native.go`）。
- [x] 集合树键盘操作：树带 `Label` 与保存在应用上的 `Select` 游标，左右键及 Shift（macOS 为 Option）加左右键展开/折叠分支；展开集合由 `ui.WatchFunc` 监听，只把差异分支键写回 `treeOpen`，搜索过滤期间不写（`TestTreeKeyboardExpandWritesBackToTreeOpen`、`TestTreeKeyboardWithFilterDoesNotWriteTreeOpen`）。
- [x] 历史记录左列与 MCP 调用审计表改用原生 `ui.List` 虚拟列表：按 key 复用行，长列表只渲染可见行（`TestHistorySelectionAndFilterRedraw` 与审计卡片滚动断言）。
- [x] 同步侧栏待删除/冲突副本/可撤销覆盖、环境列表、环境变量表、概览「最近使用」列表改用 `ui.For` keyed 复用；新增环境变量分配稳定 UID，概览最近使用按类型、名称、位置复用行（`env_overview_for_test.go`）。
- [x] 环境变量删除按钮改为点击时直接调用 `envDeleteVar` 并 `envTouch`，修复单次构建视图下旧后置删除分支不可达导致删不掉的问题。
- [x] 原生 `ui.Table` / `ui.GridView` 替换评估与落地：Runner 弹窗表格已由手写行循环改为原生 `ui.Table`（选择/方法/请求/结果/耗时五列，固定选择/方法/结果/耗时列与自适应请求列，`RowHeight(34)`，行键为序号与请求 ID，表头首列用 `HeaderCell` 放全选框，失败明细移到表格下方整行显示），运行中进度与结果随 Store 实时刷新；重录 `runner-{compact,wide}-{light,dark}.png` 四张基线。请求参数/字段表仍保留带可拖拽分栏列宽的 `ui.For` + `Split` 手写布局（列宽拖拽与几何基线收益更高），Cookie 表等其他小表也未换 `ui.Table`。
- [x] 继续排查仍用手写循环建行的静态小列表（设置导航、部分工具面板等）：固定不变的列表可保留，能复用行或有增删的列表再迁 `ui.For` / `ui.List`。审计结论：有增删或可复用的动态列表已迁完（KV/字段/响应字段/断言表、环境列表与变量表、概览最近使用、同步侧栏三块、历史左列与 MCP 审计 `ui.List`、调用树等）；剩余手写 `for` 均为固定长度或小集合（设置导航、标签按钮行、菜单项、弹窗底部按钮、同步侧栏按集合的小区块等），保留手写循环。
- [x] 为集合树补大树用例：数百行时确认只创建可见行，展开/折叠不重建整棵树。新增 `TestTreeVirtualizesLargeCollection`：400 个根请求 + 400 个分组内请求，在 1120×760 窗口里展开集合、展开分组、折叠再展开、以及过滤重建时，可访问树中的请求行数都 ≤ 60（视口内的行），`tt.Stats().Made` 增量落在 `40×可见行+200` 以内，远低于整棵一次建完的开销。

## 六、分栏、滚动与布局

- [x] 集合侧栏宽度、请求/响应横向与纵向比例、各标签页比例、文档分屏比例全部改为纯 `*ui.Signal[float32]`，`ui.Split` 直接跟随信号；删除 `splitSignal` 的 Effect 回写；文档分屏比例变化由 `ui.Watch` 记录并保存。
- [x] Markdown 预览与分屏共用 `previewScroll`（绑定 `TrackScroll`），切换模式保留滚动位置；分屏回顶判断先读 `ScrollState.Target()`，静止时再回退当前偏移。
- [x] Markdown 分屏锚点改为信号与 `ui.Watch`：源码顶部行与同步滚动开关被监听，预览滚动位置用 `ui.Untrack` 读取，初始对齐由 Watch 首次 apply 完成。
- [x] 相对滚动视口的百分比布局（`ScrollView` 百分比宽高）尚未使用；评估用于宽表格或长图预览，实现内容较窄时铺满、较宽时横向滚动。评估结论：现有宽表格/代码区已有自己的列宽信号与横向滚动容器（`Row/Column` 上 `Fill` 与表格 `MinWidth` 已铺满可用宽度），Markdown 预览受 `mdeditor` 的图片加载/尺寸逻辑约束；`s.MinWidth(s.Percent(100))` 的收益集中在「内容比视口窄时铺满」，当前没有需要它的页面，故不引入（保留后续用于长图预览）。
- [x] 检查其余需要记住或跳转滚动位置的页面是否应使用 `ScrollState.ScrollIntoView` 与 `Target()`（如查找命中跳转、历史详情）。检查结论：查找命中跳转（`app_state.go` 的 `scrollToCurrentFindHit` 与 `find_view.go` 的 `findVirtualView`）统一走 `tab.findList.ScrollTo(line, Center)`，并以 `findScrollKey(query,index)` 去重避免同一命中重复滚动，列表未落地时的偏移由 `ScrollState`「下一帧生效」处理；标签栏揭示走 `ScrollIntoView`（`app_tabs.go`）；Markdown 分屏的预览滚动已用 `ScrollState.Target()` 判断未落地目标（`mdeditor.go`）；历史列表是 `ui.List` 虚拟列表，选中行不需要滚动，右侧详情随 `historyRev` 整块重绘并回到顶部（有意行为，未做滚动记忆），无需要改的地方。
- [x] Markdown 链接回调 `markdown.Options.OnLink` 尚未使用；若需要应用内拦截链接或自定义打开方式再接入。评估结论：不接入（保持 nil）。默认行为已满足文档预览：`http/https/mailto` 由视图在系统浏览器打开，`#标题` 在预览内滚动、脚注在视图内跳转，其他协议/相对路径直接忽略（比跳去系统更安全）；应用内没有内链路由（打开文档另有集合树与标签页），所以无需自定义拦截。

## 七、异步、定时与并发

- [x] 同步绑定表单项目列表改用 `ui.NewAsync`：服务器与令牌草案作为键，后台拉取，`ui.Loading` 显示加载、`ui.Errored` 显示错误并回退手动项目 ID 与重试；下拉按项目 ID 绑定信号；删除手写缓存与刷新版本，`fetchSyncProjects` 改为不访问应用状态的纯函数；刷新按钮用 `ui.RefreshCoalesced` 合并连续点击（`TestSyncBindFormRetryAfterFailure`、`TestSyncProjectsRefetchOnDraftChange`、`TestSyncProjectsRefreshCoalesces`）。
- [x] 同步更新轮询改为窗口定时器（`sync_poll.go`）：按各集合最近到期时间与 15 秒心跳挂 `c.After` 唤醒，`syncAutoPoll` 由 `main.go` 开启；可注入时钟 `syncNow`，`setSyncPollMinutes` 重算并立即重挂唤醒；同一时刻只跑一批探测，在途期间到期的集合合并为一个待跑批次，主线程快照任务、goroutine 发请求、窗口上下文 `Post` 回主线程应用（`TestSyncPollTimerRepeats`、`TestSyncPollCoalescesInFlight`、`TestSyncPollIntervalChangeRearms`）。
- [x] 自动保存改为窗口定时器（`undo.go`）：每秒心跳读取活动标签页与 `AutoSaveSec`、`NoAutoSave`，决定自动保存或写草稿；`autoSavePoll` 由 `main.go` 开启，测试默认关闭；可注入时钟 `autoSaveNowFn` 与 `autoSaveTickAt`，保留 `autoSaveTick` 原签名（`TestAutoSaveTimerRepeats`、`TestAutoSaveDraftTimer`、`TestAutoSaveLoopOffByDefault`）。
- [x] 其它请求密集或后台刷新页面评估接入 `ui.Async` / `RefreshCoalesced`（如 MCP 审计、同步活动、远端列表），按需补加载、错误与合并刷新用例。评估结论：审过全部网络入口后，没有第二个适合 `ui.Async` 的候选：同步项目列表已用 Async + RefreshCoalesced；请求发送/流式响应（`send`、`view_stream.go`）是用户点击触发、带各自响应生命周期与取消的状态机，不是「读一个远端值」；分享拉取（`share.go`）是打开链接时一次性的对话框加载；更新检查（`update.go`）是启动/关于页一次性请求；同步运行（`runSync`）是带目录锁、进度与日志的长任务，走 `jobs.Queue`；MCP 审计是本地数据。它们都不需要重复刷新或加载占位，故不再引入。
- [x] 新增周期任务时评估抽取统一调度辅助（时钟、开关、重复注册保护、关闭窗口停止），避免同步轮询与自动保存各维护一套。新增 `internal/app/periodic.go` 的 `periodicLoop`：保存窗口 `*ui.Context` 与已挂的 `c.After` 取消函数，`start`/`rearm` 先取消旧唤醒再挂新的（重复启动不叠加），每次唤醒执行回调后自动重挂，开关与下次等待时间由应用注入（`enabled`/`wait`/`wake`），窗口关闭时定时器随 context 一起失效。同步轮询（`startSyncPoll`/`rearmSyncPoll`/`syncPollWake`）与自动保存（`startAutoSave`/`rearmAutoSave`/`autoSaveWake`）都改为委托它，保留原函数名；`sync_poll_test.go`、`auto_save_poll_test.go` 原样通过，并新增 `TestPeriodicRearmDoesNotStackTimers`。
- [x] 补异步与定时路径的关闭窗口行为测试：窗口关闭后定时器不再执行、在途异步结果不再应用。新增 `TestPeriodicLoopsStopOnWindowClose`：同步探测被 httptest 卡住时关闭 Tester，断言窗口定时器已清零（`tt.Timers()==0`）、放行后（`a.jobs.Wait()` 收尾）探测结果不写回应用状态、同步版本不移动、脏标签页不被自动保存、无 panic（`-race` 通过）。

## 八、主题、文本与测试基础设施

- [x] 主题与调色板统一使用 `s.Palette`，必须取主题对象的地方用 `ui.Untrack(c.Theme)` 明确只读一次。
- [x] Markdown 预览、代码编辑器、JSON 树直接使用 beta.15 重写的文本栈与编辑器能力（撤销步骤、字距/行高缓存、gutter 提示、长文本查找），无需业务代码改造。
- [x] 测试与截图基础设施：新增 `TestMain`（`testmain_test.go`）在 `m.Run()` 前调用 `registerUIFont()`，避免第一个设置 `XDG_CONFIG_HOME` 临时目录的测试让 mygo 文本栈在空字体配置下初始化导致截图子集顺序差异（`-run 'TestAutoSaveTimerRepeats|TestGoldenScreens'` 等通过）；设置弹窗覆盖 `ui.Dialog` 默认 `MaxWidth(560)` 并按窗口夹紧高度，`SETTINGS_GEOMETRY_ENFORCE`、`SETTINGS_SPEC_ENFORCE`、`SETTINGS_VISUAL_ENFORCE`、`SETTINGS_ACCEPT` 全绿并重录设置相关 20 张基线；`ui_compat` 旧控件全部清零。
- [x] 可选：若后续模型信号化进入核心数据结构，评估 `ui.Store` 与 `ui.Reconcile` 统一管理列表与对象的批量更新。评估结论：Runner 试点已落地（见第四节）；核心持久化模型仍由磁盘/同步层共享，暂不迁移。
- [x] 可选：按需补齐输入法控制（见第三节）与文本框输入法声明。评估结论：同第三节，普通输入框用平台默认输入法、自绘编辑器自带 `TextInputClient` 与输入法合成，无需要声明的控件，不补齐。

## 九、验收

- 代码改动提交前运行 `FORCE=1 bash scripts/check.sh`：静态检查、构建、`go vet`、全量测试（当前 847 个 `internal/app` 测试 + 其余包）、race、`mygo vet` 全部通过。
- 跨平台：`bash scripts/crossbuild.sh` 对 linux/amd64、darwin/arm64、darwin/amd64、windows/amd64 完成构建与 vet。
- 真实窗口冒烟（Linux X11，临时配置目录）：启动主窗口、概览与标签正常；打开设置弹窗显示约 960 宽横向布局，外观/网络分区控件与底栏「保存/完成」完整可见。强制销毁窗口（非正常关闭流程）在裸 X 会话下会触发 GTK/EGL 断言，属测试关闭方式问题，正常窗口关闭未验证。
- 界面静止外观变化需说明并重录对应截图基线；无外观变化的改动保持现有基线通过（设置页、请求表格、环境弹窗、树、列表与同步面板）。
