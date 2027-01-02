// Package loadtest runs one interface under concurrency, keeps the numbers it
// needs, and stores or exports the summary. It knows nothing about the UI, the
// network layer or where the history file lives: the caller hands in the send
// function and the file path.
package loadtest

import "errors"

// Limits are fixed so a mistyped number cannot start a test that never stops.
const (
	MinConcurrency = 1
	MaxConcurrency = 200
	MinCount       = 1
	MaxCount       = 1000000
	MinDurationSec = 1
	MaxDurationSec = 3600
	// MaxRecords is how many records the history file keeps.
	MaxRecords = 200
)

// StopBy says how a test decides when to stop sending.
type StopBy string

const (
	StopByCount    StopBy = "count"
	StopByDuration StopBy = "duration"
)

// Config is what the dialog collects before a run.
type Config struct {
	Concurrency int
	Count       int
	StopBy      StopBy
	DurationSec int
}

// The validation errors name the offending field so the dialog can say which
// input box is wrong in the current language.
var (
	ErrConcurrency = errors.New("concurrency must be between 1 and 200")
	ErrStopBy      = errors.New("stop mode must be count or duration")
	ErrCount       = errors.New("count must be between 1 and 1000000")
	ErrDuration    = errors.New("duration must be between 1 and 3600 seconds")
)

// Validate checks the settings that will actually be used: the field of the
// mode that was not chosen is ignored, not rejected.
func (c Config) Validate() error {
	if c.Concurrency < MinConcurrency || c.Concurrency > MaxConcurrency {
		return ErrConcurrency
	}
	switch c.StopBy {
	case StopByCount:
		if c.Count < MinCount || c.Count > MaxCount {
			return ErrCount
		}
	case StopByDuration:
		if c.DurationSec < MinDurationSec || c.DurationSec > MaxDurationSec {
			return ErrDuration
		}
	default:
		return ErrStopBy
	}
	return nil
}

// configured zeroes the setting the chosen mode does not use, which is what a
// record stores.
func (c Config) configured() Config {
	if c.StopBy == StopByDuration {
		c.Count = 0
	} else {
		c.DurationSec = 0
	}
	return c
}
