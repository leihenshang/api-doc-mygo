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
