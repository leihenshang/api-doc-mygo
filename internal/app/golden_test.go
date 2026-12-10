package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Screenshot baselines catch layout drift the text-based tester cannot see:
// spacing, clipping, a panel that lost its border, text that overflows at a
// small window. Each case is drawn at two window sizes and both themes, so a
// layout that only works when there is room is caught.
//
// Regenerate with UPDATE_GOLDEN=1 go test -run TestGoldenScreens, then look at
// the PNGs before committing them: a baseline that "passes" because it captured
// a broken layout is worse than no baseline.
//
// Comparison allows a small share of differing pixels: font hinting differs
// between machines, but a moved panel or a lost border changes thousands.
//
// The baselines are rendered on Linux. Windows hints and anti-aliases CJK text
// very differently — the brand block, the only place with text at that size,
// reported 6-14% on screens that are pixel-identical in layout — so the budget
// is wider there. It stays a real check: a moved panel or a lost border still
// changes far more than a tenth of the pixels.
func goldenToleranceFor(goos string) float64 {
	if goos == "windows" {
		return 0.18
	}
	return 0.02
}

// goldenCase is one screen. setup runs after the app is built and before the
// first frame, so the case only has to say what a user would have done.
type goldenCase struct {
	name  string
	setup func(a *app)
}

// goldenSizes are the two windows every screen is checked in: the smallest
// supported window and a roomy desktop one. A layout that only fits the large
// one is a bug the baselines are meant to expose.
var goldenSizes = []struct {
	name string
	w, h int
}{
	{name: "compact", w: 800, h: 520},
	{name: "wide", w: 1440, h: 900},
}

func goldenCases() []goldenCase {
	return []goldenCase{
		// No root open: the welcome screen, which has its own layout.
		{name: "welcome", setup: func(a *app) {
			a.collections = nil
			a.active = -1
			a.overview = false
		}},
		// A root open on the overview cards.
		{name: "overview", setup: func(a *app) {}},
		// The request editor with the parameters table filled in.
		{name: "request", setup: func(a *app) {
			a.openRequest(a.collections[0].Folders[0].Requests[0])
		}},
		// The same request after a send: response body, headers and assertions.
		{name: "response", setup: func(a *app) {
			r := a.collections[0].Folders[0].Requests[1] // 创建用户, POST + 断言
			a.openRequest(r)
			if tb := a.activeTab(); tb != nil {
				tb.Res = goldenResult()
			}
		}},
		// Settings: the tallest dialog, most likely to overflow a short window.
		{name: "settings", setup: func(a *app) { a.settingsOpen = true }},
		// Sync panel in its unbound state (the form).
		{name: "sync", setup: func(a *app) { a.syncOpen = true }},
		// History with the three shapes a row can take: 界面手动、MCP 单发、批量汇总。
		// 选中 MCP 单发，详情看来源与参数。
		{name: "history", setup: func(a *app) {
			a.history = goldenHistory()
			a.historyOpen = true
			a.historySelected = 1
		}},
		// 同一份历史，选中批量那条：详情列出拼接后的地址与逐条明细。
		{name: "history-batch", setup: func(a *app) {
			a.history = goldenHistory()
			a.historyOpen = true
			a.historySelected = 0
		}},
		// The MCP panel, which lists tools and the audit log.
		{name: "mcp", setup: func(a *app) {
			a.panelOpen = true
			a.panel = "mcp"
			// 打开写入，集合行上才会出现「只读」开关 —— 基线要覆盖它。
			a.mcpWritable = true
		}},
		// The environment manager: left list + variable table, the widest dialog.
		{name: "env", setup: func(a *app) { a.envOpen = true }},
		// Runner with results: the table's selection, result and duration columns.
		{name: "runner", setup: func(a *app) {
			a.runnerOpen = true
			reqs := allRequests(a.collections[0])
			for i, r := range reqs {
				if i >= 2 {
					break
				}
				a.runnerRecords = append(a.runnerRecords, runnerRecord{
					ReqID: r.ID, Name: r.Name, Method: r.Method,
					Status: 200, Passed: 2, Duration: time.Duration(i+1) * 12 * time.Millisecond,
				})
			}
			if len(reqs) > 2 {
				a.runnerRecords = append(a.runnerRecords, runnerRecord{
					ReqID: reqs[2].ID, Name: reqs[2].Name, Method: reqs[2].Method,
					Status: 422, Passed: 1, Failed: 1, Duration: 8 * time.Millisecond,
					Failures: []string{"断言 状态 201 失败：实际 422"},
					// 断言明细也放进来，基线才覆盖「断言汇总」那一行。
					Assertions: []AssertionOutcome{
						{Name: "状态 201", Expr: "response.status === 201", Detail: "实际 422", Pass: false},
						{Name: "正文包含 id", Expr: `response.body contains "id"`, Pass: true},
					},
				})
			}
			for i := range a.runnerRecords[:2] {
				r := &a.runnerRecords[i]
				r.Assertions = []AssertionOutcome{
					{Name: "状态码 200", Expr: "response.status === 200", Pass: true},
					{Name: "响应耗时", Expr: "response.status < 800", Pass: true},
				}
			}
		}},
		// Trash in its empty state: what the demo collection shows, and the
		// case whose missing footer was fixed last round.
		{name: "trash", setup: func(a *app) { a.trashOpen = true }},
		// Document generation with a request open, so the markdown body draws.
		{name: "docgen", setup: func(a *app) {
			a.openRequest(a.collections[0].Folders[0].Requests[0])
			a.openDocGen()
		}},
		// Find, with hits in the response, so the count line is covered.
		{name: "find", setup: func(a *app) {
			a.openRequest(a.collections[0].Folders[0].Requests[1])
			if tb := a.activeTab(); tb != nil {
				tb.Res = goldenResult()
			}
			a.findOpen = true
			a.findText = "code"
		}},
		{name: "bulk", setup: func(a *app) {
			a.openRequest(a.collections[0].Folders[0].Requests[0])
			a.bulkOpen = true
		}},
		{name: "about", setup: func(a *app) { a.aboutOpen = true }},
		{name: "palette", setup: func(a *app) { a.paletteOpen = true }},
		{name: "shortcuts", setup: func(a *app) { a.shortcutsOpen = true }},
		// Field mapping: the project-level dictionary table.
		{name: "fieldmap", setup: func(a *app) { a.fieldMapOpen = true }},
		// Share link dialog.
		{name: "share", setup: func(a *app) { a.shareOpen = true }},
		// Import/export (transfer) dialog.
		{name: "transfer", setup: func(a *app) { a.transferOpen = true }},
		// Mock panel with its routes.
		// 底栏面板：只剩服务启停与每集合开关（细节在集合概览的 Mock 设置里）
		{name: "mock", setup: func(a *app) { a.mockPanelOpen = true }},
		// 集合级 Mock 设置：开关、路由预览与规则编辑器
		{name: "mock-settings", setup: func(a *app) {
			a.openMockSettings(a.collections[0])
		}},
		// Cookie Jar, the surface the response tab now shares its table with.
		// Seed a fixed jar: the app otherwise loads the developer's real
		// cookies.json, so this baseline changed with whoever ran the test.
		{name: "cookiejar", setup: func(a *app) {
			a.cookieOpen = true
			jar := newCookieJar(false, "")
			u, err := url.Parse("http://127.0.0.1/")
			if err != nil {
				panic(err)
			}
			jar.SetCookies(u, []*http.Cookie{
				{Name: "csrf_token", Value: "9c1f4a7e2b8d", Path: "/api"},
				{Name: "session", Value: "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiI3In0.demo", Path: "/"},
				{Name: "sid", Value: "abc", Path: "/"},
			})
			a.cookies = jar
		}},
	}
}

// goldenResult is a plausible response: JSON body, a couple of headers and a
// passing assertion, so the response pane draws every part it can.
func goldenResult() *result {
	return &result{
		Status:      200,
		StatusText:  "OK",
		Duration:    128 * time.Millisecond,
		Size:        148,
		Body:        "{\n  \"code\": 0,\n  \"msg\": \"ok\",\n  \"data\": {\n    \"id\": 7,\n    \"name\": \"小明\"\n  }\n}",
		ContentType: "application/json; charset=utf-8",
		Proto:       "HTTP/1.1",
		Host:        "127.0.0.1:2027",
		URL:         "{{host}}/api/users",
		Method:      "POST",
		At:          time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC),
		Headers: []KV{
			{Name: "Content-Type", Value: "application/json; charset=utf-8", Enabled: true},
			{Name: "X-Trace", Value: "golden-1", Enabled: true},
		},
		Passed: 2,
	}
}

func TestGoldenScreens(t *testing.T) {
	if testing.Short() {
		t.Skip("screenshot baseline skipped in -short")
	}
	update := os.Getenv("UPDATE_GOLDEN") != ""
	dir := filepath.Join("..", "..", "testdata", "golden")
	if update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, gc := range goldenCases() {
		for _, size := range goldenSizes {
			for _, dark := range []bool{false, true} {
				gc, size, dark := gc, size, dark
				theme := "light"
				if dark {
					theme = "dark"
				}
				name := fmt.Sprintf("%s-%s-%s", gc.name, size.name, theme)
				t.Run(name, func(t *testing.T) {
					a := testApp()
					if gc.setup != nil {
						gc.setup(a)
					}
					tt := ui.NewTesterWith(a.view, size.w, size.h, ui.TesterOptions{Dark: dark})
					img := tt.Image()
					if img == nil {
						t.Fatal("no frame drawn")
					}
					if b := img.Bounds(); b.Dx() != size.w || b.Dy() != size.h {
						t.Fatalf("drew %dx%d, want %dx%d", b.Dx(), b.Dy(), size.w, size.h)
					}
					path := filepath.Join(dir, name+".png")
					if update {
						if err := writePNG(path, img); err != nil {
							t.Fatal(err)
						}
						return
					}
					want, err := readPNG(path)
					if err != nil {
						t.Fatalf("baseline missing (%v); run UPDATE_GOLDEN=1 go test -run TestGoldenScreens", err)
					}
					if err := comparePNG(want, img, goldenToleranceFor(runtime.GOOS)); err != nil {
						t.Errorf("%s: %v", name, err)
					}
				})
			}
		}
	}
}

func writePNG(path string, img image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func readPNG(path string) (image.Image, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(b))
}

// comparePNG reports an error when more than tolerance of the pixels differ
// visibly, and names the first differing pixel to make the diff findable.
func comparePNG(want, got image.Image, tolerance float64) error {
	wb, gb := want.Bounds(), got.Bounds()
	if wb.Dx() != gb.Dx() || wb.Dy() != gb.Dy() {
		return fmt.Errorf("size %dx%d, want %dx%d", gb.Dx(), gb.Dy(), wb.Dx(), wb.Dy())
	}
	total := wb.Dx() * wb.Dy()
	diff := 0
	firstX, firstY := -1, -1
	for y := 0; y < wb.Dy(); y++ {
		for x := 0; x < wb.Dx(); x++ {
			wr, wg, wb2, wa := want.At(wb.Min.X+x, wb.Min.Y+y).RGBA()
			gr, gg, gbv, ga := got.At(gb.Min.X+x, gb.Min.Y+y).RGBA()
			if !near(wr, gr) || !near(wg, gg) || !near(wb2, gbv) || !near(wa, ga) {
				diff++
				if firstX < 0 {
					firstX, firstY = x, y
				}
			}
		}
	}
	if total == 0 {
		return nil
	}
	ratio := float64(diff) / float64(total)
	if ratio > tolerance {
		return fmt.Errorf("%.2f%% of pixels differ (first at %d,%d), tolerance %.2f%%",
			ratio*100, firstX, firstY, tolerance*100)
	}
	return nil
}

// near compares two 16-bit channels; a 4/255 step absorbs rounding in the
// rasterizer without hiding a real color change.
func near(a, b uint32) bool {
	const eps = 4 * 257
	if a > b {
		return a-b <= eps
	}
	return b-a <= eps
}

// goldenHistory is the three-row fixture history and history-batch share, so
// the two baselines differ only in which row is selected.
func goldenHistory() []*result {
	manual := goldenResult()
	manual.Actor, manual.Channel, manual.Action = T("用户"), T("界面"), T("发送请求")
	manual.Digest = manual.Summary()
	manual.Params = []KV{{Name: "page", Value: "1", Enabled: true}}
	manual.ParamsTotal = 1
	viaMCP := goldenResult()
	viaMCP.At = manual.At.Add(-30 * time.Minute)
	viaMCP.Actor, viaMCP.Channel, viaMCP.Action = T("MCP 客户端"), "MCP", T("发送请求")
	viaMCP.Digest = viaMCP.Summary()
	viaMCP.Params = []KV{{Name: "page", Value: "1", Enabled: true}}
	viaMCP.ParamsTotal = 1
	first, second := goldenResult(), goldenResult()
	first.URL, first.ReqName = "{{host}}/api/users?page=1", "用户列表"
	second.URL, second.ReqName = "{{host}}/api/users?page=2", "创建用户"
	batch := batchResult([]*result{first, second},
		T("用户"), T("批量"), manual.At.Add(-time.Hour), 640*time.Millisecond)
	return []*result{batch, viaMCP, manual}
}
