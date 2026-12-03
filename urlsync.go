package main

import (
	"net/url"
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

func sortedKeys(v url.Values) []string {
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	return keys
}
