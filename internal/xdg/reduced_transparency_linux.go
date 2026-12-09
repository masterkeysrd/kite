//go:build linux

package xdg

import (
	"context"
	"os/exec"
	"strings"
	"time"

	"github.com/masterkeysrd/kite/internal/linux/dbus"
)

// DetectReducedTransparency reports whether the desktop's OS reduce-transparency
// accessibility preference is enabled. It queries the XDG Desktop Portal
// (org.gnome.desktop.a11y.interface / reduced-transparency), then falls back to
// gsettings, returning false on any error or absence of the setting.
func DetectReducedTransparency() bool {
	if conn, err := dbus.DialSession(); err == nil {
		reduced := QueryPortalReducedTransparency(conn)
		_ = conn.Close()
		if reduced {
			return true
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "gsettings", "get", PortalGnomeA11yInterfaceNS, PortalReducedTransparencyKey).Output()
	if err != nil {
		return false
	}
	return ParseReducedTransparency(strings.Trim(string(out), "'\" \n\t"))
}

// QueryPortalReducedTransparency queries org.freedesktop.portal.Settings for
// the GNOME a11y reduced-transparency boolean over conn.
func QueryPortalReducedTransparency(conn *dbus.Conn) bool {
	v, ok := readPortalSetting(conn, PortalGnomeA11yInterfaceNS, PortalReducedTransparencyKey)
	if !ok {
		return false
	}
	cur := any(v)
	for range 4 {
		switch x := cur.(type) {
		case dbus.Variant:
			cur = x.Value
		case bool:
			return x
		default:
			return false
		}
	}
	return false
}
