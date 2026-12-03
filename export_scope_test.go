package main

import (
	"strings"
	"testing"
)

func TestExportSelectionFiltersRequestsAndDocs(t *testing.T) {
	a := testApp()
	c := a.collections[0]
	reqs := allRequests(c)
	if len(reqs) < 2 {
		t.Fatalf("need two requests, got %d", len(reqs))
	}
	a.ensureExportSelection(c)
	if got, _ := a.selectedExport(c); len(got) != len(reqs) {
		t.Fatalf("default selection = %d/%d", len(got), len(reqs))
	}
	a.setAllExportSelected(c, false)
	a.exportSelected[exportRequestKey(reqs[0])] = true
	got, docs := a.selectedExport(c)
	if len(got) != 1 || len(docs) != 0 {
		t.Fatalf("selection = %d,%d", len(got), len(docs))
	}
	md := exportMarkdownScope(c, got, docs)
	if !strings.Contains(md, reqs[0].Name) || strings.Contains(md, reqs[1].Name) {
		t.Errorf("markdown scope = %s", md)
	}
	api, err := exportOpenAPIScope(c, got)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(api), reqs[0].Name) || strings.Contains(string(api), reqs[1].Name) {
		t.Errorf("openapi scope = %s", api)
	}
}
