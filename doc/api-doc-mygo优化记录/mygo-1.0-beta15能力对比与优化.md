# mygo 0.11.1 与 1.0 beta.15 能力对比及本项目调整

> 日期：2026-12-23
> 基线：`github.com/egoist/mygo v0.11.1`
> 现用版本：`github.com/egoist/mygo v1.0.0-beta.15`
> 范围：`api-doc-mygo` 的界面与交互实现

## 一、结论

0.11.1 的界面是「每帧重建整棵控件树」的写法：状态放在普通字段里，界面每帧重跑一遍，
要判断悬停、按下、焦点，只能在每次重建时读一次当时的值。beta.15 换成保留式界面：视图只构建一次，
状态放在信号里，控件和样式直接跟随信号更新，只重建真正变化的部分。

这带来的不只是写法变化，也让很多 0.11.1 做不到或只能靠轮询凑合的交互，变成原生能力。
本项目已完成 beta.15 升级，本轮又把迁移后遗留的旧式悬停轮询清理掉，并记录下仍可继续使用的 1.0 能力。

## 二、0.11.1 做不到、beta.15 能做或优化的能力

| 能力 | 0.11.1 时的限制 | beta.15 的做法 | 本项目当前情况 |
| --- | --- | --- | --- |
| 视图只构建一次 | 每帧重建整棵控件树，状态一多就全量重画 | `func()` 视图只跑一次，`ui.Signal`、`Memo`、`Store` 驱动更新 | 已接入；部分导航与树仍用 `uiRev` 整块重建（见第四节） |
| 只重建变化区域 | 条件、循环每帧重新执行，无法只更新局部 | `ui.Show`、`ui.For`、`ui.Dynamic`、`ui.DynamicOn` | 弹窗、响应区、同步面板等已使用；树与部分列表仍是整块重建 |
| 状态样式（悬停/按下/焦点/禁用） | 必须每帧判断 `Hovered()`、`Pressed()` 再临时改样式 | `s.Hover(…)`、`s.Pressed(…)`、`s.Focused(…)`、`s.Disabled(…)`、`s.Checked(…)` 直接写在样式里 | 本轮清理了迁移遗留的 25 处 `if false` 旧判断，改成原生状态样式 |
| 输入控件直接跟随信号 | 控件绑定普通变量指针，再轮询 `Changed()` | `ui.TextInput(sig)`、`ui.Checkbox(sig)`、`ui.Select(sig)`、`ui.Segmented(sig)` 直接接收信号 | 查找选项、响应原文、示例树形、编辑器行号、整个设置页、请求参数/请求头/变量/表单表格与环境变量单元格已直接绑定信号；响应字段表、断言表与 gRPC/MCP/Mock 等页面仍通过 `ui_compat.go` 的指针转信号封装 |
| 列表、表格、树的原生数据驱动与复用 | 手写循环逐行创建控件，行无法按 key 复用，也难虚拟化 | `ui.List`、`ui.Table`、`ui.Tree`、`ui.GridView` 按数据与 key 生成行；树用 `Expanded(*ui.Set[K])` 保存展开状态，支持虚拟化、选择、悬停行样式 | 集合树用原生 `ui.TreeBase`，历史左列与 MCP 审计表用 `ui.List`，同步侧栏列表、环境变量表、环境列表与概览最近使用用 `ui.For` |
| 滚动控制 | `ScrollState` 是普通结构体字段，偏移在每帧源码里手动同步 | `ui.ScrollState` 提供 `X()/Y()/MaxX()/MaxY()`、`ScrollTo`、`TrackScroll`、`ScrollIntoView`；beta.15 修复 `ScrollTo` 落点并新增 `Target()`，滚轮滑到尽头会缓停 | 页签条、查找列表、MD 预览已使用；MD 预览模式与分屏共享滚动位置，分屏回顶用 `Target()` 判断未落地滚动 |
| 指针/滚轮/触摸/拖拽事件 | 用 `HandleInput` 读 `InputEvent` 轮询判断种类与按键 | `OnPointer`、`OnScroll`、`OnPinch`、`OnTouch`、`OnDrop`、`OnDragOver` 分开处理 | 已用于页签条横向滚轮、JSON 编辑器拖高度、列宽拖拽、树拖拽、图片/文件拖入 |
| 分栏与分隔条 | `ui.Split` 用普通指针宽度，拖动后要自己同步字段 | `ui.Split` 接收 `*ui.Signal[float32]`，支持 `Limits`、`Reset`；拖分隔条自动更新信号 | 侧栏宽度、请求/响应横竖比例、标签页比例与文档分屏比例均为纯信号 |
| 布局百分比 | 百分比只按父容器算 | beta.15 支持相对 `ScrollView` 视口解析百分比宽度/高度，适合「内容较窄时铺满、较宽时横向滚动」 | 本项目未专门使用；适合以后重做宽表格或长图预览 |
| 主题与调色板 | 每帧读 `c.Theme()` 取颜色 | 样式直接用 `s.Palette`，需要随主题变化时给属性函数或信号；窗口值也可以按绑定读取 | 已大量使用 `s.Palette`；少数构建时需要主题对象的地方用 `ui.Untrack(c.Theme)` 明确「只读一次」 |
| Markdown 链接回调 | 无法控制链接是否交给系统打开 | beta.15 的 `markdown.Options.OnLink` 改为 `func(url string) bool`，返回 `false` 可交回视图处理 | 本项目未使用 `OnLink`，无需改造 |
| 后台异步与合并刷新 | 多个请求同时完成时容易重复触发整页重建 | `ui.Async`、`ui.AsyncSource`、`RefreshCoalesced` 可合并突发刷新，并有进度/错误状态 | 同步绑定表单的项目列表用 `ui.NewAsync` + `ui.Loading` / `ui.Errored`，刷新按钮用 `ui.RefreshCoalesced`；同步更新轮询由窗口定时器驱动，在途探测合并为一批 |
| 原生测试与截图 | 界面每帧重建，测试依赖帧循环与旧版树 API | `ui.Tester` 支持 `AccessNamed`/`AccessAll`、固定时钟 `Now/Advance`、`Image()` 截图；`mygo vet` 可查信号误用 | 已有 92 张截图基线，`mygo vet` 清零 |
| 输入框输入法控制 | 只能在旧控件上统一关或开 | beta.15 拆成 `TextInput(v).InputMethod(on)` 与 `TextArea(v).InputMethod(on)`，自绘编辑器也可声明不启用输入法 | 本项目未单独使用输入法控制，无迁移成本 |
| 编辑器与文本细节 | 文本测量、换行、编辑器滚动等由调用方逐帧处理 | beta.15 重写文本栈，增加撤销步骤、字距/行高缓存、编辑器 gutter 图标提示、长文本查找批量处理等 | 项目已有的 Markdown 预览、代码编辑器、JSON 树直接受益，无需业务代码改造 |

## 三、本轮实际调整

### 1. 清理迁移遗留的旧式悬停/按下轮询（25 处）

迁移工具把 0.11.1 的 `if row.Hovered() { … }`、`if btn.Pressed() { … }` 这类每帧判断改写成了恒不成立的 `if false` 占位分支，
导致这些控件迁移后失去悬停反馈。本轮全部改为 1.0 原生样式：

- 请求区：保存按钮、更多按钮、链接按钮、响应区图标按钮、请求体/示例删除按钮；
- 标签栏：上一个/下一个标签、标签列表、新建请求按钮及其加号图标；
- 集合树与 JSON 树：树行操作按钮、JSON 节点展开三角；
- 同步与冲突：同步总览行、冲突记录行、冲突副本行、同步侧栏拉取/推送快捷按钮；
- Mock / MCP / 环境变量：集合开关行、MCP 信任组与可见集合行、审计记录行、环境行操作图标、全局变量删除图标；
- 概览与状态栏：集合路径复制按钮、常用操作按钮、概览设置展开行、状态栏动作按钮。

统一写法是把状态样式直接附在元素样式里，例如：

`ui.Icon(...).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)))`

不再需要 `if false` 占位，也不会再随着每帧重建丢失悬停效果。

### 2. Markdown 分屏锚点改为信号与 `ui.Watch`

原来的分屏同步在视图构造时直接调用 `syncSplit()`，既在视图体里读写信号，又不能跟随后续源码滚动；
现在：

- 锚点值改为 `*ui.Signal[string]`，预览通过 `Options.Anchor` 读取信号；
- 源码顶部行与「同步滚动」开关由 `ui.Watch` 监听，变化后在 Watch 的 apply 里更新锚点；
- 预览滚动位置的读取用 `ui.Untrack` 明确不做订阅；
- 初始对齐也由 Watch 的首次 apply 完成，不再在视图体里直接执行。

修复后开发模式下的三条信号误用诊断（`reads/writes a signal ...`）消失，分屏相关测试全部通过。

### 3. beta.15 已落地的基础收口

- `go.mod` 使用远程 `github.com/egoist/mygo v1.0.0-beta.15`，本地无 `replace`；
- 清理 801 条失效的迁移 `TODO(mygo 1.0)` 注释；
- `mygo vet` 61 条告警清零（`c.Theme()` 改为 `ui.Untrack`，一次性读取改用 `Peek`）；
- 并发同步竞态与绑定写入加锁保护；
- 重录 92 张 beta.15 截图基线。

## 四、第二轮优化（继续落地）

在第一轮清理旧式状态样式和 MD 分屏之后，又按清单落地了以下四项：

### 1. 分栏宽度改为纯信号

- 应用级集合侧栏宽度、请求/响应横向比例、纵向比例，以及标签页各自的请求/响应比例，全部改为 `*ui.Signal[float32]` 作为唯一来源。
- 去掉 `ui_compat.go` 的 `splitSignal`（原先用 `ui.Effect` 把信号写回普通字段），`ui.Split` 直接跟随信号；拖动分隔条只更新信号，读取宽度通过应用/标签页的方法取当前值。
- 文档编辑器的分屏比例也改为信号，拖动后的比例变化通过 `ui.Watch` 回调记录到当前文档并触发保存。

### 2. 历史弹窗改为信号驱动 + `ui.For`

- 新增 `historyRev` 信号：点击历史行、修改过滤文本或切换集合范围后，只重建头部计数、列表和详情，不重建过滤输入框，输入焦点不会丢失。
- 历史列表由手写循环改为 `ui.For`，以记录的唯一键复用行元素；选中态作为 item 的一部分参与更新，只有受影响的行被替换。
- 历史过滤输入框改为直接绑定 `historyFilterSignal`，不再通过普通字段 + 局部信号的兼容封装。
- 新增交互回归测试 `TestHistorySelectionAndFilterRedraw`，覆盖点击行更新详情、输入过滤词缩减列表两条路径。

### 3. `uiBridge` 裁剪

删除以下已经由 setter / 信号直接维护的每帧镜像检查：

- 标签页的分段、响应分段、原文/树形开关（直写点全部改走 `setRaw` / `setBodyTreeOn` 等 setter）；
- 设置分区、树筛选、环境敏感值显示；
- 查找打开/文本/当前命中（查找框改为直接绑定 `findTextSignal`，命中计数同时读取 `findIndexSignal`）；
- 同步绑定表单的服务器和令牌草稿（打开、输入、清空全部走 `setSyncServerDraft` / `setSyncTokenDraft`）。

`uiBridge` 现在只保留仍需兼容的少量状态：标签页表格列宽映射、环境选中项、外观/语言、全局忽略证书开关，以及同步侧栏的指纹检查。

### 4. 查找框与历史过滤直接跟随信号

查找框的文本输入改为 `ui.TextInput(a.findTextSignal())`，用户输入直接写回信号；查找计数绑定同时读取文本和当前命中信号，步进时显示的数字可即时更新。历史过滤框同样直接绑定信号。

### 5. 同步侧栏去掉指纹扫描 + 列表 keyed 化

- 删除 `syncStateFingerprint` 每帧汇总和 `syncFingerprint` 缓存字段；同步侧栏改为完全由 `syncRev` 版本信号驱动，各状态变化点（运行状态、报告保存、绑定保存、轮询结果、折叠切换、清理动作等）已经通过 `syncUIBump` 直接更新版本。
- 待删除列表、冲突副本/未落盘冲突列表、可撤销覆盖列表改为 `ui.For`，按 UID/记录 ID 复用行元素，增删一条只影响对应行。

## 五、三轮优化（原生树、原生列表、滚动目标）

### 1. 集合树改用原生 `ui.TreeBase`

- 删除 `ui_compat.go` 里的 `compatTree` 手写树包装与 `view_tree.go` 的递归手工建行代码，集合树改为 `ui.TreeBase` 数据驱动：根节点是集合，子节点是分组、请求和文档。
- 节点带稳定 key（集合/分组用原来的 `treeOpen` key，请求/文档补充所属集合前缀），展开状态由 `ui.Set[string]` 驱动；搜索时的临时自动展开只写入当轮集合，不污染用户的 `treeOpen`。
- 保留原有的自定义行内容：缩进、引导线、箭头、悬停操作按钮、右键菜单、拖拽排序/移动和选中高亮都不变；虚拟化只渲染视口内的行，大树不再一次建完所有行。
- 引导线与箭头保持原样式；箭头旋转与根节点引导线改为绑定 `TreeRow.Expanded()` 的动态样式/`ui.Show`。

### 2. 历史列表与 MCP 审计表改用原生 `ui.List`

- 历史记录左列由 `ScrollView + ui.For` 改为 `ui.List`，按记录 key 复用并虚拟化行；行内保留日分组头、选中高亮、点击更新详情。新增的 `TestHistorySelectionAndFilterRedraw` 同时覆盖选中与过滤。
- MCP 调用审计表由外层普通循环改为 `ui.List`（固定高度视口），长审计列表只渲染可见的几行；更新了测试中读取审计行的方式为先滚动到审计卡片再断言。

### 3. `ScrollState.Target()` 与预览滚动共享

- Markdown 预览模式与分屏模式共用 `previewScroll`（预览 `ScrollView` 也绑定 `TrackScroll`），来回切换模式保留滚动位置。
- 分屏同步回顶判断改为先读 `ScrollState.Target()`：有一个尚未落地的 `ScrollTo` 时按其目标位置判断，静止时再回退 `X()/Y()`。

## 六、第四轮优化（尾项收口）

### 1. 环境变量表与其余手写列表改 `ui.For`

- 环境管理左栏的环境列表、变量表改为 `ui.For`：环境按名称复用行；变量按 `KV.UID` 复用行，旧文件里没有 UID 的行用所在位置兜底，新添加的变量立即分配 `newPackageUID("var")`。
- 变量行的单元格按行号写回 `env.Vars`，不再把切片元素指针长期留在控件里——`ui.For` 复用行期间切片可能扩容，旧指针会指向旧数组。行内仍保留各自的编辑信号，输入焦点不因增删其他行而丢失。
- 删除按钮点击后直接调用 `envDeleteVar` 并 `envTouch`；原先等循环结束后统一删除的后置分支在视图只构建一次后永远读不到点击写入的索引，删除不会生效。
- 概览「最近使用」列表改为 `ui.For`，按类型、名称和位置复用行，首行不带分隔线的状态随条目保留。
- 涉及文件：`internal/app/dialogs_env.go`、`internal/app/view_overview.go`；测试：`env_overview_for_test.go` 的 `TestEnvVarTableForKeepsRowsInStepWithData`、`TestOverviewRecentListForRendersAndClicks`。

### 2. 剩余表单控件直接持有信号

- 查找条的「区分大小写」「正则」与搜索范围改为直接绑定信号：`findCase`、`findRegex` 是 `ui.Signal[bool]`，`findScope` 是保存稳定值 `body` / `headers` / `all` 的 `ui.Signal[string]`；范围下拉用 `ui.SelectNamed` 显示当前语言的文案。响应区的重建键包含这三项，勾选或切换范围后命中数与高亮立即刷新。
- 响应工具栏的「原文」开关绑定 `tab.rawSignal()`，示例区的「树形」开关绑定 `tab.respSampleTreeOnSignal()`，都用 `ui.Switch` 直接绑定并在变化时调用对应 setter。
- 编辑器行号 `lineNumbers` 改为 `ui.Signal[bool]`，设置页用 `ui.Checkbox` 直接绑定；请求体与响应示例编辑器所在分段跟随该信号重建，响应代码区按当前值决定是否画行号。
- `ui_compat.go` 保留给仍是普通字段的状态：环境变量表与请求字段等（设置页在第五轮改为直接绑定信号）；文件头写明了分工。
- 涉及文件：`app.go`、`find.go`、`find_ui.go`、`app_state.go`、`view_response.go`、`view_response_ui.go`、`view_request_respdoc.go`、`view_request_panes.go`、`view_request.go`、`dialogs_settings_panes.go`、`ui_compat.go`；测试：`signal_controls_test.go` 的 `TestFindOptionsDriveMatches`、`TestResponseRawSwitchBindsSignal`、`TestRespSampleTreeSwitchBindsSignal`、`TestLineNumbersSettingBindsEditors`、`TestLineNumbersSettingShowsSignalState`。

### 3. `ui.Async` 与合并刷新

- 同步绑定表单的项目列表改为 `ui.NewAsync`：`source` 读取服务器与令牌草案作为键，`fetch` 在后台线程请求项目列表；首次加载显示「正在加载项目列表…」，失败进入 `ui.Errored` 显示错误并退回手动项目 ID 输入框与重试按钮，成功时用下拉选择（按项目 ID 绑定信号）。
- 删除原先在视图构建期间触发的副作用与 `syncProjects*` 手写缓存、`syncFormSig` / `touchSyncForm` 刷新版本；`fetchSyncProjects` 变成不访问应用状态的纯函数，设备标识在主线程读好后传入。
- 下拉旁的刷新按钮使用 `ui.RefreshCoalesced`：请求还在途时连续点击，只会在当前请求落地后再发一次请求。
- 补了英文文案「刷新项目列表」与「请求树」。
- 涉及文件：`view_sync.go`、`app.go`、`icons.go`、`internal/i18n/locale_en.go`、`sync_test.go`；测试：`TestSyncBindFormListsProjects`、`TestSyncBindFormProjectListFailureFallsBackToID`（改为逐帧等待异步结果），以及新增的 `TestSyncBindFormRetryAfterFailure`、`TestSyncProjectsRefetchOnDraftChange`、`TestSyncProjectsRefreshCoalesces`。

### 4. 原生树键盘展开写回

- 集合树加上名称「请求树」与 `Select` 选择的信号，树的键盘游标保存在应用上，打开请求或输入过滤词导致重建后仍停在原来的行；左右键、Shift（macOS 为 Option）加左右键因此可以直接展开/折叠分支。
- 树拿到的展开集合由 `ui.WatchFunc` 监听：比较这次与上次的键列表，只把新增与移除的分支键（集合与分组）写回 `treeOpen`，与 `branchOpen` 当前值相同时不写、不触发整体重绘；首次运行只记录基线。搜索过滤期间的临时展开不写 `treeOpen`。
- 涉及文件：`view_tree_native.go`；测试：`tree_keyboard_native_test.go` 的 `TestTreeKeyboardExpandWritesBackToTreeOpen`、`TestTreeKeyboardWithFilterDoesNotWriteTreeOpen`。

## 七、第五轮优化（设置页与同步轮询）

### 1. 设置页表单改用信号

- 新增 `settings_form.go`：设置页每个控件持有一个信号（`settingsForm`），`openSettings` 从 `a.prefs`、界面缩放、主题来源和语言播种，`restoreSettings` 回滚后重新播种；对话框打开期间 `uiBridge` 把外部写入的 `a.prefs` 同步回表单，Mock、主题、语言等外部入口也直接更新对应信号。
- 外观、网络、本地三页的复选框、开关、文本输入、下拉、分段与步进器全部直接绑定表单信号，去掉 `ui_compat.go` 的局部信号封装；每组控件在 `OnChange` 里写回 `a.prefs` 并执行原有副作用（忽略证书校验同步提示信号、Markdown 默认模式更新全局默认、缩放与主题在事件中应用而不是构建时比较）。
- 新增信号版步进器 `numberStepperSignal`：输入框文本缓冲按 key 保留，模型值变化时重排文本，输入中途不被模型覆盖；加减按钮的禁用状态跟随信号。PDF 字体状态行在播种与输入变化时计算，渲染绑定该状态，不在每帧读文件系统。
- `ui_compat.go` 的兼容封装保留给仍在使用的页面。涉及文件：`settings_form.go`、`dialogs_settings_panes.go`、`ui_controls.go`、`ui_stepper.go`、`settings_draft.go`、`app.go`、`app_actions.go`、`app_state.go`、`app_topbar.go`、`ui_compat.go`；测试：`settings_form_test.go` 的 `TestSettingsFormControlsWriteThrough`、`TestSettingsFormRollsBackOnClose`、`TestSettingsFormSaveKeepsEdits`、`TestSettingsFormFollowsExternalPrefsWrite`、`TestSettingsFormLanguageSwitch`。

### 2. 同步轮询改窗口定时器与在途合并

- 视图只构建一次，原来在 `view()` 里调用一次的 `autoSyncTick` 改为由窗口定时器驱动的循环：`startSyncPoll` 保存窗口上下文，按各集合最近到期时间与 15 秒心跳挂下一次 `c.After` 唤醒，窗口关闭后定时器自动停止。真实窗口由 `main.go` 开启自动轮询；测试默认关闭，轮询用例显式开启。
- 轮询使用统一的可注入时钟 `syncNow`，默认系统时间，测试使用 Tester 虚拟时钟；`setSyncPollMinutes` 用同一时钟重算下次探测时间并立即重挂唤醒，间隔改短后无需等旧时间到达。
- 同一时刻只跑一批探测：到期集合在主线程快照探测输入（客户端、项目号、游标），网络请求放到工作 goroutine，结果通过窗口上下文的 `Post` 回到主线程应用；在途期间再次到期的集合只并入一个待跑批次，当前批次落地后最多补跑一批，慢网络下不会堆积请求。未到期、未绑定或已暂停的集合不会被探测。
- 拆出 `sync_poll.go` 保存轮询调度与探测代码，`sync_engine.go` 保留同步引擎主体。涉及文件：`sync_poll.go`、`sync_engine.go`、`app.go`、`main.go`；测试：`sync_poll_test.go` 的 `TestSyncPollTimerRepeats`、`TestSyncPollCoalescesInFlight`、`TestSyncPollIntervalChangeRearms`。

## 八、第六轮优化（表格单元格与自动保存）

### 1. 请求参数表格与环境变量单元格改用持久信号

- 新增 `table_cells.go` 管理表格单元格编辑态：请求页的参数、请求头、变量、表单、响应头、stream、gRPC metadata 表挂在标签页的 `kvCellSets`，内联 scope 表挂在 `ScopeState` 的 `kvCellSets`，环境变量表挂在应用的 `envCells`（按环境指针归属，构建时清理已删除环境）。
- 每行持有名称、值、说明、启用、文件（环境变量为名称、值、启用、敏感值）的持久信号与模型快照；行按 `KV.UID` 复用，没有 UID 的行用位置兜底。输入变化时按行键在事件回调当下重新查找模型行位置后写回，切片扩容或重排后不会写到旧数组或错行；行上移、下移、删除与表单文件勾选沿用原有 `Dirty`、`touchRows` 语义。
- 表格主体在组件体与 `ui.WatchFunc`（监听表格行版本）里对账：模型被外部改动（URL 与参数同步、批量编辑、测试直接写切片等）时重建对应行单元格并更新 `ui.For` 的行代次，保持未变行的元素与焦点。环境变量表沿用环境弹窗的行版本重建整面板对账，敏感值掩码/字段切换改读该行的持久信号。
- 批量编辑应用后补 `touchRows`，内联 scope 表补独立行版本信号，使表格重画新数据。涉及文件：`table_cells.go`、`view_request_table.go`、`dialogs_env.go`、`model.go`、`scope_state.go`、`view_request_bulk.go`、`app.go`；测试：`table_cells_test.go` 的 `TestKVTableCellsWriteModel`、`TestKVTableRowsKeepCellsThroughAddAndExternalWrite`、`TestKVTableReorderAndDeleteShowModel`、`TestKVTableFormFileCell`、`TestKVTableBulkEditShowsNewRows`、`TestEnvTableCellsFollowModelAndSecret`。

### 2. 自动保存改窗口定时器

- `autoSaveTick` 原来只在 `view()` 构建时调用一次；现在由窗口定时器每秒唤醒一次（`startAutoSave`/`armAutoSave`），读取当前活动标签页的 `Dirty`、`lastEdit`、`lastDraft` 与 `a.prefs.AutoSaveSec`、`NoAutoSave` 决定是否自动保存或写草稿。`AutoSaveSec` 可设 1 秒、草稿空闲阈值也是 1 秒，所以心跳取 1 秒，无脏页时唤醒不写盘。
- 真实窗口由 `main.go` 开启（`autoSavePoll`），测试默认关闭；自动保存使用可注入时钟 `autoSaveNowFn`，测试用 Tester 虚拟时钟推进。`autoSaveTick()` 保留原签名供既有测试直接调用，`autoSaveTickAt(now)` 供定时器使用，时间比较与写入统一用同一时钟。
- 涉及文件：`undo.go`、`app.go`、`main.go`；测试：`auto_save_poll_test.go` 的 `TestAutoSaveTimerRepeats`、`TestAutoSaveDraftTimer`、`TestAutoSaveLoopOffByDefault`。

## 九、后续仍可继续

- 响应字段表（`doc.Params`）、断言表与 body 字段表仍通过 `kvFieldFill` / `kvField` 的兼容封装读写；gRPC、MCP、Mock、scope 脚本与认证等页面也仍有 `ui_compat.go` 控件，可按同一持久信号模式逐步迁移。
- 环境「环境名」输入仍使用 `singleLineInput` 兼容封装；若环境模型本身改为信号持有，可与变量表单元格一起收敛。
- 撤销/重做替换当前请求对象后不会主动 `touchRows`（沿用原行为），表格要等下一次重建或行版本变化才跟随；后续可在 `undoActive` / `redoActive` 补行版本更新。
- 启动前的 `applyThemeIndex` 等外观入口与设置页表单通过 `uiBridge` 同步，其它页面若新增直接写 `a.prefs` 的入口，需要像设置页那样保持同步。

## 十、验收

- `FORCE=1 bash scripts/check.sh`：静态检查、构建、`go vet`、全量测试（827 个 `internal/app` 测试 + 其余包）、race、`mygo vet` 全部通过。
- 截图基线未变（设置页、请求表格、环境弹窗、树、列表与同步面板的静止外观保持一致）。
