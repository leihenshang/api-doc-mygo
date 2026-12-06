// MD 文档编辑器：源码、预览、分屏三种视图，共用一份 Markdown 源码。
//
// 它既用于 `go run . -md-editor` 的独立实验窗口，也内嵌在集合的文档页签里。
//
// 富文本（WYSIWYG）视图已经移除：mygo 的 richtext 不保存围栏代码块的语言，
// 「富文本 → Markdown」的往返会把 ```mermaid 洗成 ```，一次误编辑就足以让
// 文档里的图退化成代码块。源码 + 预览 + 分屏不经过这层转换，源码即真相。
package app

import (
	"api-doc-mygo/internal/channel"
	"log"
	"math"
	"strings"
	"unicode"

	"api-doc-mygo/internal/mermaid"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"
)

const (
	modeSource  = iota // Markdown 源码
	modePreview        // 渲染预览
	modeSplit          // 左源码右预览
)

// modeLabels is a function, not a package-level slice: T reads the current
// language, and a slice built at init would freeze the startup language.
func modeLabels() []string { return []string{T("源码"), T("预览"), T("分屏")} }

// mdDemoSource 是一份覆盖常见语法的示例文档，用于直观看到三种视图的效果。
// 用双引号拼接以便直接写出反引号。
const mdDemoSource = "# MyGo MD 编辑器 · 可行性实验\n\n" +
	"这是一份 Markdown **源码**：左边写，右边 *实时预览*，也可以在 ~~源码~~ 与预览之间切换。" +
	"底层用的是 mygo 原生的 `ui/editor` 与 `ui/markdown`，不依赖浏览器内核。\n\n" +
	"## 支持的能力\n\n" +
	"- **文本格式**：粗体、*斜体*、~~删除线~~、`行内代码`、[链接](https://github.com/egoist/mygo)\n" +
	"- 列表、任务列表、引用和代码块\n" +
	"- GFM 表格、脚注与数学公式\n\n" +
	"### 待办清单\n\n" +
	"- [x] 源码编辑（语法高亮 + 工具栏）\n" +
	"- [x] 原生渲染预览\n" +
	"- [ ] 换成你自己的文档试试\n\n" +
	"> 小技巧：分屏模式下改左边，右边同一帧就会重排。\n\n" +
	"```go\n" +
	"func main() {\n" +
	"\tfmt.Println(\"hello, mygo\")\n" +
	"}\n" +
	"```\n\n" +
	"| 模式 | 组件 | 说明 |\n" +
	"|---|---|---|\n" +
	"| 源码 | `editor.View` | Markdown 语法高亮 |\n" +
	"| 预览 | `markdown.View` | CommonMark + GFM 渲染 |\n" +
	"| 分屏 | `ui.SplitPercent` | 左源码右预览，同帧重排 |\n" +
	"\n## Mermaid 图表\n\n" +
	"预览用 mygo 原生绘制，不加载 JS；不支持的语法会回退成代码块并说明原因。\n\n" +
	"```mermaid\nflowchart TD\n" +
	"  A[Markdown 代码块] --> B{language 是 mermaid?}\n" +
	"  B -->|是| C[解析 flowchart / sequenceDiagram]\n" +
	"  B -->|否| D[CommonMark 渲染]\n" +
	"  C --> E[原生 Painter 绘制]\n" +
	"```\n\n" +
	"```mermaid\nsequenceDiagram\n" +
	"  participant U as 用户\n" +
	"  participant M as mdEditor\n" +
	"  participant R as Mermaid 渲染器\n" +
	"  U->>M: 打开文档\n" +
	"  M->>R: 解析 mermaid 代码块\n" +
	"  alt 语法受支持\n" +
	"    R-->>M: 布局并绘制\n" +
	"  else 不支持\n" +
	"    R-->>M: 回退为代码块\n" +
	"  end\n" +
	"  M-->>U: 预览\n" +
	"```\n"

// mdEditor 是 MD 编辑器的状态。source 是唯一真相源，其余视图都是它的投影。
// 它既用于独立实验窗口，也内嵌在集合的文档页签里。
type mdEditor struct {
	mode         int
	lastMode     int
	source       string
	code         *editor.State // 源码视图编辑的 buffer
	mdOpts       markdown.Options
	status       string
	showHints    bool
	onSave       func() // 文档页签的保存回调；nil 表示实验窗口
	onExport     func() // 文档导出回调
	onEdit       func() // 文档内容变化回调
	dirty        bool   // 自上次保存以来有改动
	splitPercent float32
	onLayout     func(mode int, split float32)
	// syncScroll makes the preview follow the source's scroll in split view,
	// and onSync remembers that choice. Both panes scroll otherwise.
	syncScroll bool
	onSync     func(on bool)
	// previewScroll is what the preview shows from: the scroll container writes
	// it as the user scrolls, and splitSync writes it to follow the source.
	// lastSourceY is the source offset it was last aligned to, so that a frame
	// in which nothing moved writes nothing.
	previewScroll ui.ScrollState
	lastSourceY   float64
	synced        bool
	// loadImage resolves a Markdown image reference to bytes for the preview.
	// Documents keep `/doc-assets/<hash>` and relative `./assets/…` references;
	// both must read from the collection so a preview works offline.
	loadImage func(string) (ui.ImageSource, error)
}

// mdDefaultMode is the view a document opens in. It follows settings.json
// (mdEditorMode) and only affects newly opened editors, so a temporary switch
// inside a tab is never written back to disk. Split is the default because it
// is the one view that both shows the document and lets it be edited.
var mdDefaultMode = modeSplit

// mdModeFromName maps the settings value to the internal mode constant.
func mdModeFromName(name string) int {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "source":
		return modeSource
	case "preview":
		return modePreview
	case "split":
		return modeSplit
	default:
		return modeSplit
	}
}

func newMDEditor(src string) *mdEditor {
	e := &mdEditor{source: src, lastMode: mdDefaultMode, status: T("就绪"), showHints: true, splitPercent: 50, syncScroll: true}
	// Mermaid fences render with native mygo painting; unsupported syntax
	// falls back to the highlighted code block with an explanation. The same
	// options serve the request-docs preview in view_request.go.
	e.mdOpts = *mermaid.Options()
	e.mdOpts.LoadImage = e.loadImage
	e.reload(src)
	e.mode, e.lastMode = mdDefaultMode, mdDefaultMode
	return e
}

// setImageLoader points the preview at the collection's assets. It is set when
// a document is opened, because the editor itself does not know which root the
// document belongs to.
func (e *mdEditor) setImageLoader(fn func(string) (ui.ImageSource, error)) {
	e.loadImage = fn
	e.mdOpts.LoadImage = fn
}

// reload 用一份新的 Markdown 源码重建视图，不保留历史。
func (e *mdEditor) reload(src string) {
	e.source = src
	buf := editor.NewBuffer(src)
	buf.SetLanguage(editor.LanguageFor("doc.md"))
	e.code = &editor.State{Buffer: buf, SoftWrap: true}
	e.dirty = false
	e.mode, e.lastMode = mdDefaultMode, mdDefaultMode
	// A new document starts at its top: drop the offset the last one left in
	// the preview, and make the next split frame align the two again.
	e.previewScroll.Y = 0
	e.lastSourceY, e.synced = 0, false
}

// currentSource 返回当前视图里的 Markdown 真相源：源码与分屏都从 buffer 取，
// 预览模式没有编辑，返回 source。
func (e *mdEditor) currentSource() string {
	if e.mode == modeSource || e.mode == modeSplit {
		return e.code.Buffer.String()
	}
	return e.source
}

// markEdited 记录一次编辑（用于页签脏标记）。
func (e *mdEditor) markEdited() {
	e.dirty = true
	if e.onEdit != nil {
		e.onEdit()
	}
}

// view 是实验窗口的根视图。
func (e *mdEditor) view(c *ui.Context) {
	e.body(c, true)
}

// embeddedView 是文档页签里的紧凑视图：没有实验标题和提示行，底部有保存按钮。
func (e *mdEditor) embeddedView(c *ui.Context) {
	e.body(c, false)
}

// body 渲染编辑器。standalone 决定是实验窗口还是文档页签的紧凑布局。
// 模式选择器放在最前，点击后同帧即可完成同步。
func (e *mdEditor) body(c *ui.Context, standalone bool) {
	if e.mode != e.lastMode {
		e.switchMode(e.lastMode, e.mode)
		e.lastMode = e.mode
		if e.onLayout != nil {
			e.onLayout(e.mode, e.splitPercent)
		}
	}

	// Padding(top, right, bottom, left). Keep it tight: the old layout used
	// generous padding plus three stacked hint lines, leaving big empty bands
	// above and below the editor.
	pad := []float32{6, 10, 6, 10}
	if standalone {
		pad = []float32{8, 14, 8, 14}
	}
	ui.Column(c).Fill().Gap(6).Padding(pad...).Children(func() {
		e.modeSelector(c)
		if standalone {
			// One compact heading line instead of three stacked paragraphs: the old
			// title + two description lines left a wide empty band above the editor.
			line := T("MD 编辑器 · 可行性实验 — 源码 / 预览 / 分屏共用一份 Markdown")
			if e.showHints {
				line += T("（改左边，右边同帧重排）")
			}
			ui.Text(c, line).Bold().FontSize(14).SingleLine()
		}

		if e.mode == modeSource || e.mode == modeSplit {
			e.sourceToolbar(c)
		}

		switch e.mode {
		case modeSource:
			e.sourceView(c)
		case modePreview:
			e.previewView(c)
		case modeSplit:
			e.splitView(c)
		}

		if standalone {
			e.statusBar(c)
		} else {
			e.docStatusBar(c)
		}
	})
}

// modeSelector 渲染三模式切换。
func (e *mdEditor) modeSelector(c *ui.Context) {
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, T("视图")).FontSize(12).TextColor(c.Theme().TextMuted)
		ui.Segmented(c, &e.mode, modeLabels()...).Label(T("编辑模式"))
		ui.Spacer(c).Grow(1)
	})
}

// switchMode 把源码视图的编辑结果收进 source；预览与分屏读的都是它。
func (e *mdEditor) switchMode(from, to int) {
	if from == modeSource || from == modeSplit {
		e.source = e.code.Buffer.String()
	}
	if to == modeSource {
		e.code.Buffer.Reset(e.source)
	}
	if to == modeSplit {
		// Align the preview as soon as the split shows, even when the source
		// scroll has not moved since the last split was left.
		e.synced = false
	}
	e.status = T("已切换到「") + modeLabels()[to] + T("」并同步")
}

// sourceToolbar inserts Markdown around the source selection. Every command
// is one buffer edit, so one undo reverts the whole insertion.
func (e *mdEditor) sourceToolbar(c *ui.Context) {
	t := c.Theme()
	button := func(text, label, tip string, run func()) {
		// Deliberately compact: the markdown toolbar is a strip of icon-sized
		// buttons inside a 30 DIP band, not a form row.
		if ui.Button(c, text).Padding(4, 9).MinWidth(30).Label(label).Tooltip(tip).Clicked() {
			run()
		}
	}
	ui.Row(c).Gap(4).Wrap().AlignItems(ui.Center).Children(func() {
		button("B", T("源码加粗"), T("加粗选中文本"), func() { e.wrapSource("**", "**", T("粗体")) })
		button("I", T("源码斜体"), T("斜体选中文本"), func() { e.wrapSource("*", "*", T("斜体")) })
		button("</>", T("源码行内代码"), T("行内代码"), func() { e.wrapSource("`", "`", T("代码")) })
		button("{}", T("源码代码块"), T("代码块"), func() { e.wrapSource("```\n", "\n```", "code") })
		button(T("链接"), T("源码链接"), T("插入链接"), func() { e.insertLink() })
		button("❝", T("源码引用"), T("引用当前行"), func() { e.prefixSourceLines("> ") })
		button("•", T("源码列表"), T("无序列表"), func() { e.prefixSourceLines("- ") })
		button(T("表格"), T("源码表格"), T("插入表格"), func() { e.insertSource(T("| 列 1 | 列 2 |\n| --- | --- |\n|  |  |\n")) })
		ui.Spacer(c).Grow(1)
		ui.Text(c, T("源码工具栏")).FontSize(11).TextColor(t.TextMuted)
	})
}

func (e *mdEditor) sourceSelection() (int, int) {
	sel := e.code.Selection()
	start, end := sel.Start(), sel.End()
	if start == end {
		text := e.code.Buffer.String()
		lineStart := strings.LastIndexByte(text[:start], '\n') + 1
		lineEnd := strings.IndexByte(text[start:], '\n')
		if lineEnd < 0 {
			lineEnd = len(text)
		} else {
			lineEnd += start
		}
		return lineStart, lineEnd
	}
	return start, end
}

func (e *mdEditor) wrapSource(prefix, suffix, placeholder string) {
	start, end := e.sourceSelection()
	selected := e.code.Buffer.Slice(start, end)
	if selected == "" {
		selected = placeholder
	}
	e.replaceSource(start, end, prefix+selected+suffix)
}

func (e *mdEditor) insertLink() {
	start, end := e.sourceSelection()
	selected := e.code.Buffer.Slice(start, end)
	if selected == "" {
		selected = T("链接")
	}
	e.replaceSource(start, end, "["+selected+"](https://)")
}

func (e *mdEditor) prefixSourceLines(prefix string) {
	start, end := e.sourceSelection()
	selected := e.code.Buffer.Slice(start, end)
	lines := strings.Split(selected, "\n")
	for i := range lines {
		lines[i] = prefix + lines[i]
	}
	e.replaceSource(start, end, strings.Join(lines, "\n"))
}

func (e *mdEditor) insertSource(text string) {
	start := e.code.Selection().Head
	e.replaceSource(start, start, text)
}

func (e *mdEditor) replaceSource(start, end int, text string) {
	e.code.Buffer.Transact(func() {
		e.code.Buffer.Edit(editor.Edit{Start: start, End: end, Text: text})
	})
	e.code.SetSelections(editor.Selection{Anchor: start + len(text), Head: start + len(text)})
	e.source = e.code.Buffer.String()
	e.markEdited()
	e.status = T("源码已编辑")
}

// sourceView 是带 Markdown 语法高亮的源码编辑区，编辑后回写 source。
func (e *mdEditor) sourceView(c *ui.Context) {
	t := c.Theme()
	v0 := e.code.Buffer.Version()
	ui.Column(c).Grow(1).MinHeight(0).Border(1, t.Border).Radius(t.Radius).Children(func() {
		editor.View(c, e.code).Grow(1).FillWidth()
	})
	if v1 := e.code.Buffer.Version(); v1 != v0 {
		e.source = e.code.Buffer.String()
		e.status = T("源码已编辑，预览已同步")
		e.markEdited()
	}
}

// splitView is the document page's left-source/right-preview mode. Editing
// the source updates the preview source on the same frame.
func (e *mdEditor) splitView(c *ui.Context) {
	t := c.Theme()
	// Before either pane is built: the preview's scroll container adopts the
	// offset written here while it builds, so both panes move in the same
	// frame. The source offset is the one the last frame laid out, so the
	// preview trails a typed reveal by at most one frame.
	e.splitSync()
	left := func() {
		ui.Column(c).Fill().MinWidth(0).Border(1, t.Border).Radius(t.Radius).Children(func() {
			v0 := e.code.Buffer.Version()
			editor.View(c, e.code).Grow(1).FillWidth()
			if e.code.Buffer.Version() != v0 {
				e.source = e.code.Buffer.String()
				e.markEdited()
			}
		})
	}
	right := func() {
		ui.Scroll(c).Fill().MinWidth(0).Border(1, t.Border).Radius(t.Radius).Background(t.Background).
			TrackScroll(&e.previewScroll).Children(func() {
			ui.Column(c).Fill().Padding(10, 14).Children(func() {
				markdown.View(c, e.code.Buffer.String(), &e.mdOpts)
			})
		})
	}
	before := e.splitPercent
	ui.SplitPercent(c, &e.splitPercent, left, right).Fill().MinHeight(0).
		SplitLimits(ui.SplitLimits{FirstMin: 120, SecondMin: 120})
	if e.splitPercent != before && e.onLayout != nil {
		e.onLayout(e.mode, e.splitPercent)
	}
}

// splitSync aligns the preview with the source in split view.
//
// A line of Markdown is not a row of the rendering: ten lines of a mermaid
// fence become a few hundred DIPs, one long paragraph becomes a single block.
// So the panes follow the same proportion of what each can scroll rather than
// the same offset. Both say how far they are through their own content, which
// keeps a heading in view on the right while it is written on the left, short
// of the drift that differing block heights cause by the end of a long one.
//
// Only the source drives it: the preview is read-only, and writing while the
// user scrolls the preview (or while its own inertia runs) would fight them.
// The write is skipped unless the source actually moved, because every write
// stops the preview's inertia (ScrollState's beginMove and haltSnap).
func (e *mdEditor) splitSync() {
	if !e.syncScroll || e.mode != modeSplit {
		return
	}
	y := e.code.ScrollY()
	if e.synced && math.Abs(y-e.lastSourceY) < 0.5 {
		return
	}
	maxY := e.previewScroll.MaxY
	if maxY <= 0 {
		// The preview has not been laid out yet: the next frame has its height
		// and aligns them then.
		return
	}
	e.previewScroll.Y = float32(e.sourceRatio(y) * float64(maxY))
	e.lastSourceY, e.synced = y, true
}

// sourceRatio is how far the source is through the part it can scroll: 0 at
// the top, 1 at the end. LineTop of the line count is the height of every
// line; ViewportHeight is the part the editor shows. The editor scrolls its
// last line up to the top (NoScrollPastEnd is off), so the end is a line
// short of this: the ratio reaches 1 slightly early, which the container
// clamps.
func (e *mdEditor) sourceRatio(y float64) float64 {
	span := e.code.LineTop(e.lineCount()) - e.code.ViewportHeight()
	if span <= 1 {
		return 0
	}
	return min(1, max(0, y/span))
}

// lineCount is the number of lines of the source, the one after the last
// newline included, which LineTop measures as its height.
func (e *mdEditor) lineCount() int {
	return strings.Count(e.code.Buffer.String(), "\n") + 1
}

// previewView 是只读的 Markdown 渲染视图。
func (e *mdEditor) previewView(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Grow(1).Border(1, t.Border).Radius(t.Radius).Background(t.Background).Children(func() {
		ui.Column(c).Fill().Padding(12, 16).Children(func() {
			markdown.View(c, e.source, &e.mdOpts)
		})
	})
}

// statusBar 展示实时统计与全局操作。统计基于 source，保证与当前模式无关。
func (e *mdEditor) statusBar(c *ui.Context) {
	t := c.Theme()
	plain := richtext.ParseMarkdown(e.source).PlainText()
	words := len(strings.FieldsFunc(plain, unicode.IsSpace))
	chars := len([]rune(plain))

	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Textf(c, T("%s · %d 字 · %d 字符 · Markdown %d 字符 · %s"), modeLabels()[e.mode], words, chars, len([]rune(e.source)), e.status).FontSize(12).TextColor(t.TextMuted).Grow(1)
		ui.Checkbox(c, &e.showHints, T("显示提示")).Label(T("显示提示"))
		if controlButton(c, T("载入示例"), T("载入示例")).Clicked() {
			e.reset()
		}
		if controlButton(c, T("复制 Markdown"), T("复制 Markdown")).Clicked() {
			c.Services().WriteClipboard(e.source)
			e.status = T("已复制 Markdown 到剪贴板")
		}
	})
}

// docStatusBar is the compact footer for a document tab: stats plus a save
// button wired to the tab's save callback.
func (e *mdEditor) docStatusBar(c *ui.Context) {
	t := c.Theme()
	plain := richtext.ParseMarkdown(e.currentSource()).PlainText()
	words := len(strings.FieldsFunc(plain, unicode.IsSpace))

	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		mark := ""
		if e.dirty {
			mark = T(" · 未保存")
		}
		lines := len(strings.Split(e.currentSource(), "\n"))
		ui.Textf(c, T("%d 行 · %d 字%s · %s"), lines, words, mark, modeLabels()[e.mode]).FontSize(11).TextColor(t.TextMuted).Grow(1)
		// Only the split view has two panes to sync; the others show nothing
		// this switch could do.
		if e.mode == modeSplit && ui.Checkbox(c, &e.syncScroll, T("同步滚动")).Label(T("同步滚动")).Changed() {
			// Re-align at once when it is turned back on, rather than waiting
			// for the source to scroll again.
			e.synced = false
			if e.onSync != nil {
				e.onSync(e.syncScroll)
			}
		}
		if controlButton(c, T("复制预览"), T("复制预览文本")).Clicked() {
			c.Services().WriteClipboard(richtext.ParseMarkdown(e.currentSource()).PlainText())
			e.status = T("已复制预览文本")
		}
		if e.onExport != nil && controlButton(c, T("导出"), T("导出文档")).Clicked() {
			e.onExport()
		}
		if e.onSave != nil && controlPrimaryButton(c, T("保存文档"), T("保存文档")).Clicked() {
			e.onSave()
		}
	})
}

func (e *mdEditor) reset() {
	e.source = mdDemoSource
	e.code.Buffer.Reset(e.source)
	// The source may still be scrolled where it was; the next split frame
	// realigns the preview to it rather than leaving a stale offset.
	e.synced = false
	e.status = T("已载入示例文档")
}

// runMDEditor 启动独立实验窗口，不加载集合、不启动 Mock 服务。
// mode 是初始模式，方便直接查看某一种视图。
func runMDEditor(mode int) {
	e := newMDEditor(mdDemoSource)
	e.mode, e.lastMode = mode, mode
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Role: mygo.RoleFileMenu},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleFormatMenu},
			{Role: mygo.RoleWindowMenu},
		}))
		mygo.NewWindow(mygo.WindowOptions{
			Title:     T("MD 编辑器 · 可行性实验"),
			Width:     1200,
			Height:    820,
			MinWidth:  820,
			MinHeight: 560,
			StateKey:  channel.AppDir() + "-mdeditor",
			Content:   ui.View(e.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
