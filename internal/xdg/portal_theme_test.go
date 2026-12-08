package xdg

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/linux/dbus"
)

func TestPortalAndDesktopThemeDetection(t *testing.T) {
	nestedDark := dbus.Variant{Signature: "v", Value: dbus.Variant{Signature: "u", Value: uint32(1)}}
	if dark, ok := ParsePortalColorScheme(nestedDark); !ok || !dark {
		t.Fatalf("nested dark = (%v, %v), want (true, true)", dark, ok)
	}
	directLight := dbus.Variant{Signature: "u", Value: uint32(2)}
	if dark, ok := ParsePortalColorScheme(directLight); !ok || dark {
		t.Fatalf("direct light = (%v, %v), want (false, true)", dark, ok)
	}
	noPref := dbus.Variant{Signature: "u", Value: uint32(0)}
	if _, ok := ParsePortalColorScheme(noPref); ok {
		t.Fatal("no-preference (0) should return ok=false")
	}

	if !DetectDarkScheme("'prefer-dark'\n", "", "ubuntu:GNOME") {
		t.Fatal("expected gsettings prefer-dark to detect dark")
	}
	if DetectDarkScheme("'default'\n", "", "ubuntu:GNOME") {
		t.Fatal("expected gsettings default to detect light")
	}
	if !DetectDarkScheme("", "Adwaita:dark", "KDE") {
		t.Fatal("expected GTK_THEME=Adwaita:dark to detect dark")
	}
	if !IsKDE("KDE") || IsKDE("ubuntu:GNOME") {
		t.Fatal("IsKDE mismatch")
	}
	if !IsGNOME("ubuntu:GNOME") || IsGNOME("KDE") {
		t.Fatal("IsGNOME mismatch")
	}
}
