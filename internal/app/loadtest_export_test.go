package app

// 压力测试的导出：JSON/TXT 内容与默认文件名、保存成功/失败/取消时的界面状态、
// 中英两种固定标签，以及历史详情里导出和删除后当前结果仍可导出。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/loadtest"

	"github.com/egoist/mygo/ui"
)

// ltExportStats is one finished run with numbers that cover both an overflowed
// percentile (P99 nil = over 60 s) and a failure bucket.
func ltExportStats() loadtest.Stats {
	start := time.Now().Add(-2 * time.Second)
	return loadtest.Stats{
		Outcome:     loadtest.OutcomeCompleted,
		StartedAt:   start,
		EndedAt:     start.Add(2 * time.Second),
		Elapsed:     2 * time.Second,
		Dispatched:  2,
		Completed:   2,
		Success:     1,
		Failed:      1,
		SuccessRate: 0.5,
		PerSecond:   1.0,
		Latency: &loadtest.LatencyStats{
			Min: 5, Average: 10.5, P95: ltPtr(12), P99: nil, Max: 30,
		},
		StatusCodes: []loadtest.StatusCodeCount{{Status: 200, Count: 1}, {Status: 500, Count: 1}},
		Failures:    loadtest.Failures{Timeout: 0, Connect: 0, Interrupted: 0, Other: 1},
		FirstError:  "",
	}
}

// ltRunToDone starts a fake run and leaves it finished with final stats.
func ltRunToDone(t *testing.T, a *app, tb *tab, final loadtest.Stats) *ui.Tester {
	t.Helper()
	fake := newFakeRun()
	fake.setFinal(final)
	ltUseFake(t, fake)
	ltOpenDialog(t, a, tb)
	a.lt.count.Set("2")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	fake.Release()
	ltWait(t, tt, a)
	tt.Frame()
	if a.lt.phaseNum != ltDone {
		t.Fatalf("压测没有结束，phase=%d err=%q", a.lt.phaseNum, a.lt.errRun.Get())
	}
	return tt
}

// TestLoadTestExportJSONAndTXT: both files come from the core formatters, the
// default name carries the cleaned request name and start time, JSON has the
// null percentile, TXT has the fixed labels, and the history is untouched.
func TestLoadTestExportJSONAndTXT(t *testing.T) {
	a, tb := ltTestApp(t)
	tb.Req.Name = "列出/订单:测试"
	tt := ltRunToDone(t, a, tb, ltExportStats())
	if !a.lt.hasRec {
		t.Fatal("结束后没有可导出的记录")
	}
	rec := a.lt.record
	histBefore := ltHistoryRecords(t)
	if len(histBefore) != 1 {
		t.Fatalf("运行结束后历史 %d 条，应为 1", len(histBefore))
	}

	out := t.TempDir()
	var gotName string
	prev := loadtestExportSave
	t.Cleanup(func() { loadtestExportSave = prev })

	// JSON：默认文件名、内容可解析、字段与记录一致。
	jsonPath := filepath.Join(out, "result.json")
	loadtestExportSave = func(name string) (string, error) { gotName = name; return jsonPath, nil }
	ltClick(t, tt, "导出 JSON")
	if _, err := os.Stat(jsonPath); err != nil {
		t.Fatalf("JSON 没有写出来：%v", err)
	}
	stamp := rec.ID[:15]
	if !strings.HasPrefix(gotName, "loadtest-") || !strings.HasSuffix(gotName, ".json") || !strings.Contains(gotName, stamp) {
		t.Errorf("默认文件名不对：%q（应含开始时间 %s）", gotName, stamp)
	}
	if strings.ContainsAny(gotName, `/\:*?"<>|`) {
		t.Errorf("默认文件名没有清理非法字符：%q", gotName)
	}
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	var parsed loadtest.Record
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("导出的 JSON 解析失败：%v\n%s", err, data)
	}
	if parsed.Kind != loadtest.Kind || parsed.ID != rec.ID {
		t.Errorf("导出的 JSON 与记录不一致：kind=%q id=%q", parsed.Kind, parsed.ID)
	}
	if parsed.Request.Target != "http://127.0.0.1:1/orders" {
		t.Errorf("导出的目标 %q 应只有主机与路径", parsed.Request.Target)
	}
	if strings.Contains(string(data), "token") {
		t.Error("导出的 JSON 含查询参数")
	}
	if !strings.Contains(string(data), `"p99": null`) {
		t.Errorf("超过 60 秒的 99%% 应写成 null：%s", data)
	}
	if !strings.Contains(string(data), "列出/订单:测试") {
		t.Errorf("中文请求名应直接写原文：%s", data)
	}
	if got, want := a.lt.curExport.text, Tf("已导出 %s", "result.json"); got != want || a.lt.curExport.err {
		t.Errorf("导出成功提示 %q，应为 %q", got, want)
	}
	tt.Frame()
	if !tt.HasText("已导出 result.json") {
		t.Errorf("按钮下方没有显示已导出：%q", tt.Texts())
	}

	// TXT：中文界面用中文标签，数字与记录一致。
	txtPath := filepath.Join(out, "result.txt")
	loadtestExportSave = func(name string) (string, error) { gotName = name; return txtPath, nil }
	tt.Frame()
	ltClick(t, tt, "导出 TXT")
	if _, err := os.Stat(txtPath); err != nil {
		t.Fatalf("TXT 没有写出来：%v", err)
	}
	txt, err := os.ReadFile(txtPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"压力测试结果（记录 ", "请求：GET http://127.0.0.1:1/orders", "名称：", "设置：并发 10；按次数；总请求数 2",
		"结束方式：已完成", "结果：已完成 2，成功 1，失败 1，已取消 0", "成功率：50.0%",
		"延迟（毫秒）：平均 10.5；95% 延迟不超过 12；99% 延迟超过 60 秒",
		"状态码：", "200 × 1", "500 × 1", "失败原因：", "其他 1", "第一条错误：（无）",
	} {
		if !strings.Contains(string(txt), want) {
			t.Errorf("TXT 缺少「%s」：\n%s", want, txt)
		}
	}
	if strings.Contains(string(txt), "token") {
		t.Error("TXT 里出现了查询参数")
	}

	// 取消保存：不产生文件、不改状态。
	cancelPath := filepath.Join(out, "cancel.txt")
	loadtestExportSave = func(string) (string, error) { return "", nil }
	before := a.lt.curExport
	ltClick(t, tt, "导出 TXT")
	if _, err := os.Stat(cancelPath); err == nil {
		t.Error("取消保存却写出了文件")
	}
	if a.lt.curExport != before {
		t.Errorf("取消保存改了导出提示：%q → %q", before.text, a.lt.curExport.text)
	}

	// 写入失败：说明原因留在按钮下方。
	badPath := filepath.Join(t.TempDir(), "no-such-dir", "x.txt")
	loadtestExportSave = func(string) (string, error) { return badPath, nil }
	ltClick(t, tt, "导出 TXT")
	if a.lt.curExport.err != true || strings.TrimSpace(a.lt.curExport.text) == "" {
		t.Errorf("写入失败没有给出原因：%+v", a.lt.curExport)
	}
	tt.Frame()
	if !tt.HasText(a.lt.curExport.text) {
		t.Errorf("按钮下方没有显示失败原因：%q", tt.Texts())
	}

	// 导出不新增历史，不改已有记录。
	histAfter := ltHistoryRecords(t)
	if len(histAfter) != len(histBefore) || histAfter[0].ID != histBefore[0].ID {
		t.Errorf("导出改了历史：%d 条 → %d 条", len(histBefore), len(histAfter))
	}

	// 英文界面：TXT 固定标签换成英文。
	i18n.SetLang(i18n.LangEN)
	t.Cleanup(func() { i18n.SetLang(i18n.LangZH) })
	enPath := filepath.Join(out, "result-en.txt")
	loadtestExportSave = func(string) (string, error) { return enPath, nil }
	tt.Frame()
	ltClick(t, tt, "Export TXT")
	en, err := os.ReadFile(enPath)
	if err != nil {
		t.Fatalf("英文 TXT 没有写出来：%v", err)
	}
	for _, want := range []string{
		"Load test result (record ", "Outcome: Completed", "Success rate: 50.0%",
		"Latency (ms): average 10.5; 95% latency within 12; 99% latency over 60 s",
		"Status codes: ", "Failure reasons: ", "First error: (none)",
	} {
		if !strings.Contains(string(en), want) {
			t.Errorf("英文 TXT 缺少「%s」：\n%s", want, en)
		}
	}
	if strings.Contains(string(en), "压力测试结果") {
		t.Error("英文界面下 TXT 仍是中文标签")
	}
}

// TestLoadTestHistoryDetailExportAndDeleteKeepsCurrentResult: the history
// detail exports its record, deleting it empties the list, and the current
// result in 本次测试 can still be exported.
func TestLoadTestHistoryDetailExportAndDeleteKeepsCurrentResult(t *testing.T) {
	a, tb := ltTestApp(t)
	tt := ltRunToDone(t, a, tb, ltExportStats())
	out := t.TempDir()
	prev := loadtestExportSave
	t.Cleanup(func() { loadtestExportSave = prev })

	ltClick(t, tt, "历史记录")
	ltClick(t, tt, "测试记录 1")
	detailJSON := filepath.Join(out, "detail.json")
	loadtestExportSave = func(string) (string, error) { return detailJSON, nil }
	ltClick(t, tt, "导出 JSON")
	if _, err := os.Stat(detailJSON); err != nil {
		t.Fatalf("详情里导出 JSON 失败：%v", err)
	}
	if !strings.Contains(a.lt.histExport.text, "已导出") || a.lt.histExport.err {
		t.Errorf("详情导出提示不对：%+v", a.lt.histExport)
	}

	ltClick(t, tt, "删除这条记录")
	ltClick(t, tt, "确认删除")
	if recs := ltHistoryRecords(t); len(recs) != 0 {
		t.Fatalf("删除后历史文件 %d 条", len(recs))
	}
	if !tt.HasText("还没有测试记录。完成或停止一次压测后会出现在这里") {
		t.Errorf("删除后没有回到空态：%q", tt.Texts())
	}

	// 当前结果不受删除影响，仍然可以导出。
	if !a.lt.hasRec {
		t.Fatal("删除历史记录把当前结果也删了")
	}
	ltClick(t, tt, "本次测试")
	currentJSON := filepath.Join(out, "current.json")
	loadtestExportSave = func(string) (string, error) { return currentJSON, nil }
	tt.Frame()
	ltClick(t, tt, "导出 JSON")
	if _, err := os.Stat(currentJSON); err != nil {
		t.Fatalf("删掉历史记录后当前结果导不出来：%v", err)
	}
}

// TestLoadTestExportName: the default file name cleans invalid characters and
// uses the start time from the record.
func TestLoadTestExportName(t *testing.T) {
	rec := ltTestRecord("a/b:c*d?e", time.Date(2026, 12, 31, 16, 15, 2, 0, time.UTC), 3)
	name := loadtestExportName(rec, "json")
	want := "loadtest-a_b_c_d_e-" + rec.ID[:15] + ".json"
	if name != want {
		t.Errorf("默认文件名 %q，应为 %q", name, want)
	}
	rec.Request.Name = "  "
	if got := loadtestExportName(rec, "txt"); !strings.HasPrefix(got, "loadtest-request-") {
		t.Errorf("空请求名应回落到 request：%q", got)
	}
}
