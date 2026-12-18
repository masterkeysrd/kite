package osdrive

import "testing"

func TestParseKey(t *testing.T) {
	for _, tc := range []struct {
		text string
		want Key
	}{
		{"cmd+a", Key{'a', Command}},
		{"Super+Shift+Tab", Key{Tab, Command | Shift}},
		{"ctrl+option+left", Key{ArrowLeft, Control | Alt}},
		{"control+alt+ArrowDown", Key{ArrowDown, Control | Option}},
		{"command+space", Key{Space, Super}},
		{"alt++", Key{'+', Option}},
		{"Enter", Key{Enter, 0}}, {"escape", Key{Escape, 0}},
		{"F1", Key{F1, 0}}, {"shift+f12", Key{F12, Shift}},
		{"RightCommand", Key{RightCommand, 0}}, {"shift", Key{LeftShift, 0}},
		{"Z", Key{'Z', 0}}, {"日", Key{'日', 0}}, {"+", Key{'+', 0}},
	} {
		got, err := ParseKey(tc.text)
		if err != nil || got != tc.want {
			t.Errorf("ParseKey(%q) = %+v, %v; want %+v", tc.text, got, err, tc.want)
		}
	}
	for _, text := range []string{
		"", "cmd+", "+a", "shift++x", "alt+option+x", "x+y", "f13", "\n", "\xff", "ab",
	} {
		if got, err := ParseKey(text); err == nil {
			t.Errorf("ParseKey(%q) accepted as %+v", text, got)
		}
	}
}
