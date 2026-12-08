# G 环境、变量与脚本

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 11 项：已完成 11 ｜ 部分完成 0 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| G01 | 环境 CRUD | 已完成 | `[已有]` 环境 CRUD | P0 / A04 | 新建/重命名/删除；主文件+secrets 同步；文件校验 | 文件与界面同步；RT | `TestEnvironmentCRUDAndSecretRoundTrip` |
| G02 | 变量表 | 已完成 | `[已有]` 可编辑变量表 | P0 / G01 | 启用/名称/值/敏感/上下移/删除；敏感值默认打码 | 保存/重开一致 | `envDialog`；`TestEnvironmentCRUDAndSecretRoundTrip` |
| G03 | 敏感值加密 | 已完成 | `[已有]` AES-256-GCM 敏感值 | P1 / A03 | `seal:v1:` 前缀；配置目录 0600 密钥；缺钥/错钥提示 | 密文可解；换机提示 | `internal/secretbox`；`TestSealRoundTripAndKeyMode`；`TestUnsealWithoutKey` |
| G04 | 环境持久化/每根 | 已完成 | `[已有]` 每根环境写入 settings | P0 / A03/C17 | 每根选择写入 settings；重启恢复 | 切根/重启不丢 | `settings_test.go`；`remember` |
| G05 | 请求级变量 | 已完成 | `[已有]` | P0 / E09 | 保留；覆盖环境 | 优先级正确 | `TestResolveEnvAndRequestVars`/`TestSendRejectsEmptyAndMissingVars` |
| G06 | 全局变量 | 已完成 | `[已有]` globals.yml 只读镜像 | P2 / P01 | 集合根 globals.yml 读取；底栏入口/环境弹窗只读展示 | 可查看；不可误写 | `TestGlobalsMirrorReadOnly` |
| G07 | 变量解析 | 已完成 | `[已有]` 递归解析 + 循环检测 | P0 / A05 | 值内二次解析；缺变量点名；循环不递归 | 嵌套/循环/缺失用例 | `TestNestedVariablesAndCycle` |
| G08 | URL 变量悬停 | 已完成 | `[已有]` 请求全段 chips → URL 局部高亮 | P1 / G07 | 只读当前选中环境：命中直接显示该值；缺失用 `TokenInvalid` 标红，悬停提示「未匹配到变量」 | 不展示请求/全局变量来源；未匹配可见 | `TestURLVariableHover`/`TestURLVariableTokensMarkMissingAsInvalid` |
| G09 | goja 脚本引擎 | 已完成 | `[已有]` goja 引擎 | P1 / A05 | `bru.*`、5s 中断、前后脚本 | 前后脚本/超时/异常测试 | `internal/scripts`；`TestRunTimeout`；`TestPreScriptAndJSAssertion` |
| G10 | 断言引擎 | 已完成 | `[已有]` JS 断言 | P1 / G09 | 已知表达式直判；其余 goja `response.*`；失败明细 | 断言语义符合规范 | `TestPreScriptAndJSAssertion` |
| G11 | 环境文件往返 | 已完成 | `[已有]` 环境文件往返 | P0 / A04 | 保留未知顶层字段；secret 合并；主文件不写密文 | RT：只改目标字段 | `TestEnvironmentCRUDAndSecretRoundTrip` |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
