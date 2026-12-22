# MyGo ↔ 服务端同步 E2E 测试用例

> 说明：本文是 2026-12-06 的历史记录。后续规则变化（拉取保留本地、界面删除传播等）后，
> 现行用例与断言以 [`同步与冲突处理-测试用例.md`](../同步与冲突处理-测试用例.md) 和
> `internal/app/sync_e2e_live_test.go` 为准：旧 S08「随后 pull 本地收敛」已改为冲突选边后收敛，
> 旧 S10「本地删除不推送」已改为界面删除传播并保留直接删文件的边界用例 S10b。

目标：本地启动 `api-doc-go/server`（SQLite、9090），用 MyGo 的真实同步引擎和真实的
`/api/sync/*` 协议跑完整流程，既看服务端 REST 数据，也看本地文件落盘结果。

## 环境

- 服务端：`/tmp/apidoc-server`，`PORT=9090`、`DB_DSN=/tmp/apidoc-sync-e2e/apidoc.db`、限流关闭
- 客户端：`api-doc-mygo` 的 `syncing.Client` + `app.runSync`（真实实现，不 mock）
- 本地集合：复制仓库内的 `demo-collection`（6 请求 / 1 文档 / dev 环境）
- 鉴权：超管登录拿 JWT 建项目 / PAT；同步走 PAT；REST 校验走 JWT

## 用例

| ID | 场景 | 步骤 | 期望 |
|---|---|---|---|
| S01 | 协议协商 | `GET /api/meta` | `sync_proto >= share/syncapi.Proto` |
| S02 | 空项目首次拉取 | 绑定后 pull | 无错误、Pulled=0、不改本地文件 |
| S03 | 首次推送 | push 本地全部请求/文档/变量/字段字典 | 服务端 REST 列表出现同名接口（方法/URL 一致）、文档、变量、字段映射 |
| S04 | 推送幂等 | 再 push 一次 | Pushed=0，服务端 revision 不变 |
| S05 | 服务端新建 → 本地 | REST 建接口 → pull | 本地集合新增同名请求，URL 一致 |
| S06 | 服务端修改 → 本地 | REST 改该接口 URL → pull | 本地同名请求 URL 更新 |
| S07 | 本地修改 → 服务端 | 改本地请求并保存 → push | 服务端列表 URL 更新 |
| S08 | 双方冲突 | 服务端改 A、本地改 A → 仅 push | 报告 Conflicts≥1；`.conflicts/<源>/` 有本地副本；服务端保留服务端版本；随后 pull 本地收敛 |
| S09 | 服务端删除 → 本地 | REST 删除文档 → pull | 本地文档文件消失 |
| S10 | 本地删除不推送 | 删除本地请求文件 → push | 服务端仍保留（已知限制：不推断 tombstone），结果记录在汇总里 |
| S11 | 变量与 secret | 推送 dev 环境 host/token | 服务端变量列表有 host/token；token 密文入库，不等于明文 |
| S12 | 字段字典 | 本地 `field_mappings.yml` → push | 服务端字段映射列表出现该行 |
| S13 | mirror 只拉 | 绑定改 mirror、本地修改后 runSync | 推送被跳过并报「镜像模式只拉不推」，服务端不变 |
| S14 | 关闭客户端写入 | 项目 `client_write_enabled=false`、本地修改后 push | 服务端返回 rejected，报告 Rejected≥1 |
| S15 | 错误 PAT | 绑定写入无效令牌 → pull | 请求失败，报告含服务端鉴权错误；恢复后可继续 |
| S16 | 回归 | `go test ./internal/app -run 'Sync'` 等既有单测 | 全部通过；图片资源等由 `doc_assets_test` 覆盖 |
| S17 | 响应示例多端 | 本地命名示例 push → 服务端 `/item/samples`；删除本地示例再 push；服务端新建示例 pull | 服务端示例名/状态/正文正确；删除后列表为空；服务端示例落回本地 |

## 判定

- S01–S15、S17 全部通过为「主流程通过」；S10 是已知限制，按「符合预期（不推送）」判定，但要在汇总中明示。
- 服务端「展示正确」以 REST 列表/详情为准（Web 端读同一套接口）；不只信同步快照。
- 每个用例失败时不影响后续：用独立项目，失败即记录并继续，最后汇总。

## 执行结果（2026-12-06 13:27）

服务端：`/tmp/apidoc-server`，临时 SQLite `/tmp/apidoc-sync-e2e/apidoc.db`，9090，限流关闭。
客户端：`SYNC_E2E=1 go test ./internal/app -run TestSyncE2ELiveServer -v`。

| ID | 结果 | 证据 |
|---|---|---|
| S01 | PASS | `sync_proto=1`，`CheckProtocol` 通过 |
| S02 | PASS | 空项目 pull：Pulled=0，无错误 |
| S03 | PASS | 服务端 REST：6 个接口（方法/URL 一致）、3 篇文档、2 个变量、字段字典 `data.id`；Pushed=17 |
| S04 | PASS | 第二次 push：Pushed=0 |
| S05 | PASS | 服务端新建接口 → pull 后本地出现同名请求 |
| S06 | PASS | 服务端改 URL → pull 后本地 URL 更新 |
| S07 | PASS | 本地改 URL → 服务端列表 URL 更新 |
| S08 | PASS | Conflicts=1，`.conflicts/<源>/` 有本地副本；pull 后本地收敛到服务端版本 |
| S09 | PASS | 服务端删文档 → pull 后本地文件消失 |
| S17 | PASS | 本地命名示例推送后服务端 `/item/samples` 可见；本地删除同步删除；服务端新建示例拉回本地 |
| S10 | PASS（已知限制） | 本地删请求文件后 push，服务端仍保留：不推断 tombstone |
| S11 | PASS | 服务端快照里 `token` 密文 ≠ 明文 `s3cret-e2e` |
| S12 | PASS | 服务端 `/field-mapping` 出现 `data.id` |
| S13 | PASS | mirror 模式 push 被跳过，服务端 URL 不变 |
| S14 | PASS | 关闭客户端写入后 Rejected=2，服务端未写入 |
| S15 | PASS | 错误 PAT 返回鉴权错误；换回后同步恢复 |
| S16 | PASS | `go test ./internal/app -run Sync` 全部通过（含文档资源单测） |

### 本轮发现并修复

1. **MyGo 不推分组**：请求带 `group_uid`，服务端因无分组返回 `parent_missing`，整个集合推不上去。
   已补 `pushGroups`（先于请求/文档推送，按父子顺序），文档也补 `group_uid`。
2. **op_id 恒定**：服务端 `sync_op` 以 `op_id` 为幂等键，MyGo 一直用 `<uid>:upsert`，第二次修改会被当作重试直接返回旧的 `ok`，修改静默丢失。
   已改为按内容版本生成 `api:.../group/doc/env/var/fm:...` 唯一 ID；重试同内容仍复用。
3. **冲突后游标前移**：push 返回 conflict 时仍把游标推到服务端最新，下一次 pull 会跳过冲突对应的服务端版本，本地永远收敛不了。
   已改为有冲突时不动游标，下一轮 pull 先应用服务端版本。
4. **`field_mappings.yml` 被当成请求**：根目录的字段字典被加载成名为 `field_mappings` 的请求并推成接口。
   加载器已排除该文件。
5. **服务端已修：`sync_op.op_id` 全局主键**。两个项目推送同一 op_id 时，后一个项目会命中缓存而不落库。服务端迁移 `0025_sync_op_project_scope` 改为 `(project_id, op_id)` 复合主键，并新增 `TestSyncPushSameOpIDDifferentProjects`；E2E 已对修复后的服务端重跑通过。
6. **设计口径：一个集合只绑一个项目**。因此服务端 `ext_uid` 全局唯一是预期行为，不做项目隔离；MyGo 已拒绝给已绑定集合再加第二个项目，换绑必须先解绑。E2E 每次随机 UID 只是为了让重复运行的项目彼此独立。
7. **响应示例已接入同步**：`example` 类型按 `(api_uid, 示例 uid)` 推送/拉取/删除；默认示例标记只存本地 `default` 文件，不随同步覆盖。服务端没有 example 的 headers/note 字段，拉回时保留本地这两项。
8. **已知限制**：本地删除请求/文档不传播（不推断 tombstone），服务端保留原数据；示例删除则会显式推送。
