package app

// Regression tests for the MCP review: each one covers a fix from
// doc/api-doc-mygo优化记录/代码审核/20261214/MCP模块代码审查.md and fails on the
// code as it was before the change.

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// S1: an import that only changed the response used to be reported unchanged
// and never written, because the snapshot was a shallow copy.
func TestUpsertWritesResponseOnlyChange(t *testing.T) {
	a, tools := mcpToolsFor(t)

	base := map[string]any{
		"name": "变更", "method": "GET", "url": "https://example.test/resp",
		"response": map[string]any{"sample": "AAAA"},
	}
	if _, err := mcpInvoke(t, tools, "upsert_request", base); err != nil {
		t.Fatal(err)
	}
	second := map[string]any{
		"name": "变更", "method": "GET", "url": "https://example.test/resp",
		"response": map[string]any{"sample": "BBBB"},
	}
	out, err := mcpInvoke(t, tools, "upsert_request", second)
	if err != nil {
		t.Fatal(err)
	}
	if res := upsertResult(t, out); res["action"] != "updated" {
		t.Fatalf("只改响应也应更新，实际 %+v", res)
	}
	got, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": "变更.yml"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "BBBB") {
		t.Fatalf("响应示例没写进去：%s", got)
	}
	_ = a
}

// S2: passing a folder uid built a directory named after the uid.
func TestCreateRequestAcceptsFolderUID(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]
	if _, err := createFolder(c, "", "真实分组"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections[0] = c
	f := findFolder(c, "真实分组")
	if f == nil || f.UID == "" {
		t.Fatal("分组没有 uid")
	}

	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "按uid", "method": "GET", "url": "https://example.test/u", "folder": f.UID,
	}); err != nil {
		t.Fatal(err)
	}
	back, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range allFolders(back) {
		if folder.Path == f.UID || strings.Contains(folder.Path, f.UID) {
			t.Fatalf("建出了以 uid 命名的目录：%q", folder.Path)
		}
	}
	if findRequest(back, "真实分组/按uid.yml") == nil {
		t.Error("请求没有落在真实分组里")
	}
}

// S3: two requests sharing a name were resolved silently to the first one.
func TestMCPRequestNameCollisionIsAmbiguous(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]
	for _, folder := range []string{"甲", "乙"} {
		if _, err := createFolder(c, "", folder); err != nil {
			t.Fatal(err)
		}
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections[0] = c
	for _, folder := range []string{"甲", "乙"} {
		if _, err := createRequest(c, folder, "同名"); err != nil {
			t.Fatal(err)
		}
	}

	_, err = mcpInvoke(t, tools, "update_request", map[string]any{
		"id": "同名", "summary": "改一下",
	})
	if err == nil {
		t.Fatal("同名请求应报歧义，而不是静默改第一个")
	}
	if !strings.Contains(err.Error(), "同名") {
		t.Errorf("错误信息应提到名字：%v", err)
	}
}

// S5: arbitrary bytes were written as a .png.
func TestSaveDocImageRejectsNonImage(t *testing.T) {
	c := testDiskCollection(t)
	d, err := createDoc(c, "", "图片")
	if err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d = findDoc(c, d.ID)

	notImage := []byte("this is not an image")
	if _, err := saveDocImage(c, d, notImage, "x"); err == nil {
		t.Fatal("非图片字节应当被拒绝")
	}
	// A real PNG header is still accepted.
	png := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
	link, err := saveDocImage(c, d, png, "x")
	if err != nil {
		t.Fatalf("PNG 应被接受：%v", err)
	}
	if !strings.HasSuffix(link, ".png)") {
		t.Errorf("PNG 的链接后缀不对：%s", link)
	}
}

// M4: cutting the body at a byte offset split a multi-byte character.
func TestTruncateUTF8KeepsValidString(t *testing.T) {
	body := strings.Repeat("中", 400000) // 3 bytes each, 1.2 MB
	got := truncateUTF8(body, 1<<20)
	if len(got) > 1<<20 {
		t.Fatalf("truncated to %d bytes, over the limit", len(got))
	}
	if !utf8.ValidString(got) {
		t.Fatal("截断后不是合法 UTF-8")
	}
	if len(got) == 0 {
		t.Fatal("截断掉了全部内容")
	}
}

// M10: a negative status was written to the file.
func TestSetMockRouteRejectsBadStatus(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]
	if _, err := createRequest(c, "", "有Mock"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections[0] = c

	_, err = mcpInvoke(t, tools, "set_mock_route", map[string]any{
		"id": "有Mock.yml", "status": -1,
	})
	if err == nil {
		t.Fatal("负数状态码应当被拒绝")
	}
	if !strings.Contains(err.Error(), "100") {
		t.Errorf("错误信息应说明范围：%v", err)
	}
}

// M9: get_audit with limit 0 must return an array, not null.
func TestGetAuditLimitZeroReturnsArray(t *testing.T) {
	_, tools := mcpToolsFor(t)
	out, err := mcpInvoke(t, tools, "get_audit", map[string]any{"limit": 0})
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) == "null" {
		t.Fatal("limit=0 返回了 null，应为数组")
	}
}
