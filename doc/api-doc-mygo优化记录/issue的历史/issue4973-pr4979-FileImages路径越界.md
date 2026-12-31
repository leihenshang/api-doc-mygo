# 已归档：`markdown.FileImages` 允许 `../` 与绝对路径读出目录（#4973）

> ## ✅ 已解决（v1.0.0-beta.20）
>
> - **解决版本**：`github.com/egoist/mygo v1.0.0-beta.20`（2026-12-31 发布，提交 `3d5e7e3`）
> - **上游 issue / PR**：#4973 / PR #4979 `fix(markdown): confine FileImages reads to dir via os.OpenRoot`（Fixes #4973，2026-12-30 合并）
> - **归档日期**：2026-12-31
> - **解决方式**：`FileImages(dir)` 改用 `os.OpenRoot(dir)` + `root.ReadFile(filepath.FromSlash(url))`（每次调用开关，不长期持有目录描述符）。`..` 越级、绝对路径、UNC 与 Windows 盘符路径、逃出 `dir` 的符号链接都由 `os.Root` 拒绝，目录内相对路径与目录内相对符号链接仍可用；空 URL、`data:`、`file:`（大小写不敏感）与 `://` 在碰文件系统前就被拒。`docs/ui/markdown.md` 与中文版同步写明该约束。
> - **上游测试**：`ui/markdown/fileimages_test.go` `TestFileImagesConfinesToDir`（相对/子目录/目录内符号链接可读；`../`、绝对路径、`file:`/`data:`/`https://`、UNC 与 Windows 越级、空 `dir`、逃出的相对/绝对/目录符号链接全部拒绝）。
> - **项目侧后续处理**：无需改动。本项目继续用自己的 `docAssetPath`（`internal/app/doc_assets.go`）：它除了防越界，还负责 `/doc-assets/<sha256>` 内容寻址映射、扩展名尝试与 `redact.Under` 校验，`markdown.FileImages` 不是等价替代。
> - **后续观察**：无。

---

# 原 issue 草案（保留原文）

## Issue 2：`markdown.FileImages` 允许相对路径和绝对路径读出目录

**Title**

`markdown.FileImages: "../" and absolute paths load files outside the document directory`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

`markdown.FileImages(dir)` (`ui/markdown/image.go:89`) is the documented loader for a document's local images (`docs/ui/markdown.md:355`). It only rejects URLs with `://` or `data:`:

```go
if strings.Contains(url, "://") || strings.HasPrefix(url, "data:") {
	return nil, os.ErrNotExist
}
path := strings.TrimPrefix(url, "file:")
if !filepath.IsAbs(path) {
	path = filepath.Join(dir, filepath.FromSlash(path))
}
data, err := os.ReadFile(path)
```

`filepath.Join(dir, "../secret.png")` resolves to the parent of `dir`, and an absolute path (`/etc/passwd`, `C:\...\secret.png`) or `file:C:\...\secret.png` is read as-is. A Markdown document opened from an untrusted source (an imported collection, a shared file, an AI reply) can therefore make the app read and decode any readable image file on disk — including its existence being revealed through the alt-text fallback vs. rendered image.

The app in this repo had to write its own resolver (`docAssetPath`, `doc_assets.go:41-84`) that rejects `/`, `\`, `..` escapes via `filepath.Clean` + prefix check, because it renders documents from imported/synced collections.

### Repro

```go
dir := t.TempDir()
os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
// write a valid PNG to filepath.Join(dir, "secret.png")
load := markdown.FileImages(filepath.Join(dir, "docs"))
for _, ref := range []string{"../secret.png", secret, "file:" + secret} {
	src, err := load(ref)
	fmt.Println(ref, src != nil, err)
}
// ../secret.png true <nil>
// <abs path>   true <nil>
// file:<abs>   true <nil>
```

### Actual

All three load the file outside `dir`.

### Expected

`FileImages(dir)` should confine reads to `dir`: reject `..` traversal, absolute paths, and `file:` with an absolute path (or only accept paths that resolve inside `dir` after `filepath.Clean` + prefix check). Symlinks escaping `dir` should be handled the same way.

### Workaround

Implement your own loader with a boundary check (as `doc_assets.go` does) or pre-filter image destinations. `FileImages` is only a convenience, but it is the one the docs recommend, so apps following the docs are exposed.

### Relation to existing items

No issue/PR mentions `FileImages` or path traversal in it.

### Suggested fix

In `FileImages`, clean and join the path, then check `filepath.Rel(dir, path)` does not start with `..` and is not absolute; reject absolute refs (or only allow those under `dir`). Add tests for `../`, absolute, `file:` and symlink escape.
