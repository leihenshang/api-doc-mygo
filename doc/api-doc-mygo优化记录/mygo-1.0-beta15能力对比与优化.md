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
| 输入控件直接跟随信号 | 控件绑定普通变量指针，再轮询 `Changed()` | `ui.TextInput(sig)`、`ui.Checkbox(sig)`、`ui.Select(sig)`、`ui.Segmented(sig)` 直接接收信号 | 已在查找框、同步草稿等使用；仍有一批旧表单通过 `ui_compat.go` 的指针转信号封装（后续可继续迁移） |
| 列表、表格、树的原生数据驱动与复用 | 手写循环逐行创建控件，行无法按 key 复用，也难虚拟化 | `ui.List`、`ui.Table`、`ui.Tree`、`ui.GridView` 按数据与 key 生成行；树用 `Expanded(*ui.Set[K])` 保存展开状态，支持虚拟化、选择、悬停行样式 | 集合树仍是 `compatTree` 手工行，历史列表等仍是手工循环；后续可换成原生控件 |
| 滚动控制 | `ScrollState` 是普通结构体字段，偏移在每帧源码里手动同步 | `ui.ScrollState` 提供 `X()/Y()/MaxX()/MaxY()`、`ScrollTo`、`TrackScroll`、`ScrollIntoView`；beta.15 修复 `ScrollTo` 落点并新增 `Target()`，滚轮滑到尽头会缓停 | 页签条、查找列表、MD 预览已使用；`Target()` 尚未用于需要记住滚动位置的页面 |
| 指针/滚轮/触摸/拖拽事件 | 用 `HandleInput` 读 `InputEvent` 轮询判断种类与按键 | `OnPointer`、`OnScroll`、`OnPinch`、`OnTouch`、`OnDrop`、`OnDragOver` 分开处理 | 已用于页签条横向滚轮、JSON 编辑器拖高度、列宽拖拽、树拖拽、图片/文件拖入 |
| 分栏与分隔条 | `ui.Split` 用普通指针宽度，拖动后要自己同步字段 | `ui.Split` 接收 `*ui.Signal[float32]`，支持 `Limits`、`Reset`；拖分隔条自动更新信号 | 已有分栏，但宽度仍经 `splitSignal` 桥接回普通字段；可继续改成纯信号 |
| 布局百分比 | 百分比只按父容器算 | beta.15 支持相对 `ScrollView` 视口解析百分比宽度/高度，适合「内容较窄时铺满、较宽时横向滚动」 | 本项目未专门使用；适合以后重做宽表格或长图预览 |
| 主题与调色板 | 每帧读 `c.Theme()` 取颜色 | 样式直接用 `s.Palette`，需要随主题变化时给属性函数或信号；窗口值也可以按绑定读取 | 已大量使用 `s.Palette`；少数构建时需要主题对象的地方用 `ui.Untrack(c.Theme)` 明确「只读一次」 |
| Markdown 链接回调 | 无法控制链接是否交给系统打开 | beta.15 的 `markdown.Options.OnLink` 改为 `func(url string) bool`，返回 `false` 可交回视图处理 | 本项目未使用 `OnLink`，无需改造 |
| 后台异步与合并刷新 | 多个请求同时完成时容易重复触发整页重建 | `ui.Async`、`ui.AsyncSource`、`RefreshCoalesced` 可合并突发刷新，并有进度/错误状态 | 同步/MCP 仍用 `win.Update` 和手写状态；后续接入异步列表时可使用 |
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

## 四、还可以继续做的优化（暂未改）

按收益与风险排序：

1. **把 `uiBridge` 的每帧字段镜像迁成真正的信号字段**：目前 `a.uiBridge()` 每帧扫描标签分区、筛选、草稿、设置项等普通字段，发现与信号不一致就补写；`uiRev` 也会整块重建侧栏和工作区。改为字段本身是信号后，可以去掉这层轮询，也能保留滚动位置、输入焦点和树行展开状态。
2. **用原生 `ui.Tree` 替换 `compatTree`**：现在集合树仍是 `Column/Row` 手工拼行，每次导航都整树重建；换成 `ui.Tree(items, key, children, row)` 配合 `*ui.Set[string]` 展开状态，可获得虚拟化和按 key 复用，大树更省内存与时间。风险在右键菜单、拖拽、悬停按钮的交互需要逐项回归。
3. **列表改用 `ui.For` / `ui.List`**：历史记录、环境变量表、同步冲突列表、MCP 日志等目前是手写循环；用带 key 的 `ui.For` 后，增删一行只更新该行，减少重建与焦点丢失。
4. **表单控件直接持有信号**：`ui_compat.go` 里的 `textInputField`、`checkboxField`、`selectField` 等仍是「普通字段 + 本地信号」，如果代码从别处直接改字段，控件不会跟着更新。逐步让应用状态直接存 `*ui.Signal` 可去掉这层双向同步。 
5. **分栏宽度改为纯信号**：去掉 `splitSignal` 里的 `ui.Effect` 写回普通字段，分栏拖动只改信号，由需要读宽度的逻辑按需读取。
6. **`ScrollState.Target()`**：如果以后页面要记住离开时的滚动位置并恢复，可用 `Target()` 判断滚动是否还在等待或动画中，比保存 `X()/Y()` 更准确。

## 五、验收

- `FORCE=1 bash scripts/check.sh`：静态检查、构建、`go vet`、全量测试（797 个 `internal/app` 测试 + 其余包）、race、`mygo vet` 全部通过。
- 截图基线未受本轮样式调整影响（悬停样式只在交互时出现）。
