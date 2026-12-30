package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 历史响应对比弹窗改用原生 DiffView 展示，并保留增加/删除行统计与
// 完全相同提示。
func TestHistoryDiffDialogUsesNativeDiff(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	now := time.Now()
	prev := &result{URL: "http://example.test/x", Method: "GET", Body: "a\nb\n", At: now.Add(-time.Minute)}
	cur := &result{URL: "http://example.test/x", Method: "GET", Body: "a\nc\nd\n", At: now}
	a.history = []*result{prev, cur}

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	a.openHistoryDiff(cur)
	tt.Frame()
	if !a.diffOpen.Get() {
		t.Fatal("openHistoryDiff did not open the dialog")
	}
	if !tt.HasText("对比响应") {
		t.Fatalf("missing diff dialog: %q", tt.Texts())
	}
	if !tt.HasText("+2") || !tt.HasText("−1") {
		t.Errorf("missing diff stats: %q", tt.Texts())
	}

	a.diffOpen.Set(false)
	tt.Frame()

	// Identical bodies report so instead of drawing an empty diff.
	first := &result{URL: "http://example.test/y", Method: "GET", Body: "same", At: now.Add(-2 * time.Minute)}
	a.history = append(a.history, first, &result{URL: "http://example.test/y", Method: "GET", Body: "same", At: now.Add(time.Minute)})
	a.openHistoryDiff(a.history[len(a.history)-1])
	tt.Frame()
	if !tt.HasText("两次响应的正文完全相同。") {
		t.Errorf("identical diff hint missing: %q", tt.Texts())
	}
}
