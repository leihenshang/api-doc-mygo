package app

import "testing"

// The five tables all go through these three functions now, so the crash that
// one copy produced cannot come back through another copy.

func TestRowDeleteAt(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		at   int
		want []string
	}{
		{"删中间", []string{"a", "b", "c"}, 1, []string{"a", "c"}},
		{"删首行", []string{"a", "b", "c"}, 0, []string{"b", "c"}},
		{"删末行", []string{"a", "b", "c"}, 2, []string{"a", "b"}},
		{"越界右", []string{"a", "b"}, 5, []string{"a", "b"}},
		{"越界左", []string{"a", "b"}, -1, []string{"a", "b"}},
		{"空表", nil, 0, nil},
	}
	for _, c := range cases {
		got := rowDeleteAt(c.in, c.at)
		if len(got) != len(c.want) {
			t.Errorf("%s：长度 %d，期望 %d", c.name, len(got), len(c.want))
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s：= %v，期望 %v", c.name, got, c.want)
				break
			}
		}
	}
}

// Deleting mid-loop over the original length is the crash this guards against;
// applying the index after the loop is the fix.
func TestRowDeleteAfterLoopOnly(t *testing.T) {
	rows := []string{"a", "b", "c"}
	delAt := -1
	for i := range rows {
		if i == 0 {
			delAt = i // the row's button was clicked
		}
	}
	if delAt < 0 {
		t.Fatal("没有记录到点击的索引")
	}
	rows = rowDeleteAt(rows, delAt)
	if len(rows) != 2 || rows[0] != "b" {
		t.Fatalf("循环后删除 = %v", rows)
	}
}

func TestRowMove(t *testing.T) {
	rows := []string{"a", "b", "c"}

	if !rowMoveUp(rows, 1) || rows[0] != "b" || rows[1] != "a" {
		t.Errorf("上移结果 = %v", rows)
	}
	rows = []string{"a", "b", "c"}
	if !rowMoveDown(rows, 0) || rows[0] != "b" || rows[1] != "a" {
		t.Errorf("下移结果 = %v", rows)
	}

	// Edges report false and change nothing, so the caller can skip marking the
	// model dirty.
	rows = []string{"a", "b"}
	if rowMoveUp(rows, 0) {
		t.Error("首行不该能上移")
	}
	if rowMoveDown(rows, 1) {
		t.Error("末行不该能下移")
	}
	if rowMoveUp(rows, 9) || rowMoveDown(rows, -1) {
		t.Error("越界不该报告移动成功")
	}
}
