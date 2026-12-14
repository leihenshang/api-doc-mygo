# Mock 服务代码审查

> 审查对象：`internal/app/mock.go`（内置服务、动态路由、字段示例）、
> `internal/app/view_mock.go`（服务面板与集合级规则编辑）、`toggleMock` 与地址配置。
>
> 审查方式：在独立工作树（基于 `d78d1d9`）里通读代码，并对每条结论写临时探针实测。
> 探针已删除，仓库代码未改动。标注「实测」的是跑出来的结果；标注「推断」的只有代码分析。
>
> 结论：并发安全做得好（路由表、用户表都有锁，50 个并发 POST 计数准确），
> 规则校验也严（状态码 100–599、延迟 0–60000）。问题在**动态路由被内置路径挡住**、
> **两个监听地址字段不同步**、**Set-Cookie 被硬过滤**、**空 URL 生成 `/` 路由**。

## 0. 核实与修复结果

全部 15 条逐条核实。**结论：15 条全部属实。** S1、S3 用探针当场复现。

| 编号 | 核实结论 | 修复状态 | 修复位置 | 回归测试 |
|---|---|---|---|---|
| S1 | 属实，已复现 | **已修** | 动态路由优先；只有 `/__mock/*` 保留 | `TestMockRuleOverridesBuiltinPath` |
| S2 | 属实 | **已修** | 删掉 `a.mockAddr`，统一用 `prefs.MockAddr` | 既有通道测试已改 |
| S3 | 属实，已复现 | **已修** | `mockPath` 空结果不再补成 `/` | `TestMockPathRejectsEmpty` |
| M1 | 属实 | **已修** | `Set-Cookie` 用 `Add` 下发 | `TestMockRuleCanSetCookie` |
| M2 | 属实 | **已修** | 规则体为空时退化到示例 → 字段表 | `TestMockStatusOnlyRuleKeepsBody` |
| M3 | 属实 | **已修** | `page`/`size` 真正切片，`size` 缺省 10、上限 100 | `TestMockUsersPaging` |
| M4 | 属实 | **已修** | `/echo` 对凭据类头做掩码 | `TestMockEchoMasksCredentials` |
| M5 | 属实 | **已修** | `mockDelay` 服务端夹取 60s | `TestMockDelayIsClamped` |
| M6 | 属实 | **已修** | `{id}` 段通配匹配 | `TestMockRoutePathParameter` |
| P1 | 属实 | **未改** | 见下，改动面大于收益 | — |
| P2 | 属实 | **已修** | `strconv.ParseFloat`，失败保留原文 | `TestFieldsSampleKeepsBadNumbers` |
| O1 | 属实 | **已修** | `mockSelKey` 带空格分隔 | `TestMockSelKeyHasSeparator` |
| O2 | 属实 | **未改** | 见下，与标签页那轮同类的复制问题 | — |
| O3 | 属实 | **已修** | 删掉演示数据里的空草稿行 | 既有 Mock 测试全部通过 |

### 三处说明

**S1 的修法保留了 `/__mock/*` 的独占。** 「用户配置优先」是对的，但 `/__mock/routes`
是这个服务描述自己的接口——允许一条规则把它顶掉，用户就再也看不到路由表了。
所以只对「内置演示端点」让位，对内省端点不让。

**P1 不改。** `mockRoutesFromCollections` 每次要读 `examples/` 目录，确实是每帧。
但缓存要挂在集合上、还要在「示例文件增删、规则编辑、集合重载」时失效，
而面板不是常驻界面（打开才画）。这条与历史面板 P1 同性质：有明确收益门槛，
目前没有证据表明它是瓶颈。真要优化，比缓存更划算的是把示例读取挪到
`loadCollection`（那时本来就在读盘）。

**O2 不改。** 两个面板各写一遍「集合开关」，与标签页那轮发现的复制问题是同一类。
那一轮我们用 `rowOps` 只抽了「出过缺陷的索引运算」，没有合并布局；这里同理：
两处的复选框语义（一个在面板、一个在集合对话框）目前没有 bug，
合并要跨两个文件的界面结构。等第三处出现再说。

### 顺带发现的两处测试问题

**`TestMockPanelToggleMovesGroup` 依赖了 S3 的 bug。** 它的夹具用
`createRequest(c, "", "b1")` 建请求——**URL 为空**——然后期望「乙集合有 1 条动态路由」。
那个 1 正是 S3 说的「空 URL 变成 `/` 路由」。修好 S3 后它变成 0，测试红了。
给夹具补上真实 URL（`https://example.test/b1`）后通过：**这才是它本来要测的东西**
（关掉甲后路由只剩乙的）。

**`TestMockEndToEnd` 用 `page=2&size=5` 断言响应里有 Alice。** 分页修好后，
2 个用户 + `page=2` 是空页。改用 `page=1`：这个测试要验的是端到端连通性，
不是分页边界。


## 1. 审查范围

| 文件 | 行数 | 职责 |
|---|---|---|
| `internal/app/mock.go` | 450 | 内置 HTTP/SSE/WS 服务、动态路由解析、字段示例生成 |
| `internal/app/view_mock.go` | 334 | Mock 服务面板、集合开关、路由预览与规则编辑 |
| `internal/app/app_actions.go` | 154 | `toggleMock`：启停与地址来源 |
| `internal/app/main.go` | — | 启动时把 `prefs.MockAddr` 灌进 `a.mockAddr` |

## 2. 问题总览

| 编号 | 严重程度 | 问题 | 位置 |
|---|---|---|---|
| S1 | 严重 | 动态路由无法覆盖内置路径，用户配的规则被静默忽略 | `mock.go:155` |
| S2 | 严重 | `prefs.MockAddr` 与 `a.mockAddr` 是两个字段，改设置不生效 | `main.go:151`、`app_actions.go:137` |
| S3 | 严重 | 空 URL / 纯变量 URL 会生成 `/` 路由 | `mock.go:286-304` |
| M1 | 中等 | 规则里的 `Set-Cookie` 被硬过滤，无法模拟登录态 | `mock.go:181`、`:198` |
| M2 | 中等 | 只设状态码的规则返回空 body，不会退化到示例/字段 | `mock.go:176-192` |
| M3 | 中等 | `/api/users` 的 `size` 参数被忽略，分页不真实 | `mock.go:358-368` |
| M4 | 中等 | `/echo` 原样回显 `Authorization` 等敏感头 | `mock.go:346-356` |
| M5 | 中等 | 延迟上限只在界面校验，手改 YAML 可写任意值 | `mock.go:177-179` |
| M6 | 中等 | 动态路由按 `Path` 精确匹配，不支持路径参数 | `mock.go:158` |
| P1 | 性能 | 面板每帧重建全部路由（含读示例文件） | `view_mock.go:43`、`:105` |
| P2 | 性能 | `fieldsSample` 用 `fmt.Sscan` 解析数字，失败静默为 0 | `mock.go:218-240` |
| O1 | 可维护 | `mockSelID` 用 `Path+Method` 拼接，无分隔符 | `view_mock.go:124`、`:168` |
| O2 | 可维护 | 两个面板各自实现「集合开关」，逻辑重复 | `view_mock.go:325`、`:92` |
| O3 | 可维护 | `demoCollection` 里大量重复的 `{Enabled: true}` 草稿行 | `mock.go:32-93` |

## 3. 严重问题

### S1 动态路由无法覆盖内置路径（已修）

**位置**：`internal/app/mock.go:154-167`

```go
func (m *mockServer) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/__mock/routes" && !isBuiltinMockPath(r.URL.Path) {
		// 才去查动态路由
	}
	m.mux.ServeHTTP(w, r)
}
```

`isBuiltinMockPath` 覆盖了 `/echo`、`/api/users`、`/api/users/*`、`/slow`、`/__mock/*`。
只要请求落在这几个路径上，**动态路由根本不参与匹配**，直接走内置实现。

**实测**：给 `/api/users` 注册一条 `Status: 418, Body: "tea"` 的规则，
请求 `/api/users` 返回的仍是内置的用户列表（`code:0, data.items:[Alice, Bob]`），
规则完全没生效。`/api/users/1` 同理（走内置 `userDetail`）。

**影响**：用户在 Mock 设置里给示例请求配了规则、面板也显示「请求规则」为来源，
但服务给出的不是那份规则 —— 界面承诺与实际行为不符，而且没有任何提示。
演示集合恰好就把请求指向 `/api/users`，所以这是开箱即遇的路径。

**建议**：动态路由优先于内置（用户显式配置的应当赢），
或至少在 `mockRoutesFromCollections` 里跳过与内置路径冲突的路由并在面板上标出来。

### S2 `prefs.MockAddr` 与 `a.mockAddr` 是两个字段（已修）

**位置**：`main.go:150-152`（启动时单向拷贝）、`app_actions.go:137`（`toggleMock` 读 `a.mockAddr`）、
`dialogs_settings_panes.go:248`（设置页写 `a.prefs.MockAddr`）、`view_mock.go:18`（面板写 `a.mockAddr`）

两个字段各有一个编辑入口：设置页改 `prefs.MockAddr`，Mock 面板改 `a.mockAddr`。
`toggleMock` 只用 `a.mockAddr`，而 `prefs.MockAddr` 只在启动时被拷进 `a.mockAddr`。

**实测**：把 `prefs.MockAddr` 从 `:2027` 改成 `:5000` 后，`a.mockAddr` 仍是 `:2027`；
Mock 面板显示旧值，再点「启动」监听的还是旧端口。

**影响**：用户在设置里改了 Mock 端口，重启服务不生效，只有重启整个应用才行；
而 Mock 面板里那个输入框又能改，两个入口给出两种结果。

**建议**：只保留一个来源。让设置页与面板绑定同一个字段（删掉 `a.mockAddr`，
统一用 `prefs.MockAddr`），`toggleMock` 直接读 `prefs.MockAddr`。

### S3 空 URL / 纯变量 URL 会生成 `/` 路由（已修）

**位置**：`internal/app/mock.go:286-304`（`mockPath`）

```go
if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
	if u, err := http.NewRequest("GET", raw, nil); err == nil {
		return u.URL.Path
	}
	return ""
}
if !strings.HasPrefix(raw, "/") {
	raw = "/" + raw
}
return raw
```

变量剥离用的是 `strings.LastIndex(raw, "}}")`，取最后一个 `}}` 之后的部分。
若整条 URL 都是变量（`{{host}}{{path}}`）或为空，剩下的就是空串，随后被补成 `/`。

**实测**：
- `"{{host}}{{path}}"` → `/`
- `""` → `/`
- `"   "` → `/`
- `"http://a.test"`（无路径）→ `""`（这条反而正确）

`mockRoutesFromCollections` 里只过滤了 `path == "" || strings.Contains(path, "{{")`，
`/` 能通过。

**影响**：一条地址还没填、或者整条写成变量的请求，会在 Mock 服务里注册一条 `GET /`。
由于动态路由是精确匹配，`/` 本身很少被请求，危害有限；
但它会出现在路由预览里，让用户以为已经生效，也干扰「共 N 条动态路由」的计数。

**建议**：`mockPath` 里把空结果与 `/` 都当作无效（除非用户真的把地址写成了 `/`），
或要求至少有非变量的路径段。

## 4. 中等问题

### M1 规则里的 `Set-Cookie` 被硬过滤（已修）

**位置**：`mock.go:181`、`:198`

两处都写着 `!strings.EqualFold(h.Name, "Set-Cookie")`，把 `Set-Cookie` 从自定义头里剔除。

**实测**：规则里加一条 `Set-Cookie: sid=1`，响应里没有该头。

**影响**：Mock 服务本来最常用于模拟登录后的接口，而登录态靠 `Set-Cookie` 建立。
这条过滤让「模拟登录 → 携带 cookie 请求后续接口」这个最主要的用法做不出来。
代码里没有注释说明为什么过滤（推测是怕影响 Cookie Jar 的调试状态），
但用户完全无法知情。

**建议**：允许 `Set-Cookie`（用 `w.Header().Add` 而不是 `Set`，以支持多条），
或在面板上明确写出「Set-Cookie 不会被下发」。

### M2 只设状态码的规则返回空 body（已修）

**位置**：`mock.go:174-192`

```go
if route.Rule != nil {
	...
	w.WriteHeader(status)
	_, _ = w.Write([]byte(route.Rule.Body))
	return
}
```

`Rule != nil` 就立刻返回，不再看 `route.Example` 与 `route.Fields`。

**实测**：规则只设了 `Status: 204`、body 为空，响应是 204 + 空体。
若不是 204 而是 200，同样返回空体 —— 而不是「用响应示例」或「用字段表」。

**影响**：用户只想改状态码（比如把成功响应改成 500 测错误处理），
配上 `applyMockRule` 的「状态码 0 也存为 200」逻辑，很容易得到一条空响应的 200，
断言与前端都拿不到结构。

**建议**：`Rule.Body` 为空时继续往下走 Example → Fields，只是改状态码；
或在校验里提示「响应体为空，将返回空内容」。

### M3 `/api/users` 的 `size` 参数被忽略（已修）

**位置**：`mock.go:358-368`

只读 `page`，`items` 永远是全部用户。

**实测**：`GET /api/users?page=2&size=1` 返回 `page:2` 但 `items` 仍是两条。

**影响**：演示集合里 `用户列表` 这条请求带 `size=10` 并写明「最大 100」，
Mock 却完全不遵守 —— 用它验证分页逻辑会得到错误结论。

**建议**：按 `page`/`size` 真正切片，`size` 缺省 10、上限 100，并在 `total` 里给总数。

### M4 `/echo` 原样回显 `Authorization`（已修）

**位置**：`mock.go:346-356`

```go
for k := range r.Header {
	headers[k] = r.Header.Get(k)
}
```

把所有请求头原样写进响应体。

**实测**：带 `Authorization: Bearer super-secret-token` 请求 `/echo`，
响应体里明文包含该令牌。

**影响**：`/echo` 是内置演示端点，用户会把响应粘到 issue、截图或聊天里，
令牌跟着泄露。项目对 MCP 审计、历史、导出都专门做了脱敏，这里没有。

**建议**：对 `Authorization`、`Cookie`、`X-Api-Key` 等头做掩码（保留前几位），
或只回显头名。

### M5 延迟上限只在界面校验（已修）

**位置**：`mock.go:177-179`、`view_mock.go:251`

界面限制 0–60000ms，但 `writeRoute` 直接 `time.Sleep`，没有上限。
手改 YAML 写 `delayMs: 3600000` 会让该路由挂一小时。

**影响**：Mock 服务是本地开发工具，长 sleep 会占住连接与 goroutine；
若同时有多条这样的路由，服务会变得不可用。

**建议**：服务端也夹一次（比如 60s 上限），超出按上限处理并记一条日志。

### M6 动态路由按 `Path` 精确匹配，不支持路径参数（已修）

**位置**：`mock.go:158`（`route.Path == r.URL.Path`）

**实测**：注册 `/api/users/1` 后请求 `/api/users/2` 不命中（返回 404）。
配合内置 `userDetail` 的通配前缀，`/api/users/2` 会走内置逻辑 —— 又一次被内置覆盖。

**影响**：REST 风格的接口（`/users/{id}`）无法用一条规则覆盖全部 id，
只能逐个 id 建请求。这与面板上「路由预览」的存在暗示不符。

**建议**：支持 `{id}` 段的通配匹配（按段比较，`{...}` 匹配任意一段），
或至少不支持时在预览里标明「仅精确匹配」。

## 5. 性能

### P1 面板每帧重建全部路由（未改，见第 0 节）

**位置**：`view_mock.go:43`（底部计数）、`:105`（集合对话框的路由预览）

`mockRoutesFromCollections` 对每个请求调 `loadResponseExamples`（读 `examples/` 目录），
而这些都在每帧的构建函数里。

**建议**：打开面板时算一次并缓存，`setRoutes` 或集合重载时失效。

### P2 `fieldsSample` 用 `fmt.Sscan` 解析数字（已修）

**位置**：`mock.go:224-228`

```go
case "number", "integer":
	var n float64
	fmt.Sscan(f.Example, &n)
	out[f.Name] = n
```

`Sscan` 失败时 `n` 保持 0 且不报错。

**实测**：字段 `{Type:"number", Example:"abc"}` 生成 `"n": 0`；
布尔字段 `Example:"yes"` 生成 `false`。

**影响**：字段表里填的不是合法数字时，Mock 静默返回 0，用户会以为是自己的接口写错了。

**建议**：用 `strconv.ParseFloat` 并区分「解析失败」——失败时保留原始字符串
或跳过该字段。

## 6. 可维护点

### O1 `mockSelID` 用 `Path+Method` 拼接，无分隔符（已修）

**位置**：`view_mock.go:124`（构造）、`:168`（写入）、`:202`（比较）

`r.Path + r.Method` 直接拼。路径 `/xGET` 配方法 `""` 与路径 `/x` 配方法 `GET`
都会得到 `/xGET`。当前 `mockRuleEditor` 里对空方法做了跳过，实际撞车概率低，
但拼接不带分隔符始终是隐患。

**建议**：用 `Method + " " + Path`（面板显示的正是这个形式）。

### O2 两个面板各自实现「集合开关」（未改，见第 0 节）

`mockPanelGroup`（`:325`）与 `mockCollectionDialog`（`:92`）各写一遍
「checkbox + 写 `mockRoots` + `syncMockRoutes`」。
与标签页那轮发现的「同一逻辑复制多份」是同一种问题。

### O3 `demoCollection` 里大量重复的 `{Enabled: true}` 草稿行（已修）

**位置**：`mock.go:32-93`

每个请求的 `Params`/`Headers`/`Vars` 末尾都塞一个空的 `{Enabled: true}`。
这些是编辑器用的草稿行，写在演示数据里让「示例集合」看起来多了一行空参数。
建议演示数据只放真实内容，草稿行由编辑器在打开时补。

## 7. 修复建议的先后顺序

1. **先修 S1（动态路由被内置挡住）**：这是 Mock 的核心可用性问题，
   文档里承诺的「响应来源优先级」在示例路径上不成立。
2. **再修 S2（两个地址字段）**：合并成一个，避免两种入口两种结果。
3. **然后修 M1、M2**：Set-Cookie 与空 body 直接影响最常用的两种 mock 场景。
4. **接着修 S3、M3、M4、M5、M6**。
5. **最后处理性能与可维护项**。

改动路由匹配时补测试：内置路径被规则覆盖、路径参数通配、空 URL 不生成路由。

## 8. 实测记录

在独立工作树（`d78d1d9`）里跑的临时探针，探针已删除，仓库代码未改动。

| 结论 | 观察到的结果 |
|---|---|
| S1 内置优先 | 给 `/api/users` 注册 `418 tea`，实际返回内置用户列表 |
| S2 地址不同步 | 改 `prefs.MockAddr=:5000` 后 `a.mockAddr` 仍是 `:2027` |
| S3 空 URL | `{{host}}{{path}}`、`""`、`"   "` 都得到 `/` |
| M1 Set-Cookie | 规则里加 `Set-Cookie` 后响应里没有该头 |
| M2 空 body 规则 | 只设 `Status:204` 时返回空体，不退化到示例/字段 |
| M3 分页 | `page=2&size=1` 返回 `page:2` 但 `items` 仍是全部两条 |
| M4 echo 泄露 | 响应体明文包含 `Authorization: Bearer super-secret-token` |
| M6 路径参数 | 注册 `/api/users/1` 后请求 `/api/users/2` 不命中 |
| P2 数字解析 | `number` 字段示例 `abc` → `0`；`boolean` 示例 `yes` → `false` |

**实测正确、不构成问题的**：

- 并发安全：`setRoutes` 与 `serve` 都有读写锁，边改路由边发 200 次请求无异常；
  50 个并发 POST 后用户数正好 52（`next` 自增在锁内）。
- 规则校验：状态码限制 100–599、延迟 0-60000、三者全空时提示用「清除规则」。
- `mockPath` 对绝对 URL 解析正确（去掉 query 与主机，保留路径）；
  含 `{{` 的路径在 `mockRoutesFromCollections` 里被跳过。
- 未知路径返回结构化 404（`code/msg/path`），不是裸 404。
- `/api/users` 的 POST 校验：空 name 与非法 JSON 都返回 400，正常返回 201。
- SSE 端点会响应 `r.Context().Done()`，客户端断开即退出循环。

**未能验证的**：WebSocket 端点（`wsEcho`）只在代码层面阅读，未起真实连接；
托盘与 Mock 面板的联动（需要真窗口）。

## 9. 修复是怎么做的

### S1 动态路由优先

```go
if !isMockIntrospectionPath(r.URL.Path) {
    m.mu.RLock()
    route, ok := m.matchRouteLocked(r)
    m.mu.RUnlock()
    if ok { m.writeRoute(w, route); return }
}
m.mux.ServeHTTP(w, r)
```

去掉了 `!isBuiltinMockPath(...)` 那道门。`/__mock/routes|sse|ws` 仍独占：
它们是服务的内省接口，被规则顶掉就再看不到路由表了。
匹配逻辑抽成 `matchRouteLocked`，路径参数（M6）也在里面。

### S3 空路径不注册

`mockPath` 在补 `/` 之前先判空：

```go
if raw == "" { return "" }
```

`mockRoutesFromCollections` 已经把 `path == ""` 过滤掉，所以不再产生 `/` 路由。
「变量主机 + 真实路径」（`{{host}}/api/users`）仍然解析成 `/api/users`——
剥离变量的方式没变，只是不再把空结果当成根路径。

### M1 / M2 / M5 写路由

- **M1**：`Set-Cookie` 用 `Header().Add`（支持多条），不再过滤。
- **M2**：规则体为空时依次退化 → 示例体 → 字段表 → 仅状态码。
- **M5**：`mockDelay(rule)` 抽成函数并夹取 60s；测试直接断言函数返回值，
  不必真的等一分钟。

### M3 / M4 / M6

- **M3**：`page`/`size` 真正切片，`size` 缺省 10、上限 100，`total` 是总数。
- **M4**：`/echo` 对 `Authorization`/`Cookie`/`X-Api-Key` 等做掩码（保留前 8 位），
  其余头部原样。
- **M6**：`mockPathMatches` 按段比较，`{name}` 匹配任意一段；段数必须相等。

### S2 单一地址来源

删掉 `app.mockAddr` 字段与它的初始化，四处引用改指 `a.prefs.MockAddr`：
`toggleMock`、命令面板的 hint、Mock 面板的输入框、`main.go` 的启动拷贝。
启动时那句单向赋值随之删除——不再需要。

### P2 / O1 / O3

- **P2**：数字用 `strconv.ParseFloat`，失败保留原始字符串；布尔认
  `true/1/yes` 与 `false/0/no`（原来只有字面 `"true"`）。
- **O1**：`mockSelKey(path, method)` = `"METHOD PATH"`。
- **O3**：演示数据里 7 处空 `{Enabled: true}` 草稿行删掉；`Vars` 置 nil。
  草稿行由编辑器的「添加一行」补，不该出现在示例数据里。

## 10. 测试执行结果

```
bash scripts/check.sh
  static: ok
  build:  ok
  vet:    ok
  test:   all tests passed (internal/app sharded, the rest in parallel)
  race:   skipped — no C compiler
  mygo vet: ok
  ==> ok   (56s)
```

新增 11 条用例，覆盖 S1/S3/M1—M6/O1/P2 各一条：

| 测试 | 覆盖 |
|---|---|
| `TestMockRuleOverridesBuiltinPath` | S1：规则压过 `/api/users` |
| `TestMockIntrospectionPathsAreNotOverridable` | S1：`/__mock/*` 仍独占 |
| `TestMockRoutePathParameter` | M6：`{id}` 通配、段数校验 |
| `TestMockPathRejectsEmpty` | S3：空与纯变量不出路由，正常 URL 不受影响 |
| `TestMockRuleCanSetCookie` | M1 |
| `TestMockStatusOnlyRuleKeepsBody` | M2 |
| `TestMockDelayIsClamped` | M5：夹取函数 |
| `TestMockEchoMasksCredentials` | M4：掩码且不误伤普通头 |
| `TestMockUsersPaging` | M3：size 生效、total 是总数 |
| `TestFieldsSampleKeepsBadNumbers` | P2 |
| `TestMockSelKeyHasSeparator` | O1 |

**`-race` 未跑**（本机无 C 编译器）。本轮无新增并发代码——
路由查找仍在读锁内，只是多了一层函数调用。

**两处既有测试因这次修复变红，改的是夹具不是断言**：

1. `TestMockPanelToggleMovesGroup` 的夹具建请求时 URL 为空，靠 S3 的 bug
   拿到「1 条动态路由」。补上真实 URL 后它测的才是本意（关甲后只剩乙的路由）。
2. `TestMockEndToEnd` 用 `page=2&size=5` 断言响应含 Alice；2 个用户下 page 2 是空页。
   改 `page=1`——它验的是端到端连通，不是分页边界。

**另有一处非计划发现**：顶栏（`app_topbar.go`）还有一份
「搜索请求、环境、命令」的占位符文案，与命令面板里那份不同步。
上一轮只改了面板，顶栏那份仍在，这轮一并改成
「搜索已打开集合的请求、文档与命令」，并删掉对应的旧英文词条。
