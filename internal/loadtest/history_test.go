package loadtest

// 历史读写：坏行与未知版本跳过、200 条裁旧、临时文件改名、删除、清空、
// 权限与读不出来的情况。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sampleRecord(n int) Record {
	at := time.Date(2026, 12, 31, 16, 15, 2, 0, time.FixedZone("", 8*3600)).Add(time.Duration(n) * time.Minute)
	p95, p99 := 23, 31
	return NewRecord(RequestSummary{
		Name: "列出订单", Method: "GET", Target: "https://api.example.com/orders?a=1",
		Collection: "示例集合",
	}, Config{Concurrency: 10, Count: 100, StopBy: StopByCount}, Stats{
		Outcome: OutcomeCompleted, StartedAt: at, EndedAt: at.Add(4 * time.Second),
		Elapsed: 4 * time.Second, Completed: 100, Success: 90, Failed: 10,
		SuccessRate: 0.9, PerSecond: 25,
		Latency:     &LatencyStats{Min: 18, Average: 22.4, P95: &p95, P99: &p99, Max: 95},
		StatusCodes: []StatusCodeCount{{Status: 200, Count: 90}, {Status: 500, Count: 10}},
	})
}

func historyPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "api-doc-mygo", "loadtest-history.jsonl")
}

func TestLoadHistoryMissingFileIsEmpty(t *testing.T) {
	records, err := LoadHistory(historyPath(t))
	if err != nil {
		t.Fatalf("文件不存在不该报错：%v", err)
	}
	if len(records) != 0 {
		t.Errorf("应为空历史，实际 %d 条", len(records))
	}
}

func TestAppendThenLoadKeepsOrder(t *testing.T) {
	path := historyPath(t)
	first, second := sampleRecord(1), sampleRecord(2)
	if err := AppendHistory(path, first); err != nil {
		t.Fatal(err)
	}
	if err := AppendHistory(path, second); err != nil {
		t.Fatal(err)
	}
	records, err := LoadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("读回 %d 条，应为 2", len(records))
	}
	if records[0].ID != first.ID || records[1].ID != second.ID {
		t.Errorf("顺序应为旧在前：%s, %s", records[0].ID, records[1].ID)
	}
	if records[0].Result.Completed != 100 || records[0].Request.Target != "https://api.example.com/orders" {
		t.Errorf("读回的记录内容不符：%+v", records[0])
	}
	// 一行一条，行内容就是完整 JSON。
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("文件有 %d 行，应为 2", len(lines))
	}
	if !strings.HasPrefix(lines[0], `{"kind":"api-doc-mygo.loadtest","version":1,"id":"`) {
		t.Errorf("行内容 = %q", lines[0])
	}
	if strings.Contains(string(b), "\\u") {
		t.Errorf("中文被转义了：%s", lines[0])
	}
}

func TestLoadHistorySkipsBadLinesAndUnknownVersion(t *testing.T) {
	path := historyPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	good := sampleRecord(1)
	line, err := encodeRecord(good)
	if err != nil {
		t.Fatal(err)
	}
	content := strings.Join([]string{
		"{这行是坏的",
		string(line),
		"",
		`{"kind":"other.tool","version":1,"id":"x"}`,
		`{"kind":"api-doc-mygo.loadtest","version":99,"id":"y"}`,
		`{"kind":"api-doc-mygo.loadtest","version":1,"id":"20261231-161502-ffff","request":{"name":"半截"}}`,
		"[]",
	}, "\n")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	records, err := LoadHistory(path)
	if err != nil {
		t.Fatalf("坏行不该让读取失败：%v", err)
	}
	if len(records) != 2 {
		t.Fatalf("读回 %d 条，应为 2（好记录 + version 1 的半截记录）", len(records))
	}
	if records[0].ID != good.ID {
		t.Errorf("第一条 = %q", records[0].ID)
	}
	// 再追加时坏行仍在（下次改写才消失），但读取仍然只看到有效记录。
	if err := AppendHistory(path, sampleRecord(2)); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "这行是坏的") {
		t.Error("追加一行不该改动已有的坏行")
	}
	if records, err = LoadHistory(path); err != nil || len(records) != 3 {
		t.Errorf("追加后读回 %d 条（%v），应为 3", len(records), err)
	}
}

func TestAppendHistoryKeepsMaxRecords(t *testing.T) {
	path := historyPath(t)
	for i := 0; i < MaxRecords; i++ {
		if err := AppendHistory(path, sampleRecord(i)); err != nil {
			t.Fatalf("写第 %d 条失败：%v", i+1, err)
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(b), "\n"); lines != MaxRecords {
		t.Fatalf("文件有 %d 行，应为 %d", lines, MaxRecords)
	}
	records, err := LoadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	oldest := records[0].ID

	extra := sampleRecord(MaxRecords)
	if err := AppendHistory(path, extra); err != nil {
		t.Fatalf("写第 201 条失败：%v", err)
	}
	records, err = LoadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != MaxRecords {
		t.Fatalf("裁剪后 %d 条，应为 %d", len(records), MaxRecords)
	}
	if records[0].ID == oldest {
		t.Error("最旧的一条应被丢掉")
	}
	if records[len(records)-1].ID != extra.ID {
		t.Error("最新的记录应排在最后")
	}
	b, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(b), "\n"); lines != MaxRecords {
		t.Errorf("裁剪后文件有 %d 行，应为 %d", lines, MaxRecords)
	}
}

// TestLoadHistoryKeepsNewestMaxRecords 文件被手工撑到 205 行时，读取就只留最新的
// 200 条，追加时也仍然保持 200 条。
func TestLoadHistoryKeepsNewestMaxRecords(t *testing.T) {
	path := historyPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	written := make([]Record, 0, MaxRecords+5)
	var buf strings.Builder
	for i := 0; i < MaxRecords+5; i++ {
		rec := sampleRecord(i)
		written = append(written, rec)
		line, err := encodeRecord(rec)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	if err := os.WriteFile(path, []byte(buf.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	records, err := LoadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != MaxRecords {
		t.Fatalf("读出 %d 条，应为 %d", len(records), MaxRecords)
	}
	if records[0].ID != written[5].ID {
		t.Errorf("最旧的一条 = %s，应为第 6 条 %s（前 5 条丢掉）", records[0].ID, written[5].ID)
	}
	if records[len(records)-1].ID != written[MaxRecords+4].ID {
		t.Errorf("最新的一条 = %s，应为 %s", records[len(records)-1].ID, written[MaxRecords+4].ID)
	}
	if records[0].Result.StartedAt > records[len(records)-1].Result.StartedAt {
		t.Errorf("顺序应为旧在前：%s → %s", records[0].Result.StartedAt, records[len(records)-1].Result.StartedAt)
	}

	extra := sampleRecord(MaxRecords + 5)
	if err := AppendHistory(path, extra); err != nil {
		t.Fatal(err)
	}
	records, err = LoadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != MaxRecords {
		t.Fatalf("追加后 %d 条，应为 %d", len(records), MaxRecords)
	}
	if records[0].ID != written[6].ID {
		t.Errorf("追加后最旧的一条 = %s，应为 %s", records[0].ID, written[6].ID)
	}
	if records[len(records)-1].ID != extra.ID {
		t.Errorf("追加后最新的一条 = %s，应为 %s", records[len(records)-1].ID, extra.ID)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(b), "\n"); lines != MaxRecords {
		t.Errorf("追加后文件有 %d 行，应为 %d", lines, MaxRecords)
	}
}

func TestDeleteAndClearHistory(t *testing.T) {
	path := historyPath(t)
	a, b, c := sampleRecord(1), sampleRecord(2), sampleRecord(3)
	for _, rec := range []Record{a, b, c} {
		if err := AppendHistory(path, rec); err != nil {
			t.Fatal(err)
		}
	}
	if err := DeleteHistory(path, b.ID); err != nil {
		t.Fatal(err)
	}
	records, err := LoadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[0].ID != a.ID || records[1].ID != c.ID {
		t.Fatalf("删一条后 = %v", ids(records))
	}
	// 删不存在的 id 不改变文件。
	if err := DeleteHistory(path, "不存在的编号"); err != nil {
		t.Fatal(err)
	}
	if records, _ = LoadHistory(path); len(records) != 2 {
		t.Errorf("删不存在的 id 应无副作用，实际 %v", ids(records))
	}
	if err := ClearHistory(path); err != nil {
		t.Fatal(err)
	}
	records, err = LoadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Errorf("清空后仍有 %d 条", len(records))
	}
	b2, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(b2) != 0 {
		t.Errorf("清空后文件应为空，实际 %q", string(b2))
	}
}

func TestHistoryDirAndFilePermissions(t *testing.T) {
	path := historyPath(t)
	rec := sampleRecord(1)
	if err := AppendHistory(path, rec); err != nil {
		t.Fatal(err)
	}
	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Errorf("目录权限 = %o，应为 700", perm)
	}
	fileInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fileInfo.Mode().Perm(); perm != 0o600 {
		t.Errorf("文件权限 = %o，应为 600", perm)
	}
	// 改写（裁剪 / 删除）后权限也不能变宽。
	if err := DeleteHistory(path, rec.ID); err != nil {
		t.Fatal(err)
	}
	fileInfo, err = os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fileInfo.Mode().Perm(); perm != 0o600 {
		t.Errorf("改写后文件权限 = %o，应为 600", perm)
	}
}

func TestHistoryWritesLeaveNoTempFile(t *testing.T) {
	path := historyPath(t)
	for i := 0; i < 3; i++ {
		if err := AppendHistory(path, sampleRecord(i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := ClearHistory(path); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != filepath.Base(path) {
			t.Errorf("目录里留下了临时文件：%s", e.Name())
		}
	}
}

func TestHistoryWriteFailureKeepsOldContent(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	// 父级是一个普通文件，路径建不出来，写入必须失败而不是抛异常。
	path := filepath.Join(blocker, "loadtest-history.jsonl")
	if err := AppendHistory(path, sampleRecord(1)); err == nil {
		t.Error("写不进去时应返回错误")
	}
	if err := ClearHistory(path); err == nil {
		t.Error("清空写不进去时也应返回错误")
	}

	if os.Geteuid() == 0 {
		t.Skip("root 账号不受文件与目录权限限制")
	}
	// 文件本身不可写：追加失败，原内容不变。
	ro := filepath.Join(dir, "ro")
	if err := os.MkdirAll(ro, 0o700); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(ro, "loadtest-history.jsonl")
	rec := sampleRecord(2)
	if err := AppendHistory(good, rec); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(good, 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(good, 0o600) })
	if err := AppendHistory(good, sampleRecord(3)); err == nil {
		t.Error("文件不可写时追加应报错")
	}
	if records, err := LoadHistory(good); err != nil || len(records) != 1 || records[0].ID != rec.ID {
		t.Errorf("追加失败后原内容应保留，实际 %v（%v）", ids(records), err)
	}

	// 目录不可写：改写（删除、清空、裁剪）失败，原文件内容不变。
	if err := os.Chmod(good, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(ro, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(ro, 0o700) })
	if err := DeleteHistory(good, rec.ID); err == nil {
		t.Error("目录不可写时删除应报错")
	}
	if err := ClearHistory(good); err == nil {
		t.Error("目录不可写时清空应报错")
	}
	if records, err := LoadHistory(good); err != nil || len(records) != 1 || records[0].ID != rec.ID {
		t.Errorf("改写失败后原内容应保留，实际 %v（%v）", ids(records), err)
	}
}

func TestLoadHistoryReportsReadError(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadHistory(dir); err == nil {
		t.Error("路径是目录时应返回读取错误")
	}
}

func ids(records []Record) []string {
	out := make([]string, 0, len(records))
	for _, r := range records {
		out = append(out, r.ID)
	}
	return out
}

// TestAppendHistoryHandlesMissingTrailingNewline 文件末尾没有换行（崩溃或手工
// 编辑留下）时，追加的新记录要另起一行，不能粘在坏行后面一起丢掉。
func TestAppendHistoryHandlesMissingTrailingNewline(t *testing.T) {
	path := historyPath(t)
	first := sampleRecord(1)
	if err := AppendHistory(path, first); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b = []byte(strings.TrimRight(string(b), "\n"))
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	second := sampleRecord(2)
	if err := AppendHistory(path, second); err != nil {
		t.Fatal(err)
	}
	records, err := LoadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[0].ID != first.ID || records[1].ID != second.ID {
		t.Fatalf("追加后读回 %v，应为两条完整记录", ids(records))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "\n"+string(mustEncode(t, second))) {
		t.Errorf("新记录应另起一行：%q", raw)
	}
}

func mustEncode(t *testing.T, rec Record) []byte {
	t.Helper()
	line, err := encodeRecord(rec)
	if err != nil {
		t.Fatal(err)
	}
	return line
}

// TestLoadHistoryRejectsOversizedFile 超过 8 MiB 的历史文件不读进内存，返回可读
// 错误；追加也要先拒绝，不能把坏文件继续改大。
func TestLoadHistoryRejectsOversizedFile(t *testing.T) {
	path := historyPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, maxHistoryFileBytes+1); err != nil {
		t.Fatal(err)
	}
	_, err := LoadHistory(path)
	if err == nil {
		t.Fatal("超大历史文件应报错")
	}
	if !strings.Contains(err.Error(), "too large") {
		t.Errorf("错误文案应说明文件过大：%v", err)
	}
	if err := AppendHistory(path, sampleRecord(1)); err == nil {
		t.Error("超大历史文件不应再追加")
	}
	info, statErr := os.Stat(path)
	if statErr != nil {
		t.Fatal(statErr)
	}
	if info.Size() != maxHistoryFileBytes+1 {
		t.Errorf("拒绝后文件大小被改了：%d", info.Size())
	}
}
