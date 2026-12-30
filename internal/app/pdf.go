// PDF 导出：把导出的 Markdown 排成 A4 文档。排版只覆盖我们自己生成的元素
// （标题、段落、列表、表格、代码块、引用、本地图片），所以不引入完整的
// Markdown 引擎，也不需要浏览器内核。
package app

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-pdf/fpdf"
	"golang.org/x/image/font/sfnt"
)

// pdfPage is the geometry of an exported page, in millimetres.
const (
	pdfMarginX   = 16.0
	pdfMarginTop = 16.0
	pdfMarginBot = 16.0
	pdfBodySize  = 10.5
	pdfLineH     = 5.4
)

// pdfFontCandidates lists TrueType fonts that cover Chinese. fpdf only reads
// TrueType outlines, so the CJK fonts that ship as .ttc or CFF .otf (Noto CJK,
// PingFang, Microsoft YaHei) are deliberately absent: naming them would fail at
// run time instead of falling through to the next candidate.
var pdfFontCandidates = []string{
	"/usr/share/fonts/fonts-gb/GB_ST_GB18030.ttf",
	"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttf",
	"/usr/share/fonts/truetype/wqy/wqy-microhei.ttf",
	"/usr/share/fonts/truetype/arphic/uming.ttf",
	"/usr/share/fonts/truetype/unifont/unifont.ttf",
	"/Library/Fonts/Arial Unicode.ttf",
	"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
	`C:\Windows\Fonts\simhei.ttf`,
	`C:\Windows\Fonts\simsun.ttf`,
}

// findPDFFont returns the first usable TrueType font: the user's choice first,
// then the platform candidates, then any .ttf under the user's font directory.
func findPDFFont(preferred string) (string, error) {
	try := func(path string) bool {
		return validPDFFont(path)
	}
	if try(preferred) {
		return preferred, nil
	}
	for _, path := range pdfFontCandidates {
		if try(path) {
			return path, nil
		}
	}
	// Last resort: the user may have installed a CJK TrueType font somewhere in
	// their own font directory. Only the top level is scanned, so this stays
	// cheap.
	if home, err := os.UserHomeDir(); err == nil {
		for _, dir := range []string{filepath.Join(home, ".fonts"), filepath.Join(home, ".local/share/fonts")} {
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".ttf") {
					path := filepath.Join(dir, e.Name())
					if try(path) {
						return path, nil
					}
				}
			}
		}
	}
	return "", errors.New(T("没有找到可用的中文字体（TrueType .ttf）。请在设置里指定字体路径。"))
}

// validPDFFont reports whether path is a readable TrueType font file. Checking
// only exists/size accepted a .woff2, a .ttc or a text file as the user's
// choice, and fpdf then failed the whole PDF with "undefined font: cjk".
func validPDFFont(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() || st.Size() == 0 {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return false
	}
	_, err = sfnt.Parse(b)
	return err == nil
}

// pdfFontBytes picks the font to embed. The user's explicit choice wins; then
// the embedded subset when it covers every rune in the document; then a system
// TrueType font for the rare characters the subset lacks. The embedded family
// is what makes PDF export work on a machine with no CJK fonts at all.
func pdfFontBytes(markdown, preferred string) ([]byte, string, error) {
	if p := strings.TrimSpace(preferred); p != "" {
		if validPDFFont(p) {
			if b, err := os.ReadFile(p); err == nil && len(b) > 0 {
				return b, p, nil
			}
		}
	}
	if embeddedFontCovers(markdown) {
		return embeddedFontTTF, T("内置字体"), nil
	}
	fontPath, err := findPDFFont("")
	if err != nil {
		missing := missingGlyphs(markdown)
		if len(missing) > 20 {
			missing = append(missing[:20], '…')
		}
		return nil, "", fmt.Errorf("%s：%s",
			T("内置字体缺少字符，且没有找到可用的系统 TrueType 字体"), string(missing))
	}
	data, err := os.ReadFile(fontPath)
	if err != nil {
		return nil, "", fmt.Errorf(T("读取字体失败：%w"), err)
	}
	return data, fontPath, nil
}

// exportPDFScopeMarkdown builds the PDF source: the scope Markdown with each
// request's docs and each document's body having their local images inlined as
// data URIs (resolved against the document's own folder in the collection), so
// the PDF written elsewhere still shows the figures.
func exportPDFScopeMarkdown(col *collection, reqs []*Request, docs []*mdDoc) string {
	var b strings.Builder
	b.WriteString("# " + col.Name + "\n\n")
	for _, r := range reqs {
		cp := *r
		if col != nil && cp.Docs != "" {
			// The request's docs live relative to its folder.
			path := cp.Folder
			if path != "" {
				path += "/"
			}
			path += "request.md"
			cp.Docs, _ = inlineDocImages(cp.Docs, col, path)
		}
		b.WriteString("## " + cp.Method + " " + cp.Name + "\n\n" + requestBodyMarkdown(&cp) + "\n")
	}
	for _, d := range docs {
		content := d.Content
		if col != nil {
			content, _ = inlineDocImages(content, col, d.Path)
		}
		b.WriteString("## " + d.Name + "\n\n" + content + "\n\n")
	}
	return b.String()
}

// exportPDF renders markdown into a PDF file at path. It returns the number of
// pages written so the caller can report something more useful than "saved".
func exportPDF(markdown, path, preferredFont string) (int, error) {
	return exportPDFFor(nil, markdown, path, preferredFont)
}

// exportPDFFor is exportPDF with the source collection: images referenced by
// the exported Markdown resolve both against the output file's folder and the
// collection directory (./assets/pic.png and /doc-assets/<hash>), the same way
// the preview and HTML export resolve them.
func exportPDFFor(col *collection, markdown, path, preferredFont string) (int, error) {
	data, _, err := pdfFontBytes(markdown, preferredFont)
	if err != nil {
		return 0, err
	}
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(pdfMarginX, pdfMarginTop, pdfMarginX)
	pdf.SetAutoPageBreak(true, pdfMarginBot)
	pdf.SetFooterFunc(func() {
		pdf.SetY(-12)
		pdf.SetFont("cjk", "", 8)
		pdf.SetTextColor(120, 120, 120)
		pdf.CellFormat(0, 6, fmt.Sprintf(T("第 %d 页"), pdf.PageNo()), "", 0, "C", false, 0, "")
	})
	pdf.AddUTF8FontFromBytes("cjk", "", data)
	pdf.AddPage()
	pdf.SetFont("cjk", "", pdfBodySize)

	r := &pdfRenderer{pdf: pdf, width: 210 - 2*pdfMarginX, dir: filepath.Dir(path), col: col}
	if err := r.render(markdown); err != nil {
		return 0, err
	}
	if err := pdf.OutputFileAndClose(path); err != nil {
		return 0, fmt.Errorf(T("写入 PDF 失败：%w"), err)
	}
	return pdf.PageNo(), nil
}

// pdfRenderer walks the markdown lines and draws them. It keeps the small
// amount of state the syntax needs: whether a code block is open.
type pdfRenderer struct {
	pdf        *fpdf.Fpdf
	width      float64
	dir        string // directory of the output file, for relative image paths
	col        *collection
	dataImages int
}

func (r *pdfRenderer) render(md string) error {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	inCode := false
	codeLang := ""
	var code []string
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if inCode {
				r.codeBlock(code, codeLang)
				code, codeLang, inCode = nil, "", false
			} else {
				inCode = true
				codeLang = strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
			}
			continue
		}
		if inCode {
			code = append(code, line)
			continue
		}
		switch {
		case trimmed == "":
			r.pdf.Ln(2.4)
		case trimmed == "---" || trimmed == "***":
			r.rule()
		case mdHeadingLine(trimmed):
			level, title, _ := mdHeading(trimmed)
			r.heading(title, level)
		case strings.HasPrefix(trimmed, ">"):
			r.quote(strings.TrimSpace(strings.TrimPrefix(trimmed, ">")))
		case strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ "):
			r.bullet(strings.TrimSpace(trimmed[2:]), 0)
		case isOrderedItem(trimmed):
			marker, rest := splitOrdered(trimmed)
			r.bullet(rest, len(marker))
		case strings.HasPrefix(trimmed, "|"):
			// Collect the whole table before drawing: column widths need every
			// row, and a table must not break in the middle of its header.
			var rows []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
				rows = append(rows, strings.TrimSpace(lines[i]))
				i++
			}
			i--
			r.table(rows)
		case strings.HasPrefix(trimmed, "!["):
			r.image(trimmed)
		default:
			r.paragraph(trimmed)
		}
	}
	if inCode && len(code) > 0 {
		r.codeBlock(code, codeLang)
	}
	return nil
}

// mdHeadingLine reports whether a line is an ATX heading as CommonMark reads
// it (one to six "#" followed by a space): "#tag" is a paragraph in the preview
// and HTML export, so the PDF must print it the same way.
func mdHeadingLine(s string) bool {
	_, _, ok := mdHeading(strings.TrimSpace(s))
	return ok
}

func isOrderedItem(s string) bool {
	_, ok := orderedPrefix(s)
	return ok
}

// orderedPrefix returns the "1. " marker of an ordered list item.
func orderedPrefix(s string) (string, bool) {
	dot := strings.Index(s, ". ")
	if dot <= 0 || dot > 3 {
		return "", false
	}
	if _, err := strconv.Atoi(s[:dot]); err != nil {
		return "", false
	}
	return s[:dot+2], true
}

func splitOrdered(s string) (string, string) {
	if marker, ok := orderedPrefix(s); ok {
		return marker, strings.TrimSpace(s[len(marker):])
	}
	return "", s
}

func (r *pdfRenderer) heading(text string, level int) {
	sizes := map[int]float64{1: 19, 2: 15.5, 3: 13, 4: 11.5}
	size, ok := sizes[level]
	if !ok {
		size = 11
	}
	r.pdf.Ln(3)
	r.pdf.SetFont("cjk", "", size)
	r.pdf.SetTextColor(24, 24, 24)
	for _, line := range r.wrap(inlinePlain(text), r.width) {
		r.pdf.CellFormat(r.width, size*0.42, line, "", 1, "L", false, 0, "")
	}
	r.pdf.Ln(1.2)
	r.pdf.SetFont("cjk", "", pdfBodySize)
	r.pdf.SetTextColor(40, 40, 40)
}

func (r *pdfRenderer) paragraph(text string) {
	r.pdf.SetTextColor(40, 40, 40)
	for _, line := range r.wrap(inlinePlain(text), r.width) {
		r.pdf.CellFormat(r.width, pdfLineH, line, "", 1, "L", false, 0, "")
	}
	r.pdf.Ln(1.4)
}

func (r *pdfRenderer) bullet(text string, indent int) {
	indentMM := 4.0 + float64(indent)
	avail := r.width - indentMM
	r.pdf.SetTextColor(40, 40, 40)
	lines := r.wrap(inlinePlain(text), avail)
	for i, line := range lines {
		if i == 0 {
			r.pdf.CellFormat(indentMM, pdfLineH, "-", "", 0, "L", false, 0, "")
		} else {
			r.pdf.CellFormat(indentMM, pdfLineH, "", "", 0, "L", false, 0, "")
		}
		r.pdf.CellFormat(avail, pdfLineH, line, "", 1, "L", false, 0, "")
	}
}

func (r *pdfRenderer) quote(text string) {
	r.pdf.SetTextColor(110, 110, 110)
	r.pdf.SetFont("cjk", "", pdfBodySize-0.5)
	indent := 5.0
	for _, line := range r.wrap(inlinePlain(text), r.width-indent) {
		r.pdf.CellFormat(indent, pdfLineH, "", "", 0, "L", false, 0, "")
		r.pdf.CellFormat(r.width-indent, pdfLineH, line, "", 1, "L", false, 0, "")
	}
	r.pdf.SetFont("cjk", "", pdfBodySize)
	r.pdf.SetTextColor(40, 40, 40)
}

func (r *pdfRenderer) rule() {
	r.pdf.Ln(2)
	y := r.pdf.GetY()
	r.pdf.SetDrawColor(210, 210, 210)
	r.pdf.Line(pdfMarginX, y, pdfMarginX+r.width, y)
	r.pdf.Ln(3)
}

// codeBlock draws a shaded box with the code, keeping each source line whole
// where it fits and folding the ones that do not.
func (r *pdfRenderer) codeBlock(lines []string, lang string) {
	if len(lines) == 0 {
		return
	}
	r.pdf.Ln(1)
	r.pdf.SetFont("cjk", "", 9)
	r.pdf.SetFillColor(246, 246, 248)
	r.pdf.SetTextColor(50, 50, 50)
	const pad = 2.5
	inner := r.width - 2*pad
	var wrapped []string
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			wrapped = append(wrapped, "")
			continue
		}
		wrapped = append(wrapped, r.wrap(line, inner)...)
	}
	// Keep the box from splitting across pages when it fits on one.
	height := float64(len(wrapped))*4.6 + 2*pad
	startY := r.pdf.GetY()
	if startY+height < 297-pdfMarginBot && height < 200 {
		r.boxBackground(height)
	}
	r.pdf.SetXY(pdfMarginX+pad, startY+pad)
	for _, line := range wrapped {
		r.pdf.CellFormat(inner, 4.6, line, "", 1, "L", false, 0, "")
		r.pdf.SetX(pdfMarginX + pad)
	}
	// Resume below the box, not below the last line: the bottom padding belongs
	// to the block, and text after it must not sit on the grey.
	r.pdf.SetY(startY + height + 2)
	r.pdf.SetFont("cjk", "", pdfBodySize)
	r.pdf.SetTextColor(40, 40, 40)
}

// boxBackground paints the code block's background before the text so the text
// is not covered.
func (r *pdfRenderer) boxBackground(height float64) {
	x, y := r.pdf.GetX(), r.pdf.GetY()
	r.pdf.Rect(x, y, r.width, height, "F")
	r.pdf.SetXY(x, y)
}

// table draws a pipe table: the first row is the header, the second is the
// separator and is skipped, the rest are body rows.
func (r *pdfRenderer) table(rows []string) {
	if len(rows) < 2 {
		return
	}
	cells := make([][]string, 0, len(rows))
	for _, row := range rows {
		if isTableSeparator(row) {
			continue
		}
		cells = append(cells, splitTableRow(row))
	}
	if len(cells) == 0 {
		return
	}
	cols := 0
	for _, row := range cells {
		if len(row) > cols {
			cols = len(row)
		}
	}
	if cols == 0 {
		return
	}
	colW := r.width / float64(cols)
	r.pdf.SetFont("cjk", "", 9.5)
	for i, row := range cells {
		header := i == 0
		if header {
			r.pdf.SetFillColor(242, 243, 246)
			r.pdf.SetTextColor(30, 30, 30)
		} else {
			r.pdf.SetTextColor(50, 50, 50)
		}
		// Wrap every cell first so the row height fits the tallest one.
		wrapped := make([][]string, cols)
		lines := 1
		for c := 0; c < cols; c++ {
			text := ""
			if c < len(row) {
				text = inlinePlain(row[c])
			}
			wrapped[c] = r.wrap(text, colW-3)
			if len(wrapped[c]) > lines {
				lines = len(wrapped[c])
			}
		}
		rowH := float64(lines) * 4.4
		if r.pdf.GetY()+rowH > 297-pdfMarginBot {
			r.pdf.AddPage()
			r.pdf.SetFont("cjk", "", 9.5)
		}
		x0, y0 := r.pdf.GetX(), r.pdf.GetY()
		for c := 0; c < cols; c++ {
			r.pdf.Rect(x0+float64(c)*colW, y0, colW, rowH, "D")
			for k, line := range wrapped[c] {
				r.pdf.SetXY(x0+float64(c)*colW+1.5, y0+1.2+float64(k)*4.4)
				r.pdf.CellFormat(colW-3, 4.4, line, "", 0, "L", header, 0, "")
			}
		}
		r.pdf.SetXY(x0, y0+rowH)
	}
	r.pdf.SetFont("cjk", "", pdfBodySize)
	r.pdf.SetTextColor(40, 40, 40)
	r.pdf.Ln(3)
}

func splitTableRow(row string) []string {
	return splitTableCells(row)
}

// image embeds a local image when it exists and can be read; a remote or
// missing image is drawn as its alt text so the page never silently loses a
// figure.
func (r *pdfRenderer) image(line string) {
	alt, src := parseImageLine(line)
	if strings.HasPrefix(src, "http") {
		r.paragraph("[" + T("图片") + "] " + alt + " — " + src)
		return
	}
	if data, ok := decodeDataImageURI(src); ok {
		name := fmt.Sprintf("data-image-%d", r.nextDataImage())
		if info := r.pdf.RegisterImageOptionsReader(name, fpdf.ImageOptions{ImageType: "PNG", ReadDpi: true}, bytes.NewReader(data)); info != nil && r.pdf.Error() == nil {
			r.pdf.ImageOptions(name, pdfMarginX, r.pdf.GetY(), r.scaledWidth(info), r.scaledHeight(info), false, fpdf.ImageOptions{}, 0, "")
			r.pdf.Ln(r.scaledHeight(info) + 3)
			return
		}
	}
	path := r.imagePath(src)
	if _, err := os.Stat(path); err != nil {
		r.paragraph("[" + T("图片") + "] " + alt)
		return
	}
	opt := fpdf.ImageOptions{ImageType: "", ReadDpi: true}
	// fpdf records a load error on the document and fails OutputFileAndClose
	// for the whole PDF; a missing or unreadable image must degrade to alt text
	// instead of losing every page.
	info := r.pdf.RegisterImageOptions(path, opt)
	if info == nil || r.pdf.Error() != nil {
		r.paragraph("[" + T("图片") + "] " + alt)
		return
	}
	w := r.width
	h := w * info.Height() / info.Width()
	if h > 120 {
		h = 120
		w = h * info.Width() / info.Height()
	}
	if r.pdf.GetY()+h > 297-pdfMarginBot {
		r.pdf.AddPage()
	}
	r.pdf.ImageOptions(path, pdfMarginX, r.pdf.GetY(), w, h, false, opt, 0, "")
	r.pdf.Ln(h + 3)
}

// placeImage draws an already-registered image (by its registered name) at the
// current y, scaled to the column width and capped in height.
func (r *pdfRenderer) placeImage(name string) {
	info := r.pdf.GetImageInfo(name)
	if info == nil {
		return
	}
	w := r.width
	h := w * info.Height() / info.Width()
	if h > 120 {
		h = 120
		w = h * info.Width() / info.Height()
	}
	if r.pdf.GetY()+h > 297-pdfMarginBot {
		r.pdf.AddPage()
	}
	r.pdf.ImageOptions(name, pdfMarginX, r.pdf.GetY(), w, h, false, fpdf.ImageOptions{}, 0, "")
	r.pdf.Ln(h + 3)
}

func (r *pdfRenderer) nextDataImage() int {
	r.dataImages++
	return r.dataImages
}

func (r *pdfRenderer) scaledWidth(info *fpdf.ImageInfoType) float64 {
	w, h := r.width, r.width*info.Height()/info.Width()
	if h > 120 {
		w = 120 * info.Width() / info.Height()
	}
	return w
}

func (r *pdfRenderer) scaledHeight(info *fpdf.ImageInfoType) float64 {
	h := r.width * info.Height() / info.Width()
	if h > 120 {
		h = 120
	}
	return h
}

// decodeDataImageURI decodes a data:image/...;base64,... URI embedded by the
// export scope's inlining, returning the raw image bytes.
func decodeDataImageURI(src string) ([]byte, bool) {
	if !strings.HasPrefix(src, "data:image/") {
		return nil, false
	}
	i := strings.Index(src, ";base64,")
	if i < 0 {
		return nil, false
	}
	b, err := base64.StdEncoding.DecodeString(src[i+len(";base64,"):])
	if err != nil || len(b) == 0 {
		return nil, false
	}
	return b, true
}

// imagePath resolves an image reference to a file on disk: /doc-assets/<hash>
// and collection-relative paths resolve against the source collection, others
// against the output directory.
func (r *pdfRenderer) imagePath(src string) string {
	if r.col != nil && r.col.Dir != "" && src != "" && !strings.HasPrefix(src, "http") &&
		!strings.HasPrefix(src, "/") && !strings.HasPrefix(src, docAssetURLPrefix) || strings.HasPrefix(src, docAssetURLPrefix) {
		if r.col != nil && r.col.Dir != "" {
			if p := docAssetPath(r.col, "", src); p != "" {
				return p
			}
		}
	}
	path := src
	if !filepath.IsAbs(path) && !strings.HasPrefix(path, "http") {
		path = filepath.Join(r.dir, path)
	}
	return path
}

// parseImageLine reads ![alt](src) and tolerates a title after the source.
func parseImageLine(line string) (alt, src string) {
	line = strings.TrimSpace(line)
	end := strings.Index(line, "](")
	if !strings.HasPrefix(line, "![") || end < 0 {
		return "", ""
	}
	alt = line[2:end]
	rest := line[end+2:]
	if i := strings.Index(rest, ")"); i >= 0 {
		rest = rest[:i]
	}
	if i := strings.IndexAny(rest, " \t"); i >= 0 {
		rest = rest[:i]
	}
	return alt, strings.TrimSpace(rest)
}

// wrap breaks text into lines that fit width. It prefers a space or CJK
// punctuation as the break point and falls back to a hard break, which is what
// Chinese needs: the language has no spaces to break on.
func (r *pdfRenderer) wrap(text string, width float64) []string {
	if strings.TrimSpace(text) == "" {
		return []string{""}
	}
	var out []string
	var line strings.Builder
	flush := func() {
		out = append(out, strings.TrimRight(line.String(), " "))
		line.Reset()
	}
	for _, ch := range text {
		line.WriteRune(ch)
		if r.pdf.GetStringWidth(line.String()) <= width {
			continue
		}
		// Too wide: back off one rune and break after the last space when there
		// is one, so an English sentence does not split mid-word.
		s := line.String()
		runes := []rune(s)
		line.Reset()
		line.WriteString(string(runes[:len(runes)-1]))
		if i := strings.LastIndex(line.String(), " "); i > 0 && float64(i) > width*0.35 {
			head := line.String()[:i]
			tail := strings.TrimLeft(line.String()[i:], " ")
			out = append(out, head)
			line.Reset()
			line.WriteString(tail)
		} else {
			out = append(out, line.String())
			line.Reset()
		}
		line.WriteRune(ch)
	}
	if line.Len() > 0 {
		flush()
	}
	return out
}

// inlinePlain drops inline markdown markers that would otherwise print as
// characters. Links keep their text and lose the URL, which the PDF cannot
// follow usefully anyway.
func inlinePlain(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// ![alt](src) → alt, [text](url) → text
	for {
		start := strings.Index(s, "![")
		if start < 0 {
			break
		}
		alt, _ := parseImageLine(s[start:])
		end := strings.Index(s[start:], ")")
		if end < 0 {
			break
		}
		s = s[:start] + alt + s[start+end+1:]
	}
	for {
		start := strings.Index(s, "[")
		if start < 0 {
			break
		}
		mid := strings.Index(s[start:], "](")
		if mid < 0 {
			break
		}
		end := strings.Index(s[start:], ")")
		if end < 0 {
			break
		}
		text := s[start+1 : start+mid]
		s = s[:start] + text + s[start+end+1:]
	}
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "`", "")
	return s
}
