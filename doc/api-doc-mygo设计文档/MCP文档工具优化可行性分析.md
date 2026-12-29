# MCP 文档工具优化可行性分析

> 日期：2026-12-29
> 状态：分析完成；2026-12-29 已按规划实施，完成情况见文末「实施完成情况」。
> 依据：当前代码（`internal/app/mcp_tools_docs.go`、`mcp_tools_folder.go`、`mcp_tools_request.go`、`internal/store/docs.go`、`internal/store/history.go`、`internal/app/sync_pull.go` 等）。

## 结论

9 条都能落地，但价值和成本差别较大。先做第一批：列表摘要、自动新增或更新（`upsert_doc`）、批量导入（带只检查不写入的预览）、移动文档（`move_doc`）、按完整路径建目录；再做版本检查和链接检查；批次恢复成本最高，现有回收站和编辑记录已能覆盖大部分兜底需求，建议缓做。

| 建议 | 价值 | 成本 | 建议 |
|---|---|---|---|
| 1 移动文档 `move_doc` | 高 | 低（存储层已有） | 第一批，但要处理相对路径和同步 |
| 2 批量导入文档 | 高 | 中（照 `import_requests`） | 第一批 |
| 3 自动新增或更新 `upsert_doc` | 高 | 低 | 第一批 |
| 4 导入预览（新增/更新/移动/删除） | 中高 | 低中 | 第一批（先新增/更新/删除开关；移动规则要定） |
| 5 列表返回摘要 | 高 | 低 | 第一批（更新时间需现查或加载时记录） |
| 6 修改前版本检查 | 中高 | 低 | 第二批（依赖第 5 条的版本值） |
| 7 统一目录创建 | 中 | 中 | 第一批（存储层统一做） |
| 8 链接检查与自动改路径 | 中 | 中 | 第二批；先检查，自动改写可选；同时改图片相对路径 |
| 9 批次记录与恢复 | 中 | 高 | 缓做（第三批） |

## 现有代码里已经有的基础

- 文档的移动：存储层已有 `MoveDocFile`（界面拖拽文档就在用），保留文档编号（文首 `uid`）、正文和编辑记录（`UpdateEditHistoryRel` 把记录的相对路径改到新位置）；目标目录必须已存在，同名会报错。MCP 只是还没有对应工具。
- 请求的批量导入：`import_requests` 已支持一次最多 200 条、只检查不写入（`dryRun`）、单条失败不中断并逐条返回 `{index, action, id, error}`，整批结束后才重新载入一次集合；文档导入可以照这套做。
- 保存前的覆盖保护：`SaveDoc` 写盘前会比对加载时的整文件校验值和磁盘当前文件，外部程序改过文件会拒绝覆盖。但 MCP 客户端读到的版本没有被记住，两个客户端先后改同一篇文档时，后一个仍会直接覆盖前一个。
- 文档载入：集合加载时每篇文档的正文已经在内存里，`MDDoc` 只有整文件校验值 `DiskHash`，没有修改时间和字数。
- 同步：本地移动文档后推送会把新目录发给服务器；但拉取时已有文档只更新正文和排序号，不更新目录和名称，别的设备不会跟着移动。
- 目录创建：`create_doc`、`upsert_request`、`import_requests` 的 `folder` 能按路径建出缺失目录；`create_folder` 只能建一级且父目录必须已存在；`move_request` 和 `MoveDocFile` 要求目标目录已存在。
- 链接：应用预览没有接管链接点击（相对 `.md` 链接点不开），HTML 导出原样保留相对地址；没有检查或改写文档间链接的功能。图片插入时按文档所在目录算相对路径（如 `../assets/x.png`），移动文档不会改正文，图片也会断。

## 逐条评估

### 1. 移动文档（`move_doc`）

- 价值：高。现在只能新建再删旧的，文档编号、编辑记录、同步关系都会断。
- 做法：定位文档（沿用现有的按 id、编号、路径或名称查找）→ 确保目标目录存在（第 7 条）→ 调用 `MoveDocFile` → 重新载入集合并返回 `{id, path, folder}`；目标目录已有同名文档报错。它是写工具，自动带写开关、弹窗确认和审计。
- 要补的两件事：① 移动后正文里的相对链接和相对图片路径会失效，需要配合第 8 条修正；② 同步拉取目前不处理文档目录变化，本地移动在别的设备上不会生效。要决定是否支持；不支持就在工具说明里写清。
- 验收：移动后文档编号不变、编辑记录能接着看到旧版本、正文不丢；目标同名报错且原文件不动。

### 2. 批量导入文档（`import_docs`）

- 价值：高。一次调用处理多篇，减少确认次数与往返；失败项可按逐条结果重试。
- 做法：参数 `docs`（每项 `folder`、`name`、`content`，可带 `uid`）、`dryRun`、可选删除开关（见第 4 条）；限制条数（建议 50–100 条）并限制单次正文总大小，因为 MCP 的 HTTP 入口整个请求最多 4 MB（stdio 入口 16 MB）；逐条走 `upsert_doc` 的判断，单条失败不中断，每项返回 `{index, action, id, path, error}`，全部结束后统一重新载入集合一次；每篇写入仍经过 `SaveDoc`，保留磁盘比对和编辑记录。
- 验收：一批里故意放一条非法路径和一条重名冲突，其余仍成功；`dryRun` 不写盘；重复提交同一批，第二次全为 `unchanged`。

### 3. 自动新增或更新（`upsert_doc`）

- 价值：高。调用方不用先查再决定调哪个接口。
- 规则（建议写进工具说明）：目标目录为空按集合根；在该目录内用文档显示名匹配（名称去掉首尾空格和 `.md` 后缀）。0 篇新建、1 篇更新、多篇报冲突并列出路径——文档显示名可以改得和文件名不同，同一目录可能出现多个同显示名的文档。正文完全相同返回 `unchanged`，不写盘、不记编辑历史。更新只替换正文，不改名称和目录；要换目录用 `move_doc`。目录不存在时按第 7 条创建。
- 验收：同名重复提交不新增文档；内容相同不产生新版本；多条同名返回冲突。

### 4. 导入预览（新增、更新、移动、删除清单）

- 价值：中高。批量导入前确认会改什么，避免重复和误删。
- 三段分开：
  - 新增、更新、跳过：直接复用 `upsert_doc` 的判断，成本最低。
  - 移动：先定规则。建议只在条目带 `uid`（文档编号）且该编号在别的目录找到时才算移动；只按名称匹配不到不自动当成移动，避免把别人同名的文档挪走。是否允许同一批把文档改名也一起做，待定。
  - 删除：默认不删；必须显式开关（例如 `deleteMissing: true`）并限定在指定目录内，预览单列删除清单，执行时移入回收站而不是直接删文件。
- 一个现有约束：`dryRun` 目前是写在写工具里的，服务端在进入工具之前就会要求写权限并弹确认，只读模式下也不可见。预览要能不弹确认、只读可用，建议预览做成只读工具（例如 `preview_doc_import`），或者让 `dryRun` 跳过确认（会改到服务端统一判断，需一并定权限和审计口径）。
- 验收：`dryRun` 返回四类标记和每项路径，不修改任何文件；删除开关关闭时永不出现删除项。

### 5. 列表摘要：更新时间、字数、内容校验值

- 价值：高。先看列表就能判断要不要读全文、要不要更新。
- 做法：`list_docs` 增加 `updatedAt`（文件最后修改时间，样式如 `2026-12-29T10:30:00+08:00`）、`words`（按字符数，中文一个汉字算一个，不算空白字符，规则写进说明）、`version`（正文内容校验值：对正文算 SHA-256，取结果前 16 个十六进制字符）。`get_doc` 也返回 `version`，供第 6 条用。校验值只算正文，不算文首头部信息；否则改名称、改目录、调顺序都会让校验值变化但内容没变。
- 成本：字数和校验值直接用内存里的正文计算；修改时间目前没存，建议在 `list_docs` 里按需查文件时间（多一次文件信息查询），或加载文档时记录；前者只影响列举调用，推荐前者，需在测试里确认批量场景开销可接受。
- 验收：内容不变重复调用，`version` 不变；只改名称或移动后 `version` 不变；`list_docs` 的 `updatedAt` 与文件修改时间一致。

### 6. 修改前版本检查

- 价值：中高。多个客户端或人和程序同时改一篇文档时，避免读到旧内容的人悄悄覆盖新内容。
- 做法：`update_doc` 增加可选参数 `expectedVersion`（`upsert_doc`、`import_docs` 可选支持）；服务端拿它和当前磁盘正文的版本比对，不同就拒绝写入，返回冲突错误（用 MCP 已有 `CONFLICT` 错误码），并带上当前版本和更新时间；一致才写。不传则保持现在的覆盖行为，兼容旧调用。`SaveDoc` 原有的整文件比对保留，防外部程序改文件。
- 边界：按正文版本比较，不按整文件；否则重命名或移动后会被误判为冲突。批量导入时哪些项要求版本检查需明确（建议逐项可选，不强制）。
- 验收：两个客户端都读旧版本，第一个写入成功，第二个带旧版本写入返回冲突且磁盘内容不变；不带版本号的调用行为不变。

### 7. 统一目录创建方式

- 价值：中。现在各工具对目录要求不一致，调用方要猜。
- 做法：在存储层做一个「按完整路径确保目录」的函数：拒绝 `..` 和非法路径段；逐级创建缺失目录；缺 `folder.yml` 的目录补写带编号（`uid`）的目录文件（同步按这个编号认目录）；同时更新内存里的分组树；返回目录路径与编号。`create_folder`、`create_doc`、`move_request`、`move_doc`、`import_docs` 都改走它。现有 `create_folder` 增加按完整路径创建（如新参数 `path`，或明确 `parent` 可为完整路径），已存在直接返回现有目录，不报「已存在」；若同名位置类型冲突再报错。
- 注意：补 `folder.yml` 会改变同步里的分组身份，已有同步测试需要覆盖；路径按整个集合根解析，避免相对路径歧义。
- 验收：一次传 `a/b/c` 能建出三级目录且每级都有 `folder.yml`；已存在的 `a/b` 再调一次直接返回原目录、不重复建；越界路径被拒。

### 8. 链接检查与移动后自动改路径

- 价值：中。批量导入、移动、归档之后容易留下坏链接；同时顺带解决移动后相对图片断掉的问题。
- 现状：应用预览没处理相对 `.md` 链接；导出 HTML 只原样输出地址；没有检查功能。图片路径是插入时按文档目录算好的相对路径，移动文档不会重算。
- 做法分两步：
  - 只读检查（建议工具 `check_doc_links`）：扫每篇正文里的 Markdown 链接和图片引用，跳过代码块和行内代码中的内容；只处理相对路径（去掉 `#锚点` 和 `?查询`），按来源文档所在目录解析，判断目标文档或图片是否在集合里存在；外部 `http(s):`、`mailto:` 等跳过。返回 `{source, link, target, reason}` 清单。带空格或尖括号写法的链接列入测试样例。
  - 自动改写（移动或导入时可选开启，例如 `fixLinks: true`，或先只返回改动清单确认）：移动文档后，把其他文档里指向它的相对链接改成新路径；同时修正被移动文档自己的相对图片路径；只改能解析到集合内已知文档或图片的链接，其余不动；改写会记编辑历史，批量改写后统一重新载入一次。目录改名或移动是否也一起改，待定。
- 难点：要正确跳过代码块、行内代码和转义字符，跨目录相对路径按 `/` 计算；需要固定样例测试。
- 验收：移动带图片和互链的两篇文档后，检查工具返回 0 条坏链；改写只改集合内可解析链接；代码块里的示例链接不被改。

### 9. 批次记录与恢复

- 价值：中。一次导入包含新增、更新、移动、删除时，想整体撤回或只重试失败项。
- 现状：单篇删除进回收站，可 `restore_trash`；每篇保存前的版本进编辑记录；批量导入逐条返回结果；没有批次记录。实际上失败项重新提交一次（内容相同会自动跳过）就能重试，删除也能从回收站恢复，所以整批恢复是锦上添花。
- 成本高的三个点：① 记录存哪：放集合里的隐藏目录会随集合走，但要在导出排除名单里补上，否则导出包会带上（现在排除名单是固定的几个名字）；放本机配置目录不污染集合，但换机器就没了，还要清理。② 恢复语义：批次之后又被改过的文档要提示还是直接覆盖；恢复本身要写编辑记录并更新同步待删清单；移动要移回原处且处理同名冲突。③ 失败重试要记录每项状态，避免重复执行成功项。
- 建议：缓做。如果要做，先做最小版：记批次号、每项动作、文件路径与恢复所需信息；支持按批次查看，再恢复「本批新建」和「本批更新」（更新用编辑记录快照），删除和移动的批量恢复后续补。批次恢复也提供只检查不写入的预览。
- 验收（最小版）：一批新增、更新、删除后能按批次号撤回；恢复前弹出受影响清单；后续改过的文档拒绝静默覆盖并给出原因。

## 需要先定下来的规则

1. 如何认同一篇文档：默认「目标目录 + 显示名」；带 `uid` 时以 `uid` 为准，是否允许顺带移动目录，待定。
2. 导入是否允许删除：默认永不删除；必须显式开关并限定目录；删除只进回收站。
3. 本地移动文档后，其他设备拉取是否跟着移动：支持则要处理本地未提交修改；不支持则工具说明写清。
4. 批次记录和链接自动改写的存储位置与开关范围：待定。

## 新增工具的改动成本

- 每增删一个 MCP 工具，要同步改 `mcpToolCount`（当前 41）、契约测试、面板文案和只读模式可见数量，以及工具描述的中英文词条；写工具自动具备写开关、写权限复查、确认弹窗与审计日志。
- 实际落地新增 7 个工具：`move_doc`、`upsert_doc`、`import_docs`、`preview_doc_import`（只读预览）、`check_doc_links`（只读检查）、`list_doc_batches`（只读列表）、`restore_doc_batch`；工具数从 41 增至 48。目录按完整路径创建收进 `create_folder` 与存储层；版本检查做成 `update_doc`、`upsert_doc`、`import_docs` 的可选参数。

## 建议实施顺序

- 第一批：5 列表摘要（含版本值）→ 3 `upsert_doc` → 2 批量导入加 4 预览（先做新增、更新、跳过和显式删除开关）→ 7 统一目录创建 → 1 `move_doc`（工具本身，同时修移动后的图片相对路径）。
- 第二批：6 版本检查 → 8 链接只读检查与可选自动改写 → 4 预览里的移动规则完善。
- 第三批：9 批次记录与最小恢复。

## 还能顺带解决

- 界面拖拽移动文档现在也会留下相对图片坏链，第 8 条的自动改写应同时覆盖界面移动，而不只是 MCP。
- `create_folder` 和 `create_doc` 对缺失目录处理不一致，第 7 条统一后消失。

## 实施完成情况（2026-12-29）

9 条建议均已实施。实现以文档里的规则为准；下面列出实际落地内容、与评估时的差异和测试。

| # | 建议 | 状态 | 落地内容 | 主要位置与测试 |
|---|---|---|---|---|
| 1 | 移动文档 `move_doc` | 已完成 | 工具按 id/编号/路径/名称定位文档，目标目录不存在时按路径创建；保留编号、正文与编辑记录；总是修正被移动文档自己的相对链接与图片路径；`fixLinks=true` 时同时修正其他文档里指向它的相对链接。界面拖拽移动文档也改走同一套修正逻辑。 | `mcp_tools_docs_batch.go`、`doc_links.go`、`view_tree_drag.go`；`TestMCPMoveDocFixesLinks`、`TestTreeMoveDocFixesLinks` |
| 2 | 批量导入文档 `import_docs` | 已完成 | `docs` 最多 100 篇；逐条返回 `{index, action, id, path, error}`，单条失败不中断；正文相同算 `unchanged` 不写盘；支持 `dryRun`、`fixLinks`、`deleteMissing` + `pruneFolder`；整批结束只重新载入一次集合并生成批次记录。 | `mcp_docs_ext.go`、`mcp_tools_docs_batch.go`；`TestMCPPreviewImportApplyAndRestoreBatch`、`TestMCPImportDocsMovesByUIDAndFixesLinks`、`TestMCPImportDocsPartialFailureAndDryRun` |
| 3 | 自动新增或更新 `upsert_doc` | 已完成 | 按「目标目录 + 文档显示名」匹配：0 篇新建、1 篇更新、多篇报 CONFLICT；更新只替换正文；正文相同返回 `unchanged`；支持 `dryRun`、`expectedVersion`；目录不存在按路径创建。 | `mcp_docs_ext.go`、`mcp_tools_docs_batch.go`；`TestMCPUpsertDoc` |
| 4 | 导入预览 | 已完成 | 新增只读工具 `preview_doc_import`（不要求写开关、不弹写确认，只读模式可见），与 `import_docs` 共用同一套判断，逐条列出 `created / updated / unchanged / moved / deleted` 与 `deletedItems`。移动只在条目带 `uid` 且该编号在别的目录时触发；删除默认关闭，必须 `deleteMissing=true` 且只删 `pruneFolder` 这一层文档，执行时进回收站。条目写错（例如缺 content）时，它点名的文档不会被 `deleteMissing` 误删。 | `mcp_docs_ext.go`、`mcp_tools_docs_batch.go`；`TestMCPPreviewImportApplyAndRestoreBatch`、`TestMCPImportDocsMovesByUIDAndFixesLinks` |
| 5 | 列表返回摘要 | 已完成 | `list_docs` 增加 `updatedAt`（文件最后修改时间）、`words`（非空白字符数）、`version`（正文 SHA-256 前 16 位十六进制）；`get_doc` 也返回这三项。校验值只算正文，改名或移动不变。 | `mcp_docs_ext.go`、`mcp_tools_docs.go`；`TestMCPListDocsSummaryAndVersion` |
| 6 | 修改前版本检查 | 已完成 | `update_doc`、`upsert_doc`、`import_docs` 条目支持 `expectedVersion`：与当前正文的 `version` 不一致时返回 `CONFLICT` 且不写入；不传时保持原覆盖行为；`SaveDoc` 原有的磁盘整文件比对保留。 | `mcp_docs_ext.go`、`mcp_tools_docs.go`、`mcp_tools_docs_batch.go`；`TestMCPUpdateDocVersionCheck`、`TestMCPUpsertDoc`、`TestMCPImportDocsPartialFailureAndDryRun` |
| 7 | 统一目录创建方式 | 已完成 | 存储层新增 `EnsureFolderPath`：拒绝 `..` 与非法段、逐级建目录、每级补写带 uid 的 `folder.yml`、同步更新内存分组树；已存在的目录直接复用。`create_folder` 支持 `path` 完整路径，`parent` 也可给不存在的完整路径；`create_doc`、`move_request`、`move_doc`、`import_docs` 以及 MCP 创建/导入请求都走它。 | `internal/store/collection_folder.go`、`collection_folder` 调用方；`TestMCPCreateFolderByPath` |
| 8 | 链接检查与自动改路径 | 已完成 | 只读工具 `check_doc_links` 检查相对链接与图片引用，跳过代码块、行内代码和外部链接，返回缺失与越出集合目录的条目；`move_doc` 总修正被移动文档自身链接与图片，`fixLinks=true` 同时修正其他文档；`import_docs` 的纯移动条目与 `fixLinks` 同理；界面拖拽移动已接入。目录改名/移动时的链接修正仍按原方案待定；未解析到集合内已知目标的链接不改。 | `doc_links.go`、`mcp_tools_docs_batch.go`；`TestMCPMoveDocFixesLinks`、`TestMCPImportDocsMovesByUIDAndFixesLinks`、`TestScanDocLinksSkipsCodeAndExternal`、`TestRewriteMovedDocLinksPreservesCodeAndExternals`、`TestCheckDocLinksReasons` |
| 9 | 批次记录与恢复 | 已完成 | `import_docs` 有实际变更时在集合内 `.mcp-batches/<批次号>.json` 记下每项动作与恢复所需信息（新建后的版本、更新前的正文、移动前后路径、删除的回收站条目；导出已排除该目录）。`list_doc_batches` 列出批次；`restore_doc_batch` 反向恢复新建（移入回收站）、更新（恢复原正文）、移动（移回原目录并修正链接）、删除（从回收站恢复），批次之后又被改过的文档跳过并给出原因；支持 `dryRun`。 | `mcp_doc_batches.go`、`mcp_tools_docs_batch.go`、`internal/store/export_raw.go`；`TestMCPPreviewImportApplyAndRestoreBatch`、`TestMCPRestoreBatchSkipsChangedDoc` |

### 实现说明

- 工具数从 41 增至 48，`mcpToolCount`、契约测试、面板文案与新增工具的标题/注解已同步；新增的只读工具在只读模式下可见，写工具仍走写开关、写权限复查、确认弹窗与审计日志。
- 与评估时的差别：预览单独做成只读工具 `preview_doc_import`，没有改服务端统一的写确认逻辑；批次记录放在集合内隐藏目录并加入导出排除名单；批次恢复实际覆盖了新建、更新、移动、删除四类（原最小版只要求新建和更新）。
- 仍然维持「待定」的只有：本地移动文档后，其他设备同步拉取是否跟随移动目录。当前拉取只更新正文和排序号，不改变已有文档的目录与名称；推送仍会把新目录发给服务器。
- 文档里的目标仍不包含：目录改名或目录移动后的链接修正、Markdown 引用式链接（`[id]: url`）与 HTML 链接的解析、代码块以外的行内 HTML 属性链接。

### 测试

- 新增测试文件：`internal/app/mcp_docs_enhanced_test.go`、`internal/app/doc_links_test.go`（覆盖上面表中各项）。
- 定向运行：`go test -race -count=1 -run 'TestMCP(...)|TestTreeMoveDocFixesLinks|TestScanDocLinks...|TestRewriteMovedDocLinks...|TestCheckDocLinksReasons' ./internal/app` 通过。
- 全量：`FORCE=1 CROSS=1 bash scripts/check.sh` 中 static、build、vet、mygo vet、cross-build 通过；`internal/app` 中除两条与本次改动无关的既有失败外全部通过：
  - `TestSyncE2EDualDeviceScaffold`：缺少被忽略的本地参考目录 `.doc/ui_reference/demo-collection`。
  - `TestConcurrentCollectionSyncsRunInParallel`：race 阶段报同步绑定写信号的既有竞态。
  这两条已在干净 HEAD `417a80e` 上复跑确认同样失败，不是本次改动引入。
- 其它包（`internal/store`、`internal/i18n` 等）测试通过。
