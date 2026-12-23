package app

// Regression tests for the tabs/history review:
// doc/api-doc-mygo优化记录/代码审核/20261214/历史回收站与标签页代码审查.md.

import (
	"os"
	"strings"
	"testing"
	"time"
)

func tabsWith(n int) *app {
	a := newApp(nil)
	for i := 0; i < n; i++ {
		a.tabs = append(a.tabs, &tab{Req: &Request{Name: "t"}, Seq: i + 1})
	}
	a.active = n - 1
	return a
}

// S1: the unsaved-changes prompt must count only the tabs being closed.
func TestBatchCloseCountsOnlyClosingTabs(t *testing.T) {
	// A dirty tab to the right of the range: closing the left must not prompt.
	a := tabsWith(4)
	a.tabs[3].Dirty = true
	a.confirmBatchClose("关闭左侧标签", func(i int) bool { return i < 2 }, func() {})
	if a.confirmOpen.Get() {
		t.Error("脏标签不在关闭范围内，不该提示")
	}

	// "Close others" keeps the dirty one: must not prompt either.
	b := tabsWith(3)
	b.tabs[2].Dirty = true
	b.confirmBatchClose("关闭其他标签", func(i int) bool { return i != 2 }, func() {})
	if b.confirmOpen.Get() {
		t.Error("被保留的脏标签不该触发提示")
	}

	// A dirty tab that really is being closed must prompt.
	c := tabsWith(3)
	c.tabs[0].Dirty = true
	c.confirmBatchClose("关闭左侧标签", func(i int) bool { return i < 1 }, func() {})
	if !c.confirmOpen.Get() {
		t.Error("会关掉脏标签时必须提示")
	}
}

// S2: closing the tabs to the left keeps the current tab selected.
func TestCloseTabsBeforeKeepsCurrentTab(t *testing.T) {
	a := tabsWith(5)
	current := a.tabs[4]
	a.closeTabsBefore(3)
	if len(a.tabs) != 2 {
		t.Fatalf("剩余 %d 个标签，应为 2", len(a.tabs))
	}
	if a.tabs[a.active] != current {
		t.Error("清理左侧标签后，正在看的标签被切走了")
	}

	// When the active tab itself is removed, fall back into range.
	b := tabsWith(5)
	b.active = 1
	b.closeTabsBefore(3)
	if b.active < 0 || b.active >= len(b.tabs) {
		t.Errorf("激活项被关掉后索引越界：%d / %d", b.active, len(b.tabs))
	}
}

// S2/O2: the three close-others/before/after paths share one implementation.
func TestCloseTabsAfterKeepsEarlierActive(t *testing.T) {
	a := tabsWith(5)
	a.active = 1
	current := a.tabs[1]
	a.closeTabsAfter(2)
	if a.tabs[a.active] != current {
		t.Error("关闭右侧时不该动当前标签")
	}
}

// M5: a duplicated tab has no ID, so it is an unsaved draft.
func TestDuplicateTabIsDirty(t *testing.T) {
	a := newApp(nil)
	a.tabs = append(a.tabs, &tab{Req: &Request{Name: "原"}, Seq: 1})
	a.active = 0
	a.duplicateTab(0)
	dup := a.tabs[len(a.tabs)-1]
	if dup.Req.ID != "" {
		t.Errorf("副本不该有 ID：%q", dup.Req.ID)
	}
	if !dup.Dirty {
		t.Error("无 ID 的副本应标脏，否则关窗时会无提示丢弃")
	}
}

// M2: clearing history resets the selection.
func TestClearHistoryResetsSelection(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newApp(nil)
	a.historySelected = 4
	a.clearHistory()
	if a.historySelected != 0 {
		t.Errorf("清空后选中项 = %d，应为 0", a.historySelected)
	}
}

// M4: a batch has no single status code.
func TestBatchResultHasNoSingleStatus(t *testing.T) {
	rows := []*result{
		{Status: 0}, {Status: 500}, {Status: 200},
	}
	out := batchResult(rows, "用户", "批量", time.Now(), time.Second)
	if out.Status != 0 {
		t.Errorf("批量状态码 = %d，应为 0（无单一状态）", out.Status)
	}
	// Status 0 with no error counts as passed (nothing says it failed), 500 as
	// failed, 200 as passed — the point here is that the single Status is 0.
	if out.Passed != 2 || out.Failed != 1 {
		t.Errorf("计数 = 通过 %d 失败 %d", out.Passed, out.Failed)
	}
	// A single result keeps its status.
	single := batchResult([]*result{{Status: 201}}, "用户", "批量", time.Now(), time.Second)
	if single.Status != 201 {
		t.Errorf("单条批量状态码 = %d，应为 201", single.Status)
	}
}

// M1: two collections sharing a directory name must not scope together.
func TestHistoryScopeUsesRootKey(t *testing.T) {
	a := newApp(nil)
	a.historyRootFilter = "/a/proj"
	sameNameOtherDir := &result{Root: "proj", RootKey: scopeKey("/b/proj")}
	if a.historyInScope(sameNameOtherDir, a.historyRootFilter) {
		t.Error("末级同名但目录不同的历史被算进了同一作用域")
	}
	same := &result{Root: "proj", RootKey: scopeKey("/a/proj")}
	if !a.historyInScope(same, a.historyRootFilter) {
		t.Error("同目录的历史应当命中")
	}
	// Rows from before RootKey existed still fall back to the name.
	legacy := &result{Root: "proj"}
	if !a.historyInScope(legacy, a.historyRootFilter) {
		t.Error("无 RootKey 的旧记录应按名字兜底命中")
	}
}

// M3: filtering keeps the highlight on the same record.
func TestHistorySelectionFollowsRecord(t *testing.T) {
	a := newApp(nil)
	base := time.Now()
	for i := 0; i < 5; i++ {
		a.history = append(a.history, &result{
			Method: "GET", URL: "https://x/" + string(rune('a'+i)), At: base.Add(time.Duration(i) * time.Second),
		})
	}
	// Select the last row, then filter down to it.
	a.historySelected = 4
	a.historySelectedKey = historyRowKey(a.history[4])
	a.historyFilter = "/e"
	rows := a.historyMatches(a.historyFilter)
	if len(rows) != 1 {
		t.Fatalf("过滤命中 %d 条", len(rows))
	}
	if historyRowKey(rows[0]) != a.historySelectedKey {
		t.Error("过滤后选中的记录变了")
	}
}

// P2: a single append writes one line and keeps the file readable.
func TestAppendHistoryFileAddsOneLine(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newApp(nil)
	a.addHistory(&result{Method: "GET", URL: "https://x/1", At: time.Now(), Status: 200})
	a.addHistory(&result{Method: "POST", URL: "https://x/2", At: time.Now(), Status: 201})

	path, err := historyFile()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Errorf("历史文件有 %d 行，应为 2：%q", len(lines), data)
	}
	// Both rows must survive a reload (the append path writes the same shape).
	rows := loadHistoryFile()
	if len(rows) != 2 {
		t.Errorf("重载得到 %d 条", len(rows))
	}
}
