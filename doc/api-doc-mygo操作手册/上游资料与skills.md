# 上游资料与 skills

用 MyGo 的 API 之前先查这里，别凭印象猜。猜错的 API 编译不过还算轻的，猜对了名字但语义不对，
要等跑起来才发现。

## 到哪查

| 资料 | 位置 |
|---|---|
| MyGo 仓库 | https://github.com/egoist/mygo |
| 本地源码 | `../mygo`（兄弟目录）。存在就用它，最权威 |
| 英文文档 | 仓库内 `docs/`：`architecture.md` 必读；`ui/` 下各组件文档；`ui/testing.md` 讲 `ui.Tester` |
| 中文文档 | 仓库内 `docs-zh/`（不含 `architecture.md`，其余基本对应） |
| 组件清单 | `go doc github.com/egoist/mygo/ui`。里面没有的符号就是不存在，不用再试 |

查的顺序：本地 `../mygo` 存在就用本地源码；不存在就读 `.agents/skills/` 里的两份技能；
再不够就到 GitHub 仓库看对应路径。

## 示例

本地 `../mygo` 存在时在 `../mygo/examples/` 下，否则到 GitHub 的 `examples/` 看。
与本项目最贴近的几个：

- `gallery`：原生界面组件巡览，认控件从这开始
- `code-editor`：代码编辑器与 diff。本项目的地址栏高亮、文档源码模式都用 `ui/editor`
- `documents`：文档类应用骨架；同类的还有 `notes`、`markdown-chat`、`text-buffer`
- `tabs`、`context-menu`、`drag-drop`、`clipboard`、`frameless`、`menubar-native`、`todo`

## 两处 skills 不要混

`.agents/skills/` 是上游 mygo 随版本拷进来的，只读，不要就地改。升级 mygo 后重新拷贝。
里面两个：`mygo-maintenance` 讲界面生命周期、身份绑定、线程、`ui.NewTester`、`go tool mygo vet`、
升级迁移；`mygo-native-modules` 讲 Swift、Kotlin、Rust、Zig 原生模块——本项目目前没有任何原生模块
目录，暂时用不上，但保留着别删。

`skills/` 是本仓库自己的，可以改。里面三个：`ui-to-native-delivery`（界面改动的交付流程与规格模板）、
`native-ui-contract-test`（语义/几何/视觉三层契约测试怎么写）、`html-visual-mock`（单文件 HTML 原型）。
界面相关的约定就落在这三个里，改了约定要同步它们，否则下次生成规格和测试会照旧结论走。
