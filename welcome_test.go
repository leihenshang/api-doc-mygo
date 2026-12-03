package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWelcomeWithoutCollections(t *testing.T) {
	a := newApp(nil)
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("欢迎使用 api-doc-mygo") || !tt.HasText("还没有打开的集合") {
		t.Fatalf("welcome missing: %q", tt.Texts())
	}
	if err := tt.Click("欢迎使用示例"); err != nil {
		t.Fatal(err)
	}
	if len(a.collections) != 1 {
		t.Fatalf("demo collection not added: %d", len(a.collections))
	}
}
