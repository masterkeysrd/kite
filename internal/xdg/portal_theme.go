package xdg

import (
	"os"
	"strings"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/linux/dbus"
)

// CurrentDesktop returns the XDG_CURRENT_DESKTOP environment value.
func CurrentDesktop() string {
	return os.Getenv("XDG_CURRENT_DESKTOP")
}

// IsKDE reports whether desktop (typically XDG_CURRENT_DESKTOP) identifies a
// KDE Plasma session.
func IsKDE(desktop string) bool {
	return strings.Contains(strings.ToLower(desktop), "kde")
}

// IsGNOME reports whether desktop (typically XDG_CURRENT_DESKTOP) identifies a
// GNOME or Ubuntu Shell session.
func IsGNOME(desktop string) bool {
	lower := strings.ToLower(desktop)
	return strings.Contains(lower, "gnome") || strings.Contains(lower, "ubuntu")
}

// Freedesktop XDG Desktop Portal Settings constants.
const (
	PortalDesktopService    = "org.freedesktop.portal.Desktop"
	PortalDesktopPath       = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	PortalSettingsInterface = "org.freedesktop.portal.Settings"
	PortalAppearanceNS      = "org.freedesktop.appearance"
	PortalColorSchemeKey    = "color-scheme"
	PortalSettingsMatchRule = "type='signal',interface='org.freedesktop.portal.Settings',member='SettingChanged'"
	PortalQueryTimeout      = 250 * time.Millisecond
)

// ParsePortalColorScheme decodes an org.freedesktop.portal.Settings color-scheme
// variant (which may be double-wrapped by Settings.Read). Per the XDG Desktop
// Portal spec: 1 = prefer-dark, 2 = prefer-light, 0 = no preference.
func ParsePortalColorScheme(v dbus.Variant) (dark bool, ok bool) {
	cur := any(v)
	for range 3 {
		switch x := cur.(type) {
		case dbus.Variant:
			cur = x.Value
		case uint32:
			switch x {
			case 1:
				return true, true
			case 2:
				return false, true
			default:
				return false, false
			}
		case int32:
			switch x {
			case 1:
				return true, true
			case 2:
				return false, true
			default:
				return false, false
			}
		default:
			return false, false
		}
	}
	return false, false
}

// ParsePortalColorSchemeSignal parses an org.freedesktop.portal.Settings
// SettingChanged signal body, returning (dark, matched).
func ParsePortalColorSchemeSignal(msg dbus.Message) (dark bool, matched bool) {
	if msg.Type != dbus.TypeSignal || msg.Interface != PortalSettingsInterface || msg.Member != "SettingChanged" {
		return false, false
	}
	d := dbus.NewDecoder(msg.Body)
	ns, err := d.ReadString()
	if err != nil || ns != PortalAppearanceNS {
		return false, false
	}
	keyName, err := d.ReadString()
	if err != nil || keyName != PortalColorSchemeKey {
		return false, false
	}
	v, err := d.ReadVariant()
	if err != nil {
		return false, false
	}
	dark, ok := ParsePortalColorScheme(v)
	if !ok {
		return false, true
	}
	return dark, true
}

// QueryPortalColorScheme queries org.freedesktop.portal.Settings for
// org.freedesktop.appearance / color-scheme over conn.
func QueryPortalColorScheme(conn *dbus.Conn) (dark bool, ok bool) {
	if conn == nil {
		return false, false
	}
	e := dbus.NewEncoder()
	e.WriteString(PortalAppearanceNS)
	e.WriteString(PortalColorSchemeKey)
	reply, err := conn.CallWithTimeout(
		PortalDesktopService,
		PortalDesktopPath,
		PortalSettingsInterface,
		"Read",
		"ss",
		e.Bytes(),
		PortalQueryTimeout,
	)
	if err != nil || reply.Type != dbus.TypeMethodReturn {
		return false, false
	}
	v, err := dbus.NewDecoder(reply.Body).ReadVariant()
	if err != nil {
		return false, false
	}
	return ParsePortalColorScheme(v)
}

// DetectDarkScheme infers dark desktop appearance from GTK_THEME, gsettings
// output, and XDG_CURRENT_DESKTOP when the XDG portal is unavailable.
func DetectDarkScheme(gsettingsOut, gtkTheme, xdgDesktop string) bool {
	gtkLower := strings.ToLower(gtkTheme)
	if strings.Contains(gtkLower, "dark") {
		return true
	}
	if strings.Contains(gtkLower, "light") {
		return false
	}
	gs := strings.ToLower(strings.TrimSpace(strings.Trim(strings.TrimSpace(gsettingsOut), "'\"")))
	switch gs {
	case "prefer-dark":
		return true
	case "prefer-light", "default":
		return false
	}
	return strings.Contains(strings.ToLower(xdgDesktop), "dark")
}

// ParseColorSchemeOutput maps gsettings, GTK_THEME, and XDG_CURRENT_DESKTOP
// hints into an [event.ColorScheme].
func ParseColorSchemeOutput(gsettingsOut, gtkTheme, xdgDesktop string) event.ColorScheme {
	if DetectDarkScheme(gsettingsOut, gtkTheme, xdgDesktop) {
		return event.ColorSchemeDark
	}
	return event.ColorSchemeLight
}
