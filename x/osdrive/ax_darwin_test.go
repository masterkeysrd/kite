package osdrive

import "testing"

func TestParseAXBool(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		fallback bool
		want     bool
	}{
		{name: "empty fallback true", raw: "", fallback: true, want: true},
		{name: "empty fallback false", raw: "", fallback: false, want: false},
		{name: "true fallback true", raw: "true", fallback: true, want: true},
		{name: "true fallback false", raw: "true", fallback: false, want: true},
		{name: "false fallback true", raw: "false", fallback: true, want: false},
		{name: "false fallback false", raw: "false", fallback: false, want: false},
		{name: "unexpected fallback true", raw: "1", fallback: true, want: true},
		{name: "unexpected fallback false", raw: "yes", fallback: false, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseAXBool(tt.raw, tt.fallback); got != tt.want {
				t.Errorf("parseAXBool(%q, %v) = %v, want %v", tt.raw, tt.fallback, got, tt.want)
			}
		})
	}
}
