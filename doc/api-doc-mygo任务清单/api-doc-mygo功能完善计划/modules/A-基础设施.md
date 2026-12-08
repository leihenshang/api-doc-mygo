# A 基础设施与依赖

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 11 项：已完成 11 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| A01 | 数据层与依赖策略 | 已完成 | `[已有]` share v0.15.3 + `internal/explorer` | P0 / — | 引入 share；explorer 统一文件读写；旧 `enabled` 归一化；ADR 记录 | ADR 通过；`go list` 可复现；现有测试不回归 | `internal/explorer`；`TestCollectionSavePreservesUnknownAndLegacyFields`；`GOWORK=off go test ./...` |
| A02 | 模块/工具链/GOWORK | 已完成 | `[已有]` Go 1.27.4；`GOWORK=off` | P0 / — | 保留独立 module；文档统一 `GOWORK=off` | 构建、测试、`mygo vet` 全绿 | `scripts/check.sh`（static/build/vet/test/e2e/race/mygo vet）；`TestDocsConsistency`；`GOWORK=off` 已写入 AGENTS.md |
| A03 | 设置持久化 | 已完成 | `[已有]` `internal/settings` + `settings.go` | P0 / A01 | 36 字段；原子写 0600；旧 session 一次性迁移 | 36 字段读写；旧 session 自动迁移；RT | `TestSaveLoadRoundTripAllFields`；`TestLoadAppSettingsMigratesSession`；`TestRememberWritesSettings` |
| A04 | 集合读写/变更服务 | 已完成 | `[已有]` explorer + `collection.go` | P0 / A01 | 统一文件读写；补移动动作；保留未知字段 | 新建/改名/移动/删除 RT；未知字段不丢 | `TestMoveRequestFileRoundTrip`；`TestCollectionSavePreservesUnknownAndLegacyFields` |
| A05 | 发送服务 | 已完成 | `[已有]` `client.go` + `httpclient.go` | P0 / A01 | body/认证/Cookie jar/代理/mTLS/重定向/流式回调 | httptest 覆盖 body/认证/Cookie/流式；错误可读 | `TestHTTPClientKeepsCookies`；`TestSendWithStreamChunks`；`TestAuthAndJSONBody` |
| A06 | 后台任务回写 | 已完成 | `[已有]` `internal/jobs` + `tabBySeq` | P0 / A05 | 并发队列；结果按 tab Seq 回写；失败进状态栏 | 发送不阻塞 UI；页签重排/关闭不串结果；race 通过 | `TestQueueRunsAndWaits`；`TestTabBySeqAfterReorderAndClose`；`go test -race ./...` |
| A07 | 图标/品牌 | 已完成 | `[已有]` `icons.go`、`internal/iconbutton`、`resources/` | P2 / A09 | [MyGo] SVG 路径/窗口/托盘共用；按钮 Label | 主要页面无缺图标；图标按钮有 Label | `TestIconButtonsRender`；`go test ./...` |
| A08 | 启动参数/面板入口 | 已完成 | `[已有]` `-panel mcp` | P2 / O | 保留现有参数；新增 MCP 启动入口与设置面板；非法面板报错 | 参数矩阵测试；未知参数报错 | `TestPanelArgumentMatrix`；`TestMCPPanelRendersAndCloses` |
| A09 | 构建/打包/应用标识 | 已完成 | `[已有]` `scripts/build-linux.sh`、Windows 脚本、`mygo.json` | P2 / A07 | Linux tar.gz/deb/rpm/PKGBUILD；`--version` 注入；应用标识改为 `com.leihenshang.apidocmygo` | Linux/Windows 产物可构建；版本/图标正确 | `bash scripts/build-linux.sh`；`bash scripts/build-windows.sh --no-installer --no-zip`；NOTICE 已入包 |
| A10 | 许可/第三方 | 已完成 | `[已有]` `THIRD_PARTY_NOTICES.md` | P2 / A01 | 记录直接/主要传递依赖、嵌入资源；未使用 Lucide/dagre | 发布物含 NOTICE；清单可核对 | `THIRD_PARTY_NOTICES.md` |
| A11 | UI/行为测试骨架 | 已完成 | `[已有]` 40+ 用例、`scripts/check.sh`、GitHub Actions | P0 / — | [MyGo] 分域测试；Tester 点击/输入/断言；统一门禁 | 新增功能至少 1 条 UI 用例；门禁在 CI | `bash scripts/check.sh`；`.github/workflows/check.yml` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
