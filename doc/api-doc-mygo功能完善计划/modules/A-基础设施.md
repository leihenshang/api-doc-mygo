# A 基础设施与依赖

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 11 项：已完成 4 ｜ 部分完成 6 ｜ 未开始 1
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| A01 | 数据层与依赖策略 | 已完成 | `[已有]` share v0.15.3 + `internal/explorer` | P0 / — | 引入 share；explorer 统一文件读写；旧 `enabled` 归一化；ADR 记录 | ADR 通过；`go list` 可复现；现有测试不回归 | `internal/explorer`；`TestCollectionSavePreservesUnknownAndLegacyFields`；`GOWORK=off go test ./...` |
| A02 | 模块/工具链/GOWORK | 已完成 | `[已有]` Go 1.27.4；`GOWORK=off` | P0 / — | 保留独立 module；文档统一 `GOWORK=off` | 构建、测试、`mygo vet` 全绿 | 基线 |
| A03 | 设置持久化 | 已完成 | `[已有]` `internal/settings` + `settings.go` | P0 / A01 | 36 字段；原子写 0600；旧 session 一次性迁移 | 36 字段读写；旧 session 自动迁移；RT | `TestSaveLoadRoundTripAllFields`；`TestLoadAppSettingsMigratesSession`；`TestRememberWritesSettings` |
| A04 | 集合读写/变更服务 | 已完成 | `[已有]` explorer + `collection.go` | P0 / A01 | 统一文件读写；补移动动作；保留未知字段 | 新建/改名/移动/删除 RT；未知字段不丢 | `TestMoveRequestFileRoundTrip`；`TestCollectionSavePreservesUnknownAndLegacyFields` |
| A05 | 发送服务 | 部分完成 | `[部分]` `client.go` + `httpclient.go` | P0 / A01 | 已补共享 Cookie jar、代理、mTLS、重定向；流式待 N 系列 | httptest 覆盖 body/认证/Cookie；错误可读 | `TestHTTPClientKeepsCookies`；`TestHTTPClientRedirectAndProxySettings` |
| A06 | 后台任务回写 | 部分完成 | `[部分]` `send` goroutine + `win.Update` | P0 / A05 | 统一 job/queue；结果按 tab id 回写；失败进状态栏 | 发送/导入/Runner/MCP 不阻塞 UI；race 通过 | 基线已有部分 |
| A07 | 图标/品牌 | 部分完成 | `[部分]` `icons.go`、`internal/iconbutton`、`native_experiment.go` | P2 / A09 | [MyGo] 移植 SVG 路径；窗口/托盘/打包共用 | 主要页面无缺图标；图标按钮有 Label | 基线已有部分 |
| A08 | 启动参数/面板入口 | 部分完成 | `[部分]` 更多参数；无 `-panel` | P2 / O | 保留现有参数，补 `-panel mcp` | 参数矩阵测试；未知参数报错 | 基线已有部分 |
| A09 | 构建/打包/应用标识 | 部分完成 | `[部分]` Windows 脚本、`mygo.json`、`main.go` | P2 / A07 | [MyGo] 补 Linux deb/安装包、版本注入；应用标识/标题/可执行名对齐 | Linux/Windows 产物可启动；版本/图标正确 | 基线已有部分 |
| A10 | 许可/第三方 | 未开始 | `[缺]` | P2 / A01 | 记录依赖、嵌入资源、Lucide/dagre/share 许可 | 发布物含 LICENSE/NOTICE；清单可核对 | — |
| A11 | UI/行为测试骨架 | 部分完成 | `[部分]` 40+ 用例 | P0 / — | [MyGo] 建立每域测试文件；Tester 点击/输入/断言模型 | 新增功能至少 1 条 UI 用例；门禁在 CI | 基线已有部分 |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
