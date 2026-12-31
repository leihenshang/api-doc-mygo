# 已归档：`ui/netimage` 默认客户端不做 SSRF 与重定向校验（#4977）

> ## ✅ 已解决（v1.0.0-beta.20）
>
> - **解决版本**：`github.com/egoist/mygo v1.0.0-beta.20`（2026-12-31 发布，提交 `3d5e7e3`）
> - **上游 issue / PR**：#4977 / PR #4996 `fix(ui/netimage): guard default HTTP client against SSRF and unsafe redirects`（Fixes #4977，2026-12-30 合并，2 个提交）
> - **归档日期**：2026-12-31
> - **解决方式**：不再用 `http.DefaultClient`，改为惰性初始化的 SSRF 防护默认客户端（`ui/netimage/client.go`）：
>   - 拨号前强制 `http`/`https`（`SetClient` 自定义客户端时也生效）；
>   - 校验 URL 与每一跳重定向（`CheckRedirect`，最多 10 跳）：拒绝 `localhost`/`*.localhost`、非公网 IP（回环、私有、链路本地、组播、未指定、`0.0.0.0/8`、CGNAT `100.64.0.0/10`、保留 `240.0.0.0/4`、IPv4 映射/转换/兼容 IPv6、本地用途 NAT64 `64:ff9b:1::/48`、discard `100::/64`）、非规范的数值型 IPv4 写法（`2130706433`、`0x7f000001`、`0177.0.0.1`、`127.1`），以及 `https` → `http` 降级；
>   - 直连时在 `connect()` 前用 `net.Dialer.Control` 校验解析出的 IP，挡住 DNS 指向内网与 DNS rebinding；
>   - 保留合理的客户端网络用法：经 `netproxy.Proxy` 使用系统代理（本机/内网代理照常，但目标 URL 仍必须公网）、嵌入公网 IPv4 的 IPv6 NAT64（`64:ff9b::/96`）、FakeIP TUN 段（`198.18.0.0/15`）不拦截；确实要从 `localhost`/内网取图的调用方通过 `netimage.SetClient` 显式选择加入；
>   - `SetClient` GoDoc 与 `docs/ui/image.md`（含中文版）写明默认信任边界。
> - **上游测试**：`ui/netimage/client_test.go` 覆盖回环（IPv4/IPv6）、受限网段、非规范数值 IP、重定向校验、`net.Dialer.Control` 拨号拦截、本机代理兼容、`SetClient` 选择加入与重置。
> - **项目侧后续处理**：无需改动。本项目不使用 `ui/netimage`（文档图片只从集合目录读本地文件）。
> - **后续观察**：无。

---

# 原 issue 草案（保留原文）

## Issue 6：`ui/netimage` 默认不限制 URL 协议、回环/内网地址与重定向

**Title**

`ui/netimage: default client fetches any URL including loopback and follows redirects without checks`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

`netimage` downloads pictures from URLs and caches them. Its `fetch` (`ui/netimage/netimage.go:623-700`) uses `m.client`, defaulting to `http.DefaultClient` (`:643`), with a 60 s context timeout (`:645`), a 64 MiB byte cap (`:687`) and a 64 Mi pixel cap (`:474`). It does not:

- restrict the scheme (only http/https are possible via `http.Client`, but `SetClient` allows anything and `data:`/custom schemes fail late);
- block loopback/private/link-local addresses (SSRF) — `http://127.0.0.1:...`, `http://[::1]`, `http://169.254.169.254/latest/meta-data/...` are fetched;
- disable or validate redirects (`http.DefaultClient` follows up to 10 redirects, including to loopback from a public URL);
- pin the resolved IP (DNS rebinding).

`netimage` is often given image URLs from untrusted content (a note, a chat message, a feed). An app that passes such a URL lets the content make the app fetch internal services.

### Repro

```go
// In a test with an httptest server on 127.0.0.1:
srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	// image bytes
}))
netimage.Image(srv.URL + "/pic.png") // fetched: loopback is not blocked
```

### Actual

Loopback and private addresses are fetched like any public URL; redirects are followed blindly.

### Expected

Default to a safe client for `netimage` (block loopback/private/link-local/multicast addresses after DNS resolution, disable cross-host redirects or re-validate each hop, optionally pin the validated IP), or document that apps passing untrusted URLs must call `SetClient` with a guarded client. A `netimage.Options` hook to check the URL/host before fetching would also help.

### Workaround

Call `netimage.SetClient` with a custom `http.Client` whose `Transport` rejects non-public IPs and whose `CheckRedirect` validates each hop. The app in this repo does not use `netimage` (it loads images from local files only), so it is not exposed today.

### Relation to existing items

- `netproxy` (#4156) normalises loopback and scheme checks for proxy config, not for `netimage` fetches.
- `ui/markdown` `LoadImage` is caller-supplied; `netimage` is the framework's own fetcher.

### Suggested fix

Add a default guarded transport (SSRF protection as above) and/or a `netimage.Options.ValidateURL func(*url.URL) error` hook, and document the trust boundary in `docs/ui/image.md`. Add a test asserting a loopback URL is refused by default.
