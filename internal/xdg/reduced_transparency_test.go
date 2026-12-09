package xdg

import "testing"

func TestParseReducedTransparency(t *testing.T) {
	for _, tc := range []struct {
		val  string
		want bool
	}{
		{"true", true},
		{"True", true},
		{"TRUE", true},
		{"1", true},
		{"0", false},
		{"reduce", true},
		{"Reduce", true},
		{"REDUCE", true},
		{"reduced", true},
		{"Reduced", true},
		{"  reduced  ", true},
		{"false", false},
		{"", false},
		{"no", false},
		{"none", false},
		{"garbage", false},
	} {
		if got := ParseReducedTransparency(tc.val); got != tc.want {
			t.Errorf("ParseReducedTransparency(%q) = %v, want %v", tc.val, got, tc.want)
		}
	}
}
