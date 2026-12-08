# 使用手册

`api-doc-mygo` 的**怎么用**：安装运行、命令行参数、Mock、Mermaid 支持的语法子集、集合目录格式、
快捷键与界面速览。**项目做什么、为什么这么做**看 [`../README.md`](../README.md) 与
[`../api-doc-mygo设计文档/`](../api-doc-mygo设计文档/)；**AI 该怎么干活**看
[`../api-doc-mygo操作手册/`](../api-doc-mygo操作手册/)。

## 目录

| 文件 | 内容 |
|---|---|
| [运行与构建.md](运行与构建.md) | 前置版本、`go run`、`mygo dev/build`、命令行参数表、打包 |
| [集合目录格式.md](集合目录格式.md) | 目录结构、请求文件 YAML、环境与密文 |
| [内置Mock.md](内置Mock.md) | 示例集合的路由表、启停方式 |
| [Mermaid支持范围.md](Mermaid支持范围.md) | 支持的语法子集、明确不支持的写法 |
| [界面与快捷键.md](界面与快捷键.md) | 顶栏、集合树、页签、请求/响应区、状态栏、快捷键 |

## 一句话上手

```bash
go run .                              # 内置示例集合 + 本地 Mock
go run . -collection /path -env dev   # 打开磁盘集合
go tool mygo dev .                    # 热重载开发窗口
```
