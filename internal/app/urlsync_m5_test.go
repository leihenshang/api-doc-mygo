package app

import "testing"

// M5: an API key injected into the query must not become a parameter row —
// the table is saved into the collection file, so the secret would be written
// to disk. Only the exact pair the auth injects is skipped; a value the user
// typed under the same key stays.
func TestSyncURLSkipsInjectedAPIKey(t *testing.T) {
	cases := []struct {
		name   string
		url    string
		req    Request
		wantKV []KV
	}{
		{
			name: "注入的那一对被排除",
			url:  "https://example.test/x?k=new&page=2",
			req:  Request{AuthType: "apikey", AuthKey: "k", AuthValue: "new", AuthIn: "query"},
			wantKV: []KV{
				{Name: "page", Value: "2", Enabled: true},
			},
		},
		{
			name: "用户手写的同名不同值保留",
			url:  "https://example.test/x?k=old&page=2",
			req:  Request{AuthType: "apikey", AuthKey: "k", AuthValue: "new", AuthIn: "query"},
			wantKV: []KV{
				{Name: "k", Value: "old", Enabled: true},
				{Name: "page", Value: "2", Enabled: true},
			},
		},
		{
			name: "header 认证不动 query",
			url:  "https://example.test/x?k=keep",
			req:  Request{AuthType: "apikey", AuthKey: "k", AuthValue: "v", AuthIn: "header"},
			wantKV: []KV{
				{Name: "k", Value: "keep", Enabled: true},
			},
		},
		{
			name: "没有认证时全部保留",
			url:  "https://example.test/x?k=1",
			req:  Request{},
			wantKV: []KV{
				{Name: "k", Value: "1", Enabled: true},
			},
		},
	}
	for _, c := range cases {
		r := c.req
		r.URL = c.url
		if err := syncURLToParams(&r); err != nil {
			t.Fatalf("%s：%v", c.name, err)
		}
		if len(r.Params) != len(c.wantKV) {
			t.Fatalf("%s：得到 %+v，期望 %+v", c.name, r.Params, c.wantKV)
		}
		for i, want := range c.wantKV {
			got := r.Params[i]
			if got.Name != want.Name || got.Value != want.Value {
				t.Errorf("%s：第 %d 行 = %s=%s，期望 %s=%s",
					c.name, i, got.Name, got.Value, want.Name, want.Value)
			}
		}
	}
}
