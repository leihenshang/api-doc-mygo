package loadtest

// 记录：一次测试结束后要保存的汇总，以及地址与错误文本的清理。

import (
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Kind and Version identify the record shape. A record whose kind or version
// is not this one is skipped when the history is read.
const (
	Kind    = "api-doc-mygo.loadtest"
	Version = 1
)

// maxErrorChars is how long the first failure text may be.
const maxErrorChars = 160

// RequestSummary is what a record keeps about the request. Target holds only
// the scheme, host and path.
type RequestSummary struct {
	Name       string `json:"name"`
	Method     string `json:"method"`
	Target     string `json:"target"`
	Collection string `json:"collection"`
}

// RecordConfig is the settings a run used. The setting of the mode that was
// not chosen is 0.
type RecordConfig struct {
	Concurrency int    `json:"concurrency"`
	Count       int    `json:"count"`
	StopBy      string `json:"stopBy"`
	DurationSec int    `json:"durationSec"`
}

// RecordResult is the summary of one run.
type RecordResult struct {
	Outcome            string            `json:"outcome"`
	StartedAt          string            `json:"startedAt"`
	EndedAt            string            `json:"endedAt"`
	ElapsedMs          int64             `json:"elapsedMs"`
	Completed          int               `json:"completed"`
	Success            int               `json:"success"`
	Failed             int               `json:"failed"`
	Cancelled          int               `json:"cancelled"`
	SuccessRate        float64           `json:"successRate"`
	CompletedPerSecond float64           `json:"completedPerSecond"`
	LatencyMs          *LatencyStats     `json:"latencyMs"`
	StatusCodes        []StatusCodeCount `json:"statusCodes"`
	Failures           Failures          `json:"failures"`
	FirstError         string            `json:"firstError"`
}

// Record is one finished test as it is stored in the history file and
// exported: the same fields in both places.
type Record struct {
	Kind    string         `json:"kind"`
	Version int            `json:"version"`
	ID      string         `json:"id"`
	Request RequestSummary `json:"request"`
	Config  RecordConfig   `json:"config"`
	Result  RecordResult   `json:"result"`
}

// timeLayout keeps the numeric offset instead of switching to a UTC "Z" on a
// machine set to UTC.
const timeLayout = "2006-01-02T15:04:05-07:00"

// NewID is the local start time plus four random hex characters, enough to
// tell records apart on this computer.
func NewID(t time.Time) string {
	base := t.Local().Format("20060102-150405")
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		return base + "-0000"
	}
	return base + "-" + hex.EncodeToString(b[:])
}

// NewRecord turns a finished run into the stored summary. The id comes from
// the start time; the outcome comes from the run itself.
func NewRecord(req RequestSummary, cfg Config, st Stats) Record {
	c := cfg.configured()
	codes := st.StatusCodes
	if codes == nil {
		codes = []StatusCodeCount{}
	}
	var latency *LatencyStats
	if st.Latency != nil {
		cp := *st.Latency
		latency = &cp
	}
	return Record{
		Kind:    Kind,
		Version: Version,
		ID:      NewID(st.StartedAt),
		Request: RequestSummary{
			Name:       req.Name,
			Method:     strings.ToUpper(strings.TrimSpace(req.Method)),
			Target:     CleanTarget(req.Target),
			Collection: req.Collection,
		},
		Config: RecordConfig{
			Concurrency: c.Concurrency,
			Count:       c.Count,
			StopBy:      string(c.StopBy),
			DurationSec: c.DurationSec,
		},
		Result: RecordResult{
			Outcome:            string(st.Outcome),
			StartedAt:          st.StartedAt.Local().Format(timeLayout),
			EndedAt:            st.EndedAt.Local().Format(timeLayout),
			ElapsedMs:          st.Elapsed.Milliseconds(),
			Completed:          st.Completed,
			Success:            st.Success,
			Failed:             st.Failed,
			Cancelled:          st.Cancelled,
			SuccessRate:        st.SuccessRate,
			CompletedPerSecond: st.PerSecond,
			LatencyMs:          latency,
			StatusCodes:        codes,
			Failures:           st.Failures,
			FirstError:         CleanError(st.FirstError),
		},
	}
}

// CleanTarget keeps only the scheme, host and path of an address: the user
// name, password, query parameters and fragment never reach a record.
func CleanTarget(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil {
		if i := strings.IndexAny(s, "?#"); i >= 0 {
			s = s[:i]
		}
		return stripUserinfo(s)
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	u.RawFragment = ""
	return u.String()
}

// stripUserinfo drops the "name:password@" part of an address that could not
// be parsed as a URL.
func stripUserinfo(s string) string {
	i := strings.Index(s, "://")
	if i < 0 {
		return s
	}
	rest := s[i+3:]
	at := strings.LastIndex(rest, "@")
	if at < 0 {
		return s
	}
	if j := strings.IndexAny(rest, "/?#"); j >= 0 && at > j {
		return s
	}
	return s[:i+3] + rest[at+1:]
}

// CleanError is the first send failure text a record keeps: the user name and
// query string of any address inside it are removed, newlines become spaces,
// and the result is cut to 160 characters.
func CleanError(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return ""
	}
	s = cleanErrorAddresses(s)
	if utf8.RuneCountInString(s) <= maxErrorChars {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxErrorChars-1]) + "…"
}

// cleanErrorAddresses walks the addresses inside an error text and cleans each
// one with CleanTarget. An address ends only at whitespace or a quote and
// starts at its scheme: commas, semicolons, parentheses and apostrophes are
// legal URL characters, and breaking on them would leave the rest of a query
// string in the error text.
func cleanErrorAddresses(s string) string {
	const scheme = "://"
	var b strings.Builder
	for {
		i := strings.Index(s, scheme)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		start := i
		for start > 0 && isSchemeByte(s[start-1]) {
			start--
		}
		end := i + len(scheme)
		for end < len(s) && !isURLBreak(s[end]) {
			end++
		}
		// A punctuation mark ending a sentence belongs to the text after the
		// address, not to the address itself.
		for end > i+len(scheme) && isSentenceTail(s[end-1]) {
			end--
		}
		b.WriteString(s[:start])
		b.WriteString(CleanTarget(s[start:end]))
		s = s[end:]
	}
}

// isSchemeByte marks the characters an address scheme is made of; walking back
// from "://" over these finds where the address starts without swallowing the
// punctuation or words in front of it.
func isSchemeByte(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	case c == '+', c == '-', c == '.':
		return true
	}
	return false
}

// isURLBreak marks what ends an address inside an error text. Only whitespace
// and quoting are breaks; URL punctuation stays inside so the query string is
// cleaned as a whole.
func isURLBreak(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '"', '<', '>', '`':
		return true
	}
	return false
}

// isSentenceTail marks the punctuation that may end the sentence around an
// unquoted address in an error text.
func isSentenceTail(c byte) bool {
	switch c {
	case ')', ',', ';', '.':
		return true
	}
	return false
}
