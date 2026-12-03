# K 导入导出

[← 任务清单](../01-任务清单.md) ｜ [文档首页](../README.md)

> 共 11 项：已完成 9 ｜ 部分完成 2 ｜ 未开始 0
>
> 完成一项后，同时更新本表 `状态`/`证据`、`01-任务清单.md` 的汇总和 `08-进度记录.md`。

## 任务

| ID | 任务 | 状态 | 现状 | 优先级/依赖 | 实施方式 | 验收 | 证据 |
|---|---|---|---|---|---|---|---|
| K01 | Postman v1/v2 | 已完成 | `[已有]` Postman v2 导入 | P1 / A04/K06 | 解析 item/request/url/header/body/auth；脚本提示 | 请求数正确 | `TestImportPostmanAndDedup` |
| K02 | Insomnia | 已完成 | `[已有]` Insomnia v4 导入 | P1 / K06 | 解析 request/group/env；环境写入 environments | 环境/变量/请求可读 | `TestImportInsomnia` |
| K03 | OpenAPI JSON/YAML | 已完成 | `[已有]` OpenAPI JSON/YAML | P1 / K06 | paths/方法/query/header/请求体 example | 两种格式均可 | `TestImportOpenAPIAndExport` |
| K04 | Bruno `.bru` | 已完成 | `[已有]` `.bru` 文件/目录导入 | P1 / K06 | 解析 meta/get/headers/params/body/vars；保留 `~` 禁用 | 文件夹/变量/请求正确 | `TestParseBrunoAndImportDir` |
| K05 | OpenCollection/集合包 | 部分完成 | `[部分]` 目录包复制导入 | P1 / A04 | 校验 opencollection.yml 并复制整树；JSON 包、uid 重生成、docs 映射未做 | 导入后目录结构正确 | `TestImportCollectionPackageCopiesTree`；JSON/uid/docs 待补 |
| K06 | 导入落点/去重/提示 | 已完成 | `[已有]` 落点/去重 | P1 / C09 | 目标分组；同名 `-2`；不覆盖 | 不覆盖已有文件 | `TestImportPostmanAndDedup` |
| K07 | 导出 Markdown | 已完成 | `[已有]` Markdown 导出 | P1 / H13 | 请求/字段/头/文档；表格转义 | 文件可读；范围正确 | `TestImportOpenAPIAndExport` |
| K08 | 导出单文件 HTML | 已完成 | `[已有]` 单文件 HTML | P1 / K07 | Markdown 转义包裹单文件 | 可离线打开 | `runExport`；`TestImportOpenAPIAndExport` |
| K09 | 导出 OpenAPI/集合包 | 已完成 | `[已有]` OpenAPI 3 导出 | P1 / A04 | paths/method/summary/query 参数 | 导入导出往返 | `TestImportOpenAPIAndExport` |
| K10 | cURL/代码生成 | 已完成 | `[已有]` cURL/代码生成复用 | P1 / E16 | 见 E16/E17；导入导出面板可调用 | 与请求草稿一致 | `TestCurlRoundTrip`；`codeSnippet` |
| K11 | 导出范围树/计数 | 部分完成 | `[部分]` 导出当前集合 | P1 / K07 | 显示请求/文档计数；树勾选未做 | 未勾选不出现 | `runExport`；范围仍为全集合 |

## 备注

- 实施前先读 `02-架构与决策.md`、`03-页面与样式.md`、`05-验收标准.md`。
- `证据` 填测试命令、测试文件、截图路径或提交号，不要只写“已完成”。
