package main

import (
	"testing"
	"time"
)

func TestDragHoverExpandsAfterDelay(t *testing.T) {
	a := testApp()
	key := "folder:demo:用户"
	if a.dragHover(key) {
		t.Fatal("hover expanded immediately")
	}
	a.dragHoverAt = time.Now().Add(-700 * time.Millisecond)
	if !a.dragHover(key) {
		t.Fatal("hover did not expand after 600ms")
	}
	a.dragLeave(key)
	if a.dragHoverKey != "" {
		t.Fatal("drag leave did not reset the timer")
	}
}
