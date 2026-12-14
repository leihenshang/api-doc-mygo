package app

import (
	"net/url"
	"sort"
)

func syncURLToParams(r *Request) error {
	if r == nil {
		return nil
	}
	u, err := url.Parse(r.URL)
	if err != nil {
		return err
	}
	values := u.Query()
	rows := make([]KV, 0, len(values))
	for _, name := range sortedKeys(values) {
		for _, value := range values[name] {
			rows = append(rows, KV{Name: name, Value: value, Enabled: true})
		}
	}
	r.Params = rows
	return nil
}

func syncParamsToURL(r *Request) error {
	if r == nil {
		return nil
	}
	u, err := url.Parse(r.URL)
	if err != nil {
		return err
	}
	values := url.Values{}
	for _, row := range r.Params {
		if row.Enabled && row.Name != "" {
			values.Add(row.Name, row.Value)
		}
	}
	u.RawQuery = values.Encode()
	r.URL = u.String()
	return nil
}

// sortedKeys returns the map's keys in order. It was a hand-written bubble
// sort; sort.Strings does the same thing in one line and in O(n log n).
func sortedKeys(v url.Values) []string {
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
