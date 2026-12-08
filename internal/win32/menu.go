package win32

import "github.com/masterkeysrd/kite/core/menu"

// FormatWin32MenuLabel formats a menu item label with a right-aligned Windows
// shortcut string (e.g. "Save\tCtrl+S"). If shortcut is empty or invalid,
// label is returned unchanged.
func FormatWin32MenuLabel(label, shortcut string) string {
	if shortcut == "" {
		return label
	}
	formatted := menu.FormatShortcut(shortcut, "windows")
	if formatted == "" {
		return label
	}
	return label + "\t" + formatted
}
