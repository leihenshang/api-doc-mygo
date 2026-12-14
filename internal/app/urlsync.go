package app

import (
	"net/url"
	"sort"
	"strings"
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
	// An API key added to the URL for sending is a credential, not a parameter
	// the user typed. Skipping that exact pair keeps the secret out of the
	// table, which is what gets saved into the collection file. Only the pair
	// the auth would inject is skipped: a parameter the user wrote with the
	// same name but a different value stays, because removing it would delete
	// something they typed.
	authKey, authValue, hasAuth := authQueryPair(r)
	for _, name := range sortedKeys(values) {
		for _, value := range values[name] {
			if hasAuth && name == authKey && value == authValue {
				continue
			}
			rows = append(rows, KV{Name: name, Value: value, Enabled: true})
		}
	}
	r.Params = rows
	return nil
}

// authQueryPair is the key/value this request's authentication adds to the
// query. Only apikey-in-query adds one; every other auth type works on a header.
func authQueryPair(r *Request) (key, value string, ok bool) {
	if r == nil {
		return "", "", false
	}
	authType, k, v, in := r.AuthType, r.AuthKey, r.AuthValue, r.AuthIn
	if authType == "" || authType == "inherit" {
		if r.DefaultAuth == nil {
			return "", "", false
		}
		authType, k, v, in = r.DefaultAuth.Type, r.DefaultAuth.Key, r.DefaultAuth.Value, r.DefaultAuth.In
	}
	if authType != "apikey" || !strings.EqualFold(in, "query") {
		return "", "", false
	}
	k = strings.TrimSpace(k)
	if k == "" {
		return "", "", false
	}
	return k, v, true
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
