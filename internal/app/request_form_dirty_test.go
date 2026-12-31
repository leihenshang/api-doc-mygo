package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Editing a field in any request form segment has to mark the tab dirty, so
// the save button highlights, the tab strip shows its unsaved dot, and closing
// the tab asks first. The cell and field watches wrote the model directly and
// never touched the tab's dirty state, so an edit could be lost on close.
func TestRequestFormEditsMarkDirty(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "表单"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := findRequest(c, "表单.yml")
	r.Params = []KV{{Name: "a", Value: "1", Enabled: true}}
	r.Headers = []KV{{Name: "X-A", Value: "1", Enabled: true}}
	r.Vars = []KV{{Name: "v", Value: "1", Enabled: true}}
	r.BodyType = "json"
	r.BodyRaw = `{"a":1}`
	r.Fields = []Field{{Name: "a", Type: "number", Required: true, Example: "1", Description: "d"}}
	r.EnsureRespDoc().Sample = `{"code":0}`
	r.EnsureRespDoc().ContentType = respTypeJSON
	r.EnsureRespDoc().Params = []respParam{{FieldName: "code", Type: "number", Required: true, Description: "d"}}
	r.Assertions = []Assertion{{Name: "ok", Expr: "response.status === 200"}}
	r.AuthType = "bearer"
	a := newApp([]*collection{c})
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	tb := a.activeTab()

	check := func(label, name, text string, sectionIdx int) {
		t.Helper()
		if label != "" {
			tb.setSection(sectionIdx)
			tt.Frame()
		}
		tb.setDirty(false)
		tt.Frame()
		clickInput(t, tt, name)
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(text)
		tt.Frame()
		tt.Frame()
		if !tb.Dirty {
			t.Errorf("%s: tab not marked dirty after edit", name)
		}
		if !tt.HasText("未保存") {
			t.Errorf("%s: tab strip missing the unsaved dot", name)
		}
	}

	// 参数 / 请求头 / 变量：名称、值、说明、启用勾选
	check("参数", "query 名称 1", "b", 0)
	check("", "query 值 1", "2", 0)
	check("", "query 说明 1", "note", 0)
	check("请求头", "header 名称 1", "X-B", 2)
	check("", "header 值 1", "2", 2)
	check("", "header 说明 1", "hnote", 2)
	check("变量", "var 名称 1", "w", 5)

	// 响应字段：说明、字段名、类型
	check("响应字段", "响应字段说明 1", "new desc", 4)
	check("", "响应字段名 1", "stat", 4)
	check("", "响应字段类型 1", "string", 4)

	// 断言
	check("断言", "断言名称 1", "n2", 7)
	check("", "断言表达式 1", "response.status === 201", 7)

	// 认证、脚本
	check("认证", "令牌", "tok2", 3)
	check("脚本", "前置脚本", "x", 6)
	check("", "后置脚本", "y", 6)

	// 请求体字段表与响应字段必填勾选
	check("请求体字段表", "字段名 1", "b", 1)
	check("", "字段说明 1", "x", 1)
	tb.setSection(4)
	tt.Frame()
	tb.setDirty(false)
	tt.Frame()
	clickRole(t, tt, "响应字段必填 1", ui.RoleCheckBox)
	tt.Frame()
	if !tb.Dirty || !tt.HasText("未保存") {
		t.Errorf("响应字段必填 1: dirty=%v dot=%v", tb.Dirty, tt.HasText("未保存"))
	}
	tb.setSection(0)
	tt.Frame()
	tb.setDirty(false)
	tt.Frame()
	clickRole(t, tt, "query 启用 1", ui.RoleCheckBox)
	tt.Frame()
	if !tb.Dirty || !tt.HasText("未保存") {
		t.Errorf("query 启用 1: dirty=%v dot=%v", tb.Dirty, tt.HasText("未保存"))
	}

	// 编辑后关闭标签必须弹出未保存提示。
	if tb.Dirty {
		a.requestCloseTab(a.active)
		tt.Frame()
		if !a.confirmOpen.Get() {
			t.Error("closing a dirty tab after a form edit did not ask first")
		}
	}
}

// The rich text body and response sample editors write the model through a
// per-frame hook; those edits must mark the dirty signal, not the plain field.
func TestRequestSourceEditorsMarkDirty(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "源编辑"); err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)
	r := findRequest(c, "源编辑.yml")
	r.BodyType = "json"
	r.BodyRaw = `{"a":1}`
	r.EnsureRespDoc().Sample = `{"code":0}`
	r.EnsureRespDoc().ContentType = respTypeJSON
	a := newApp([]*collection{c})
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	tb := a.activeTab()

	// 请求体源编辑器：点文本区输入
	tb.setSection(1)
	tt.Frame()
	tb.setDirty(false)
	tt.Frame()
	clickInput(t, tt, "请求体内容")
	tt.Type(" ")
	tt.Frame()
	tt.Frame()
	if !tb.Dirty || !tt.HasText("未保存") {
		t.Errorf("body editor edit: dirty=%v dot=%v", tb.Dirty, tt.HasText("未保存"))
	}

	// 响应数据源编辑器
	tb.setSection(4)
	tt.Frame()
	tb.setDirty(false)
	tt.Frame()
	clickInput(t, tt, "响应数据")
	tt.Type(" ")
	tt.Frame()
	tt.Frame()
	if !tb.Dirty || !tt.HasText("未保存") {
		t.Errorf("sample editor edit: dirty=%v dot=%v", tb.Dirty, tt.HasText("未保存"))
	}
}

// The save button in the title row highlights while the tab is dirty; a form
// edit has to move its background to the accent, not just flip the field.
func TestRequestFormEditHighlightsSaveButton(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "高亮"); err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)
	r := findRequest(c, "高亮.yml")
	r.EnsureRespDoc().Params = []respParam{{FieldName: "code", Type: "number", Description: "d"}}
	a := newApp([]*collection{c})
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	tb := a.activeTab()
	bg := func() (uint8, uint8, uint8) {
		save := mustAccess(t, tt, "保存")
		return visColorAt(tt.Image(), save.Bounds.X+4, save.Bounds.Y+save.Bounds.H/2)
	}
	if r, g, b := bg(); r < 200 || g < 200 || b < 200 {
		t.Fatalf("clean save button background = (%d,%d,%d), want light surface", r, g, b)
	}
	tb.setSection(4)
	tt.Frame()
	clickInput(t, tt, "响应字段说明 1")
	tt.Type("updated")
	tt.Frame()
	tt.Frame()
	if !tb.Dirty {
		t.Fatal("response field description edit did not mark the tab dirty")
	}
	if r, g, b := bg(); !(b > 150 && r < 120) {
		t.Errorf("save button background after form edit = (%d,%d,%d), want accent blue", r, g, b)
	}
}

// The gRPC and streaming editors bind the same form cells; their fields have to
// mark the tab dirty too.
func TestGRPCAndStreamEditsMarkDirty(t *testing.T) {
	a := testApp()
	a.newScratchKind("grpc")
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	tb := a.activeTab()
	for _, name := range []string{"gRPC 地址", "gRPC 服务", "gRPC 方法", "proto 路径"} {
		tb.setDirty(false)
		tt.Frame()
		clickInput(t, tt, name)
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type("x")
		tt.Frame()
		tt.Frame()
		if !tb.Dirty || !tt.HasText("未保存") {
			t.Errorf("%s: dirty=%v dot=%v", name, tb.Dirty, tt.HasText("未保存"))
		}
	}

	a.newScratchKind("websocket")
	tt.Frame()
	tb = a.activeTab()
	tb.setDirty(false)
	tt.Frame()
	clickInput(t, tt, "WebSocket 发送消息")
	tt.Type("ping")
	tt.Frame()
	tt.Frame()
	if !tb.Dirty || !tt.HasText("未保存") {
		t.Errorf("WebSocket 发送消息: dirty=%v dot=%v", tb.Dirty, tt.HasText("未保存"))
	}
}
