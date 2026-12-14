package fields

import "testing"

func TestDerive(t *testing.T) {
	got, err := Derive(`{"name":"A","user":{"id":1},"items":[{"sku":"x"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"items", "items[].sku", "name", "user", "user.id"}
	if len(got) != len(want) {
		t.Fatalf("fields %v, want %v", got, want)
	}
	for i, f := range got {
		if f.Name != want[i] {
			t.Errorf("field %d = %s, want %s", i, f.Name, want[i])
		}
	}
	if _, err := Derive(`not json`); err == nil {
		t.Error("invalid JSON should fail")
	}
}

// M3/M4: a large integral number keeps its digits, and no field is guessed as
// required — a single sample cannot prove a field is mandatory.
func TestDeriveKeepsBigNumbersAndLeavesRequiredFalse(t *testing.T) {
	got, err := Derive(`{"big":12345678901234567890,"nested":{"x":1},"list":[{"y":"v"}],"n":null}`)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Field{}
	for _, f := range got {
		byName[f.Name] = f
		if f.Required {
			t.Errorf("%s 被标成必填；单个样本推不出必填性", f.Name)
		}
	}
	big, ok := byName["big"]
	if !ok {
		t.Fatal("缺少 big 字段")
	}
	if big.Example != "12345678901234567890" {
		t.Errorf("大整数示例 = %q，应为原文", big.Example)
	}
}
