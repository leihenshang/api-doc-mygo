package main

import "testing"

func TestResolveVariableDefaults(t *testing.T) {
	env := &environment{Name: "dev", Vars: []KV{
		{Name: "host", Value: "prod.example", Enabled: true},
		{Name: "empty", Value: "", Enabled: true},
	}}
	reqVars := []KV{{Name: "token", Value: "request-token", Enabled: true}}

	tests := []struct {
		name     string
		input    string
		want     string
		wantMiss []string
	}{
		{
			name:  "defined environment value wins over default",
			input: "{{host:fallback}}",
			want:  "prod.example",
		},
		{
			name:  "undefined name uses fallback",
			input: "{{missing:fallback}}",
			want:  "fallback",
		},
		{
			name:  "empty fallback is still provided",
			input: "{{missing:}}",
			want:  "",
		},
		{
			name:  "fallback may contain a URL",
			input: "{{missing:http://localhost:8080}}",
			want:  "http://localhost:8080",
		},
		{
			name:     "undefined name without fallback is reported",
			input:    "{{missing}}",
			want:     "{{missing}}",
			wantMiss: []string{"missing"},
		},
		{
			name:  "request variable wins over fallback",
			input: "{{token:fallback}}",
			want:  "request-token",
		},
		{
			name:  "defined empty value is not replaced by fallback",
			input: "{{empty:fallback}}",
			want:  "",
		},
		{
			name:  "spaces around name and fallback are trimmed",
			input: "{{ missing : dev }}",
			want:  "dev",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, missing := resolve(tt.input, env, reqVars)
			if got != tt.want {
				t.Errorf("resolve(%q) = %q, want %q", tt.input, got, tt.want)
			}
			if len(missing) != len(tt.wantMiss) {
				t.Fatalf("resolve(%q) missing = %v, want %v", tt.input, missing, tt.wantMiss)
			}
			for i := range tt.wantMiss {
				if missing[i] != tt.wantMiss[i] {
					t.Errorf("resolve(%q) missing[%d] = %q, want %q", tt.input, i, missing[i], tt.wantMiss[i])
				}
			}
		})
	}
}
