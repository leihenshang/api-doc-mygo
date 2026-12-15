# MCP 写操作的重载成本与并发丢更新

> 背景：一次真实 MCP 使用反馈里提到「多次调用等了 20–30 秒」。查下来服务端并不慢
> （294 次调用只有 1 次超过 500ms），但排查过程暴露了两个真实问题：
> **全量重载的成本**，以及**用指针比较定位集合导致的静默丢更新**。
> 本文记录实测数据、已做的修复，以及两个评估后未采用的方案。

## 1. 现象与澄清

审计日志（`%AppData%/api-doc-mygo/mcp-audit.jsonl`，294 条）按工具统计耗时：

| 工具 | 次数 | 总计 ms | 最大 ms | 中位 ms |
|---|---|---|---|---|
| `get_request` | 133 | 3 | 1 | 0 |
| `list_requests` | 34 | 2 | 2 | 0 |
| `update_request` | 16 | 608 | 68 | 49 |
| `create_doc` | 8 | 2700 | 2389 | 31 |
| `import_requests` | 3 | 75 | 72 | 3 |

**服务端累计执行约 3.6 秒，294 次里只有 1 次超过 500ms。** 所以那 20–30 秒不在
工具执行里。排查过程中定位到两个更值得处理的点，与「慢」不是同一件事。

## 2. 问题一：每次写操作同步全量重扫

22 个写工具都在返回前调 `a.mcpReload(c)`：

```
MCP HTTP goroutine
  → tool.Handler
      → 写文件
      → mcpReload → mygo.RunOnMain(阻塞)
                       → reloadCollection → store.LoadCollection（全量）
                       → refreshTabsAfterMCP
```

`mygo.RunOnMain` 内部 `<-done` 等待（`mygo/loop.go`），所以 HTTP goroutine 会
一直阻塞到 UI 主线程把这轮重载跑完。这段同步是刻意的——注释写着「写工具返回后调用方
通常立刻回读，异步会出现刚创建却查不到」——但代价是整库重扫。

`LoadCollection` 没有任何缓存，对 1000 个请求的集合大约是：读文件 2000 次（正文 +
算 DiskHash）、YAML 解析 3000+ 次、`ReadDir` 21 次，另外 manifest 与 `folder.yml`
各被读两遍（`LoadCollection` 与 `LoadCollectionScope` / `LoadFolderScope` 各一次）。

**实测（本机，`TestLargeCollectionStaysResponsive`）**：`load 1000 requests: 13.98s`。
`perf_test.go` 的注释另记了两个历史值 5.8s / 14.1s，波动来自 Windows 杀毒过滤驱动。

放大因素：

- **并发写排队**：`RunOnMain` 是主线程 FIFO，N 个写请求 = N 次全量扫描，延迟线性叠加。
- **watcher 再扫一遍**：写文件本身触发文件监听，300ms 防抖后 `reloadCollectionQuiet`
  又一次全量。一次写 = 1 次阻塞全量 + 1 次异步全量。
- **主线程可能正忙**：重载排在主线程队列里，如果正在渲染 1000 行的树（单帧预算 900ms）
  或开着模态，等待进一步叠加。

## 3. 问题二：指针比较定位集合，并发时静默丢更新

`reloadCollection` 用指针相等找要替换的槽位：

```go
for i, existing := range a.collections {
    if existing == col { a.collections[i] = nc; break }
}
```

并发两个写请求时：第一个重载把 `a.collections[0]` 换成新对象，第二个请求手里还是
**旧指针**，`existing == col` 不成立 → 新树被静默丢弃，`break` 都没进。客户端随后
回读拿到旧数据，可能重试，进一步放大延迟。

同型代码另有两处：`closeCollection`（重载后关集合会静默不关）与
`reloadCollectionQuiet`（拉取结果被丢弃）。

## 4. 已做的修复

### 4.1 按 `Dir` 定位集合

新增 `app.collectionIndex(col)`：有 `Dir` 时按 `Dir` 匹配，没有目录（内置示例集合，
不会被重载、也就不会过期）才退回指针比较。三处调用点统一改过去。

### 4.2 请求文件解析缓存

新增 `internal/store/reqcache.go`。缓存的是「读文件 + 解 YAML」的产物
`*explorer.RequestFile`——它只读，装配 `*Request` 时只被读取，可以安全复用。
**`*Request` 不缓存**：UI 会就地改它（脏标记、响应结果），共享同一对象会让两处编辑
互相看到对方未保存的状态。

几个约束都写在代码注释里：

| 决策 | 理由 |
|---|---|
| 失效判据 `mtime + size`，不做内容哈希 | 哈希要先读文件，而读文件正是要省掉的部分 |
| 写路径显式 `InvalidateRequest` | 文件系统 mtime 精度可能只有 1 秒，同秒连续写会漏判 |
| `DiskHash` 一并缓存 | 否则命中后仍要读一次文件算哈希，等于白省 |
| `cloneExtra` 深拷贝 | 缓存里的 `Extra` 是共享 map，`SaveRequest` 会往里写键，直接挂给待写对象会污染缓存 |
| 按目录分区 + 全局上限 4000 + LRU | 关掉的集合不该永久占着解析结果 |

**实测（300 请求，`TestCachedLoadIsFaster`）**：冷 50ms → 热 41ms（首版记 100ms → 41ms）。
**实测（1000 请求，重载场景）**：首次 8.66s（含杀毒扫描），热加载显著更快。

#### 4.2.1 复用 `ReadDir` 的 `DirEntry` 取 stat

第一版缓存仍有每文件一次 `os.Stat`，而 `ReadDir` 本来就返回 `DirEntry`，它的
`Info()` 在多数平台上由目录读取批量提供。实测 500 个文件：逐个 `stat` 23ms，
`ReadDir + Info` 1ms（**5%**）。

- `LoadRequestFile` 拆出 `loadRequestFileWithStat(path, folder, root, entry)`，
  旧签名保留（传 nil 退回 `os.Stat`）；
- 根目录与 `LoadFolder` 的循环把 `e` 传下去；
- 顺带修掉第一版自引入的重复 stat：`LoadRequestFile` 与 `cachedRequestFile`
  各做一次，改为把 stat 结果传进缓存查询。

**实测（500 请求）**：冷 227ms → 204ms，热 73ms → 54ms。

### 4.3 缓存正确性

四个用例把边界钉死：

- 两次加载结果逐字段一致（含 `DiskHash`）；
- 改写一个文件后必须重新解析（不依赖 mtime 精度，因为 `SaveRequest` 显式失效）；
- 删除文件的请求必须消失；
- `DropRequestCache` 只影响指定根，不误伤其它集合。

### 4.4 目录结构短路（方案 1）

即使有解析缓存，一次「什么都没变」的重载仍要走完 `ReadDir` × 目录数、装配全部
`*Request`、`syncMockRoutes`。500 请求实测 54ms。而这类重载非常常见：切页签、
点刷新、watcher 被别的目录触发。

新增 `collectionCache`：`LoadCollection` 先取一个**结构快照**，与上次建树时的快照
一致就直接返回旧树，一个文件都不解析。

**快照由两部分组成，缺一不可**：

| 组成 | 抓什么 | 为什么需要 |
|---|---|---|
| 目录条目名集合（排序去重后拼接） | 增 / 删 / 改名 | 不依赖任何时间戳语义，`ReadDir` 本来就要枚举 |
| 每个目录的 mtime | 结构的廉价判据 | 有它才能让「未变」的判断走快速路径 |
| `opencollection.yml` 的内容哈希 | 清单变化 | 该文件在根目录内，其内容改动不动目录 mtime |

内容哈希只算清单，因为清单极小；请求文件的内容变化由 §4.2 的文件级缓存负责，
那层用 mtime+size，不需要读内容。

**为什么两者都要**：目录 mtime 在「改文件内容」时**不变**（实测见下表），所以它
永远无法覆盖内容修改；而条目名集合在「时间戳不可靠的文件系统」上仍是准的。合起来
才能既快又不漏。

#### 平台语义（实测，`TestDirMtimeSemantics`）

| 操作 | 目录 mtime | 条目名集合 |
|---|---|---|
| 新建文件 | 变 | 变 |
| 删除文件 | 变 | 变 |
| 改名 | 变 | 变 |
| 新建子目录 | 变 | 变 |
| **改写文件内容** | **不变** | **不变** |
| 子目录内新建 | **父目录不变**，子目录变 | 父不变，子变 |

由此得出两条实现约束：

1. **必须递归遍历所有子目录**——子目录内的变化不会冒泡到父目录。
2. **内容改写必须由写路径显式失效**——目录快照看不见它。

第 2 条是本方案唯一的正确性风险，处理方式见 §4.5。

#### 平台验证状态

本文的语义结论在 **Windows 10/11（NTFS）** 上实测得出。Linux 与 macOS 的语义由
POSIX 定义（目录 mtime 在条目增删改名时更新），与上表一致，但**本机无法运行
Linux/macOS 测试**（WSL 被安全策略拦截，且无 CI 工作流），所以：

- 三个平台的**代码可编译**已确认：`GOOS={linux,darwin,windows} go build ./internal/store` 全部通过；
- 三平台的**行为断言**写在 `TestDirMtimeSemantics` 里，**不跳过任何平台**，
  在任一平台跑 `go test ./internal/store -run TestDirMtimeSemantics` 即可验证；
- 关键的是：**方案的正确性不依赖 mtime 语义**。条目名集合那一半在任何平台都成立，
  所以即使某个平台的目录 mtime 不可靠（网络盘、部分 FUSE 挂载），最坏情况是
  「少了一次快速路径、多解析几个文件」，**不会读到旧数据**。

`TestCollectionShortcutDetectsStructureWithoutMtime` 专门证明这一点：把缓存的快照
改成「时间戳看起来没变」，新增文件仍被检测到——因为名字集合变了。

#### 失效点

| 位置 | 场景 |
|---|---|
| `SaveRequest` | MCP / UI 保存请求 |
| `SaveDoc` / `writeCollectionFile` | 保存文档 |
| `SaveEnvironment` | 保存环境 |
| `setSyncBinding` | 推进同步游标（写 `.sync.json`） |
| `reloadCollectionQuiet` | 外部改动（watcher 确认内容真的变了） |
| `forceReloadCollection` | 用户手动「刷新集合」 |
| `dropRequestCache` | 集合关闭 |

**`setSyncBinding` 是实测抓出来的**：第一版短路漏了它，`TestSyncPullAndPush` 立刻
失败（`base_rev = 0, want 5`）。原因很典型——`.sync.json` 的游标既不在目录条目名
里，也不在 manifest 里，目录结构完全没变，但它是 collection 结构体上的状态。短路
返回缓存的旧结构体，游标退回绑定时的值，下次同步会重放已经拉过的修订。
这类「状态存在第三处文件里」的地方是短路的盲区，`TestCollectionShortcutRereadsBinding`
把它钉死。

注意 `reloadCollection`（MCP 写后调用）**不无条件失效**：写路径已经失效了，短路
在这里生效才有价值。而**手动刷新**走 `forceReloadCollection`，它强制失效——用户
点刷新就是想看磁盘真相，不能被缓存糊弄。

#### 实测

| 场景（500 请求） | 耗时 |
|---|---|
| 冷加载 | 82ms |
| 结构未变（短路） | **~0** |
| 单文件改写后重载（走文件级缓存） | **~0** |

上表是二轮复核（`LoadCollection` 前先 `DropCollectionCache` + `DropRequestCache`，
并已预热一次）的数字，比首版记录的 214ms / <1ms / 56ms 更快。差异主要来自首次读盘与
杀毒过滤驱动：同一台机器上，**未预热**的第一次冷加载会到秒级（500 请求实测 6.1s），
预热后稳定在几十毫秒。比较耗时必须在同一进程内预热后再测，否则量到的是病毒扫描。

## 5. 未采用的方案

### A. 写后只更新受影响对象，不重扫

做完这件事，「写」就能变成 O(1)：改哪个 `Request` 就只替换那个对象。

**没做，因为要覆盖 22 个工具 × 每种变更路径**（新建/更新/删除/移动请求、增删改名分组、
文档、环境、globals、mock 路由、回收站恢复……）。每条路径都要维护「树里哪个位置对应
这个文件」，漏掉一条就是界面与实际不一致——而且这种不一致**没有任何自动检查能发现**，
只能靠人肉点。

收益是延迟从「全量加载」降到「几毫秒」，但那只有在集合很大时才重要；而缓存已经把
未变文件的成本降到接近零，两者的收益区间高度重叠。

**若将来要做**：先让 `LoadCollection` 返回「哪些文件变了」的清单，再让每个写工具声明
它改了哪个 ID，由一处统一应用。在拿到变更清单之前不要分头改 22 处。

### B. 全量重载改异步

`mcpReload` 不阻塞，用 `postMain` 排队，回读前先等一个「已重载」信号。

**没做，因为它精确地破坏现有的一致性保证**：现在「写完立刻 `get_request` 能看到」
是同步换来的，改成异步后要么客户端容忍读到旧数据，要么每个读工具都要先等重载信号
——后者等于把阻塞搬到读路径，并没有省掉等待，只是换了个地方排队。

真正需要解决的是「重载本身太慢」（已由缓存解决），而不是「重载阻塞了」。
在重载已经便宜的前提下，同步反而是最简单且正确的选择。

## 6. 仍然存在、但不打算现在动的

- **`a.collections` / `a.tabs` 无锁**：MCP goroutine 与 UI 主线程并发读写。`RunOnMain`
  只让「重载」跑在主线程，`mcpCollection` / `allRequests` 仍在 HTTP goroutine 上直接读。
  这是数据竞争，`-race` 能测出来（本机缺 C 编译器，跑不了）。
- **`manifest` 与 `folder.yml` 各读两遍**：`LoadCollection` + `LoadCollectionScope`
  读同一份清单。属独立的小优化，改它要动 `scope.go` 的调用契约，价值低于风险。
- **watcher 的二次全量**：写操作后 watcher 仍会异步再扫一遍。缓存让它变便宜了，
  但「写一次扫两遍」的骨架还在。

### 复核实况（2026-12-14，`430c37f`）

经过后续几轮模块审查与修复，本文各项逐条复核如下。

| 项 | 状态 |
|---|---|
| §3 按 `Dir` 定位集合 | **仍是修复态**。`app.collectionIndex` 存在，6 个调用点都在用 |
| §4.2 请求文件解析缓存 | **仍在**。`reqcache.go` 的 `cachedRequestFile` / `InvalidateRequest` / `DropRequestCache` 与 LRU 撤离逻辑完整 |
| §4.2.1 复用 `DirEntry` 的 stat | **仍在**。`statFor(entry, path)` |
| §4.4 目录结构短路 | **仍在**。`takeDirSnapshot` / `dirSnapshot.equal` / `cachedCollection` 齐全，11 个 `TestCollectionShortcut*` 全绿 |
| §4.4 平台语义结论 | **仍成立**。`TestDirMtimeSemantics` 6 个子测试全绿（内容改写不动目录 mtime、子目录变化不冒泡） |
| §6 三条遗留 | **三条都还在**：`app` 结构体至今无锁；`manifest` 仍由 `LoadCollection` 与 `LoadCollectionScope` 各读一次；`watchDebounce` 仍是 300ms |

两处描述已按当前实现校正：

1. **耗时数字偏保守**，已按二轮实测下调（见 §4.4 与 §4.2）。这不是代码退步，而是
   首版数值带着首次读盘与杀毒扫描的成本。
2. **`reloadCollectionQuiet` 的失效策略**：它在 `sync_engine.go:260` 显式
   `dropCollectionCache`，注释写明「重载必须反映磁盘真实状态，短路先失效」。
   这与 `reloadCollection`（MCP 写后调用，不失效、让短路生效）是**两条不同路径**，
   §4.4 失效点表里已分别列出，无需改动。

## 7. 验证

```bash
cd D:/project/zq/api-doc-go/api-doc-mygo

# 缓存与并发定位
go test -run 'TestLoadCollection|cache|DropRequestCache' ./internal/store
go test -run 'CollectionIndex|StalePointer' ./internal/app

# 重载耗时的整体回归
go test -run TestLargeCollectionStaysResponsive ./internal/app

bash scripts/check.sh
```

两个既有测试已反向验证过：把 `collectionIndex` 回退成纯指针比较，
`TestCollectionIndexMatchesAfterReload` 与 `TestCloseCollectionThroughStalePointer`
立即失败。
