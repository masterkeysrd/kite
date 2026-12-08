package xdg

import (
	"image/color"
	"math"
	"os"
	"strings"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/theme"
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
	PortalDesktopService      = "org.freedesktop.portal.Desktop"
	PortalDesktopPath         = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	PortalSettingsInterface   = "org.freedesktop.portal.Settings"
	PortalAppearanceNS        = "org.freedesktop.appearance"
	PortalColorSchemeKey      = "color-scheme"
	PortalAccentColorKey      = "accent-color"
	PortalContrastKey         = "contrast"
	PortalGnomeInterfaceNS    = "org.gnome.desktop.interface"
	PortalEnableAnimationsKey = "enable-animations"
	PortalSettingsMatchRule   = "type='signal',interface='org.freedesktop.portal.Settings',member='SettingChanged'"
	PortalQueryTimeout        = 250 * time.Millisecond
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

// ParsePortalAccentColor decodes an org.freedesktop.portal.Settings accent-color
// variant (which may be double-wrapped by Settings.Read). Per the XDG Desktop
// Portal spec, accent-color is a (ddd) struct of sRGB components in [0.0, 1.0].
// Out-of-range or NaN components are rejected.
func ParsePortalAccentColor(v dbus.Variant) (color.RGBA, bool) {
	cur := any(v)
	for range 4 {
		switch x := cur.(type) {
		case dbus.Variant:
			cur = x.Value
		case []any:
			if len(x) != 3 {
				return color.RGBA{}, false
			}
			r, rok := x[0].(float64)
			g, gok := x[1].(float64)
			b, bok := x[2].(float64)
			if !rok || !gok || !bok {
				return color.RGBA{}, false
			}
			return rgbFloatsToRGBA(r, g, b)
		case []float64:
			if len(x) != 3 {
				return color.RGBA{}, false
			}
			return rgbFloatsToRGBA(x[0], x[1], x[2])
		case [3]float64:
			return rgbFloatsToRGBA(x[0], x[1], x[2])
		default:
			return color.RGBA{}, false
		}
	}
	return color.RGBA{}, false
}

func rgbFloatsToRGBA(r, g, b float64) (color.RGBA, bool) {
	if !(r >= 0 && r <= 1) || !(g >= 0 && g <= 1) || !(b >= 0 && b <= 1) {
		return color.RGBA{}, false
	}
	return color.RGBA{
		R: uint8(math.Round(r * 255)),
		G: uint8(math.Round(g * 255)),
		B: uint8(math.Round(b * 255)),
		A: 255,
	}, true
}

// ParsePortalContrast decodes an org.freedesktop.portal.Settings contrast
// variant (which may be double-wrapped by Settings.Read). Per the XDG Desktop
// Portal spec: 0 = normal contrast, 1 = higher contrast.
func ParsePortalContrast(v dbus.Variant) (highContrast bool, ok bool) {
	cur := any(v)
	for range 4 {
		switch x := cur.(type) {
		case dbus.Variant:
			cur = x.Value
		case uint32:
			switch x {
			case 0:
				return false, true
			case 1:
				return true, true
			default:
				return false, false
			}
		case int32:
			switch x {
			case 0:
				return false, true
			case 1:
				return true, true
			default:
				return false, false
			}
		default:
			return false, false
		}
	}
	return false, false
}

// ParsePortalReducedMotion decodes an org.gnome.desktop.interface
// enable-animations boolean variant (which may be double-wrapped by
// Settings.Read). enable-animations == false maps to reduced = true.
func ParsePortalReducedMotion(v dbus.Variant) (reduced bool, ok bool) {
	cur := any(v)
	for range 4 {
		switch x := cur.(type) {
		case dbus.Variant:
			cur = x.Value
		case bool:
			return !x, true
		default:
			return false, false
		}
	}
	return false, false
}

func readPortalSetting(conn *dbus.Conn, namespace, key string) (dbus.Variant, bool) {
	if conn == nil {
		return dbus.Variant{}, false
	}
	e := dbus.NewEncoder()
	e.WriteString(namespace)
	e.WriteString(key)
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
		return dbus.Variant{}, false
	}
	v, err := dbus.NewDecoder(reply.Body).ReadVariant()
	if err != nil {
		return dbus.Variant{}, false
	}
	return v, true
}

// QueryPortalColorScheme queries org.freedesktop.portal.Settings for
// org.freedesktop.appearance / color-scheme over conn.
func QueryPortalColorScheme(conn *dbus.Conn) (dark bool, ok bool) {
	v, ok := readPortalSetting(conn, PortalAppearanceNS, PortalColorSchemeKey)
	if !ok {
		return false, false
	}
	return ParsePortalColorScheme(v)
}

// QueryPortalTheme queries org.freedesktop.portal.Settings over conn for
// color-scheme, accent-color, contrast, and enable-animations. It returns the
// normalized theme snapshot and reports whether at least one setting resolved.
func QueryPortalTheme(conn *dbus.Conn) (theme.Theme, bool) {
	if conn == nil {
		return theme.Theme{}, false
	}
	var (
		t     theme.Theme
		anyOK bool
	)
	if v, ok := readPortalSetting(conn, PortalAppearanceNS, PortalColorSchemeKey); ok {
		if dark, ok := ParsePortalColorScheme(v); ok {
			if dark {
				t.SystemScheme = theme.SchemeDark
			} else {
				t.SystemScheme = theme.SchemeLight
			}
			anyOK = true
		}
	}
	if v, ok := readPortalSetting(conn, PortalAppearanceNS, PortalAccentColorKey); ok {
		if accent, ok := ParsePortalAccentColor(v); ok {
			t.Accent = accent
			anyOK = true
		}
	}
	if v, ok := readPortalSetting(conn, PortalAppearanceNS, PortalContrastKey); ok {
		if hc, ok := ParsePortalContrast(v); ok {
			t.HighContrast = hc
			anyOK = true
		}
	}
	if v, ok := readPortalSetting(conn, PortalGnomeInterfaceNS, PortalEnableAnimationsKey); ok {
		if reduced, ok := ParsePortalReducedMotion(v); ok {
			t.ReducedMotion = reduced
			anyOK = true
		}
	}
	return t.Normalized(), anyOK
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
