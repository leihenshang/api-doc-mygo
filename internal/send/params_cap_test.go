package Send

// 参数记录的容量上限：历史文件是 JSONL，一个大参数不该把它撑破。

import (
	"strings"
	"testing"
)

func TestCapParamsRowLimit(t *testing.T) {
	ps := make([]KV, 0, 250)
	for i := 0; i < 250; i++ {
		ps = append(ps, KV{Name: "p" + strings.Repeat("a", i%5), Value: "v", Enabled: true})
	}
	out, total, trunc := CapParams(ps)
	if len(out) != maxParams {
		t.Fatalf("保留 %d 行，应为 %d", len(out), maxParams)
	}
	if total != 250 {
		t.Errorf("总数 = %d，应为 250", total)
	}
	if !trunc {
		t.Error("超过行数上限却没标记截断")
	}
}

func TestCapParamsByteLimit(t *testing.T) {
	huge := KV{Name: "big", Value: strings.Repeat("x", maxParamBytes)}
	out, total, trunc := CapParams([]KV{{Name: "a", Value: "1"}, huge, {Name: "b", Value: "2"}})
	if !trunc {
		t.Fatal("超大值应标记截断")
	}
	if total != 3 {
		t.Errorf("总数 = %d，应为 3", total)
	}
	// 第一个小参数能进，第二个超大值超限，之后停止。
	if len(out) != 1 || out[0].Name != "a" {
		t.Errorf("保留的前缀不对：%+v", out)
	}
}

func TestCapParamsKeepsSmallSetIntact(t *testing.T) {
	ps := []KV{{Name: "page", Value: "2"}, {Name: "size", Value: "20"}}
	out, total, trunc := CapParams(ps)
	if len(out) != 2 || total != 2 || trunc {
		t.Fatalf("小集合不该被改动：out=%d total=%d trunc=%v", len(out), total, trunc)
	}
	if out[0].Name != "page" || out[1].Value != "20" {
		t.Errorf("顺序或内容被改了：%+v", out)
	}
}
