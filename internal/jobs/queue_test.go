package jobs

import (
	"sync/atomic"
	"testing"
)

func TestQueueRunsAndWaits(t *testing.T) {
	q := New(2)
	var n int32
	for i := 0; i < 10; i++ {
		q.Go(func() { atomic.AddInt32(&n, 1) })
	}
	q.Wait()
	if got := atomic.LoadInt32(&n); got != 10 {
		t.Fatalf("ran %d jobs, want 10", got)
	}
}
