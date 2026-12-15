# 缺陷复盘：响应区、表格列、gRPC 入口、MCP 与另存为

> 2026-12-08 补记（12-09 更正树行菜单、12-10 复核）。每条按「现象 → 根因 → 改法 → 验证」压缩，
> 稳定规则已回填 [`README.md`](README.md) 与 [`硬规则.md`](硬规则.md)。

## 响应区

- **入口分散**：示例切换、复制/查找挤在状态行，分段下方还有工具行。改为状态行只放结果 + 示例开关，
  动作移到分段行尾；工具行只留原文开关和折叠。动作保持 `iconbuttonGhost` 28×28 和可访问名。
  `TestResponseChromePlacement`。
- **未发送就显示文档样例**：`tab.Res == nil` 时曾分支到 `responseSampleView`。删掉该分支，
  只显示「尚未发送」空态；样例仍在「响应字段」分段编辑。`TestResponseSampleHiddenBeforeSending`。
- **关掉再打开看不到历史响应**：示例菜单只读 `Req.Examples`。用 `recentResponsesFor(tab, 8)`
  按 `ReqID + Root` 取最近 8 条历史；无示例时按钮显示「响应历史」。`TestUnsentResponseHistorySwitcher`。
- **切换示例后发送仍标着旧示例**：`send()` 只重置 `Res`。发送前清空 `exampleName/exampleUID`。
  `TestSendClearsResponseSelection`。

## 证书校验

- **全局忽略证书后请求仍按校验处理**：`InsecureSSL` 原是 `bool`，`false` 无法区分「显式不忽略」和
  「跟随全局」。改成 `*bool`：`nil` 跟随全局、`true` 忽略；老文件 `false` 按跟随全局。
  HTTPS/SSE 用共享客户端，WSS 在发送时解析全局值。`TestRequestInsecureSSLFollowsGlobal` 等三条。

## 表格列

- **只有名称列能拖、表头竖线对不上**：表头用一条 `ui.Split`，表体用 `Row + Gap(8)`，两套布局差 7 DIP。
  改为共用 `tableCols(c, widths, cols, 0, cell)`：第 i 个分隔条就是第 i 条列边界。列规格用
  `tableCol{slot, def, pct, min}`，`pct` 列随窗口等比收缩；最后一列不设宽度吃掉剩余空间。
  `SplitLimits` 最小值 50–60 起。`TestFieldTableEveryColumnResizes`、`TestKVTableValueColumnResizes`、
  `TestResponseFieldTableResizesAndAligns`、`TestFieldTableHeaderAlignsWithColumns`。
- **列分隔线不该常驻**：`tableHeadCell` 曾自画右边框。去掉边框，边界交给 split：`SplitGap(0)` 时
  静止无竖线，指针进入 6 DIP 把手才由 `handle.Draw` 画 accent 线。`TestColumnRuleShowsOnlyOnHover`。

## gRPC 与入口

- **只能手填 Service/Method**：面板加「导入 .proto」，复制到集合 `protos/`、保存相对路径、
  用 `grpcx.Load` 列方法并自动填第一个；只复制主 proto，额外 import 目录仍需手填。
  `TestImportProtoFillsGRPCMethod`。
- **新建协议入口缺一处就「这里能建、那里不能建」**：标签 `+`、集合右键、分组右键、命令面板、概览页
  统一支持 HTTP/gRPC/WebSocket/SSE；`newScratchKind`/`newRequestInFolderKind` 统一处理；
  角标用 gRPC/WS/SSE，不要落回 `GET`。`TestTabAddCreatesGRPCRequest` 等四条。
- **树行菜单**（12-09 更正）：改用 `PopoverMenuButton` + `app.treeMenuOpen`，`···` 节点常驻、
  隐藏时 `Opacity(0).IgnoreInput(true)`；点击前置 `hoverRow`。见 `硬规则.md` 与
  `优化记录/可行性分析/界面交互可行性分析已实施.md` §2。

## 门禁与文档

- **基线纪律**：compact 对布局最敏感，改一处可能牵动 20+ 张。先跑一遍拿失败列表，只更新失败项，
  其余 `git checkout` 还原；更新后看一张 light、一张 dark、一张 compact，再跑全量 `go test ./...`。
- **文档一致性**：改 `T()` 文案同步 `locale_en.go`；任务进度同步任务表、模块表、`08-进度记录.md`
  （`docgate_test.go` 校验数字一致）；一次性调查回填本手册，不新建 md。
- **门禁曾静默失效**：`static.sh` 的 import direction 正则写成 `'internal/(...)$ '`，`$` 后接空格永不命中，
  自加入起从未拦过反向依赖。改为行首锚定 `'^api-doc-mygo/internal/(model|store|send|i18n) '` 并补两条新边界。
  教训：写「不许 X」的检查后要造一个 X 确认拦截，**脚本通过不等于门禁有效**。

## MCP

- **写入成功但下一次读不到**（两个缺陷叠加）：`LoadFolder` 把分组内 `README.md` 无条件当仓库说明跳过，
  而 `CreateDoc` 允许同名；递归时又把父目录当集合根，二级以下 ID 丢第一段。
  改法：只有没有 `uid` frontmatter 的 README 才隐藏；`LoadFolder` 显式传集合根；
  `mcpReload` 用 `mygo.RunOnMain` 同步重载。`TestNestedFolderIDsStayRootRelative` 等三条。
- **反复导入同一份清单堆出重复接口**：新增 `upsert_request`/`import_requests`，身份 = 目录 + 方法 + URL。
  0 条建、1 条改、多条报错列候选（不猜）；内容一致返回 `unchanged` 不写盘；≤200 条，单条失败不中断整批。
  工具数 40 → 42。`TestMCPUpsertCreatesThenUpdates` 等四条。
- **写了响应字段但 UI 的「响应字段」是空的**：`fields` 写的是 `http.body.fields`（请求体字段表），
  UI 响应字段读 `respdoc.params`。改法：`fields` 描述改为「请求体字段表」；新增 `response` 对象读写
  `respdoc`，`get_request` 始终返回该键；打开请求默认落到有内容的分页。
  `TestMCPBodyFieldsAndResponseFieldsAreSeparate` 等。

## 另存为

- **示例集合请求 Ctrl+S 只提示「只能另存为」却不开窗**：旧判断只看 `Req.ID == ""`，
  示例集合 ID 非空但 `Dir == ""`。改法：`needsSaveAs` 判 ID 为空**或**集合无目录；弹窗补集合与分组
  两个下拉（只列有目录的集合）；ID 用相对集合根的完整路径，同名自动加序号；保存后清错、重载、
  把页签带到目标集合。`TestSaveShortcutOnDemoRequestOpensSaveAs` 等五条。
