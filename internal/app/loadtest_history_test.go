package app

// 压力测试历史的读写与界面：最新在前、坏行与未知版本跳过、最多 200 条、
// 删除与清空都要确认、写历史失败不影响结果，以及历史和请求历史完全分开。

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-doc-mygo/internal/channel"
	"api-doc-mygo/internal/loadtest"
)

func ltPtr(v int) *int { return &v }

// ltTestRecord builds a stored record for the fixtures.
func ltTestRecord(name string, started time.Time, completed int) loadtest.Record {
	st := loadtest.Stats{
		Outcome:     loadtest.OutcomeCompleted,
		StartedAt:   started,
		EndedAt:     started.Add(2 * time.Second),
		Elapsed:     2 * time.Second,
		Dispatched:  completed,
		Completed:   completed,
		Success:     completed,
		SuccessRate: 1,
		PerSecond:   float64(completed) / 2,
		Latency: &loadtest.LatencyStats{
			Min: 5, Average: 10.5, P95: ltPtr(12), P99: ltPtr(20), Max: 30,
		},
		StatusCodes: []loadtest.StatusCodeCount{{Status: 200, Count: completed}},
	}
	return loadtest.NewRecord(loadtest.RequestSummary{
		Name: name, Method: "GET", Target: "http://example.test/orders?token=x", Collection: "示例集合",
	}, loadtest.Config{Concurrency: 5, Count: completed, StopBy: loadtest.StopByCount}, st)
}

func ltMustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// ltWriteHistoryFile writes raw lines to the history file, creating its folder.
func ltWriteHistoryFile(t *testing.T, lines ...string) {
	t.Helper()
	path := loadtestHistoryPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	content := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestLoadTestHistoryListDetailDeleteClear: a fresh list shows newest first with
// its two-line summary, a row opens the detail, deleting one record asks first,
// and clearing empties the file and shows the empty state.
func TestLoadTestHistoryListDetailDeleteClear(t *testing.T) {
	a, tb := ltTestApp(t)
	base := time.Now().Add(-3 * time.Hour)
	oldRec := ltTestRecord("旧订单", base, 10)
	midRec := ltTestRecord("中订单", base.Add(time.Hour), 20)
	newRec := ltTestRecord("新订单", base.Add(2*time.Hour), 30)
	ltWriteHistoryFile(t, ltMustJSON(t, oldRec), ltMustJSON(t, midRec), ltMustJSON(t, newRec))

	ltOpenDialog(t, a, tb)
	if len(a.lt.hist) != 3 {
		t.Fatalf("打开弹窗读回 %d 条历史，应为 3", len(a.lt.hist))
	}
	if a.lt.hist[0].Request.Name != "新订单" || a.lt.hist[2].Request.Name != "旧订单" {
		t.Fatalf("历史列表不是最新在前：%q → %q", a.lt.hist[0].Request.Name, a.lt.hist[2].Request.Name)
	}
	tt := ltFrame(t, a)
	ltClick(t, tt, "历史记录")
	if !tt.HasText("历史只保存在这台电脑上") {
		t.Errorf("缺少「历史只保存在这台电脑上」：%q", tt.Texts())
	}
	if !tt.HasText("测试记录 1") || !tt.HasText("测试记录 3") {
		t.Errorf("历史列表缺少行：%q", tt.Texts())
	}
	if !tt.HasText("新订单") || !tt.HasText("http://example.test/orders") {
		t.Errorf("历史行缺少摘要（名称与主机路径）：%q", tt.Texts())
	}
	if tt.HasText("token=x") {
		t.Error("历史列表显示了查询参数")
	}

	// 点第一行进详情：时间、结束方式、统计、导出与删除入口。
	ltClick(t, tt, "测试记录 1")
	if !a.lt.showDetail || a.lt.selID != newRec.ID {
		t.Fatalf("没有进入详情：showDetail=%v selID=%q", a.lt.showDetail, a.lt.selID)
	}
	for _, want := range []string{"返回历史", "导出 JSON", "导出 TXT", "删除这条记录", "结束方式：已完成"} {
		if !tt.HasText(want) {
			t.Errorf("历史详情缺少「%s」：%q", want, tt.Texts())
		}
	}
	ltClick(t, tt, "返回历史")
	if a.lt.showDetail {
		t.Fatal("返回历史后还停在详情")
	}
	if !tt.HasText("测试记录 2") {
		t.Errorf("返回历史后没有回到列表：%q", tt.Texts())
	}

	// 删除第二条要确认；确认后文件与列表都少一条，并回到列表。
	ltClick(t, tt, "测试记录 2")
	if a.lt.selID != midRec.ID {
		t.Fatalf("点第二行打开了 %q", a.lt.selID)
	}
	ltClick(t, tt, "删除这条记录")
	if !a.confirmOpen.Get() {
		t.Fatal("删除记录没有先确认")
	}
	tt.Frame()
	if !tt.HasText("删除测试记录") {
		t.Errorf("确认框标题不对：%q", tt.Texts())
	}
	if !tt.HasText("删除后不能恢复；不会影响「本次测试」里还在的结果。") {
		t.Errorf("确认框正文不对：%q", tt.Texts())
	}
	ltClick(t, tt, "确认删除")
	if a.confirmOpen.Get() {
		t.Fatal("确认后确认框没有关闭")
	}
	if a.lt.showDetail {
		t.Error("删除后还停在已删记录的详情")
	}
	recs := ltHistoryRecords(t)
	if len(recs) != 2 {
		t.Fatalf("删除后文件里 %d 条，应为 2", len(recs))
	}
	if len(a.lt.hist) != 2 || a.lt.hist[0].Request.Name != "新订单" || a.lt.hist[1].Request.Name != "旧订单" {
		t.Errorf("删除后内存列表不对：%+v", a.lt.hist)
	}

	// 清空全部也要确认；清空后列表为空态，文件里不留记录。
	ltClick(t, tt, "清空历史")
	if !a.confirmOpen.Get() {
		t.Fatal("清空历史没有先确认")
	}
	tt.Frame()
	ltClick(t, tt, "确认清空")
	if recs := ltHistoryRecords(t); len(recs) != 0 {
		t.Errorf("清空后文件里还有 %d 条", len(recs))
	}
	if len(a.lt.hist) != 0 {
		t.Errorf("清空后列表还有 %d 条", len(a.lt.hist))
	}
	if !tt.HasText("还没有测试记录。完成或停止一次压测后会出现在这里") {
		t.Errorf("清空后没有显示空态：%q", tt.Texts())
	}
}

// TestLoadTestHistorySkipsBadLinesAndUnknownVersion: a damaged line or a record
// from a newer format is skipped without hiding the rest.
func TestLoadTestHistorySkipsBadLinesAndUnknownVersion(t *testing.T) {
	a, tb := ltTestApp(t)
	base := time.Now().Add(-time.Hour)
	keep1 := ltTestRecord("早的记录", base, 5)
	keep2 := ltTestRecord("后的记录", base.Add(time.Minute), 6)
	future := keep1
	future.Version = loadtest.Version + 1
	future.ID = "future-record"
	ltWriteHistoryFile(t,
		ltMustJSON(t, keep1),
		"这不是 JSON",
		ltMustJSON(t, future),
		ltMustJSON(t, keep2),
	)

	ltOpenDialog(t, a, tb)
	if len(a.lt.hist) != 2 {
		t.Fatalf("坏行与未知版本应被跳过，实际读到 %d 条", len(a.lt.hist))
	}
	if a.lt.hist[0].Request.Name != "后的记录" || a.lt.hist[1].Request.Name != "早的记录" {
		t.Errorf("跳过后顺序不对：%+v", a.lt.hist)
	}
	tt := ltFrame(t, a)
	ltClick(t, tt, "历史记录")
	if !tt.HasText("早的记录") || !tt.HasText("后的记录") {
		t.Errorf("跳过后其余记录应显示：%q", tt.Texts())
	}
	if tt.HasText("future-record") {
		t.Error("未知版本的记录被显示了")
	}
}

// TestLoadTestHistoryKeepsTwoHundred: reading keeps the newest 200, and one
// more finished run drops the oldest from both file and memory list.
func TestLoadTestHistoryKeepsTwoHundred(t *testing.T) {
	a, tb := ltTestApp(t)
	base := time.Now().Add(-300 * time.Second)
	lines := make([]string, 0, loadtest.MaxRecords)
	for i := 0; i < loadtest.MaxRecords; i++ {
		lines = append(lines, ltMustJSON(t, ltTestRecord(fmt.Sprintf("请求 %d", i), base.Add(time.Duration(i)*time.Second), 1)))
	}
	ltWriteHistoryFile(t, lines...)
	ltOpenDialog(t, a, tb)
	if len(a.lt.hist) != loadtest.MaxRecords {
		t.Fatalf("读回 %d 条，应为 %d", len(a.lt.hist), loadtest.MaxRecords)
	}
	if a.lt.hist[0].Request.Name != "请求 199" {
		t.Errorf("最新一条应是请求 199，实际=%q", a.lt.hist[0].Request.Name)
	}

	// 写第 201 条：最旧的被丢掉，文件仍只有 200 行。
	fake := newFakeRun()
	startAt := base.Add(time.Hour)
	fake.setFinal(loadtest.Stats{
		Outcome: loadtest.OutcomeCompleted, StartedAt: startAt, EndedAt: startAt.Add(time.Second),
		Elapsed: time.Second, Dispatched: 1, Completed: 1, Success: 1, SuccessRate: 1,
	})
	ltUseFake(t, fake)
	a.lt.count.Set("1")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	fake.Release()
	ltWait(t, tt, a)

	recs := ltHistoryRecords(t)
	if len(recs) != loadtest.MaxRecords {
		t.Fatalf("写第 201 条后文件里 %d 条，应为 %d", len(recs), loadtest.MaxRecords)
	}
	if recs[0].Request.Name == "请求 0" {
		t.Error("最旧一条没有被丢掉")
	}
	if recs[0].Request.Name != "请求 1" {
		t.Errorf("丢掉最旧后文件首条应是请求 1，实际=%q", recs[0].Request.Name)
	}
	if recs[len(recs)-1].Request.Name != tb.Req.Name {
		t.Errorf("新记录不在文件末尾：%q", recs[len(recs)-1].Request.Name)
	}
	if len(a.lt.hist) != loadtest.MaxRecords {
		t.Fatalf("内存列表 %d 条，应为 %d", len(a.lt.hist), loadtest.MaxRecords)
	}
	if a.lt.hist[0].Request.Name != tb.Req.Name {
		t.Errorf("内存列表首条应是新记录，实际=%q", a.lt.hist[0].Request.Name)
	}
	if a.lt.hist[loadtest.MaxRecords-1].Request.Name == "请求 0" {
		t.Error("内存列表还留着最旧的一条")
	}
}

// TestLoadTestHistoryWriteFailure: an unwritable history directory still shows
// and exports the result, writes the reason under the result, and leaves the
// list with what it had.
func TestLoadTestHistoryWriteFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	// 把配置目录下的应用目录占成普通文件，建不出来也就写不进去。
	blocker := filepath.Join(dir, channel.AppDir())
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, tb := ltTestAppWith(t)
	fake := newFakeRun()
	fake.setFinal(loadtest.Stats{
		Outcome: loadtest.OutcomeCompleted, StartedAt: time.Now(), EndedAt: time.Now(),
		Elapsed: time.Second, Dispatched: 2, Completed: 2, Success: 2, SuccessRate: 1,
	})
	ltUseFake(t, fake)
	ltOpenDialog(t, a, tb)
	if a.lt.histLoadErr == "" {
		t.Error("历史文件读不出来时应记下原因")
	}
	a.lt.count.Set("2")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	fake.Release()
	ltWait(t, tt, a)
	tt.Frame()
	if a.lt.phaseNum != ltDone {
		t.Fatalf("写历史失败影响了结果：phase=%d", a.lt.phaseNum)
	}
	if !a.lt.hasRec {
		t.Fatal("写历史失败后当前结果不能导出")
	}
	if !strings.Contains(a.lt.histErr, "没能写入本机测试历史") {
		t.Errorf("没有写明写入失败的原因：%q", a.lt.histErr)
	}
	if !tt.HasText("这次结果已显示，但没能写入本机测试历史：") {
		t.Errorf("结果区下方没有显示失败原因：%q", tt.Texts())
	}
	if len(a.lt.hist) != 0 {
		t.Errorf("写失败后列表不应多出记录：%d 条", len(a.lt.hist))
	}
	// 结果照常可以导出。
	out := filepath.Join(t.TempDir(), "out.json")
	prev := loadtestExportSave
	loadtestExportSave = func(string) (string, error) { return out, nil }
	t.Cleanup(func() { loadtestExportSave = prev })
	ltClick(t, tt, "导出 JSON")
	if _, err := os.Stat(out); err != nil {
		t.Errorf("写历史失败后导出也失败了：%v", err)
	}
	// 历史分段里显示读取失败原因。
	ltClick(t, tt, "历史记录")
	if !tt.HasText("读取测试历史失败：") {
		t.Errorf("历史分段没有显示读取失败的原因：%q", tt.Texts())
	}
}

// TestLoadTestHistoryApartFromRequestHistory: a load test adds nothing to the
// request history file or the history dialog's list.
func TestLoadTestHistoryApartFromRequestHistory(t *testing.T) {
	a, tb := ltTestApp(t)
	fake := newFakeRun()
	fake.setFinal(loadtest.Stats{
		Outcome: loadtest.OutcomeCompleted, StartedAt: time.Now(), EndedAt: time.Now(),
		Elapsed: time.Second, Dispatched: 1, Completed: 1, Success: 1, SuccessRate: 1,
	})
	ltUseFake(t, fake)
	ltOpenDialog(t, a, tb)
	a.lt.count.Set("1")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	fake.Release()
	ltWait(t, tt, a)
	tt.Frame()

	if len(a.history) != 0 {
		t.Errorf("压测写进了请求历史：%d 条", len(a.history))
	}
	if recs := ltHistoryRecords(t); len(recs) != 1 {
		t.Fatalf("压测历史 %d 条，应为 1", len(recs))
	}
	// 请求历史文件里没有压测记录。
	histPath, err := historyFile()
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(histPath); err == nil && strings.Contains(string(data), loadtest.Kind) {
		t.Error("loadtest 记录出现在 history.jsonl 里")
	}
	if recs := loadHistoryFile(); len(recs) != 0 {
		t.Errorf("请求历史读到了 %d 条压测记录", len(recs))
	}
}
