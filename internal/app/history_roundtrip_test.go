package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// historyEntry 与 result 之间是两份手写清单，json 标签和编译器都拦不住漏字段：
// 读侧漏一个，读回来是零值（界面显示空白）；写侧漏一个，omitempty 把它丢在
// 磁盘外。这里给每个字段填一个只属于它的标记值，走一遍
// 内存行 → JSON → 读回 → 再写，两次 JSON 必须逐字相同。
//
// 能抓住两类漏改：读侧漏拷，result() 里那个字段是零值，第二次写出的 JSON
// 少了这个键（或变成零）；写侧漏拷，toHistoryEntry 不复制，第二次同样缺键。
// 标记按字段名和序号生成，所以两个同类字段串位也会被发现。
//
// 派生字段按规则填，免得测试自己误报：Root 只存目录末级名，RootKey 是它的
// 摘要，DurationMs 就是 r.Duration 的毫秒数，Error 是 r.Err 的文本，Body 有
// 256 KiB 的截断线。
func TestHistoryEntryRoundTripCoversEveryField(t *testing.T) {
	var entry historyEntry
	v := reflect.ValueOf(&entry).Elem()
	tp := v.Type()
	for i := 0; i < tp.NumField(); i++ {
		f := tp.Field(i)
		fv := v.Field(i)
		switch {
		case fv.Kind() == reflect.Int || fv.Kind() == reflect.Int64:
			// 每个字段一个不同的数：Passed 与 Failed 串位能看出来。
			fv.SetInt(int64(i+1) * 1000)
		case fv.Kind() == reflect.String:
			fv.SetString("s_" + f.Name)
		case fv.Kind() == reflect.Bool:
			// 全填 true：漏拷回来是 false，JSON 立刻不同；填 false 反而看不出漏拷。
			fv.SetBool(true)
		case fv.Type() == reflect.TypeOf(time.Time{}):
			fv.Set(reflect.ValueOf(time.Date(2026, 12, 27, 10, 11, 12, 0, time.UTC)))
		case fv.Type() == reflect.TypeOf([]KV{}):
			fv.Set(reflect.ValueOf([]KV{
				{Name: f.Name + "_n", Value: f.Name + "_v", Enabled: true},
				{Name: f.Name + "_n2", Value: f.Name + "_v2", Description: "d", UID: f.Name + "_uid", Secret: true},
			}))
		case fv.Type() == reflect.TypeOf([]AssertionOutcome{}):
			fv.Set(reflect.ValueOf([]AssertionOutcome{
				{Name: f.Name + "_a", Expr: "1 == 1", Detail: f.Name + "_d", Pass: true},
			}))
		default:
			t.Fatalf("historyEntry.%s 的类型 %s 没有标记规则：加一条再跑，别让新字段绕过这个测试", f.Name, fv.Type())
		}
	}
	// 派生字段的自洽值：名字里不带分隔符，redact.Path 之后仍是它自己，摘要才稳定。
	entry.Root = "root_marker"
	entry.RootKey = scopeKey(entry.Root)
	entry.DurationMs = 1234

	first, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	var back historyEntry
	if err := json.Unmarshal(first, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, entry) {
		t.Errorf("historyEntry 自己没能原样进出 JSON（json 标签重复或丢失？）\n got %+v\nwant %+v", back, entry)
	}

	again, err := json.Marshal(toHistoryEntry(back.result()))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(again) {
		t.Errorf("historyEntry → result → historyEntry 的往返丢了字段：\n%s", historyJSONDelta(first, again))
	}
}

// historyJSONDelta lists the keys whose value differs between two encodings of
// the same row, so a failure names the field instead of printing two long lines.
func historyJSONDelta(want, got []byte) string {
	var w, g map[string]json.RawMessage
	if err := json.Unmarshal(want, &w); err != nil {
		return "want 不是 JSON 对象：" + err.Error()
	}
	if err := json.Unmarshal(got, &g); err != nil {
		return "got 不是 JSON 对象：" + err.Error()
	}
	keys := map[string]bool{}
	for k := range w {
		keys[k] = true
	}
	for k := range g {
		keys[k] = true
	}
	value := func(m map[string]json.RawMessage, k string) string {
		if v, ok := m[k]; ok {
			return string(v)
		}
		return "（缺）"
	}
	var lines []string
	for k := range keys {
		if value(w, k) != value(g, k) {
			lines = append(lines, fmt.Sprintf("%s: want %s, got %s", k, value(w, k), value(g, k)))
		}
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}
