package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"
)

// pdfSampleMarkdown covers every element the renderer handles, including a long
// Chinese paragraph with no spaces (the case that needs character wrapping) and
// a wide table.
const pdfSampleMarkdown = `# 支付中心接口文档

本文档由 api-doc-mygo 导出，用于验证中文排版、折行与表格。

## 创建退款

- 方法：POST
- 地址：https://pay.example.com/refunds
- 认证：Bearer token

这是一段很长的中文说明，用来验证没有空格的中文也能按字符宽度折行，而不是整段挤在一行里溢出页面边界。再补一些文字让它超过一行：退款会在三个工作日内原路返回，具体到账时间取决于发卡行。

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| order_id | string | 是 | 订单号，长度不超过 64 |
| amount | number | 是 | 退款金额，单位为分 |
| reason | string | 否 | 退款原因 |

` + "```json" + `
{
  "order_id": "20261204001",
  "amount": 100
}
` + "```" + `

> 注意：退款金额不能超过原订单金额。

---

### 响应示例

` + "```json" + `
{"ok": true}
` + "```" + `
`

// TestExportPDFWritesReadableFile is the W27 acceptance test: a PDF is produced,
// it is a real PDF, and the Chinese text survives (the font embedding works).
func TestExportPDFWritesReadableFile(t *testing.T) {
	if _, err := findPDFFont(""); err != nil {
		t.Skip("no TrueType CJK font on this machine: ", err)
	}
	path := filepath.Join(t.TempDir(), "doc.pdf")
	pages, err := exportPDF(pdfSampleMarkdown, path, "")
	if err != nil {
		t.Fatal(err)
	}
	if pages < 1 {
		t.Errorf("pages = %d", pages)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 1000 {
		t.Fatalf("PDF is only %d bytes", len(data))
	}
	if !strings.HasPrefix(string(data), "%PDF-1.") {
		t.Fatalf("output is not a PDF: %q", string(data[:8]))
	}
	// The trailer and the embedded font are what make it openable and printable;
	// a PDF without an xref table is rejected by most readers.
	if !strings.Contains(string(data), "%%EOF") {
		t.Error("PDF has no EOF marker")
	}
	if !strings.Contains(string(data), "FontFile2") {
		t.Error("the font was not embedded")
	}
}

// TestExportPDFRefusesWithoutFont keeps the failure honest: a missing font is
// reported before a half-written file is left behind.
func TestExportPDFRefusesWithoutFont(t *testing.T) {
	if _, err := findPDFFont(""); err == nil {
		t.Skip("this machine has a CJK font, so the empty case cannot be reached")
	}
	path := filepath.Join(t.TempDir(), "doc.pdf")
	if _, err := exportPDF("# 标题", path, ""); err == nil {
		t.Fatal("exportPDF succeeded without a font")
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("a file was written despite the failure")
	}
}

// TestWrapBreaksChineseByCharacter is the layout rule that keeps CJK inside the
// margin: with no spaces to break on, the break has to fall between characters.
func TestWrapBreaksChineseByCharacter(t *testing.T) {
	r, err := testPDFRenderer()
	if err != nil {
		t.Skip(err)
	}
	long := strings.Repeat("退款会在三个工作日内原路返回。", 6)
	lines := r.wrap(long, 80)
	if len(lines) < 2 {
		t.Fatalf("long Chinese text stayed on %d line(s)", len(lines))
	}
	for _, line := range lines {
		if w := r.pdf.GetStringWidth(line); w > 81 {
			t.Errorf("line is %.1f mm wide, over the 80 mm column: %q", w, line)
		}
	}
	if strings.Join(lines, "") != long {
		t.Error("wrapping lost or duplicated characters")
	}
}

// TestWrapKeepsEnglishWords checks the other half of the rule: an English
// sentence breaks at spaces, not mid-word.
func TestWrapKeepsEnglishWords(t *testing.T) {
	r, err := testPDFRenderer()
	if err != nil {
		t.Skip(err)
	}
	text := "The refund is returned to the original payment method within three business days."
	lines := r.wrap(text, 60)
	if len(lines) < 2 {
		t.Fatalf("text stayed on %d line(s)", len(lines))
	}
	for _, line := range lines {
		if strings.HasPrefix(line, " ") || strings.HasSuffix(line, " ") {
			t.Errorf("line has a stray space: %q", line)
		}
	}
	if got := strings.Join(strings.Fields(strings.Join(lines, " ")), " "); got != text {
		t.Errorf("wrapping changed the text: %q", got)
	}
}

func testPDFRenderer() (*pdfRenderer, error) {
	font, err := findPDFFont("")
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(font)
	if err != nil {
		return nil, err
	}
	pdf := newTestPDF(data)
	return &pdfRenderer{pdf: pdf, width: 180, dir: "."}, nil
}

// TestInlinePlainDropsMarkers checks the text cleanup that keeps ** and ` out of
// the printed page.
func TestInlinePlainDropsMarkers(t *testing.T) {
	cases := map[string]string{
		"**加粗**":                    "加粗",
		"`code` 与 **粗**":            "code 与 粗",
		"[文档](https://example.com)": "文档",
		"![截图](assets/a.png)":       "截图",
		"普通文本":                      "普通文本",
	}
	for in, want := range cases {
		if got := inlinePlain(in); got != want {
			t.Errorf("inlinePlain(%q) = %q, want %q", in, got, want)
		}
	}
}

// splitTableRow must honor escaped pipes the Markdown exporter writes ("\|"),
// otherwise a response field description containing "|" would shift every
// later column in the PDF table.
func TestPDFTableRowKeepsEscapedPipe(t *testing.T) {
	cells := splitTableRow(`| code | integer | yes | 状态码 \| 0 成功 | 0 |`)
	if len(cells) != 5 {
		t.Fatalf("cells = %d (%q), want 5", len(cells), cells)
	}
	if cells[3] != "状态码 | 0 成功" {
		t.Errorf("escaped pipe cell = %q", cells[3])
	}
}

// The PDF source (single-file Markdown) carries the response documentation.
func TestPDFSourceContainsRespDoc(t *testing.T) {
	c := &collection{Name: "PDF 响应"}
	r := &Request{
		Name: "查询", Method: "GET", URL: "http://x/q",
		RespDoc: &respDoc{
			Status: 200, ContentType: "application/json", Type: "object",
			Sample: `{"id":1}`,
			Params: []respParam{{FieldName: "id", Type: "int64", Required: true, Description: "主键"}},
		},
	}
	md := exportMarkdownScope(c, []*Request{r}, nil)
	for _, want := range []string{"### 响应", "- 状态码：`200`", "**响应字段**", "| id | int64 | yes | 主键 |", "**响应示例**", `{"id":1}`} {
		if !strings.Contains(md, want) {
			t.Errorf("PDF markdown lacks %q:\n%s", want, md)
		}
	}
	path := filepath.Join(t.TempDir(), "r.pdf")
	pages, err := exportPDF(md, path, "")
	if err != nil {
		t.Fatal(err)
	}
	if pages < 1 {
		t.Errorf("pages = %d", pages)
	}
}

// newTestPDF builds the same document the exporter uses, without the footer and
// margins, so width measurements match the real layout.
func newTestPDF(font []byte) *fpdf.Fpdf {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddUTF8FontFromBytes("cjk", "", font)
	pdf.AddPage()
	pdf.SetFont("cjk", "", pdfBodySize)
	return pdf
}
