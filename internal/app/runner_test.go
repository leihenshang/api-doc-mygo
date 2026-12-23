package app

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRunnerStopsOnFailureAndJUnit(t *testing.T) {
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer second.Close()
	a := testApp()
	c := a.collections[0]
	c.Requests = []*Request{
		{ID: "a.yml", Name: "A", Method: "GET", URL: first.URL, TimeoutSec: 5, Assertions: []Assertion{{Expr: "response.status === 200"}}},
		{ID: "b.yml", Name: "B", Method: "GET", URL: second.URL, TimeoutSec: 5, Assertions: []Assertion{{Expr: "response.status === 200"}}},
		{ID: "c.yml", Name: "C", Method: "GET", URL: first.URL, TimeoutSec: 5},
	}
	a.runnerSelected = map[string]bool{"a.yml": true, "b.yml": true, "c.yml": true}
	a.startRunner(false)
	records := a.runnerRecordList()
	if len(records) != 2 {
		t.Fatalf("records = %d", len(records))
	}
	if !a.runnerRunState().Stopped || records[1].ok() {
		t.Fatalf("runner did not stop on failure: %+v", records)
	}
	data, err := junitXML(records)
	if err != nil {
		t.Fatal(err)
	}
	var suites junitSuites
	if err := xml.Unmarshal(data, &suites); err != nil {
		t.Fatal(err)
	}
	if suites.Tests != 2 || suites.Failures != 1 {
		t.Fatalf("junit = %+v", suites)
	}
}

func TestRunnerExtractionFeedsNextRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"data":{"token":"abc"},"ok":true}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer abc" {
			w.WriteHeader(401)
			return
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()
	a := testApp()
	c := a.collections[0]
	c.Requests = []*Request{
		{ID: "a.yml", Name: "A", Method: "GET", URL: srv.URL + "/token", TimeoutSec: 5,
			Extract: []ExtractRule{{Name: "token", JSONPath: "data.token"}}},
		{ID: "b.yml", Name: "B", Method: "GET", URL: srv.URL + "/next", TimeoutSec: 5,
			Headers:    []KV{{Name: "Authorization", Value: "Bearer {{token}}", Enabled: true}},
			Assertions: []Assertion{{Expr: "response.status === 200"}}},
	}
	a.runnerSelected = map[string]bool{"a.yml": true, "b.yml": true}
	a.startRunner(false)
	records := a.runnerRecordList()
	if len(records) != 2 || !records[1].ok() {
		t.Fatalf("records = %+v", records)
	}
}
