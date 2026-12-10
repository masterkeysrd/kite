package chrome_test

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/chrome"
)

func TestParseAccessKey(t *testing.T) {
	for _, tc := range []struct {
		label string
		text  string
		key   rune
		index int
	}{
		{"&File", "File", 'f', 0},
		{"Sa&ve", "Save", 'v', 2},
		{"Plain", "Plain", 0, -1},
		{"R&&D", "R&D", 0, -1},
		{"R&&D &Tools", "R&D Tools", 't', 4},
		{"Trailing&", "Trailing&", 0, -1},
	} {
		text, key, index := chrome.ParseAccessKey(tc.label)
		if text != tc.text || key != tc.key || index != tc.index {
			t.Errorf("ParseAccessKey(%q) = %q, %q, %d; want %q, %q, %d",
				tc.label, text, key, index, tc.text, tc.key, tc.index)
		}
	}
}
