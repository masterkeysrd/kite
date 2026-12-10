package xdg

import (
	"strings"
)

// Freedesktop XDG Desktop Portal reduced-transparency setting constants.
const (
	// PortalGnomeA11yInterfaceNS is the GNOME accessibility interface schema
	// hosting the reduced-transparency boolean.
	PortalGnomeA11yInterfaceNS = "org.gnome.desktop.a11y.interface"
	// PortalReducedTransparencyKey is the reduced-transparency key name shared
	// by the GNOME a11y schema and the XDG Desktop Portal.
	PortalReducedTransparencyKey = "reduced-transparency"
)

// ParseReducedTransparency decodes a reduced-transparency setting value from
// gsettings or portal output. It recognizes "true", "1", "reduce", and
// "reduced" case-insensitively, returning false for every other value.
func ParseReducedTransparency(val string) bool {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "true", "1", "reduce", "reduced":
		return true
	default:
		return false
	}
}
