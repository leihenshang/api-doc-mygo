package model

import "encoding/json"

// RespDoc is the response-side documentation stored in a request file's
// top-level respdoc block.
type RespDoc struct {
	Type        string      `json:"type,omitempty"` // JSON root type: object / array
	Params      []RespParam `json:"params,omitempty"`
	Sample      string      `json:"sample,omitempty"`
	ContentType string      `json:"contentType,omitempty"`
	Status      int         `json:"status,omitempty"`
	Headers     []KV        `json:"headers,omitempty"`

	raw map[string]any
	// paramRaw keeps the params rows exactly as they were read (camelCase
	// keys, unknown keys and all).
	paramRaw []any
}

// RespParam is one documented response field.
type RespParam struct {
	FieldName   string `json:"fieldName"`
	Type        string `json:"type,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Description string `json:"description,omitempty"`
	Example     string `json:"example,omitempty"`
}

// LoadRespDoc reads the respdoc block from a request file's extras.
func LoadRespDoc(extra map[string]any) *RespDoc {
	v, ok := extra["respdoc"]
	if !ok || v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var d RespDoc
	if err := json.Unmarshal(b, &d); err != nil {
		return nil
	}
	if m, ok := v.(map[string]any); ok {
		d.raw = m
		if list, ok := m["params"].([]any); ok {
			d.paramRaw = list
		}
	}
	if d.IsEmpty() {
		return nil
	}
	return &d
}

// IsEmpty reports whether the block has nothing worth writing.
func (d *RespDoc) IsEmpty() bool {
	if d == nil {
		return true
	}
	if d.Type != "" || d.Sample != "" || d.ContentType != "" || d.Status != 0 || len(d.Params) > 0 || len(d.Headers) > 0 {
		return false
	}
	return len(d.knownKeysOnly()) == 0
}

func (d *RespDoc) knownKeysOnly() []string {
	var out []string
	for k := range d.raw {
		switch k {
		case "type", "params", "sample", "contentType", "status", "headers":
		default:
			out = append(out, k)
		}
	}
	return out
}

// ToExtra renders the block for the request file, keeping unknown keys.
func (d *RespDoc) ToExtra() map[string]any {
	out := map[string]any{}
	for k, v := range d.raw {
		out[k] = v
	}
	setOrDelete(out, "type", d.Type)
	switch {
	case len(d.Params) == 0:
		delete(out, "params")
	case len(d.paramRaw) == len(d.Params):
		out["params"] = d.paramRaw
	default:
		out["params"] = paramsToExtra(d.Params)
	}
	setOrDelete(out, "sample", d.Sample)
	setOrDelete(out, "contentType", d.ContentType)
	if d.Status != 0 {
		out["status"] = d.Status
	} else {
		delete(out, "status")
	}
	if len(d.Headers) > 0 {
		out["headers"] = headersToExtra(d.Headers)
	} else {
		delete(out, "headers")
	}
	return out
}

func paramsToExtra(params []RespParam) []map[string]any {
	out := make([]map[string]any, 0, len(params))
	for _, p := range params {
		m := map[string]any{"fieldName": p.FieldName}
		if p.Type != "" {
			m["type"] = p.Type
		}
		if p.Required {
			m["required"] = true
		}
		if p.Description != "" {
			m["description"] = p.Description
		}
		if p.Example != "" {
			m["example"] = p.Example
		}
		out = append(out, m)
	}
	return out
}

func headersToExtra(headers []KV) []map[string]any {
	out := make([]map[string]any, 0, len(headers))
	for _, h := range headers {
		m := map[string]any{"name": h.Name, "value": h.Value, "enabled": h.Enabled}
		if h.Description != "" {
			m["description"] = h.Description
		}
		if h.Type != "" {
			m["type"] = h.Type
		}
		out = append(out, m)
	}
	return out
}

func setOrDelete(m map[string]any, key, value string) {
	if value == "" {
		delete(m, key)
		return
	}
	m[key] = value
}

// Clone keeps a draft from writing through to the saved request.
func (d *RespDoc) Clone() *RespDoc {
	if d == nil {
		return nil
	}
	c := *d
	c.Params = append([]RespParam(nil), d.Params...)
	c.Headers = append([]KV(nil), d.Headers...)
	c.paramRaw = append([]any(nil), d.paramRaw...)
	if d.raw != nil {
		c.raw = make(map[string]any, len(d.raw))
		for k, v := range d.raw {
			c.raw[k] = v
		}
	}
	return &c
}

// CopyRawFrom preserves unknown keys and the original params array when a new
// response sample replaces only part of the block.
func (d *RespDoc) CopyRawFrom(old *RespDoc) {
	if d == nil || old == nil {
		return
	}
	if old.raw != nil {
		d.raw = make(map[string]any, len(old.raw))
		for k, v := range old.raw {
			d.raw[k] = v
		}
	}
	d.paramRaw = append([]any(nil), old.paramRaw...)
}
