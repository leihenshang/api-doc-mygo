package app

import (
	"sort"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Dragging the divider in a table header changes the name column width and
// the body inputs follow it.
func TestTableNameColumnResize(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	tb := a.activeTab()
	tb.tableWidths = nil
	tt.Frame() // initialize the default through the first table build

	name, ok := tt.Find("query 名称 1")
	if !ok {
		t.Fatal("query name input missing")
	}
	splits := tableSplitters(tt)
	if len(splits) == 0 {
		t.Fatal("table column splitter missing")
	}
	split := splits[0] // 名称 | 值
	before := *tableNameWidth(tb, "query", 150)
	x, y := split.X+split.W/2, split.Y+split.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x + 20, Y: y})
	tt.Release(ui.Point{X: x + 20, Y: y})
	tt.Frame()

	after := *tableNameWidth(tb, "query", 150)
	if after <= before+10 {
		t.Errorf("table name width did not grow: before=%v after=%v", before, after)
	}
	grown, ok := tt.Find("query 名称 1")
	if !ok {
		t.Fatal("query name input missing after resize")
	}
	if grown.W <= name.W+5 {
		t.Errorf("name input did not follow the divider: before=%.1f after=%.1f", name.W, grown.W)
	}
}

// The body field table has the same draggable name column.
func TestFieldTableNameColumnResize(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tb := a.activeTab()
	tb.Req.Fields = []Field{{Name: "id", Type: "string", Required: true}}
	// 1.0: the editor area rebuilds on the tab's signals, so the section and
	// the body mode are set through their setters and the table is touched.
	tb.setSection(1)
	tb.BodyMode = 1
	tb.touchEditor()
	tt.Frame()

	name, ok := tt.Find("字段名 1")
	if !ok {
		t.Fatal("field name input missing")
	}
	splits := tableSplitters(tt)
	if len(splits) == 0 {
		t.Fatal("field table splitter missing")
	}
	split := splits[0] // 字段名 | 类型
	x, y := split.X+split.W/2, split.Y+split.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x + 25, Y: y})
	tt.Release(ui.Point{X: x + 25, Y: y})
	tt.Frame()
	grown, ok := tt.Find("字段名 1")
	if !ok {
		t.Fatal("field name input missing after resize")
	}
	if grown.W <= name.W+3 {
		t.Errorf("field name did not follow the divider: before=%.1f after=%.1f", name.W, grown.W)
	}
}

// 字段表每一列的边界都能拖：拖动「类型 | 必填」只改类型列，表头与输入框一起动。
func TestFieldTableEveryColumnResizes(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tb := a.activeTab()
	tb.Req.Fields = []Field{{Name: "id", Type: "string", Required: true, Example: "1", Description: "d"}}
	tb.setSection(1)
	tb.BodyMode = 1
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()

	splits := tableSplitters(tt)
	if len(splits) < 4 {
		t.Fatalf("字段表只有 %d 条分隔条，应为 4（字段名/类型/必填/示例/说明 之间各一条）", len(splits))
	}

	typeBefore := *tableColWidth(tb, "fields", "type", 110)
	nameBefore := *tableColWidth(tb, "fields", "name", 150)
	reqInputBefore, ok := tt.Find("字段必填 1")
	if !ok {
		t.Fatal("必填复选框缺失")
	}

	// splits 按 x 升序：0=字段名|类型, 1=类型|必填, 2=必填|示例, 3=示例|说明
	split := splits[1]
	x, y := split.X+split.W/2, split.Y+split.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x + 24, Y: y})
	tt.Release(ui.Point{X: x + 24, Y: y})
	tt.Frame()

	if got := *tableColWidth(tb, "fields", "type", 110); got <= typeBefore+10 {
		t.Errorf("类型列没有变宽：before=%v after=%v", typeBefore, got)
	}
	if got := *tableColWidth(tb, "fields", "name", 150); got != nameBefore {
		t.Errorf("拖类型边界不该改字段名列：before=%v after=%v", nameBefore, got)
	}
	reqInputAfter, ok := tt.Find("字段必填 1")
	if !ok {
		t.Fatal("拖动后必填复选框缺失")
	}
	if reqInputAfter.X <= reqInputBefore.X+10 {
		t.Errorf("必填列没跟着右移：before=%.1f after=%.1f", reqInputBefore.X, reqInputAfter.X)
	}
}

// 表头标签与它那一列的输入框左边缘对齐，分隔线落在列边界上。
func TestFieldTableHeaderAlignsWithColumns(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tb := a.activeTab()
	tb.Req.Fields = []Field{{Name: "id", Type: "string", Required: true, Example: "1", Description: "d"}}
	tb.setSection(1)
	tb.BodyMode = 1
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()

	pairs := [][2]string{
		{"字段名", "字段名 1"},
		{"类型", "字段类型 1"},
		{"示例", "字段示例 1"},
		{"说明", "字段说明 1"},
	}
	for _, p := range pairs {
		head, ok := tt.Find(p[0])
		if !ok {
			t.Fatalf("表头 %q 缺失", p[0])
		}
		input, ok := tt.Find(p[1])
		if !ok {
			t.Fatalf("输入框 %q 缺失", p[1])
		}
		if d := head.X - input.X; d < -1.5 || d > 1.5 {
			t.Errorf("%s 表头 x=%.1f 与输入框 x=%.1f 没对齐（差 %.1f）", p[0], head.X, input.X, d)
		}
	}

	// 拖动把手就落在列边界上：最后一条分隔条的 x 应该落在「说明」输入框左侧附近。
	splits := tableSplitters(tt)
	if len(splits) < 4 {
		t.Fatalf("分隔条 = %d，应为 4", len(splits))
	}
	desc, ok := tt.Find("字段说明 1")
	if !ok {
		t.Fatal("说明输入框缺失")
	}
	last := splits[len(splits)-1]
	if last.X+last.W > desc.X+2 {
		t.Errorf("示例|说明 的分隔条 x=%.1f 越过了说明列起点 %.1f", last.X+last.W, desc.X)
	}
}

// 列分隔线平时不画，指针压在边界上才出现（accent），移开就消失：表格静止时
// 只有「标签 + 输入框」，不是一张竖线网格。
func TestColumnRuleShowsOnlyOnHover(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Folders[0].Requests[0])
	tb := a.activeTab()
	tb.Req.Fields = []Field{{Name: "page_num", Type: "integer", Example: "1", Description: "可选，页码"}}
	tb.setSection(1)
	tb.BodyMode = 1

	var theme *ui.Theme
	view := func() {
		c := ui.Current()
		theme = c.Theme()
		a.view()
	}
	tt := ui.NewTesterWith(view, 1120, 760, ui.TesterOptions{})
	tt.Frame()
	if theme == nil {
		t.Fatal("没拿到主题")
	}
	ar, ag, ab := theme.Accent.R, theme.Accent.G, theme.Accent.B

	// 表头那一条链：分隔条里 y 最小的那一组。
	var header []ui.Rect
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleSplitter && n.Bounds.H > 25 && n.Bounds.H < 45 && n.Bounds.W < 20 {
			header = append(header, n.Bounds)
		}
	}
	if len(header) == 0 {
		t.Fatal("没有列分隔条")
	}
	sort.Slice(header, func(i, j int) bool { return header[i].Y < header[j].Y })
	top := header[0].Y
	var band []ui.Rect
	for _, r := range header {
		if r.Y == top {
			band = append(band, r)
		}
	}
	sort.Slice(band, func(i, j int) bool { return band[i].X < band[j].X })

	// 静止：每条边界上都没有 accent 竖线。
	img := tt.Image()
	for _, r := range band {
		x, y := r.X+r.W/2, r.Y+r.H/2
		if cr, cg, cb := visColorAt(img, x, y); visNearColor(cr, cg, cb, ar, ag, ab, 24) {
			t.Errorf("静止时 x=%.1f 处还有分隔线：rgb(%d,%d,%d)", x, cr, cg, cb)
		}
	}

	// 指针压到第二条边界（类型 | 必填）上：只有这一条亮起来。
	target := band[1]
	tx, ty := target.X+target.W/2, target.Y+target.H/2
	tt.MoveTo(ui.Point{X: tx, Y: ty})
	img = tt.Image()
	if cr, cg, cb := visColorAt(img, tx, ty); !visNearColor(cr, cg, cb, ar, ag, ab, 40) {
		t.Errorf("hover 后 x=%.1f 处没有 accent 分隔线：rgb(%d,%d,%d)，accent=rgb(%d,%d,%d)",
			tx, cr, cg, cb, ar, ag, ab)
	}
	if cr, cg, cb := visColorAt(img, band[0].X+band[0].W/2, band[0].Y+band[0].H/2); visNearColor(cr, cg, cb, ar, ag, ab, 24) {
		t.Errorf("hover 第二条边界时，第一条也跟着亮了")
	}

	// 移开：又消失。
	tt.MoveTo(ui.Point{X: band[0].X - 60, Y: ty})
	img = tt.Image()
	if cr, cg, cb := visColorAt(img, tx, ty); visNearColor(cr, cg, cb, ar, ag, ab, 24) {
		t.Errorf("指针移开后分隔线还在：rgb(%d,%d,%d)", cr, cg, cb)
	}
}

// 参数表的「值 | 说明」边界同样可拖，值列吸收剩余宽度。
func TestKVTableValueColumnResizes(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tb := a.activeTab()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()

	splits := tableSplitters(tt)
	if len(splits) < 2 {
		t.Fatalf("参数表只有 %d 条分隔条，应为 2（名称|值、值|说明）", len(splits))
	}
	// 值 与 说明 按占比分：分隔条往右拖，值的占比变大、说明变窄。
	pctBefore := *tableColWidth(tb, "query", "value", 55)
	valueBefore, ok := tt.Find("query 值 1")
	if !ok {
		t.Fatal("值输入框缺失")
	}
	descBefore, ok := tt.Find("query 说明 1")
	if !ok {
		t.Fatal("说明输入框缺失")
	}
	split := splits[1] // 值 | 说明
	x, y := split.X+split.W/2, split.Y+split.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x + 30, Y: y})
	tt.Release(ui.Point{X: x + 30, Y: y})
	tt.Frame()
	if got := *tableColWidth(tb, "query", "value", 55); got <= pctBefore+2 {
		t.Errorf("值的占比没有变大：before=%v after=%v", pctBefore, got)
	}
	valueAfter, ok := tt.Find("query 值 1")
	if !ok {
		t.Fatal("拖动后值输入框缺失")
	}
	if valueAfter.W <= valueBefore.W+10 {
		t.Errorf("值列没有变宽：before=%.1f after=%.1f", valueBefore.W, valueAfter.W)
	}
	descAfter, ok := tt.Find("query 说明 1")
	if !ok {
		t.Fatal("拖动后说明输入框缺失")
	}
	if descAfter.W >= descBefore.W-10 {
		t.Errorf("说明列没有变窄：before=%.1f after=%.1f", descBefore.W, descAfter.W)
	}
}

// tableSplitters returns the column dividers of the tables in the request pane,
// left to right: they are the short, thin splitters (the pane split spans the
// whole height).
func tableSplitters(tt *ui.Tester) []ui.Rect {
	var out []ui.Rect
	for _, n := range tt.AccessAll() {
		if n.Role != ui.RoleSplitter {
			continue
		}
		if n.Bounds.H > 25 && n.Bounds.H < 45 && n.Bounds.W < 20 {
			out = append(out, n.Bounds)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].X < out[j].X })
	// 表头和每一行都建同一条列链，同一条边界会出现多次：按 x 去重。
	dedup := out[:0]
	for _, r := range out {
		if len(dedup) > 0 && r.X-dedup[len(dedup)-1].X < 2 {
			continue
		}
		dedup = append(dedup, r)
	}
	return dedup
}

// 响应字段表（响应字段 → 字段表格）与请求侧同一套列链：每列可拖，表头对齐。
func TestResponseFieldTableResizesAndAligns(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Folders[0].Requests[0])
	tb := a.activeTab()
	tb.Req.EnsureRespDoc().Params = []respParam{
		{FieldName: "code", Type: "int", Required: true, Description: "0 成功"},
	}
	tb.Section, tb.RespFieldsMode = 4, 2
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()

	head, ok := tt.Find("字段名")
	if !ok {
		t.Fatal("响应字段表头缺失")
	}
	name, ok := tt.Find("响应字段名 1")
	if !ok {
		t.Fatal("响应字段名输入框缺失")
	}
	if d := head.X - name.X; d < -1.5 || d > 1.5 {
		t.Errorf("响应字段表头 x=%.1f 与输入框 x=%.1f 没对齐（差 %.1f）", head.X, name.X, d)
	}

	splits := tableSplitters(tt)
	if len(splits) < 3 {
		t.Fatalf("响应字段表只有 %d 条分隔条，应为 3", len(splits))
	}
	typeBefore := *tableColWidth(tb, "respfields", "type", 76)
	split := splits[1] // 类型 | 必填
	x, y := split.X+split.W/2, split.Y+split.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x + 20, Y: y})
	tt.Release(ui.Point{X: x + 20, Y: y})
	tt.Frame()
	if got := *tableColWidth(tb, "respfields", "type", 76); got <= typeBefore+5 {
		t.Errorf("响应字段的类型列没有变宽：before=%v after=%v", typeBefore, got)
	}
}
