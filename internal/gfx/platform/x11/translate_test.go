package x11

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/linux/xkb"
)

func TestParseScale(t *testing.T) {
	for _, tc := range []struct {
		name            string
		resourceManager string
		gdkScale        string
		qtScale         string
		want            float32
	}{
		{"default", "", "", "", 1},
		{"xft 96", "Xft.dpi:\t96\n", "", "", 1},
		{"xft 192", "Xft.antialias: 1\nXft.dpi:\t192\nXft.hinting: 1\n", "", "", 2},
		{"xft 144", "Xft.dpi: 144", "", "", 1.5},
		{"gdk scale overrides xft", "Xft.dpi: 144", "2", "", 2},
		{"qt scale overrides xft", "Xft.dpi: 144", "", "1.25", 1.25},
		{"invalid values fall back", "Xft.dpi: -10", "abc", "0", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseScale(tc.resourceManager, tc.gdkScale, tc.qtScale); got != tc.want {
				t.Errorf("parseScale = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCursorNames(t *testing.T) {
	shapes := []style.CursorShape{
		style.CursorDefault,
		style.CursorPointer,
		style.CursorText,
		style.CursorNotAllowed,
		style.CursorGrab,
		style.CursorResizeEW,
		style.CursorResizeNS,
	}
	seen := make(map[string]bool)
	for _, s := range shapes {
		name := cursorName(s)
		if name == "" {
			t.Errorf("cursorName(%v) is empty", s)
		}
		if seen[name] {
			t.Errorf("duplicate cursor name %q for shape %v", name, s)
		}
		seen[name] = true
		if len(cursorFallbacks(s)) == 0 {
			t.Errorf("cursorFallbacks(%v) is empty", s)
		}
	}
}

func TestTranslateButtonAndMotion(t *testing.T) {
	if got := translateButton(200, 100, x11ButtonLeft, xkb.X11ShiftMask, false, 2); got == nil ||
		*got != (internalevent.RawMouse{X: 100, Y: 50, Button: event.ButtonLeft, Mod: key.ModShift}) {
		t.Errorf("left down = %+v", got)
	}
	if got := translateButton(200, 100, x11ButtonRight, 0, true, 2); got == nil ||
		*got != (internalevent.RawMouse{X: 100, Y: 50, Button: event.ButtonRight, Up: true}) {
		t.Errorf("right up = %+v", got)
	}
	if got := translateButton(100, 100, x11ButtonMiddle, xkb.X11ControlMask, false, 1); got == nil ||
		*got != (internalevent.RawMouse{X: 100, Y: 100, Button: event.ButtonMiddle, Mod: key.ModCtrl}) {
		t.Errorf("middle down = %+v", got)
	}
	if got := translateButton(100, 100, x11ButtonWheelUp, 0, false, 1); got == nil || got.DeltaY != -16 {
		t.Errorf("wheel up = %+v, want DeltaY -16", got)
	}
	if got := translateButton(100, 100, x11ButtonWheelUp, 0, true, 1); got != nil {
		t.Errorf("wheel up release = %+v, want nil", got)
	}
	if got := translateButton(100, 100, x11ButtonWheelDn, 0, false, 1); got == nil || got.DeltaY != 16 {
		t.Errorf("wheel down = %+v, want DeltaY 16", got)
	}
	if got := translateButton(100, 100, x11ButtonWheelLt, 0, false, 1); got == nil || got.DeltaX != -16 {
		t.Errorf("wheel left = %+v, want DeltaX -16", got)
	}
	if got := translateButton(100, 100, x11ButtonWheelRt, 0, false, 1); got == nil || got.DeltaX != 16 {
		t.Errorf("wheel right = %+v, want DeltaX 16", got)
	}
	if got := translateMotion(300, 150, x11Button1Mask|xkb.X11Mod1Mask, 1.5); got == nil ||
		*got != (internalevent.RawMouse{X: 200, Y: 100, Button: event.ButtonLeft, Move: true, Mod: key.ModAlt}) {
		t.Errorf("motion = %+v", got)
	}
}

func TestParseColorScheme(t *testing.T) {
	for _, tc := range []struct {
		gtk, xdg string
		want     event.ColorScheme
	}{
		{"Adwaita:dark", "GNOME", event.ColorSchemeDark},
		{"Yaru-dark", "ubuntu:GNOME", event.ColorSchemeDark},
		{"Adwaita", "GNOME", event.ColorSchemeLight},
		{"", "", event.ColorSchemeLight},
	} {
		if got := parseColorScheme(tc.gtk, tc.xdg); got != tc.want {
			t.Errorf("parseColorScheme(%q, %q) = %v, want %v", tc.gtk, tc.xdg, got, tc.want)
		}
	}
}

func TestParseColorSchemeOutput(t *testing.T) {
	tests := []struct {
		name      string
		gsettings string
		gtk       string
		xdg       string
		want      event.ColorScheme
	}{
		{"gsettings prefer-dark", "'prefer-dark'\n", "", "ubuntu:GNOME", event.ColorSchemeDark},
		{"gsettings prefer-light", "'prefer-light'\n", "", "ubuntu:GNOME", event.ColorSchemeLight},
		{"gsettings default", "'default'\n", "", "ubuntu:GNOME", event.ColorSchemeLight},
		{"gtk dark overrides prefer-light", "'prefer-light'\n", "Adwaita:dark", "GNOME", event.ColorSchemeDark},
		{"gtk light overrides prefer-dark", "'prefer-dark'\n", "Yaru-light", "ubuntu:GNOME", event.ColorSchemeLight},
		{"gtk neutral honors gsettings prefer-dark", "'prefer-dark'\n", "Adwaita", "GNOME", event.ColorSchemeDark},
		{"empty fallback light", "", "", "", event.ColorSchemeLight},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseColorSchemeOutput(tc.gsettings, tc.gtk, tc.xdg); got != tc.want {
				t.Errorf("parseColorSchemeOutput(%q, %q, %q) = %v, want %v",
					tc.gsettings, tc.gtk, tc.xdg, got, tc.want)
			}
		})
	}
}

func BenchmarkTranslateMotion(b *testing.B) {
	b.ReportAllocs()
	var sink *internalevent.RawMouse
	for b.Loop() {
		sink = translateMotion(300, 150, x11Button1Mask|xkb.X11Mod1Mask, 1.5)
	}
	_ = sink
}

func BenchmarkTranslateButton(b *testing.B) {
	b.ReportAllocs()
	var sink *internalevent.RawMouse
	for b.Loop() {
		sink = translateButton(200, 100, x11ButtonLeft, xkb.X11ShiftMask, false, 2)
	}
	_ = sink
}

func BenchmarkParseScale(b *testing.B) {
	const res = "Xft.antialias: 1\nXft.dpi:\t144\nXft.hinting: 1\n"
	b.ReportAllocs()
	var sink float32
	for b.Loop() {
		sink = parseScale(res, "", "")
	}
	_ = sink
}
