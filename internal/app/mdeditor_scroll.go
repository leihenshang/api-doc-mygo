// MD 文档编辑器：分屏滚动同步。源码顶部行落到哪个块、预览据此滚到哪个块，
// 以及对齐需要的行数计算都在这里。
package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// mdBlock is a top-level block of the source: the line it starts on, from 0,
// and its index among the document's blocks.
type mdBlock struct {
	line  int
	index int
}

// blockAtLine returns the block starting at or before line, from 0: the block
// the preview shows at its top when the source is scrolled to that line.
//
// The document is parsed here rather than read from the view, which keeps no
// handle out: anchoring is asked by line, and the view finds the block back
// through AnchorBlock from the same parse.
func (e *mdEditor) blockAtLine(line int) mdBlock {
	// The buffer version is what says the source changed: reading the text
	// out to compare it copied the whole document on every scroll step.
	if v := e.code.Buffer.Version(); !e.blocksReady || e.blocksVer != v {
		e.blocks, e.blocksVer, e.blocksReady = mdBlocks(e.code.Buffer.String()), v, true
	}
	// The last block starting at or before the line: a heading at the top
	// names itself, and a line inside a paragraph names that paragraph.
	best := mdBlock{}
	for _, b := range e.blocks {
		if b.line > line {
			break
		}
		best = b
	}
	return best
}

// mdBlocks returns the top-level blocks of src, in order, with the line each
// starts on.
//
// A block's first line is what the preview can align to: a fence's ten lines
// are one block, so every line inside it resolves to the fence.
func mdBlocks(src string) []mdBlock {
	d := parser.New(parser.Default)
	d.Set(src)
	out := make([]mdBlock, 0, d.Len())
	for i := 1; i < d.Len(); i++ {
		// Top-level blocks only: an item of a list scrolls its list, as the
		// view folds a table's rows into its table.
		b := d.Block(i)
		if b.Parent != 0 {
			continue
		}
		out = append(out, mdBlock{line: mdLineOf(src, b.Start), index: i})
	}
	return out
}

// mdLineOf returns the line of src, from 0, the byte off starts on.
//
// The document keeps a block's start offset but not its line, and the view
// needs a line so the source's top one can name the block it falls in. Counting
// the newlines before off is what the offsets allow.
func mdLineOf(src string, off int) int {
	if off > len(src) {
		off = len(src)
	}
	return strings.Count(src[:off], "\n")
}

// setAnchorSignal publishes an anchor to the preview only when it changes, so
// a frame that does not move the block writes nothing.
func (e *mdEditor) setAnchorSignal(anchor string) {
	if e.anchorSig != nil && e.anchorSig.Peek() != anchor {
		e.anchorSig.Set(anchor)
	}
}

// splitSync aligns the preview with the source in split view.
//
// A line of Markdown is not a row of the rendering: ten lines of a mermaid
// fence become a few hundred DIPs, one long paragraph becomes a single block.
// Following the same proportion of each pane's scroll drifts by the end of a
// long document, so this follows the block the source's top line falls in
// instead: the view scrolls that block into view, and ScrollIntoView's
// nearest alignment puts a block above the viewport back at its top, which is
// where the source's top line is.
//
// Only the source drives it: the preview is read-only, and scrolling it while
// the user drags it would fight them. Nothing is written unless the top block
// changes, so a frame that moves within one block changes nothing.
func (e *mdEditor) splitSync() {
	if e.mode != modeSplit {
		return
	}
	if !e.syncScroll {
		// Off: an anchor left over from before would still scroll the preview
		// when the view next builds, so it is dropped here rather than kept.
		e.anchor, e.synced = "", false
		e.setAnchorSignal("")
		return
	}
	line := e.topSourceLine()
	b := e.blockAtLine(line)
	if e.synced && b.line == e.anchorLine {
		return
	}
	e.anchorLine, e.synced = b.line, true
	e.anchor = "#L" + itoa(b.line+1)
	if b.line == 0 {
		// The top block is where the preview starts; clear the anchor and put
		// a scrolled preview back at its top instead of aligning to padding.
		e.setAnchorSignal("")
		if e.previewScroll != nil {
			x, y := e.previewScrollPosition()
			if y > 0 {
				e.previewScroll.ScrollTo(x, 0)
			}
		}
		return
	}
	e.setAnchorSignal(e.anchor)
}

// topSourceLine returns the source line at the top of the editor, from 0.
//
// LineTop is the top of a line in DIPs below the first, as the last frame laid
// the lines out, so the top line is the last one starting at or above the
// offset. Binary search: LineTop rises with the line, and a long document has
// thousands of them.
func (e *mdEditor) topSourceLine() int {
	y := e.code.ScrollY()
	lo, hi := 0, e.lineCount()-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if e.code.LineTop(mid) <= y {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// lineCount is the number of lines of the source, the one after the last
// newline included, which LineTop measures as its height.
func (e *mdEditor) lineCount() int {
	return e.code.Buffer.LineCount()
}

// previewScrollPosition returns where the preview is, or where a ScrollTo
// still on its way is going: Target covers a pending scroll before the next
// layout lands, and falls back to the last shown place at rest.
func (e *mdEditor) previewScrollPosition() (float32, float32) {
	var x, y float32
	ui.Untrack(func() struct{} {
		if tx, ty, pending := e.previewScroll.Target(); pending {
			x, y = tx, ty
			return struct{}{}
		}
		x, y = e.previewScroll.X(), e.previewScroll.Y()
		return struct{}{}
	})
	return x, y
}
