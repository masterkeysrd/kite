package win32

import "testing"

func TestFormatWin32MenuLabel(t *testing.T) {
	tests := []struct {
		name     string
		label    string
		shortcut string
		want     string
	}{
		{"no shortcut", "Open...", "", "Open..."},
		{"primary+s", "Save", "primary+s", "Save\tCtrl+S"},
		{"primary+shift+z", "Redo", "primary+shift+z", "Redo\tCtrl+Shift+Z"},
		{"super+k", "Focus", "super+k", "Focus\tWin+K"},
		{"alt+f4", "Exit", "alt+f4", "Exit\tAlt+F4"},
		{"already formatted", "Copy", "Ctrl+C", "Copy\tCtrl+C"},
		{"invalid shortcut ignored", "Broken", "ctrl+", "Broken"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatWin32MenuLabel(tc.label, tc.shortcut); got != tc.want {
				t.Errorf("FormatWin32MenuLabel(%q, %q) = %q, want %q", tc.label, tc.shortcut, got, tc.want)
			}
		})
	}
}
