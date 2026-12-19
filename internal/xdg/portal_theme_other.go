//go:build !linux

package xdg

import (
	"github.com/masterkeysrd/kite/core/theme"
)

// DetectTheme returns a zero theme snapshot on non-Linux hosts.
func DetectTheme(Env) theme.Theme {
	return theme.Theme{}
}

// DetectColorScheme infers light/dark color scheme from GTK_THEME and
// XDG_CURRENT_DESKTOP on non-Linux hosts.
func DetectColorScheme(env Env) theme.Scheme {
	if DetectDarkSchemeFallback(env.GTKTheme, env.CurrentDesktop) {
		return theme.SchemeDark
	}

	return theme.SchemeLight
}

// DetectDarkSchemeFallback checks gtkTheme and xdgDesktop on non-Linux hosts.
func DetectDarkSchemeFallback(gtkTheme, xdgDesktop string) bool {
	return DetectDarkScheme("", gtkTheme, xdgDesktop)
}
