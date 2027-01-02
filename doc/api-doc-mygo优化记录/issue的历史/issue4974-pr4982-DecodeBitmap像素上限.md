# 已归档：`DecodeBitmap` / `DecodeBitmapScaled` 没有像素上限（#4974）

> ## ✅ 已解决（v1.0.0-beta.20）
>
> - **解决版本**：`github.com/egoist/mygo v1.0.0-beta.20`（2026-12-31 发布，提交 `3d5e7e3`）
> - **上游 issue / PR**：#4974 / PR #4982 `fix(ui): cap DecodeBitmap and DecodeBitmapScaled dimensions and reject short headers`（Fixes #4974，2026-12-30 合并）
> - **归档日期**：2026-12-31
> - **解决方式**：在 `image.Decode` 之前先做头部检查：
>   - **64 Mi 像素上限** `maxBitmapPixels = maxStreamPNGAllocation / 4`（`= 64<<20`，与 `ui/netimage.maxPixels`、GIF/APNG/PNG 流式解码上限一致），`image.DecodeConfig` 后超限直接报错；
>   - **短文件伪造头部检查**：PNG `pngTooShort` 也用于 `decodeBitmapScaledPNG`；JPEG `jpegTooShort`（SOF0/SOF1 与渐进式 DC `Ss == 0`，按每 8×8 块 1 bit 的严格下界）挡掉 597 字节 8000×8000 这类伪造；GIF `gifTooShort`（首帧按 LZW 最大膨胀 2736 像素/字节）；BMP `bmpTooShort`（未压缩行字节数）；WebP `webpTooShort`（未压缩 `ALPH` 块）。
>   - 覆盖 `DecodeBitmap`、`DecodeBitmapScaled`，以及调用它们的 `ui.DecodeImage`、`markdown.FileImages`、`ui/richtext`。
> - **上游验证**：修复前 597 字节 8000×8000 JPEG 分配约 93.7 MB、16384×16384 JPEG 约 384 MB、短 GIF/WebP 约 62.5–256 MB、BMP 约 244 MB–1 GiB、`DecodeBitmapScaled` 短 PNG 约 114.5 MB；修复后全部返回错误且分配 < 1 MiB，正常可压缩图片仍能解码。测试在 `ui/bitmap*_test.go`（PR 正文列出复现数据）。
> - **项目侧后续处理**：无需改动，自动受益。`internal/app/doc_assets.go` 的 `docImageLoader` 继续用 `ui.DecodeBitmap`（现在带像素上限），`maxDocAssetBytes = 10 << 20` 仍保留（它管的是压缩后文件大小，与解码像素上限互补）。`internal/app/icons.go` 的 `DecodeBitmapScaled` 同样受益。
> - **后续观察**：无。

---

# 原 issue 草案（保留原文）

## Issue 3：`DecodeBitmap` / `DecodeBitmapScaled` 对 JPEG 等没有像素上限，小文件可占上百 MB

**Title**

`ui.DecodeBitmapScaled: JPEG/GIF/WebP have no pixel limit — a 597-byte JPEG allocates ~93 MB`

**Body**

### Environment

- `github.com/egoist/mygo v1.0.0-beta.19` (Go 1.27.4, Windows 11 / Linux, native UI)

### Summary

PNG has a decompression guard (`pngTooShort`, `ui/bitmap.go:211-235`) that refuses a PNG whose header claims more pixels than its bytes could inflate to, and the streaming PNG decoder caps allocation at 256 MiB (`ui/bitmap_png.go:19`). `NewGIFDecoder` also refuses a logical screen over 64 Mi pixels (`ui/gif.go:40-42`).

`DecodeBitmap` (`ui/image.go:74`) and `DecodeBitmapScaled` (`ui/bitmap.go:68`) call `image.Decode(bytes.NewReader(data))` for anything that is not a short PNG (`ui/bitmap.go:75`). For JPEG the stdlib decoder reads the SOF dimensions and allocates the full image (`image/jpeg` `image.NewRGBA` from header dimensions) before scanning data; for GIF first-frame decode, WebP and BMP (`x/image`) the same pattern applies.

Measured: a 597-byte JPEG whose SOF says 8000×8000 allocates **~93 MB** in `ui.DecodeBitmapScaled` before failing with "missing 0xff00 sequence". A 16k×16k claim (a few hundred bytes) would ask for hundreds of MB. `ui/netimage` already guards this in its own `safeDecode` (`ui/netimage/netimage.go:468-476`: `maxPixels = 64 << 20` checked via `image.DecodeConfig`), so the framework knows the risk; the public `ui.DecodeBitmap`/`DecodeBitmapScaled` and `markdown.FileImages` do not apply it.

This matters for apps that decode images from untrusted input: imported/synced collections (`doc_assets.go:109` calls `ui.DecodeBitmap`), pasted images, markdown previews, `FileImages`.

### Repro

```go
// Start from a valid tiny JPEG, patch its SOF0 height/width to 8000x8000.
sof := ... // 597 bytes
runtime.GC()
var m1, m2 runtime.MemStats
runtime.ReadMemStats(&m1)
_, err := ui.DecodeBitmapScaled(sof, 64)
runtime.ReadMemStats(&m2)
fmt.Println(err, (int64(m2.HeapAlloc)-int64(m1.HeapAlloc))/1024, "KB")
// invalid JPEG format: missing 0xff00 sequence 93774 KB
```

### Actual

~93 MB allocated for a 597-byte file, before any error.

### Expected

`DecodeBitmap` / `DecodeBitmapScaled` should check `image.DecodeConfig` dimensions (e.g. a configurable or fixed pixel cap like `netimage`'s `maxPixels`, or a cap on `DecodeBitmapScaled`'s `maxSide` scaled dimensions) before calling `image.Decode`, and return an error instead of allocating. A pixel budget for `DecodeBitmap` (no `maxSide`) is also needed.

### Workaround

Call `image.DecodeConfig` and reject large dimensions before `ui.DecodeBitmap`; or use `ui/netimage`'s `safeDecode` pattern (recover panic + `DecodeConfig` + `maxPixels`). The app's `docImageLoader` does neither today; it relies on `maxDocAssetBytes = 10 << 20` on the compressed file size, which does not bound decoded pixels.

### Relation to existing items

- #3665 / #3666 capped APNG/thumbnail fallback by PNG header claims.
- #4555 / #2750 / #2732 optimised decoding (stream JPEG/PNG) but did not add a dimension cap.
- #868 added `DecodeImage`; no cap mentioned.
- `ui/netimage` has its own `maxPixels`; public `ui` decoders do not.

### Suggested fix

Before `image.Decode` in `DecodeBitmap`/`DecodeBitmapScaled`, run `image.DecodeConfig` and reject when `w*h` exceeds a limit (e.g. 64 Mi pixels, matching `netimage.maxPixels`), or when a scaled decode would need more than `maxSide`-bounded output. Add a test with the patched JPEG above asserting an error and a small heap delta.
