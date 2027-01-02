package loadtest

// 一次发送回报什么，以及统计结果里用到的几个值。

import (
	"context"
	"time"
)

// Failure says why one request failed. FailureNone means a response arrived,
// and FailureCancelled means the caller cancelled it, which a manual stop does.
type Failure string

const (
	FailureNone        Failure = ""
	FailureTimeout     Failure = "timeout"
	FailureConnect     Failure = "connect"
	FailureInterrupted Failure = "interrupted"
	FailureOther       Failure = "other"
	FailureCancelled   Failure = "cancelled"
)

// Sample is all one request reports: no body, no headers, no assertion result.
type Sample struct {
	Status  int
	Elapsed time.Duration
	Bytes   int64
	Failure Failure
	Error   string
}

// DoFunc sends one request. The context is cancelled when the test is stopped
// by hand, so a sample that comes back with FailureCancelled is not counted as
// a failure.
type DoFunc func(ctx context.Context) Sample

// Outcome says how a run ended.
type Outcome string

const (
	OutcomeCompleted Outcome = "completed"
	OutcomeTimeUp    Outcome = "time_up"
	OutcomeStopped   Outcome = "stopped"
)

// Failures counts the four failure kinds. Cancelled is not one of them: a
// manually stopped request is counted on its own in Stats.Cancelled.
type Failures struct {
	Timeout     int `json:"timeout"`
	Connect     int `json:"connect"`
	Interrupted int `json:"interrupted"`
	Other       int `json:"other"`
}

// StatusCodeCount is one row of the status distribution.
type StatusCodeCount struct {
	Status int `json:"status"`
	Count  int `json:"count"`
}

// LatencyStats is in milliseconds. P95 and P99 are nil when that percentile
// falls in the last bucket, the one worth more than 60 seconds; the whole
// LatencyStats is nil when no response arrived.
type LatencyStats struct {
	Min     int     `json:"min"`
	Average float64 `json:"average"`
	P95     *int    `json:"p95"`
	P99     *int    `json:"p99"`
	Max     int     `json:"max"`
}

// Stats is the merged result of one run, or of one moment while it runs.
type Stats struct {
	Outcome     Outcome
	StartedAt   time.Time
	EndedAt     time.Time
	Elapsed     time.Duration
	Dispatched  int
	Completed   int
	Success     int
	Failed      int
	Cancelled   int
	SuccessRate float64
	PerSecond   float64
	Latency     *LatencyStats
	StatusCodes []StatusCodeCount
	Failures    Failures
	FirstError  string
}
