//go:build linux

package xdg

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/linux/dbus"
)

// DoubleClickInterval reads the desktop mouse setting, or returns zero if unavailable.
func DoubleClickInterval() time.Duration {
	const schema = "org.gnome.desktop.peripherals.mouse"
	const setting = "double-click"
	if conn, err := dbus.DialSession(); err == nil {
		value, ok := readPortalSetting(conn, schema, setting)
		_ = conn.Close()
		if ok {
			if inner, nested := value.Value.(dbus.Variant); nested {
				value = inner
			}
			switch ms := value.Value.(type) {
			case int32:
				return time.Duration(max(ms, 0)) * time.Millisecond
			case uint32:
				return time.Duration(ms) * time.Millisecond
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "gsettings", "get", schema, setting).Output()
	if err != nil {
		return 0
	}
	ms, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 32)
	if err != nil {
		return 0
	}

	return time.Duration(ms) * time.Millisecond
}

// DetectTheme resolves the desktop's OS theme (color scheme, accent color,
// high-contrast, and reduced-motion preferences) via the Freedesktop XDG
// Desktop Portal, falling back to DetectDarkSchemeFallback when the portal
// does not report a color scheme.
func DetectTheme(env Env) theme.Theme {
	var t theme.Theme
	if conn, err := dbus.DialSession(); err == nil {
		pt, ok := QueryPortalTheme(conn)
		_ = conn.Close()
		if ok {
			t = pt
		}
	}
	if t.SystemScheme == theme.SchemeUnknown {
		if DetectDarkSchemeFallback(env.GTKTheme, env.CurrentDesktop) {
			t.SystemScheme = theme.SchemeDark
		} else {
			t.SystemScheme = theme.SchemeLight
		}
	}
	return t.Normalized()
}

// DetectColorScheme resolves the desktop's preferred light/dark scheme by
// querying the Freedesktop XDG Desktop Portal (org.freedesktop.portal.Settings)
// first, then falling back to GTK_THEME, gsettings, and XDG_CURRENT_DESKTOP.
func DetectColorScheme(env Env) event.ColorScheme {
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
	if DetectDarkSchemeFallback(env.GTKTheme, env.CurrentDesktop) {
		return event.ColorSchemeDark
	}
	return event.ColorSchemeLight
}

// DetectDarkSchemeFallback detects dark mode from gtkTheme (GTK_THEME),
// gsettings, and xdgDesktop (XDG_CURRENT_DESKTOP) when the XDG Desktop Portal
// is unavailable.
func DetectDarkSchemeFallback(gtkTheme, xdgDesktop string) bool {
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
