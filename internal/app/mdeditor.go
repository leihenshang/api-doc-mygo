// MD 富文本编辑器可行性实验。
//
// 这是 mygo 原生 UI 能力的一个验证窗口，与 api-doc-go client 的请求功能无关，
// 通过 `go run . -md-editor` 单独启动。它把 mygo 自带的三套组件串起来：
//
//  1. 富文本（所见即所得）：ui/richtext 的 Editor + Document
//  2. Markdown 源码：ui/editor 的 View（Markdown 语法高亮）
//  3. 渲染预览：ui/markdown 的 View（CommonMark + GFM）
//
// 三者以一份 Markdown 源码为唯一真相源，用 richtext.ParseMarkdown 与
// Text.Markdown() 做双向转换。切换模式时把当前模式的编辑结果收进 source，
// 再让目标模式从 source 重新加载，以此验证「富文本 ⇄ 源码 ⇄ 预览」能否一致。
package app

import (
	"log"
	"strings"
	"unicode"

	"api-doc-mygo/internal/mermaid"

	"github.com/egoist/mygo/transfer"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"
)

const (
	modeRich    = iota // 富文本所见即所得
	modeSource         // Markdown 源码
	modePreview        // 渲染预览
	modeSplit          // 左源码右预览
)

// modeLabels is a function, not a package-level slice: T reads the current
// language, and a slice built at init would freeze the startup language.
func modeLabels() []string { return []string{T("富文本"), T("源码"), T("预览"), T("分屏")} }

// mdDemoSource 是一份覆盖常见语法的示例文档，用于直观看到三种模式的效果。
// 用双引号拼接以便直接写出反引号。
const mdDemoSource = "# MyGo MD 编辑器 · 可行性实验\n\n" +
	"这是一个**富文本编辑器**：既能像 Word 一样*所见即所得*地编辑，也能切换到 ~~Markdown 源码~~ 和渲染预览。" +
	"底层用的是 mygo 原生的 `ui/richtext` 与 `ui/markdown`，不依赖浏览器内核。\n\n" +
	"## 支持的能力\n\n" +
	"- **文本格式**：粗体、*斜体*、~~删除线~~、`行内代码`、[链接](https://github.com/egoist/mygo)\n" +
	"- 列表、任务列表、引用和代码块\n" +
	"- GFM 表格、脚注与数学公式\n\n" +
	"### 待办清单\n\n" +
	"- [x] 富文本编辑（工具栏 + 快捷键）\n" +
	"- [x] Markdown 双向转换\n" +
	"- [ ] 换成你自己的文档试试\n\n" +
	"> 小技巧：在富文本模式下输入 `# `、`- `、`**bold**`，会自动变成标题、列表和粗体。\n\n" +
	"```go\n" +
	"func main() {\n" +
	"\tfmt.Println(\"hello, mygo\")\n" +
	"}\n" +
	"```\n\n" +
	"| 模式 | 组件 | 说明 |\n" +
	"|---|---|---|\n" +
	"| 富文本 | `richtext.Editor` | 所见即所得，Markdown 快捷输入 |\n" +
	"| 源码 | `editor.View` | Markdown 语法高亮 |\n" +
	"| 预览 | `markdown.View` | CommonMark + GFM 渲染 |\n" +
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
	doc          *richtext.Document // 富文本模式编辑的文档
	code         *editor.State      // 源码模式编辑的 buffer
	mdOpts       markdown.Options
	status       string
	linkOpen     bool
	linkURL      string
	showHints    bool
	richDirty    bool   // 富文本内容被改动、尚未导出到 source
	onSave       func() // 文档页签的保存回调；nil 表示实验窗口
	onExport     func() // 文档导出回调
	onEdit       func() // 文档内容变化回调
	dirty        bool   // 自上次保存以来有改动
	splitPercent float32
	onLayout     func(mode int, split float32)
	onImage      func([]byte) (string, error)
	// loadImage resolves a Markdown image reference to bytes for the preview.
	// Documents keep `/doc-assets/<hash>` and relative `./assets/…` references;
	// both must read from the collection so a preview works offline.
	loadImage func(string) (ui.ImageSource, error)
}

// mdDefaultMode is the view a document opens in. It follows settings.json
// (mdEditorMode) and only affects newly opened editors, so a temporary switch
// inside a tab is never written back to disk.
var mdDefaultMode = modeRich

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
		return modeRich
	}
}

func newMDEditor(src string) *mdEditor {
	e := &mdEditor{source: src, lastMode: mdDefaultMode, status: T("就绪"), showHints: true, splitPercent: 50}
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

// reload 用一份新的 Markdown 源码重建三个视图，不保留历史。
func (e *mdEditor) reload(src string) {
	e.source = src
	e.doc = richtext.NewDocument(richtext.ParseMarkdown(src))
	buf := editor.NewBuffer(src)
	buf.SetLanguage(editor.LanguageFor("doc.md"))
	e.code = &editor.State{Buffer: buf, SoftWrap: true}
	e.richDirty = false
	e.dirty = false
	e.mode, e.lastMode = modeRich, modeRich
}

// currentSource 返回当前视图里的 Markdown 真相源：切模式前先把正在编辑的
// 视图内容收进 source，避免保存时漏掉源码模式或富文本模式的未同步改动。
func (e *mdEditor) currentSource() string {
	if e.mode == modeSource || e.mode == modeSplit {
		return e.code.Buffer.String()
	}
	if e.mode == modeRich && e.richDirty {
		return e.doc.Text().Markdown()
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
			line := T("MD 富文本编辑器 · 可行性实验 — 富文本 / 源码 / 预览共用一份 Markdown")
			if e.showHints {
				line += T("（输入 # 、- 、**粗体** 可即时格式化）")
			}
			ui.Text(c, line).Bold().FontSize(14).SingleLine()
		}

		if e.mode == modeRich {
			e.toolbar(c)
		} else if e.mode == modeSource || e.mode == modeSplit {
			e.sourceToolbar(c)
		}

		switch e.mode {
		case modeRich:
			e.richView(c)
		case modeSource:
			e.sourceView(c)
		case modePreview:
			e.previewView(c)
		case modeSplit:
			e.splitView(c)
		}

		// 只有富文本真的被改动才重新序列化；单纯切换模式不破坏原 Markdown
		// 源码（richtext 的往返不保留代码块语言等信息）。
		if e.mode == modeRich && e.richDirty {
			e.source = e.doc.Text().Markdown()
			e.richDirty = false
			e.status = T("格式已修改，Markdown 已同步")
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

// switchMode 把 from 模式的编辑结果收进 source，再让 to 模式从 source 加载。
func (e *mdEditor) switchMode(from, to int) {
	switch from {
	case modeRich:
		// 富文本的改动已在发生时导出；这里兜底处理尚未导出的改动。
		if e.richDirty {
			e.source = e.doc.Text().Markdown()
			e.richDirty = false
		}
	case modeSource:
		e.source = e.code.Buffer.String()
	}
	switch to {
	case modeRich:
		e.doc.SetText(richtext.ParseMarkdown(e.source))
	case modeSource:
		e.code.Buffer.Reset(e.source)
	}
	e.status = T("已切换到「") + modeLabels()[to] + T("」并同步")
}

// richView 是所见即所得编辑区。用户的编辑实时回写 source，保证另两种模式立即跟上。
func (e *mdEditor) richView(c *ui.Context) {
	changed := richtext.Editor(c, e.doc, richtext.EditorOptions{
		Label:         T("MD 富文本编辑器"),
		Placeholder:   T("开始写作…"),
		OnLinkCommand: func() { e.openLink() },
		OnCommand: func(name string) bool {
			if name == "paste" {
				return e.pasteImage(c)
			}
			return false
		},
	}).Grow(1).FillWidth().Changed()
	if changed {
		e.source = e.doc.Text().Markdown()
		e.richDirty = false
		e.status = T("富文本已编辑，Markdown 已同步")
		e.markEdited()
	}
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
		e.status = T("源码已编辑，切回富文本将重新解析")
		e.markEdited()
	}
}

// splitView is the document page's left-source/right-preview mode. Editing
// the source updates the preview source on the same frame.
func (e *mdEditor) splitView(c *ui.Context) {
	t := c.Theme()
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
		ui.Scroll(c).Fill().MinWidth(0).Border(1, t.Border).Radius(t.Radius).Background(t.Background).Children(func() {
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

// previewView 是只读的 Markdown 渲染视图。
func (e *mdEditor) previewView(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Grow(1).Border(1, t.Border).Radius(t.Radius).Background(t.Background).Children(func() {
		ui.Column(c).Fill().Padding(12, 16).Children(func() {
			markdown.View(c, e.source, &e.mdOpts)
		})
	})
}

// toolbar 用 Document.Formatting() 反映选区格式，命令直接作用于选区。
// KeepFocus 让点击工具栏后键盘焦点仍留在编辑器，选中文字后可直接改格式。
func (e *mdEditor) toolbar(c *ui.Context) {
	t := c.Theme()
	doc := e.doc
	f := doc.Formatting()

	button := func(text, label, tip string, on bool, run func()) ui.Element {
		b := ui.Button(c, text).KeepFocus().Padding(4, 9).MinWidth(30).Label(label).Tooltip(tip)
		if on {
			b.Background(t.Accent.Alpha(0.18))
		}
		if b.Clicked() {
			run()
			e.richDirty = true
		}
		return b
	}
	divider := func() { ui.Box(c).Width(1).Height(20).Background(t.Border) }

	ui.Row(c).Gap(4).Wrap().AlignItems(ui.Center).Children(func() {
		style := map[int]string{0: T("正文"), 1: T("标题 1"), 2: T("标题 2"), 3: T("标题 3"), 4: T("标题 4")}[f.Paragraph.Heading]
		if f.ParagraphsMixed {
			style = ""
		}
		if ui.Select(c, &style, []string{T("标题 1"), T("标题 2"), T("标题 3"), T("标题 4"), T("正文")}).Height(appControlHeight).KeepFocus().Width(110).Label(T("段落样式")).Changed() {
			doc.SetHeading(map[string]int{T("标题 1"): 1, T("标题 2"): 2, T("标题 3"): 3, T("标题 4"): 4, T("正文"): 0}[style])
			e.richDirty = true
		}
		divider()
		button("B", T("加粗"), T("加粗 (Ctrl/Cmd+B)"), f.Bold == richtext.FormatOn, doc.ToggleBold).Bold()
		button("I", T("斜体"), T("斜体 (Ctrl/Cmd+I)"), f.Italic == richtext.FormatOn, doc.ToggleItalic).Italic()
		button("U", T("下划线"), T("下划线 (Ctrl/Cmd+U)"), f.Underline == richtext.FormatOn, doc.ToggleUnderline).Underline()
		button("S", T("删除线"), T("删除线 (Ctrl+Shift+X)"), f.Strikethrough == richtext.FormatOn, doc.ToggleStrikethrough).Strikethrough()
		button("</>", T("行内代码"), T("行内代码 (Ctrl+Shift+E)"), f.Code == richtext.FormatOn, doc.ToggleCode)
		link := button(T("链接"), T("链接"), T("插入链接 (Ctrl/Cmd+K)"), f.Link != "", func() { e.openLink() })
		ui.Popover(c, link, &e.linkOpen, func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				input := singleLineInput(c, &e.linkURL).Placeholder("https://").Width(260).AutoFocus().Label(T("链接地址"))
				if input.Submitted() || controlButton(c, T("插入链接"), T("插入链接")).Clicked() {
					doc.SetLink(strings.TrimSpace(e.linkURL))
					e.linkOpen = false
					e.richDirty = true
				}
				if f.Link != "" && controlButton(c, T("移除链接"), T("移除链接")).Clicked() {
					doc.SetLink("")
					e.linkOpen = false
					e.richDirty = true
				}
			})
		})
		divider()
		button("•", T("无序列表"), T("无序列表 (Ctrl+Shift+8)"), f.Paragraph.List == richtext.Bullets, func() { doc.ToggleList(richtext.Bullets) })
		button("1.", T("有序列表"), T("有序列表 (Ctrl+Shift+7)"), f.Paragraph.List == richtext.Numbers, func() { doc.ToggleList(richtext.Numbers) })
		button("☑", T("任务列表"), T("任务列表 (Ctrl+Shift+L)"), f.Paragraph.List == richtext.Tasks, func() { doc.ToggleList(richtext.Tasks) })
		button("❝", T("引用"), T("引用"), f.Paragraph.Quote, doc.ToggleQuote)
		button("{}", T("代码块"), T("代码块"), f.Paragraph.CodeBlock, doc.ToggleCodeBlock)
		divider()
		button("←", T("撤销"), T("撤销 (Ctrl/Cmd+Z)"), false, doc.Undo)
		button("→", T("重做"), T("重做 (Ctrl/Cmd+Shift+Z)"), false, doc.Redo)
	})
}

func (e *mdEditor) openLink() {
	e.linkURL = e.doc.Formatting().Link
	e.linkOpen = true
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
	e.doc.SetText(richtext.ParseMarkdown(e.source))
	e.code.Buffer.Reset(e.source)
	e.richDirty = false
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
			Title:     T("MD 富文本编辑器 · 可行性实验"),
			Width:     1200,
			Height:    820,
			MinWidth:  820,
			MinHeight: 560,
			StateKey:  "api-doc-mygo-mdeditor",
			Content:   ui.View(e.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// pasteImage takes a bitmap paste, stores it through the collection callback
// and inserts a Markdown image link. Text pastes return false so the editor's
// normal paste still runs.
func (e *mdEditor) pasteImage(c *ui.Context) bool {
	if e.onImage == nil {
		return false
	}
	data := c.Services().ReadClipboardData(transfer.PNG)
	png, err := data.Read(transfer.PNG)
	if err != nil || len(png) == 0 {
		return false
	}
	link, err := e.onImage(png)
	if err != nil {
		e.status = T("插入图片失败：") + err.Error()
		return true
	}
	start, caret := e.doc.Selection()
	if caret < start {
		start, caret = caret, start
	}
	e.doc.Edit(func(ed *richtext.Edit) {
		ed.ReplaceString(start, caret, link, richtext.Attributes{})
	})
	e.source = e.doc.Text().Markdown()
	e.richDirty = false
	e.markEdited()
	e.status = T("已插入图片")
	return true
}
