//go:build linux

package xdg

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/linux/dbus"
)

// DetectColorScheme resolves the desktop's preferred light/dark scheme by
// querying the Freedesktop XDG Desktop Portal (org.freedesktop.portal.Settings)
// first, then falling back to GTK_THEME, gsettings, and XDG_CURRENT_DESKTOP.
func DetectColorScheme() event.ColorScheme {
	if conn, err := dbus.DialSession(); err == nil {
		dark, ok := QueryPortalColorScheme(conn)
		_ = conn.Close()
		if ok {
			if dark {
				return event.ColorSchemeDark
			}
			return event.ColorSchemeLight
		}
	}
	if DetectDarkSchemeFallback(CurrentDesktop()) {
		return event.ColorSchemeDark
	}
	return event.ColorSchemeLight
}

// DetectDarkSchemeFallback detects dark mode via GTK_THEME, gsettings, and
// XDG_CURRENT_DESKTOP when the XDG Desktop Portal is unavailable.
func DetectDarkSchemeFallback(xdgDesktop string) bool {
	gtkTheme := os.Getenv("GTK_THEME")
	gtkLower := strings.ToLower(gtkTheme)
	var gsettingsOut string
	if !strings.Contains(gtkLower, "dark") && !strings.Contains(gtkLower, "light") {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.desktop.interface", "color-scheme").Output(); err == nil {
			gsettingsOut = string(out)
		}
	}
	return DetectDarkScheme(gsettingsOut, gtkTheme, xdgDesktop)
}
