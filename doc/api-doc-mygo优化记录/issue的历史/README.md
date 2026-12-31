# issue 的历史（已解决归档）

这里放**已经被 mygo 上游修复**的 issue 记录：本项目提交或起草的上游 issue，在某个 mygo 版本里有了明确的修复 PR 与测试证据，就从同级目录的草案里整节搬到这里。**未解决的 issue 留在原草案**，不搬。

## 归档规则

1. **只归档有证据的**：上游发布说明里点名的条目 + 能在模块缓存源码里找到对应 PR 号注释的测试（`go/pkg/mod/github.com/egoist/mygo@<版本>/...`）。没有这两样不算已解决。
2. **编号以发布说明为准**：上游发行说明写作 `(#PR, #issue)` 或单个 `(#PR)`（本轮已用 upstream issues/PR 页面确认过 #4957、#4962、#4963、#4972、#4973、#4974、#4975、#4977、#5052、#5053、#5054 与 PR #4959、#4968、#4970、#4979、#4981、#4982、#4983、#4996、#5060、#5062、#5063）。
3. **命名**：`issue<上游 issue 号>-pr<PR 号>-<主题>.md`；只有 PR 号时用 `pr<PR 号>-<主题>.md`。一眼能看出上游编号与主题。
4. **文件结构**：
   - 顶部「已解决」块：解决版本、PR/issue 号、日期、解决方式（上游实际怎么修的，不是我们建议怎么修）、项目侧后续处理、验证入口（上游测试文件）。
   - 下方保留原 issue 草案的 Title / Environment / Summary / Repro / Actual / Expected / Workaround / Suggested fix 等正文，**保留英文原文不改写**，供对照「实际修法 vs 当初建议」。
5. **不再改正文**：后续有新情况（上游又改了、行为再变化）追加在顶部块的「后续观察」，不动英文正文。
6. **只归档本轮（beta.20）解决的**：更早版本已修的旧 issue 留在原草案里加一行说明即可，不顺手搬家（例如 beta.15 草案的 Issue 1 是 beta.16 的 #4431 修的）。
7. 归档后原位置不再保留正文；混合草案里只删已搬走的小节，并在原位留一行指向这里的链接。

## 索引

| 文件 | 上游 issue / PR | 主题 | 解决版本 | 项目侧处理 |
|---|---|---|---|---|
| `issue4957-pr4959-全窗装饰覆盖层拦截滚轮.md` | #4957 / PR #4959 | 全窗装饰覆盖层吞滚轮 | v1.0.0-beta.20 | 去掉窗口边框覆盖层的 `.IgnoreInput(true)` |
| `issue4962-pr4970-控件统一高度.md` | #4962 / PR #4970 | 控件默认高度不一致、`TextInput` 紧凑高度不居中 | v1.0.0-beta.20（`Theme.ControlHeight` 仍留 post-1.0） | 本轮已收敛：5 处单行输入改 `Height(appControlHeight)+Padding(0,8)`，`appControlPadY` 只留请求 URL 行；默认 92 张黄金全过、未重录（108 张基线有 ≤1.81% 容差内字形漂移） |
| `issue4963-pr4968-Tabs换行配件与下划线.md` | #4963 / PR #4968 | `Tabs` 换行、每页配件、下划线覆盖 | v1.0.0-beta.20（能力本已可用，本轮补文档与测试） | 可选：`sectionTab` 自绘条可换原生 `ui.Tabs`（本轮未迁） |
| `issue4972-pr4981-Link与OpenURL协议校验.md` | #4972 / PR #4981 | `ui.Link`/`OpenURL`/`OpenExternal` 协议校验 | v1.0.0-beta.20 | 无需改动（未用 `ui.Link`） |
| `issue4973-pr4979-FileImages路径越界.md` | #4973 / PR #4979 | `FileImages` 可越出目录读文件 | v1.0.0-beta.20 | 无需改动（继续用 `docAssetPath`） |
| `issue4974-pr4982-DecodeBitmap像素上限.md` | #4974 / PR #4982 | `DecodeBitmap` 无像素上限 | v1.0.0-beta.20 | 无需改动，自动受益 |
| `issue4975-pr4983-markdown图片并发取消与缓存.md` | #4975 / PR #4983 | `LoadImage` 无并发上限/取消/淘汰 | v1.0.0-beta.20 | **破坏性**：图片加载器签名加 `ctx`；可用 `ClearImages()` |
| `issue4977-pr4996-netimage默认客户端SSRF.md` | #4977 / PR #4996 | `netimage` 默认客户端 SSRF | v1.0.0-beta.20 | 无需改动（未用 `netimage`） |
| `issue5053-pr5060-主色失焦InactiveAccent.md` | #5053 / PR #5060 | `WithAccent` 后失焦仍用默认灰 | v1.0.0-beta.20 | 保持现状：继续清空 `InactiveAccent` |
| `issue5054-pr5063-Tester绘制菜单测试接口.md` | #5054 / PR #5063 | `Tester` 只认系统菜单 | v1.0.0-beta.20 | 手写菜单辅助改为直接委托原生 `tt.Menu`/`tt.ChooseMenuItem`/`tt.CloseMenu`（保留薄封装），`menuRows` 只留几何断言 |

## 仍在跟踪（未归档）

留在原草案里的：

- `../mygo性能与安全改进-上游issue草案.md`：Issue 5（`For`/`List`/`Table`/`Tree` 对不可比较元素退回 `reflect.DeepEqual`）。
- `../mygo-Tester滚动点击与主色失焦与绘制菜单-上游issue草案.md`：Issue 1（`tt.Click` 不滚动屏外元素，上游 issue #5052；#5062 只改进报错文案，明确不做自动滚动）。
- `../mygo界面控件变通-上游issue草案.md`：Issue 3（Toast 错误卡片）、4（FindBar/TextHighlight 选项）、5（command.Palette 分组与限额）、6（横向 ScrollView 不吃竖向滚轮）。
- `../mygo长文档内存-issue草案.md`、`../mygo托盘菜单间距-上游issue草案.md`、`../mygo-1.0-beta15-上游issue草案.md`：beta.20 未涉及。

## 相关记录

- 发行说明抄录：`../mygo发行记录/mygo-1.0-beta20.md`
- 本轮升级调整：`../mygo-1.0-beta20升级调整.md`
