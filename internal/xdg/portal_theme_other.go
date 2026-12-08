//go:build !linux

package xdg

import (
	"os"

	"github.com/masterkeysrd/kite/core/event"
)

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
