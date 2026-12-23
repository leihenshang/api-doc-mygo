package app

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type runnerRecord struct {
	Name     string
	Method   string
	URL      string
	Status   int
	Duration time.Duration
	Passed   int
	Failed   int
	Failures []string
	Err      error
	ReqID    string

	Assertions []AssertionOutcome

	// ResURL is the URL as actually sent (variables resolved, params appended);
	// URL above stays the template for display in the table.
	ResURL string
}

func (r runnerRecord) ok() bool {
	return r.Err == nil && r.Failed == 0
}

// runnerRecordKey identifies a record across runs for ui.Reconcile: the
// request's ID, or the name for a scratch request that has none.
func runnerRecordKey(r runnerRecord) string {
	if r.ReqID != "" {
		return r.ReqID
	}
	return "scratch:" + r.Name
}

// runnerRun is a run's progress and finish state, held in a signal so the
// Runner dialog follows a run starting, each request finishing and the stop on
// a failure without being built again.
type runnerRun struct {
	Running bool
	Stopped bool
	Done    int
	Total   int
}

// runnerRunState reads the run state as it stands (untracked).
func (a *app) runnerRunState() runnerRun { return a.runnerRun.Peek() }

// updateRunnerRun edits the run state in its signal.
func (a *app) updateRunnerRun(fn func(r *runnerRun)) {
	r := a.runnerRun.Peek()
	fn(&r)
	a.runnerRun.Set(r)
}

// runnerRecordList reads the records as they stand (untracked).
func (a *app) runnerRecordList() []runnerRecord { return a.runnerRecords.Peek() }

// updateRunnerRecords edits the records in their store.
func (a *app) updateRunnerRecords(fn func(l *[]runnerRecord)) {
	a.runnerRecords.Update(fn)
}

// setRunnerRecords puts a whole batch of records in the store, reconciling by
// key: entries whose keys stay keep their identity and take only the values
// that differ, so rows showing unchanged records wake for nothing. The Runner
// dialog's table and summary follow the store; this is how a batch (a saved
// run, a test or a golden fixture) replaces it.
func (a *app) setRunnerRecords(records []runnerRecord) {
	a.runnerRecords.Update(func(l *[]runnerRecord) {
		ui.Reconcile(l, records, runnerRecordKey)
	})
}

type junitSuites struct {
	XMLName  xml.Name     `xml:"testsuites"`
	Tests    int          `xml:"tests,attr"`
	Failures int          `xml:"failures,attr"`
	Suites   []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Name     string      `xml:"name,attr"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Cases    []junitCase `xml:"testcase"`
}

type junitCase struct {
	Name    string        `xml:"name,attr"`
	Time    string        `xml:"time,attr"`
	Failure *junitFailure `xml:"failure,omitempty"`
	Error   *junitFailure `xml:"error,omitempty"`
}

type junitFailure struct {
	Message string `xml:"message,attr"`
	Text    string `xml:",chardata"`
}

func junitXML(records []runnerRecord) ([]byte, error) {
	suite := junitSuite{Name: "api-doc-mygo runner"}
	for _, r := range records {
		c := junitCase{Name: r.Name, Time: fmt.Sprintf("%.3f", r.Duration.Seconds())}
		if r.Err != nil {
			c.Error = &junitFailure{Message: r.Err.Error(), Text: r.Err.Error()}
			suite.Failures++
		} else if r.Failed > 0 {
			c.Failure = &junitFailure{Message: strings.Join(r.Failures, "; "), Text: strings.Join(r.Failures, "\n")}
			suite.Failures++
		}
		suite.Cases = append(suite.Cases, c)
	}
	suite.Tests = len(suite.Cases)
	doc := junitSuites{Tests: suite.Tests, Failures: suite.Failures, Suites: []junitSuite{suite}}
	return xml.MarshalIndent(doc, "", "  ")
}

func (a *app) runnerRequests() []*Request {
	col := a.currentCollection()
	if col == nil {
		return nil
	}
	return allRequests(col)
}

func (a *app) runnerSelectedRequests() []*Request {
	var out []*Request
	for _, r := range a.runnerRequests() {
		if a.runnerSelected[r.ID] {
			out = append(out, r)
		}
	}
	return out
}

func (a *app) initRunnerSelection() {
	if a.runnerSelected == nil {
		a.runnerSelected = map[string]bool{}
	}
	for _, r := range a.runnerRequests() {
		if _, ok := a.runnerSelected[r.ID]; !ok {
			a.runnerSelected[r.ID] = true
		}
	}
}

func (a *app) startRunner(onlyFailed bool) {
	if a.runnerRunState().Running {
		return
	}
	prev := a.runnerRecordList()
	var reqs []*Request
	if onlyFailed {
		failed := map[string]bool{}
		for _, rec := range prev {
			if !rec.ok() {
				failed[rec.ReqID] = true
			}
		}
		for _, r := range a.runnerRequests() {
			// An empty ReqID means a scratch request, and two of them share the
			// empty string. Marking every "" as failed turned "rerun the failed
			// ones" into "rerun every scratch request". A record with no id can
			// only be matched back by position, so scratch rows are compared by
			// name when the id is empty.
			if r.ID != "" {
				if failed[r.ID] {
					reqs = append(reqs, r)
				}
				continue
			}
			for _, rec := range prev {
				if !rec.ok() && rec.ReqID == "" && rec.Name == r.Name {
					reqs = append(reqs, r)
					break
				}
			}
		}
	} else {
		reqs = a.runnerSelectedRequests()
	}
	if len(reqs) == 0 {
		a.setStatus(T("没有选中的请求"), true)
		return
	}
	a.runnerRun.Set(runnerRun{Running: true, Total: len(reqs)})
	// A new run starts with no records: the store keeps what the dialog shows.
	a.runnerRecords.Update(func(l *[]runnerRecord) { *l = nil })
	ctx, cancel := context.WithCancel(context.Background())
	a.runnerCancel = cancel
	env := a.currentEnv()
	started := time.Now()
	run := func() {
		defer func() {
			apply := func() {
				a.updateRunnerRun(func(r *runnerRun) { r.Running = false })
				a.runnerCancel = nil
				a.setStatus(fmt.Sprintf(T("Runner 完成：%d 个请求"), len(a.runnerRecordList())), false)
				a.recordRunnerHistory(started)
			}
			a.runnerApply(apply)
		}()
		runnerVars := map[string]string{}
		for _, r := range reqs {
			select {
			case <-ctx.Done():
				return
			default:
			}
			clone := r.Clone()
			for name, value := range runnerVars {
				found := false
				for i := range clone.Vars {
					if clone.Vars[i].Name == name {
						clone.Vars[i].Value, clone.Vars[i].Enabled = value, true
						found = true
					}
				}
				if !found {
					clone.Vars = append(clone.Vars, KV{Name: name, Value: value, Enabled: true})
				}
			}
			res := send(ctx, clone, env, a.client)
			rec := runnerRecord{
				Name: r.Name, Method: r.Method, URL: r.URL, ReqID: r.ID, ResURL: res.URL,
				Status: res.Status, Duration: res.Duration, Passed: res.Passed,
				Failed: res.Failed, Failures: append([]string(nil), res.Failures...), Err: res.Err,
				// Keep the per-assertion rows too: the run summary groups them by
				// name, which the failure strings alone cannot do reliably.
				Assertions: append([]AssertionOutcome(nil), res.Assertions...),
			}
			for _, rule := range r.Extract {
				if rule.Name == "" {
					continue
				}
				value, ok := extractValue(res, rule)
				if !ok {
					rec.Failed++
					rec.Failures = append(rec.Failures, "提取失败："+rule.Name)
					continue
				}
				runnerVars[rule.Name] = value
			}
			a.runnerApply(func() {
				a.runnerRecords.Update(func(l *[]runnerRecord) { *l = append(*l, rec) })
				a.updateRunnerRun(func(run *runnerRun) { run.Done++ })
			})
			if rec.Err != nil || rec.Failed > 0 {
				a.runnerApply(func() {
					a.updateRunnerRun(func(run *runnerRun) { run.Stopped = true })
					a.setStatus(T("Runner 在失败项停止：")+r.Name, true)
				})
				return
			}
		}
	}
	if a.win == nil {
		run()
		return
	}
	go run()
}

func (a *app) runnerApply(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

func (a *app) stopRunner() {
	if a.runnerCancel != nil {
		a.runnerCancel()
		a.runnerCancel = nil
	}
	if a.runnerRunState().Running {
		a.updateRunnerRun(func(r *runnerRun) {
			r.Stopped = true
			r.Running = false
		})
		a.setStatus(T("Runner 已停止"), false)
	}
}

func extractValue(res *result, rule ExtractRule) (string, bool) {
	if res == nil {
		return "", false
	}
	if rule.Status {
		return fmt.Sprint(res.Status), true
	}
	if rule.Header != "" {
		for _, h := range res.Headers {
			if strings.EqualFold(h.Name, rule.Header) {
				return h.Value, true
			}
		}
		return "", false
	}
	var v any
	if json.Unmarshal([]byte(res.Body), &v) != nil {
		return "", false
	}
	path := strings.Trim(strings.TrimSpace(rule.JSONPath), ".")
	if path == "" {
		return "", false
	}
	cur := v
	for _, part := range strings.Split(path, ".") {
		switch c := cur.(type) {
		case map[string]any:
			next, ok := c[part]
			if !ok {
				return "", false
			}
			cur = next
		case []any:
			// "data.list.0.id": a numeric segment indexes the array. Without
			// it the walk failed on any list, so the common "create then look
			// up by the returned id" chain could not be built.
			idx, err := strconv.Atoi(part)
			if err != nil || idx < 0 || idx >= len(c) {
				return "", false
			}
			cur = c[idx]
		default:
			return "", false
		}
	}
	switch x := cur.(type) {
	case string:
		return x, true
	case nil:
		return "", false
	default:
		b, _ := json.Marshal(x)
		return string(b), true
	}
}

// recordRunnerHistory folds a finished run into one history row. A run of 50
// requests is one event with a digest; writing 50 rows would push everything
// else out of the list.
func (a *app) recordRunnerHistory(started time.Time) {
	records := a.runnerRecordList()
	if len(records) == 0 {
		return
	}
	rows := make([]*result, 0, len(records))
	for _, rec := range records {
		url := rec.ResURL
		if url == "" {
			url = rec.URL
		}
		rows = append(rows, &result{
			Method: rec.Method, ReqID: rec.ReqID, ReqName: rec.Name, URL: url,
			Status: rec.Status, Duration: rec.Duration,
			Passed: rec.Passed, Failed: rec.Failed, Err: rec.Err,
		})
	}
	agg := batchResult(rows, T("用户"), T("批量"), started, time.Since(started))
	if c := a.currentCollection(); c != nil {
		agg.Root, agg.RootName = c.Dir, c.Name
	}
	a.addHistory(agg)
}
