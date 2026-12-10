# 第三方许可与资源清单

本文件是 `api-doc-mygo` 发布物的 NOTICE。发布时请同时保留各依赖自带的
LICENSE 文件；本文件只做索引，不替代原始许可证文本。

## 直接依赖

| 模块 | 版本 | 许可证 | 用途 |
|---|---:|---|---|
| `github.com/egoist/mygo` | v0.11.1 | MIT | 原生窗口、`ui` 组件、打包工具 |
| `github.com/leihenshang/api-doc-go-share` | v0.15.3 | MIT | 集合文件类型与编解码、同步线协议 |
| `gopkg.in/yaml.v3` | v3.0.1 | MIT / Apache-2.0（双许可） | YAML 读写 |
| `github.com/dop251/goja` | v0.0.0-20260926152631 | MIT | 请求前后置脚本的 JS 运行时 |
| `github.com/go-pdf/fpdf` | v0.9.0 | MIT | PDF 导出（嵌入 TrueType 字体） |
| `github.com/bufbuild/protocompile` | v0.14.1 | Apache-2.0 | gRPC 反射得到的 `.proto` 解析 |
| `golang.org/x/crypto` | v0.57.0 | BSD-3-Clause | PBKDF2（同步口令派生） |
| `golang.org/x/image` | v0.46.0 | BSD-3-Clause | 内置字体解析与缺字检测 |
| `golang.org/x/net` | v0.59.0 | BSD-3-Clause | WebSocket 客户端 |
| `google.golang.org/grpc` | v1.84.0 | Apache-2.0 | gRPC 一元/流式调用、反射 |
| `google.golang.org/protobuf` | v1.36.12 | BSD-3-Clause | protobuf 动态消息与 JSON 映射 |
| `modernc.org/sqlite` | v1.64.0 | BSD-3-Clause | 同步索引（纯 Go，无 CGO） |

## 主要传递依赖

以下模块随 MyGo 或 YAML 依赖引入，发布时应保留其 LICENSE：

| 模块 | 版本 | 许可证 |
|---|---:|---|
| `github.com/ProtonMail/go-crypto` | v1.4.1 | BSD-3-Clause |
| `github.com/cloudflare/circl` | v1.6.2 | BSD-3-Clause |
| `github.com/ebitengine/purego` | v0.11.1 | Apache-2.0 |
| `github.com/go-text/typesetting` | v0.3.5 | Unlicense OR BSD-3-Clause |
| `github.com/klauspost/compress` | v1.18.6 | BSD-3-Clause |
| `github.com/ulikunitz/xz` | v0.5.15 | BSD-3-Clause |
| `go.digitalxero.dev/rpm` | v0.3.4 | MIT |
| `golang.org/x/sys` | v0.48.0 | BSD-3-Clause |
| `golang.org/x/text` | v0.43.0 | BSD-3-Clause |

完整版本以 `go.mod` / `go.sum` 为准；新增依赖时同步更新本表。

## 嵌入资源

| 资源 | 来源/许可 |
|---|---|
| `resources/icon.png`、`resources/icon-dev.png` | 本项目应用图标 |
| `internal/app/resources/api-drawn.svg`、`internal/app/resources/app-icon.png`、`internal/app/resources/app-icon-dev.png` | 本项目品牌图标 |
| `internal/iconbutton/icons.go` 中的 SVG | 本项目内联图标，未嵌入 Lucide 或 dagre |
| 字体 | `internal/app/assets/HarmonyOS_Sans_SC_Regular.ttf`：HarmonyOS Sans SC，Copyright 2021 Huawei Device Co., Ltd.，按 HarmonyOS Sans Fonts License Agreement 随包嵌入；许可原文见 `internal/app/assets/HarmonyOS-Sans-LICENSE.txt` 与发布资源 `resources/HarmonyOS-Sans-LICENSE.txt`。字形数据与 Wails 客户端共用同一份 GB2312 子集（约 7600 字），未改动字形；仅从 WOFF2 还原为 TrueType 供 fpdf/MyGo 使用。 |

## 发布检查

- 产物目录同时包含本文件与依赖 LICENSE（至少 MyGo、share、yaml.v3、HarmonyOS Sans 字体许可）。
- 若将来嵌入 Lucide 图标、dagre 或字体，先在本表登记并附对应许可证。
- 不以“未修改源码”为由省略许可证文本。
