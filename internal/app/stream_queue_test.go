package app

import (
	"testing"
	"time"

	"api-doc-mygo/internal/jobs"
)

// Streams (SSE / WebSocket / gRPC server stream) take the dedicated stream
// queue; ordinary sends stay on the shared one.
func TestSendQueueForRoutesStreams(t *testing.T) {
	a := testApp()
	cases := []struct {
		name string
		r    *Request
		want *jobs.Queue
	}{
		{"http", &Request{Kind: "http"}, a.jobs},
		{"empty kind", &Request{}, a.jobs},
		{"sse", &Request{Kind: "sse"}, a.streamJobs},
		{"websocket", &Request{Kind: "websocket"}, a.streamJobs},
		{"grpc server stream", &Request{Kind: "grpc", GRPC: &grpcConfig{Stream: "server"}}, a.streamJobs},
		{"grpc server stream other case", &Request{Kind: "grpc", GRPC: &grpcConfig{Stream: "Server"}}, a.streamJobs},
		{"grpc unary", &Request{Kind: "grpc", GRPC: &grpcConfig{Stream: "unary"}}, a.jobs},
		{"grpc without config", &Request{Kind: "grpc"}, a.jobs},
		{"nil request", nil, a.jobs},
	}
	for _, tc := range cases {
		if got := a.sendQueueFor(tc.r); got != tc.want {
			t.Errorf("%s: got %p, want %p", tc.name, got, tc.want)
		}
	}

	// Without a stream queue a stream send falls back to the shared queue
	// instead of being dropped.
	bare := &app{jobs: a.jobs}
	if got := bare.sendQueueFor(&Request{Kind: "sse"}); got != bare.jobs {
		t.Error("nil streamJobs should fall back to jobs")
	}
}

// Two long connections fill the shared queue's two slots for the life of the
// connections, so without a stream queue a third request never starts. A
// stream send must start even while the shared queue is full.
func TestStreamSendStartsWhileSharedQueueIsFull(t *testing.T) {
	a := testApp()
	release := make(chan struct{})
	defer a.jobs.Wait()
	defer a.streamJobs.Wait()
	defer close(release)

	started := make(chan struct{}, 2)
	for i := 0; i < 2; i++ {
		a.jobs.Go(func() {
			started <- struct{}{}
			<-release
		})
	}
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("blocking job never started")
		}
	}

	// Both shared slots are taken: another job on a.jobs has to wait.
	queued := make(chan struct{})
	a.jobs.Go(func() { close(queued) })
	select {
	case <-queued:
		t.Fatal("shared queue ran a third job with both slots taken")
	case <-time.After(100 * time.Millisecond):
	}

	// A stream send submitted while the shared queue is full starts right away.
	streamStarted := make(chan struct{})
	a.sendQueueFor(&Request{Kind: "sse"}).Go(func() { close(streamStarted) })
	select {
	case <-streamStarted:
	case <-time.After(time.Second):
		t.Fatal("stream send waited behind the full shared queue")
	}
}

// Several stream tabs can be open at once: three streams must run
// concurrently on the stream queue instead of the third one queueing.
func TestStreamQueueRunsThreeStreamsAtOnce(t *testing.T) {
	a := testApp()
	release := make(chan struct{})
	defer a.streamJobs.Wait()
	defer close(release)

	started := make(chan struct{}, 3)
	for i := 0; i < 3; i++ {
		a.streamJobs.Go(func() {
			started <- struct{}{}
			<-release
		})
	}
	for i := 0; i < 3; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatalf("stream %d waited instead of running at once", i+1)
		}
	}
}
