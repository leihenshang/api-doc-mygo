// Package jobs limits background work and gives callers one place to wait for
// it in tests. UI callbacks still run on the caller's goroutine and must be
// marshalled to the main thread by the app.
package jobs

import "sync"

// Queue runs at most limit jobs at once and tracks them for Wait.
type Queue struct {
	sem chan struct{}
	wg  sync.WaitGroup
}

// New returns a queue with the given concurrency; limit <= 0 means one.
func New(limit int) *Queue {
	if limit <= 0 {
		limit = 1
	}
	return &Queue{sem: make(chan struct{}, limit)}
}

// Go submits fn. It never blocks the caller.
func (q *Queue) Go(fn func()) {
	if q == nil || fn == nil {
		return
	}
	q.wg.Add(1)
	go func() {
		defer q.wg.Done()
		q.sem <- struct{}{}
		defer func() { <-q.sem }()
		fn()
	}()
}

// Wait blocks until every submitted job finishes.
func (q *Queue) Wait() {
	if q != nil {
		q.wg.Wait()
	}
}
