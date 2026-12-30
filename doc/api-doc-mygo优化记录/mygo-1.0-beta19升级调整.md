# mygo 1.0 beta.19 升级调整

> 日期：2026-12-30
> 基线：`github.com/egoist/mygo v1.0.0-beta.18`
> 现用版本：`github.com/egoist/mygo v1.0.0-beta.19`
> 范围：`api-doc-mygo` 的依赖、URL 补全与更新检查启动路径

`go.mod` 改为 `v1.0.0-beta.19`，`go.sum` 同步更新。`go build ./...`、`go vet ./...`、`go tool mygo vet .` 通过。

## 一、破坏性变更与对照结论

| 变更 | 内容 | 本项目情况 |
|---|---|---|
| `ui.FindBar` 返回值 | 改为返回 `*FindBarElement`，新增 `Style` 与 `Focus` | 项目未使用 `ui.FindBar`；响应区查找条是自定义控件，自带范围/大小写/正则选项，无法直接替换，未改 |
| `ui.TimeInput` 返回值 | 改为返回 `*TimeInputElement`，新增分段/分隔样式与 `Focus` | 全仓未使用 `TimeInput`，无影响 |

## 二、采用的新能力

- **`editor.Completion.Range`（LSP 补全按项指定替换范围）**：`internal/app/urlhighlight.go` 的 URL 变量补全用 `urlCompletionRange` 把替换范围延伸到已有 `{{name}}` 的闭合 `}}`。补全值仍自带 `}}`，因此在已有 `{{name}}` 内（光标处或名称中间）补全时会整体替换变量片段，不再变成 `{{name}}}}`。新增 `TestURLCompletionRangeIncludesClosingBraces`。
- **`mygo.Updater.JudgeStart`（启动早期判定，失败可回滚更新）**：`internal/app/main.go` 在单实例锁之后、加载集合与设置之前调用。没有更新配置的开发构建和普通构建下为空操作；带更新通道的构建若在打开窗口前启动失败，下次启动可回退上一版本。

## 三、其余更新说明的核对

- 窗口隐藏时释放 GPU 渲染器与共享设备：项目关闭到托盘时窗口隐藏，自动受益，无需代码改动。
- 列表聚焦行向外部滚动容器滚动（`revealRect`）、表格/网格与 Windows/macOS/Linux 平台修复、终端/编辑器/视频修复：框架内部修复或本项目未使用的功能。
- 开发期新增「在 goroutine 上读写信号」日志：本项目生产代码的后台结果已走 `win.Update`/主线程执行；日志来自测试用 `apptest.Run` 的测试 goroutine，未改测试框架。
- 编辑器、终端、平台与配色等其余条目无业务代码适配项。

## 四、迁移预览

`go tool mygo migrate-ui .` 仍报告 12 个文件、21 条旧式提示（既有误报），没有 beta.19 新增的 API 破坏；未执行 `-write`。

## 五、验证

- 定向：`go test ./internal/app -run 'TestURLCompletion|TestURLHighlight|TestURLVariable|TestFindMatches|TestUpdate'` 通过。
- 全仓库：`go test ./... -count=1` 除既有 `TestSyncE2EDualDeviceScaffold`（缺少被忽略的 `.doc/ui_reference/demo-collection` 夹具）外全部通过；`internal/i18n`、`internal/store`、`internal/send`、`internal/mcp`、`internal/mermaid` 等包均通过。
- `go vet ./...`、`go tool mygo vet .` 无输出。
