package main

import "testing"

func TestPerRootTabsAndOverview(t *testing.T) {
	first := demoCollection()
	second := demoCollection()
	second.Name = "第二个集合"
	r1 := newRequest()
	r1.ID, r1.Name = "one.yml", "根一请求"
	r2 := newRequest()
	r2.ID, r2.Name = "two.yml", "根二请求"
	first.Requests = []*Request{r1}
	second.Requests = []*Request{r2}
	a := newApp([]*collection{first, second})

	a.openRequest(r1)
	a.filter = "one"
	a.setActiveCollection(1)
	if len(a.tabs) != 0 || a.filter != "" || !a.overview {
		t.Fatalf("second root should start empty: tabs=%d filter=%q overview=%v", len(a.tabs), a.filter, a.overview)
	}
	a.openRequest(r2)
	a.filter = "two"

	a.setActiveCollection(0)
	if len(a.tabs) != 1 || a.tabs[0].Req.Name != "根一请求" || a.filter != "one" {
		t.Fatalf("first root snapshot lost: tabs=%+v filter=%q", a.tabs, a.filter)
	}
	a.setActiveCollection(1)
	if len(a.tabs) != 1 || a.tabs[0].Req.Name != "根二请求" || a.filter != "two" {
		t.Fatalf("second root snapshot lost: tabs=%+v filter=%q", a.tabs, a.filter)
	}
}
