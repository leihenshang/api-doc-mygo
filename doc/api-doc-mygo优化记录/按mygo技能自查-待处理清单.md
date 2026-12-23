# 按 mygo 1.0 技能自查：api-doc-mygo 待处理清单

> 日期：2026-12-23
> 依据：`go tool mygo skills get maintenance`（mygo `v1.0.0-beta.15` 自带给 agent 的维护指南，随项目固定版本变化）
> 范围：`internal/app` 的原生界面实现，不含同步/发送等与界面无关的逻辑
> 状态：已按清单完成本轮修复与验证（2026-12-23，见下方「修复完成情况」）

## 怎么查的

三条路子一起用，结论分「实测」与「读代码」两类：

1. 用技能要求的门禁：`go tool mygo vet .`、`CGO_ENABLED=0 go test ./...`。
2. 在 `ui.NewTester` 里加临时探针，验证 `tt.Untracked()`、`tt.StaticEffects()`，并故意点击某个控件看 `tt.Click` 是否报错、界面文本是否变化。
3. 按技能的条款逐条对照代码：信号与重建、控件的值与信号绑定、悬停/按下样式、异步写回主线程、列表与树虚拟化、测试方式。

`go tool mygo vet .` 当前输出为空（没有报错）。`tt.Untracked()` 与 `tt.StaticEffects()` 在主窗口首帧也均为空。也就是说技能里能自动拦下的那两类错误目前没有，下面的问题都是**类型系统与 vet 看不见的语义问题**。

## 修复完成情况（2026-12-23）

本轮已按清单完成修复并验证：`FORCE=1 bash scripts/check.sh` 全绿（874 个 `internal/app` 测试、race、`mygo vet`、static ok）。

| # | 清单项 | 状态 | 处理与验证 |
|---|---|---|---|
| 1 | 底部状态栏写一次就再也不变 | ✅ 已修复 | `status_bar.go` 新增 `statusView`/`statusViewSignal`/`refreshStatusView`，`statusBar()` 用 `ui.DynamicOn` 绑定状态文字、错误提示、Mock/MCP/同步状态点、全局变量入口；`setStatus`/toast/`bumpSidebar`/`bumpWorkspace`/`syncUIBump` 刷新。测试：`TestStatusBarFollowsSetStatus`、`TestStatusBarMockToggleUpdates`、`TestStatusBarSyncStateUpdates`、`TestStatusBarGlobalsEntryFollowsCollection`。 |
| 2 | 环境变量行尾按钮永远点不到 | ✅ 已修复 | `dialogs_env.go` 行 hover 改 `ui.Signal[bool]` + `OnHover`，`envRowAction` 用 `LiveOpacity`/`IgnoreInput` 绑定信号，行背景用 `s.Hover`。测试：`TestEnvVarRowHoverActionsDeleteAndReorder`（悬停后可上移/下移/删除、条数减一、重编号）。 |
| 3 | 静默重载集合后界面不刷新 | ✅ 已修复 | `sync_engine.go` 的 `reloadCollectionQuiet` 替换树后 `bumpSidebar()`，当前集合再 `bumpWorkspace()`；文件监听走 `watch.go` 的 `applyWatchedReload`（回主线程）。测试：`TestQuietReloadRefreshesTreeAndStatus`。 |
| 4 | 用 `OnChange` 拿控件值再写回模型 | ✅ 已全部迁移 | 生产代码 `grep -rn "OnChange(" internal/app/*.go \| grep -v _test` 为 **0**：`form_cells.go` 6 个通用封装改 `cellStore.bind`（Watch + `c.at` 快照，外部 `sync` 不触发、真实编辑一次）；`ui_compat.go` 删除 `appInput.OnChange`；设置页 19 处集中到 `watchSettingsForm`（`watchAfterChange`，外部镜像/回滚不重复副作用）；环境页、MD 编辑器、步进器、MCP、历史/查找/树过滤、命令面板、范围认证、请求/响应/表格页、同步草稿、导入导出、侧栏宽度全部改 `watchAfterChange`/`watchEveryChange`，请求文档 textarea 的 Dirty 并入 set 回调，搜索范围由 Watch 统一触发一次。测试：新增 `skill_onchange_qa_test.go` 9 个 + `skill_onchange_inv_test.go` 6 个；`TestInFindBarOpensAndNavigates` 等既有回归通过。 |
| 5 | 工具箱把表单值存在普通字段里 | ✅ 已修复 | `form_cells.go` 新增持久 `toolsState`（输入/输出/消息/错误信号）；`view_tools.go` 两个 `ui.TextArea` 直接绑定，状态行用 `ui.Show`+绑定，动作只写信号；删除 `toolRefresh`/`bumpWorkspace` 依赖，`app.go` 旧 `toolInput/toolOutput/toolMsg/toolErr` 字段已删除。测试：`TestToolSignalsDrivePanesAndStatus`，并更新 `tools_test.go`（行为覆盖不变且不重建工作区）。 |
| 6 | 后台线程里直接改界面状态 | ✅ 已修复 | `watch.go` 的 `jobs.Go` 改为通过 `a.win.Update(apply)` 回主线程，无窗口时内联；worker 不再直接改树、写状态或写信号。与第 3 条同一测试覆盖。 |
| 7 | 64 处 `_ = c` 占位 | ✅ 已修复 | 全仓 `_ = c` 清零（删除无用的 `c := ui.Current()` 两行或仅删 `_ = c`；`app.go`、`dialogs_env.go` 遗留 3 处已由本轮清掉）。 |
| 8 | 测试没有用上 `tt.Untracked()`/`tt.StaticEffects()` | ✅ 已修复 | 新增 `assertTesterClean`（`skill_audit_test.go`），接入 `main_test.go` 主界面首帧/发送测试与 `TestMainViewNoUntrackedReadsOrStaticEffects`（首帧、打开请求、工具页均为空）。 |
| 9 | 环境变量表未用列表虚拟化 | 评估：暂不换 | 环境页是整页单滚动区且行含焦点/悬停输入控件；换 `ui.List` 需拆独立滚动高度、重录 env 基线并重验焦点/行高，收益仅在数十条以内有限。若以后支持导入大批量变量，再改表格主体为 `ui.List(cells.items(env.Vars), key, row)`（保留 `envVarRow`/`envCells`）。 |


## 一、确实会出错，需要修

### 1. 底部状态栏写一次就再也不变（实测） · ✅ 已修复

位置：`internal/app/status_bar.go:8`、`internal/app/app.go:620`、`internal/app/app_state.go:395`。

`statusBar()` 整个只在 `ui.DynamicOn(a.appearanceSignal().Get, ...)` 里构建一次，可这一层只跟「语言 / 外观」变化重建。状态栏自己在子组件体里按值读了一次：

```go
status, _, toastCount := a.statusSnapshot()
```

这是技能明确禁止的写法：**在组件体里直接读普通值，只读一次，之后不会更新**。`a.setStatus()` 只写普通字段和一个错误提示栈的版本号，不动外观信号，所以状态栏始终停在启动时那一行。

实测：测试里改完状态后连跑两帧，界面仍显示「就绪 · Mock 服务未启动」。

影响面很大，`setStatus` 在代码里被调用 390 次，覆盖「已保存」「已复制」「同步完成」「Mock 已启动」等所有一次性反馈。用户除了报错提示（走左下角那套独立的重建信号，是好的）之外，基本看不到任何状态变化。

改法：给状态行一个独立的信号（文字 + 是否错误 + 错误条数三项合成一个可比较的值），状态栏用 `ui.DynamicOn(状态信号, ...)` 包起来；或者把这段改成一个组件、用信号函数绑定文字。参考同文件里 `toastSignal` / `toastBump` 的现成写法即可。

验收：新增测试，点一次复制按钮或在代码里调 `setStatus`，跑两帧后断言状态栏文字已经变成新内容。

### 2. 环境变量行尾的上移 / 下移 / 删除三个按钮永远点不到（实测） · ✅ 已修复

位置：`internal/app/dialogs_env.go:392` 与 `489`。

同一函数里先写了一个写死的局部布尔：

```go
hovered := false
if hovered { ... }
```

后面又把这个恒为 `false` 的变量传给了行尾的三个按钮：

```go
up := envRowAction(iconChevron, ..., hovered, -90)
```

`envRowAction` 用这个值设透明度，并决定 `IgnoreInput`。结果这三个按钮透明度恒为 0，且始终被标记为「忽略鼠标」，等于只在界面上占位。

实测：打开环境弹窗，`tt.Texts()` 能找到「删除环境变量 1」「下移环境变量 1」等标签，但 `tt.Click("删除环境变量 1")` 报「没有可点击的元素」，说明点击确实到不了。

影响：环境弹窗里既不能删单个变量，也不能调整变量顺序，只剩「添加变量」。环境变量顺序会影响同名变量的取值优先级，这不是小事。

改法：照同目录里其他表的做法，给这一行建一个 `*ui.Signal[bool]`，用 `OnHover` 写入，三个按钮的透明度、`IgnoreInput` 都跟随这个信号，行背景也用 `s.Hover(...)`。不要用普通布尔。

验收：新增测试，打开环境弹窗后 `tt.Click("删除环境变量 1")` 成功且变量条数减一；上移 / 下移后顺序变化。

### 3. 静默重载集合后界面不刷新（实测） · ✅ 已修复

位置：`internal/app/watch.go:132`、`internal/app/sync_engine.go:479`。

`reloadCollectionQuiet` 只把内存里的树换成新读的，**不通知任何区域重建**；对比它的兄弟函数 `reloadCollection`，后者第一行就是 `defer a.uiBump()`。

文件监听那条路径最明显：后台 goroutine 里调用 `reloadCollectionQuiet` 之后只调了 `setStatus`，而状态栏本身又不更新（见第 1 条），等于这次外部改动在界面上没有任何痕迹。

实测：临时目录里放一个最小集合，渲染后往目录里加一个新请求文件，再调 `reloadCollectionQuiet`（模拟监听到变化后的动作），跑两帧，树里仍然只有原来那个请求。

影响：用别的编辑器或 `git pull` 改动集合目录后，用户要切一下标签或点一次刷新才看得到新内容。

改法：`reloadCollectionQuiet` 末尾补一次侧栏重建（`bumpSidebar()`，如果当前活动集合的树在工作区也有展示则一并 `bumpWorkspace()`）。注意它会被 14 处调用，其中多数调用方自己在更外层已经 bump 过，重复 bump 只是多一次重建，不会出错；也可以加一个 `reloadCollectionSilent` 供需要放在批量操作中间调用，批量结束再统一 bump。另外记得保证它在主线程调用——现在 `watch.go` 是放在 `jobs.Go` 里的，这一条要一起看第 6 条。

验收：新增测试，模拟外部改动后两帧内树里出现新请求。

## 二、写法不符合技能建议，会留隐患

### 4. 用 `OnChange` 拿控件的值再写回模型，方向反了 · ✅ 已全部迁移

技能写得很直接：**控件本身绑定信号并写入信号，需要响应就用绑定、派生值、`ui.Effect` 或 `ui.Watch`，不要用控件的 `OnChange` 处理函数**。

现在代码里有 63 处 `.OnChange(...)`，典型的写法是：

```go
f.strs.get(key, cur)        // 建一个信号
ui.TextArea(sig)
ta.OnChange(func() {
    a.toolInput = sig.Get() // 再从信号抄回普通字段
})
```

这是旧版「回调取最新值」思路的残留。功能上暂时能用（因为信号和字段同步了），但会带来两个后果：一是每改一个字段都要靠一次回调把值搬过去，搬漏一处就会出现第 1 条那种「数据变了、界面不变」的问题；二是字段变更发生在回调里，不在绑定里，顺序容易和理解不一致。

改法不必一次全改。按优先级：先把「会在多处被读取的模型字段」改成直接以信号为准（例如工具箱的输入与输出，见第 5 条），其余的等改到那个页面时顺手换成绑定或 `ui.Watch`。

### 5. 工具箱把表单值存在普通字段里，靠手动搬来搬去 · ✅ 已修复

位置：`internal/app/view_tools.go`。

`a.toolInput` / `a.toolOutput` 是普通字符串，输入框和结果框却绑着 `formCells` 里的信号。为了让界面跟上，每个动作结束都要显式调用同步函数把字段抄进信号、再 `bumpWorkspace()` 重画一次。这次修「点生成没反应」就是靠补这些调用，但这类补丁每新增一个动作都可能漏。

改法：把这两个值直接改成持久的 `*ui.Signal[string]`，两个文本框绑定它，动作只写信号不再 bump 整块工作区。这样「改完不刷新」在结构上就不可能发生。

### 6. 后台线程里直接改界面状态 · ✅ 已修复

技能要求：**慢操作放到主线程之外，进入后台前先取到窗口上下文，改信号要通过 `c.Post(...)` 或 `Window.Update` 回到主线程，绝不能在 goroutine 里直接写信号。**

现状：`watch.go:132` 与 `sync_poll.go:195` 在 `jobs.Go` 里跑；前者直接调了 `reloadCollectionQuiet`（改集合数据）和 `setStatus`（改状态字段），没有经过 `Window.Update`。`sync_poll.go` 那边是正确的，用了 `post(...)`。发送请求那边也用 `a.win.Update(apply)`，也是对的。

所以只有文件监听这一处漏了。改法：把 `watch.go` 里那次重载连同提示一起包进 `a.win.Update(func() { ... })`（没有窗口时直接执行），和第 3 条一起改。

### 7. 64 处「取到上下文但没用」的占位 · ✅ 已修复

`_ = c` 出现 64 次，例如 `internal/app/app_topbar.go:19`、`dialogs_env.go:382`。这本身不会出错，最初是为了让 `c := ui.Current()` 过编译而留的。但它掩盖了一件事：这些函数里其实**没有用到窗口上下文提供的任何能力**，说明它们不再需要连窗口，或者反过来——本该用 `c.Theme` 的地方改用了 `ui.Untrack(c.Theme)` 之后，`c` 就空了。

技能推荐的做法是用 `s.Palette` 的颜色而不是先取 `c.Theme` 再判断深浅，建议后续整理时逐处确认：能删就删掉这行；确实要主题对象的，就用 `ui.Untrack(c.Theme)` 并注释为什么必须读一次。

### 8. 测试没有用上技能给的两个诊断口 · ✅ 已修复

技能明确要求测试检查 `tt.Untracked()` 为空（有信号在组件体里被读了一次）和 `tt.StaticEffects()` 为空（effect 提前 return 导致读不到信号）。当前测试里这两个调用一处都没有。

第 1 条与第 2 条本质上都是这两类问题的变种，加了断言就能被自动发现。建议在渲染主界面的测试（`uiquick` / 首帧那类公共 helper）里统一加一条断言，而不是每个测试各写一遍。

### 9. 仍有极少数页面没有用列表虚拟化 · 评估：暂不换

`ui.List` 已经用在历史记录、查找结果、JSON 树与 MCP 审计表上；环境变量表用 `ui.For`。这两类在数据量变大时仍会构造全部行。

技能对长集合的要求是用 `ui.List` / `ui.Table` / `ui.Tree` / `ui.GridView`。环境变量一般几十条，影响有限，可以暂不处理；但如果以后支持「导入一大批变量」，需要一起换成虚拟列表。

## 三、本次不处理，仅记录

- `go tool mygo vet .` 无告警，`-race` 全量测试通过，没有发现信号在绑定里被写入或元素在视图外被创建。
- 截图基线 92 张中只有「关于」页两张在容忍度边缘（18.36% / 18.82%，阈值 18%）。和本次自查无关，但它是门禁里唯一一个稳定的红点，建议单独查一下是字体渲染差异还是真的改了布局。
- `TestSyncE2EDualDeviceScaffold` 因缺少 `.doc/ui_reference/demo-collection` 失败，属于本地缺测试数据；`TestPullPerItemWriteFailureRetries` 失败属于同步逻辑，不是界面问题，都不在本清单范围内。

## 处理顺序建议

1. 第 1 条（状态栏）——影响面最大，改动最小。
2. 第 2 条（环境变量行按钮）——功能缺失，用户已经无法操作。
3. 第 3 条与第 6 条一起改（静默重载 + 回到主线程）。
4. 第 8 条（把两个诊断断言加进公共测试）。
5. 第 4、5 条（随页面改动逐步换成信号绑定）。
6. 第 7、9 条（整理项，最后做）。
