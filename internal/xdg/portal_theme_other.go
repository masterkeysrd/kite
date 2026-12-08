//go:build !linux

package xdg

import (
	"os"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/theme"
)

// DetectTheme returns a zero theme snapshot on non-Linux hosts.
func DetectTheme() theme.Theme {
	return theme.Theme{}
}

// DetectColorScheme infers light/dark color scheme from GTK_THEME and
// XDG_CURRENT_DESKTOP on non-Linux hosts.
func DetectColorScheme() event.ColorScheme {
	if DetectDarkSchemeFallback(CurrentDesktop()) {
		return event.ColorSchemeDark
	}
	return event.ColorSchemeLight
}

// DetectDarkSchemeFallback checks GTK_THEME and XDG_CURRENT_DESKTOP on non-Linux hosts.
func DetectDarkSchemeFallback(xdgDesktop string) bool {
	return DetectDarkScheme("", os.Getenv("GTK_THEME"), xdgDesktop)
}
