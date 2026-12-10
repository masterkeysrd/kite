package svg

import (
	"math"
	"testing"
)

func TestAppendNumber(t *testing.T) {
	tests := []struct {
		name string
		in   float64
		want string
	}{
		{"zero", 0, "0"},
		{"negative zero", math.Copysign(0, -1), "0"},
		{"tiny negative rounds to zero", -0.0001, "0"},
		{"integer", 42, "42"},
		{"fraction", 1.5, "1.5"},
		{"rounded", 1.23456, "1.235"},
		{"negative", -2.25, "-2.25"},
		{"trailing zeros", 10.100, "10.1"},
		{"nan", math.NaN(), "0"},
		{"inf", math.Inf(1), "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(AppendNumber(nil, tt.in)); got != tt.want {
				t.Errorf("AppendNumber(%v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestAppendEscaped(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "abc", "abc"},
		{"markup", `a<b>&"c'`, "a&lt;b&gt;&amp;&quot;c&apos;"},
		{"whitespace", "a\tb\nc\rd e", "a&#x9;b&#xA;c&#xD;d e"},
		{"control", "a\x01b", "a\ufffdb"},
		{"invalid utf8", "a\xffb", "a\ufffdb"},
		{"non-character", "a\uFFFEb", "a\ufffdb"},
		{"unicode", "é─", "é─"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(appendEscaped(nil, tt.in)); got != tt.want {
				t.Errorf("appendEscaped(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
