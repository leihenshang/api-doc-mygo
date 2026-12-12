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

**实测（300 请求，`TestCachedLoadIsFaster`）**：冷 100ms → 热 41ms。
**实测（1000 请求，重载场景）**：首次 8.66s，热加载显著更快。

### 4.3 缓存正确性

四个用例把边界钉死：

- 两次加载结果逐字段一致（含 `DiskHash`）；
- 改写一个文件后必须重新解析（不依赖 mtime 精度，因为 `SaveRequest` 显式失效）；
- 删除文件的请求必须消失；
- `DropRequestCache` 只影响指定根，不误伤其它集合。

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
