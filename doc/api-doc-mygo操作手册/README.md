# api-doc-mygo 操作手册

> 给在本仓库工作的人和 AI：怎么做、不能怎么做、为什么。
> 开工前读本页；被纠正或返工后，把结论写进当天 `YYYYMMDD.md`，稳定规则回填本页。

## 1. 开工前（5 分钟）

1. `git status --short`、`git log -5 --oneline`：看清上一轮改动，别覆盖未提交内容。
2. 读根 `AGENTS.md`，动代码前过一遍 [`硬规则.md`](硬规则.md) 里相关的几节；涉及界面再读
   `ui设计/` 的 `01`（弹窗）和 `02`（基线），以及 `.agents/skills/mygo-maintenance/SKILL.md`；
   代码落点看 `代码结构规范.md`，查上游 API 看 [`上游资料与skills.md`](上游资料与skills.md)。
3. 翻本目录最新的 `YYYYMMDD.md`（最近踩过的坑）；需求有歧义先看源码与测试，再问，不猜。
4. 事实优先级：**源码 > 测试 > 规格文档 > 注释 > 记忆**。文档与代码冲突时先查源码。

## 2. 门禁

细节见 [`门禁与检查.md`](门禁与检查.md)。`bash scripts/check.sh` 按内容戳分两组跑，改了什么查什么：

| 组 | 查什么 | 重跑条件 |
|---|---|---|
| static | gofmt、遗留标记、import 方向、900 行上限、根目录只放入口、i18n、文档数字 | 任一被跟踪文件变化（含文档） |
| go | build、vet、test（含 E2E 与截图基线）、race、mygo vet | Go 源码 / go.mod / testdata / scripts 变化 |

- 日常 `bash scripts/check.sh`；发布前 / CI / 刚 clone 用 `FORCE=1 bash scripts/check.sh`。
- `SKIP_RACE=1` 是显式降级：不写 go 戳，下次会补跑。
- 内循环 `bash scripts/focus.sh <模式>`（≈4–12s）**不是完成判定**，提交前必须跑全量。

只有**同时**满足四条才可用 `focus.sh` 代替全量：① 总改动 ≤ 30 行且只碰 1 个包；② 不改 `T("…")` 文案；
③ 不碰渲染路径与主题令牌（`view_*.go` 布局、`styles/`、`ui_metrics.go`）；
④ 不碰跨包契约（`internal/model`、`internal/settings`、集合格式与 share 类型）。
任一不满足就跑 `bash scripts/check.sh`。判据是「能影响到什么」，不是行数。

## 3. 代码落点

```text
main.go             只调用 internal/app.Main
internal/app         UI 单包：app/tab、view_*、dialogs_*、动作
internal/model      无 UI 的领域值
internal/store      集合/文档/环境/示例/导入导出的磁盘读写
internal/send       HTTP/SSE/WebSocket、变量替换、断言
internal/grpcx      gRPC 传输与 proto 编译
internal/i18n       中英词条
internal/explorer   集合磁盘格式与未知字段保留
internal/settings   设置字段、路径、原子写
```

硬约束：根目录只放 `main.go` 和根级测试；`internal/app` 保持单包；
`model/store/send/i18n` 不 import `internal/app`；单文件 ≤ 900 行（先拆文件，不先拆包）；
新文件用域前缀（`app_`/`view_`/`dialogs_`/`sync_`/`mcp_`），不用 `utils/common/helpers/misc`。

新功能落点顺序：model → store → `view_xxx.go` → `app_actions.go` → `dialogs_xxx.go` → 同包测试 → 同步文档索引。

## 4. UI 改动

- **先定事实**：截图里的控件回源码查 Label、绑定字段、取值范围；无标签控件查 `view_*`/`dialogs_*`，不按位置猜。
  涉及布局先看几何测试和 golden，分清契约与实现细节。
- **原生 UI 不是 Web**：单位是 DIP，颜色/边框/圆角用 `c.Theme()` token；不把 HTML/CSS 直译成 Go DSL。
  跨帧只存 app/tab 字段、`ui.Handle`、`Context.Services()`；跨帧身份用 `c.Key(...)` 或 `.Bind(&handle)`。
  交互元素必须有 `Label(...)`，它既是无障碍名称也是 `ui.Tester` 的查找键。
- **菜单与浮层**：树行 `···` 用 `PopoverMenuButton` + `app.treeMenuOpen` 记录开合；节点常驻，隐藏时
  `Opacity(0).IgnoreInput(true)`，不要 hover 时销毁宿主。系统菜单不上报开合状态，不能用来驱动行底色。
  新增协议入口要五处齐：标签栏 `+`、集合右键、分组右键、命令面板、概览页。
- **测试三层**：语义（字段/文案/显隐）、几何（相对位置与对齐，不写死绝对 px）、像素（golden）。
  顺序：语义 → 几何 → 人工看 PNG → 再生成基线；只更新受影响的基线，不全部重建。
- **i18n**：改 `T()` 文案必须同步 `internal/i18n/locale_en.go`；两个门禁扫全模块，不是只扫 `internal/app`。

## 5. 数据与协议红线

- **落盘单一真源**：读写集中在 `internal/store` 与 `internal/explorer`；改字段读写同改，补 round-trip 与未知字段保留测试；
  同步 payload、导入导出、MCP 是否需要同步字段一并检查。
- **页签与异步**：状态只在主线程改；发送在 goroutine，结果经 `a.win.Update(...)` 回主线程；
  `a.win == nil`（Tester）时内联执行，否则测试观察不到结果；结果按 `tab.Seq` 回写。
- **变量与证书**：替换优先级 请求 > 环境 > 全局；`InsecureSSL` 是 `*bool`（`nil` 跟随全局），
  老值 `false` 按跟随全局处理；别因全局为 true 就给每个 HTTP 请求换 per-request transport（会丢代理/mTLS）。
  环境变量的编辑**会写盘**：`store.SaveEnvironment` 写 `environments/<环境>.yml`，敏感值加密写
  `<环境>.secrets.yml`（无敏感值时删掉），加载时只读合入；本项目没有 `environment.set/remove` 工具。
- **gRPC / 流式**：proto 只复制主文件到集合 `protos/`，保存相对路径；gRPC 没有 HTTP URL，生成的是 Target + Service/Method。
- **另存为**：判断「有没有落盘位置」用 `needsSaveAs`：ID 为空**或**当前集合没有目录；示例集合请求 ID 非空但无目录，
  Ctrl+S 必须开「另存为」。ID 用相对集合根的完整路径，保存后重载目标集合并把页签带过去。

## 6. 常见任务配方

| 任务 | 顺序 |
|---|---|
| 新增请求类型入口 | `newScratchKind`/`newRequestInFolderKind` 统一名称与落盘；五处入口补齐；标签角标别落回 `GET`；补四条测试 |
| 新表格列 | 列宽状态放 `tab.tableWidths`；表头表体共用 `tableCols`；最后一列吃剩余空间；`SplitLimits` 最小值 50–60 起；补拖动 + 表头对齐测试 |
| 改持久化字段 | model → store 读写 → round-trip → 同步/导入导出/MCP → `check.sh` |
| 改响应区 | 状态行只放结果与示例切换；分段行放正文/头/Cookie/断言 + 动作；未发送只显示空态；发送/切换示例时清旧选中态 |

## 7. 提交前检查

- [ ] `git status` 只包含本次改动；`gofmt` 已跑；`bash scripts/check.sh` 全绿
- [ ] 新增/删除的 `T()` 词条已同步；新增 UI 控件有 `Label`
- [ ] 改布局已人工看过 golden PNG，只更新受影响的基线
- [ ] 改持久化已补 round-trip；改共享状态已跑 `-race`
- [ ] 提交信息说明「改了什么 + 为什么」，不要只写「优化」

## 8. 禁止清单

- 禁止只跑单个测试就宣布完成；禁止为过测试删断言、放宽容差或全量重建 golden。
- 禁止 `internal/model/store/send/i18n` import `internal/app`；禁止把实现代码放回仓库根目录。
- 禁止绕过 `internal/explorer` 自己拼集合 YAML；禁止在文档页签直接解引用 `tab.Req`。
- 禁止把 `ui.Element`/`Parts` 存进 app 字段跨帧使用；禁止把 HTML/CSS 直接翻译成 MyGo DSL。
- 禁止未确认就删除用户数据、历史、草稿或回收站内容。
