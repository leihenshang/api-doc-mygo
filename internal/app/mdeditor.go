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
	"strconv"
	"strings"
	"unicode"

	"api-doc-mygo/internal/mermaid"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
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
	mode     int
	modeSig  *ui.Signal[int]
	lastMode int
	// hintsSig mirrors showHints for the 显示提示 box and the heading line.
	hintsSig  *ui.Signal[bool]
	source    string
	code      *editor.State // 源码视图编辑的 buffer
	mdOpts    markdown.Options
	status    string
	showHints bool
	onSave    func() // 文档页签的保存回调；nil 表示实验窗口
	onExport  func() // 文档导出回调
	onHistory func() // 文档页签的历史记录回调；nil 表示实验窗口
	onEdit    func() // 文档内容变化回调
	dirty     bool   // 自上次保存以来有改动
	// syncedVersion is the buffer version e.source was last copied from. The
	// comparison has to span frames: the editor applies keystrokes while the
	// previous frame's view is being built, so a version read at the top of
	// sourceView already includes the edit and comparing it with a fresh read
	// finds no change. Keeping the last synced version across frames is what
	// makes a keystroke visible on the next one.
	syncedVersion uint64
	splitPercent  float32
	splitPercentS *ui.Signal[float32]
	onLayout      func(mode int, split float32)
	// syncScroll makes the preview follow the source's scroll in split view,
	// and onSync remembers that choice. Both panes scroll otherwise.
	syncScroll bool
	// syncSig mirrors syncScroll so the split view follows the checkbox and
	// the alignment watcher wakes when the switch changes.
	syncSig *ui.Signal[bool]
	onSync  func(on bool)
	// previewScroll is what the preview shows from: the scroll container writes
	// it as the user scrolls, and splitSync follows the source through an
	// anchor rather than by writing it.
	previewScroll *ui.ScrollState
	// anchor is the block the source's top line falls in, as "#L<line>": the
	// view scrolls that block to the top when it changes, which is what keeps
	// the two panes together where block heights differ.
	anchor string
	// anchorSig drives the Markdown preview's Anchor option: the preview view
	// is built once in 1.0, and this signal is what makes a changed anchor
	// scroll it. The top block (line 0) is not sent: aligning it is the top
	// already, and sending "#L1" would move a preview at rest by the block's
	// top padding.
	anchorSig *ui.Signal[string]
	// anchorLine is the line the anchor names, so a frame that does not move
	// the top line writes nothing.
	anchorLine int
	// blocks maps a source line to the block starting at or before it, so the
	// anchor names a block the view can find with AnchorBlock. It is rebuilt
	// only when the buffer version it was parsed from changes.
	blocks      []mdBlock
	blocksVer   uint64
	blocksReady bool
	synced      bool
	// loadImage resolves a Markdown image reference to bytes for the preview.
	// Documents keep `/doc-assets/<hash>` and relative `./assets/…` references;
	// both must read from the collection so a preview works offline.
	loadImage func(string) (ui.ImageSource, error)
}

// mdDefaultMode is the view a document opens in. It follows settings.json
// (mdEditorMode) and only affects newly opened editors, so a temporary switch
// inside a tab is never written back to disk. Preview is the global default:
// a document opens showing its rendered form, and switching to source/split is
// an explicit per-tab choice.
var mdDefaultMode = modePreview

// mdModeFromName maps the settings value to the internal mode constant.
// Empty and legacy values ("rich" was the old default) fall back to preview.
func mdModeFromName(name string) int {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "source":
		return modeSource
	case "split":
		return modeSplit
	default:
		return modePreview
	}
}

func newMDEditor(src string) *mdEditor {
	e := &mdEditor{source: src, lastMode: mdDefaultMode, status: T("就绪"), showHints: true, splitPercent: 50, splitPercentS: ui.NewSignal(float32(50)), syncScroll: true, syncSig: ui.NewSignal(true), previewScroll: ui.NewScrollState(), anchorSig: ui.NewSignal("")}
	// Mermaid fences render with native mygo painting; unsupported syntax
	// falls back to the highlighted code block with an explanation. The same
	// options serve the request-docs preview in view_request.go.
	e.mdOpts = *mermaid.Options()
	e.mdOpts.LoadImage = e.loadImage
	// AnchorBlock resolves "#L<line>" to the block starting at or before that
	// line, of the same parse splitSync took the line from: a heading at the
	// source's top scrolls that heading into view.
	e.mdOpts.AnchorBlock = func(d *parser.Document, name string) int {
		line, ok := mdAnchorLine(name)
		if !ok {
			return -1
		}
		src := d.Source()
		best := -1
		for i := 1; i < d.Len(); i++ {
			b := d.Block(i)
			if b.Parent != 0 {
				continue
			}
			if mdLineOf(src, b.Start) <= line {
				best = i
			} else {
				break
			}
		}
		return best
	}
	e.reload(src)
	e.mode, e.lastMode = mdDefaultMode, mdDefaultMode
	return e
}

// setSyncScroll turns the split-view follow switch on or off. Turning it back
// on marks the panes unsynced so the next alignment runs at once.
// splitPercentSignal is the document split ratio as the split follows it. The
// field above keeps the last value for persistence and tests.
func (e *mdEditor) splitPercentSignal() *ui.Signal[float32] {
	if e.splitPercentS == nil {
		e.splitPercentS = ui.NewSignal(e.splitPercent)
	}
	return e.splitPercentS
}

func (e *mdEditor) setSplitPercent(v float32) {
	e.splitPercent = v
	if e.splitPercentS == nil {
		e.splitPercentS = ui.NewSignal(v)
		return
	}
	if e.splitPercentS.Peek() != v {
		e.splitPercentS.Set(v)
	}
}

func (e *mdEditor) setSyncScroll(on bool) {
	if on && !e.syncScroll {
		e.synced = false
	}
	e.syncScroll = on
	if e.syncSig != nil {
		e.syncSig.Set(on)
	}
}

// splitSyncKey is what wakes splitSync: the source's top line (a reactive
// read of the editor's scroll), and whether the follow switch is on.
type splitSyncKey struct {
	line int
	sync bool
}

// mdAnchorLine reads the line an anchor names, as splitSync writes it: "#L" and
// the line from 1. It reports false for any other anchor, which then falls back
// to the heading of that slug.
func mdAnchorLine(name string) (int, bool) {
	rest, ok := strings.CutPrefix(strings.TrimPrefix(name, "#"), "L")
	if !ok || rest == "" {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n < 1 {
		return 0, false
	}
	return n - 1, true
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
	// A new document starts at its top: a fresh scroll state makes Y read 0 at
	// once (ScrollTo would only land on the next layout), and the next split
	// frame aligns the two again. Callers that keep the editor on screen
	// rebuild its view so the preview binds the new state.
	e.previewScroll = ui.NewScrollState()
	e.anchor, e.anchorLine, e.synced = "", 0, false
	if e.anchorSig != nil {
		e.anchorSig.Set("")
	}
	e.blocks, e.blocksVer, e.blocksReady = nil, 0, false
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
func (e *mdEditor) view() {
	e.body(true)
}

// embeddedView 是文档页签里的紧凑视图：没有实验标题和提示行，底部有保存按钮。
func (e *mdEditor) embeddedView() {
	e.body(false)
}

// body 渲染编辑器。standalone 决定是实验窗口还是文档页签的紧凑布局。
// 模式选择器放在最前，点击后同帧即可完成同步。
func (e *mdEditor) body(standalone bool) {
	// The controls write their signals directly; the Watches below write the
	// plain fields the rest of the editor reads (mode, hints, sync scroll).
	// They are registered outside the DynamicOn (which rebuilds the body when
	// the mode changes) so a pick updates the field before the body is made
	// again, and the body lives as long as the editor's view.
	modeSig := e.modeSignal()
	watchAfterChange(modeSig.Get, func() int { return e.mode }, func(v int) {
		e.mode = v
	})
	hints := e.showHintsSignal()
	watchAfterChange(hints.Get, func() bool { return e.showHints }, func(v bool) {
		e.showHints = v
	})
	if e.syncSig == nil {
		e.syncSig = ui.NewSignal(e.syncScroll)
	}
	syncSig := e.syncSig
	watchAfterChange(syncSig.Get, func() bool { return e.syncScroll }, func(v bool) {
		e.setSyncScroll(v)
		if e.mode == modeSplit && e.onSync != nil {
			e.onSync(e.syncScroll)
		}
	})
	// The editor is rebuilt when another view mode is picked: source, preview
	// and split are different elements, and the view is made once.
	ui.DynamicOn(modeSig.Get, func(int) {
		e.bodyNow(standalone)
	})
}

// modeSignal mirrors mode for the editor's rebuild: the segmented control
// writes both the field and this signal.
func (e *mdEditor) modeSignal() *ui.Signal[int] {
	if e.modeSig == nil {
		e.modeSig = ui.NewSignal(e.mode)
	}
	return e.modeSig
}

// setMode switches the editor's view mode from a handler.
func (e *mdEditor) setMode(v int) {
	e.mode = v
	e.modeSignal().Set(v)
}

// bodyNow draws the editor at its current mode.
func (e *mdEditor) bodyNow(standalone bool) {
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
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(6)).Style(s.Padding(pad[0], pad[1], pad[2], pad[3])).Children(func() {
		e.modeSelector()
		if standalone {
			// One compact heading line instead of three stacked paragraphs: the old
			// title + two description lines left a wide empty band above the editor.
			hints := e.showHintsSignal()
			line := T("MD 编辑器 · 可行性实验 — 源码 / 预览 / 分屏共用一份 Markdown")
			ui.Text(func() string {
				if hints.Get() {
					return line + T("（改左边，右边同帧重排）")
				}
				return line
			}).Style(s.FontWeight(s.Bold), s.FontSize(14), s.SingleLine(true))
		}

		if e.mode == modeSource || e.mode == modeSplit {
			e.sourceToolbar()
		}

		switch e.mode {
		case modeSource:
			e.sourceView()
		case modePreview:
			e.previewView()
		case modeSplit:
			e.splitView()
		}

		if standalone {
			e.statusBar()
		} else {
			e.docStatusBar()
		}
	})
}

// modeSelector 渲染三模式切换。
func (e *mdEditor) modeSelector() {
	ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text(T("视图")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		// The segment binds the editor's mode signal (which already drives the
		// editor's rebuild), and a click writes the plain field the rest of the
		// editor reads. Picking 源码 / 预览 / 分屏 therefore switches the view.
		compactSegmentedSignal(e.modeSignal(), modeLabels()...).Label(T("编辑模式"))
		ui.Spacer().Style(s.Grow(1))
		if e.onHistory != nil {
			editHistoryIconButton(T("历史记录"), T("查看编辑记录"), func() { e.onHistory() })
		}
	})
}

// showHintsSignal mirrors showHints for the box and the heading line that
// follow it; noteShowHints records what the box wrote so the two agree.
func (e *mdEditor) showHintsSignal() *ui.Signal[bool] {
	if e.hintsSig == nil {
		e.hintsSig = ui.NewSignal(e.showHints)
	}
	return e.hintsSig
}

// switchMode 把源码视图的编辑结果收进 source；预览与分屏读的都是它。
func (e *mdEditor) switchMode(from, to int) {
	if from == modeSource || from == modeSplit {
		e.source = e.code.Buffer.String()
	}
	if to == modeSource {
		e.code.Buffer.Reset(e.source)
		// Reset bumps the buffer version without the user editing anything.
		// Adopt it now, or the next frame would read it as a keystroke and mark
		// the tab dirty the moment a document is opened in source view.
		e.syncedVersion = e.code.Buffer.Version()
	}
	if to == modeSplit {
		// Align the preview as soon as the split shows, even when the source
		// scroll has not moved since the last split was left.
		e.synced = false
	}
	e.status = T("已切换到「") + modeLabels()[to] + T("」并同步")
}

// splitView is the document page's left-source/right-preview mode. Editing
// the source updates the preview source on the same frame.
func (e *mdEditor) splitView() {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	// The anchor is the alignment: the view scrolls the block it names into
	// view when it changes, and leaving it empty keeps the preview where the
	// user put it (the switch off, or a mode without a source pane).
	e.mdOpts.Anchor = func() string { return e.anchorSig.Get() }
	// 1.0 builds the view once: follow the source's top line and the follow
	// switch through a watch, which runs before the frame lays out and so
	// aligns the preview in the same frame as the scroll. Its first run does
	// the initial alignment too, in the watch's apply rather than in the view
	// body, so alignment never writes a signal while the body runs.
	syncOn := e.syncSig
	ui.Watch(func() splitSyncKey {
		return splitSyncKey{line: e.topSourceLine(), sync: syncOn.Get()}
	}, func(cur, prev splitSyncKey) {
		if cur != prev {
			e.splitSync()
		}
	})

	left := func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(t.Radius)).Children(func() {
			editor.View(e.code).Style(s.Grow(1), s.Width(s.Fill))
			e.syncFromBuffer()
		})
	}
	right := func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(t.Radius), s.Background(s.Palette.Background)).
			TrackScroll(e.previewScroll).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10, 14)).Children(func() {
				markdown.View(e.code.Buffer.String(), &e.mdOpts)
			})
		})
	}
	sig := e.splitPercentSignal()
	ui.SplitPercent(sig, left, right).
		Limits(ui.SplitLimits{FirstMin: 120, SecondMin: 120}).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))
	ui.Watch(func() float32 { return sig.Get() }, func(v, _ float32) {
		if v != e.splitPercent {
			e.splitPercent = v
			if e.onLayout != nil {
				e.onLayout(e.mode, v)
			}
		}
	})
}

// previewView 是只读的 Markdown 渲染视图。它和分屏共用 previewScroll，
// 所以切到预览或从预览切回分屏时停在原来的位置。
func (e *mdEditor) previewView() {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.ScrollView().Style(s.Grow(1), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(t.Radius), s.Background(s.Palette.Background)).
		TrackScroll(e.previewScroll).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 16)).Children(func() {
			markdown.View(e.source, &e.mdOpts)
		})
	})
}

// statusBar 展示实时统计与全局操作。统计基于 source，保证与当前模式无关。
func (e *mdEditor) statusBar() {
	c := ui.Current()
	plain := richtext.ParseMarkdown(e.source).PlainText()
	words := len(strings.FieldsFunc(plain, unicode.IsSpace))
	chars := len([]rune(plain))

	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Textf(T("%s · %d 字 · %d 字符 · Markdown %d 字符 · %s"), modeLabels()[e.mode], words, chars, len([]rune(e.source)), e.status).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		ui.Checkbox(e.showHintsSignal(), T("显示提示")).Label(T("显示提示"))
		controlButton(T("载入示例"), T("载入示例")).OnClick(func() {
			e.reset()
		})
		controlButton(T("复制 Markdown"), T("复制 Markdown")).OnClick(func() {
			c.Clipboard().SetText(e.source)
			e.status = T("已复制 Markdown 到剪贴板")
		})
	})
}

// docStatusBar is the compact footer for a document tab: stats plus a save
// button wired to the tab's save callback.
func (e *mdEditor) docStatusBar() {
	c := ui.Current()
	plain := richtext.ParseMarkdown(e.currentSource()).PlainText()
	words := len(strings.FieldsFunc(plain, unicode.IsSpace))

	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		mark := ""
		if e.dirty {
			mark = T(" · 未保存")
		}
		lines := len(strings.Split(e.currentSource(), "\n"))
		ui.Textf(T("%d 行 · %d 字%s · %s"), lines, words, mark, modeLabels()[e.mode]).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		// Only the split view has two panes to sync; the others show nothing
		// this switch could do.
		ui.Checkbox(e.syncSig, T("同步滚动")).Label(T("同步滚动"))
		controlButton(T("复制预览"), T("复制预览文本")).OnClick(func() {
			c.Clipboard().SetText(richtext.ParseMarkdown(e.currentSource()).PlainText())
			e.status = T("已复制预览文本")
		})
		controlButton(T("导出"), T("导出文档")).OnClick(func() {
			if e.onExport != nil {
				e.onExport()
			}
		})
		controlPrimaryButton(T("保存文档"), T("保存文档")).OnClick(func() {
			if e.onSave != nil {
				e.onSave()
			}
		})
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
