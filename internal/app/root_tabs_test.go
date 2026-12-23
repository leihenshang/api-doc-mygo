package app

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
	a.setFilter("one")
	a.setActiveCollection(1)
	// 第二个 root 没有快照：概览作为普通页签打开，所以恰好只有一个概览 tab。
	if len(a.tabs) != 1 || !a.tabs[0].isOverview() || a.filter != "" || !a.overview {
		t.Fatalf("second root should start on overview: tabs=%d filter=%q overview=%v", len(a.tabs), a.filter, a.overview)
	}
	a.openRequest(r2)
	a.setFilter("two")

	a.setActiveCollection(0)
	if len(a.tabs) != 1 || a.tabs[0].Req.Name != "根一请求" || a.filter != "one" {
		t.Fatalf("first root snapshot lost: tabs=%+v filter=%q", a.tabs, a.filter)
	}
	a.setActiveCollection(1)
	// 第二个 root 保存了概览 + 根二请求两个 tab。
	if len(a.tabs) != 2 || a.tabs[1].Req.Name != "根二请求" || a.filter != "two" {
		t.Fatalf("second root snapshot lost: tabs=%+v filter=%q", a.tabs, a.filter)
	}
}
