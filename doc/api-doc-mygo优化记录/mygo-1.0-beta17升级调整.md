# mygo 1.0 beta.17 升级调整

> 日期：2026-12-27
> 基线：`github.com/egoist/mygo v1.0.0-beta.16`
> 现用版本：`github.com/egoist/mygo v1.0.0-beta.17`
> 范围：`api-doc-mygo` 的依赖、界面实现与测试

`go.mod` 已改为 `v1.0.0-beta.17`，`go.sum` 同步更新。`go build ./...`、`go vet ./...`、`go tool mygo vet .` 通过，`go test -run '^$' ./...` 通过（只编译测试，不执行用例）。

## 一、破坏性变更与对照结论

| 变更 | 内容 | 本项目情况 |
|---|---|---|
| `Element.DragAxis` | 参数改为可变参数 `func(...style.Axis) Element`，可声明无轴、单轴或双轴拖动 | 全仓未调用 `DragAxis`，无编译或行为影响 |

## 二、beta.17 更新说明中与项目相关的项

- 菜单高亮颜色：新增 `Theme.MenuHighlight` 与 `MenuHighlightText`（及 `style.Colors` 对应字段）。未设置时仍回退到 `Accent` 与 `AccentText`。本项目在 `applyUIFont` 中用 `ui.LightTheme().WithAccent(appAccent)` / `DarkTheme().WithAccent(appAccent)` 设置主题，未改这两个字段，现有菜单、选择器与组合框高亮保持原样。
- 测试字体重置：新增 `ui/golden.ResetTextFonts` 与 `apptest.ResetTextFonts`，用于修改字体环境变量后在创建测试器前重置文本栈。本项目 `testmain_test.go` 已在测试前预注册 UI 字体以消除子集顺序差异，当前继续沿用；后续如有测试需要在另一套字体环境下截图，再接入这两个重置接口。
- 事件处理链：`OnFocus`、`OnHover`、`OnPress`、`OnPointerMove` 改为链式调用，不再覆盖控件自身处理函数；`TextInput`/`TextArea` 的 `OnChange` 在撤销/重做时也会触发。项目现有信号绑定与原生样式不受影响。
- 弹窗与列表：窄窗口内的 `Dialog` 面板保持在窗口内、虚拟列表按 LIS 对账、列表取整后仍可增长等均为框架内部修复和性能优化，无需修改业务代码。
- 其余为编辑器、富文本、终端、平台与性能修复，本项目未直接依赖相关行为。

## 三、迁移预览核对

`go tool mygo migrate-ui .` 预览报告 11 个文件、21 条 TODO，内容均为已使用信号绑定控件仍被按旧式指针参数提示，或视图构建期的 `if` 分支（由 `Dynamic` 按信号重建），没有新的 beta.17 API 破坏；未执行 `-write`，也不写 `TODO(mygo 1.0)` 注释。

## 四、测试更新与验证

全量门禁 `FORCE=1 bash scripts/check.sh` 通过：static、build、vet、test、race、`go tool mygo vet .` 全绿（`internal/app` 952 个测试分 6 片，77 秒）。

同步更新的旧断言与基线：

- 移除已取消的树形切换测试，改为校验请求体与响应字段保留源文本编辑器且无树形开关：`json_tree_test.go`。
- 响应字段分段测试改为「响应数据 / 响应头」两段，并校验字段表格固定在响应数据输入框下方：`signal_controls_test.go`。
- 打开请求的默认页、响应字段派生与二进制拒绝用例改为校验 `RespDoc.Params` 与默认分段 0：`mcp_respdoc_test.go`、`derive_defaults_test.go`。
- 字段表交互与列宽测试改用 1440×900 / 1440×1000 窗口，保证字段表位于可见区域：`form_cells_test.go`、`table_resize_test.go`。
- 重建 10 张截图基线并人工查看：`env-compact-dark`、`overview-compact-dark`、`history-compact-{light,dark}`、`history-wide-{light,dark}`、`history-batch-compact-{light,dark}`、`history-batch-wide-{light,dark}`。
