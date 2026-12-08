package xdg

import (
	"image/color"
	"math"
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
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

func TestParsePortalAccentColor(t *testing.T) {
	// Wire-encode a double-wrapped Settings.Read reply for (ddd) to exercise
	// the exact []any{float64, float64, float64} shape produced by dbus.Decoder.
	enc := dbus.NewEncoder()
	enc.WriteSignature("v")
	enc.WriteSignature("(ddd)")
	enc.WriteStruct(func(e *dbus.Encoder) {
		e.WriteFloat64(0.2)
		e.WriteFloat64(0.5)
		e.WriteFloat64(1.0)
	})
	wireVariant, err := dbus.NewDecoder(enc.Bytes()).ReadVariant()
	if err != nil {
		t.Fatalf("decode wire accent variant: %v", err)
	}

	cases := []struct {
		name   string
		input  dbus.Variant
		want   color.RGBA
		wantOK bool
	}{
		{
			name:   "wire decoded nested (ddd)",
			input:  wireVariant,
			want:   color.RGBA{R: 51, G: 128, B: 255, A: 255},
			wantOK: true,
		},
		{
			name:   "direct []any black",
			input:  dbus.Variant{Signature: "(ddd)", Value: []any{0.0, 0.0, 0.0}},
			want:   color.RGBA{R: 0, G: 0, B: 0, A: 255},
			wantOK: true,
		},
		{
			name:   "double nested []any white",
			input:  dbus.Variant{Signature: "v", Value: dbus.Variant{Signature: "(ddd)", Value: []any{1.0, 1.0, 1.0}}},
			want:   color.RGBA{R: 255, G: 255, B: 255, A: 255},
			wantOK: true,
		},
		{
			name:   "[]float64 slice",
			input:  dbus.Variant{Signature: "(ddd)", Value: []float64{0.0, 0.5, 1.0}},
			want:   color.RGBA{R: 0, G: 128, B: 255, A: 255},
			wantOK: true,
		},
		{
			name:   "[3]float64 array",
			input:  dbus.Variant{Signature: "(ddd)", Value: [3]float64{1.0, 0.0, 0.0}},
			want:   color.RGBA{R: 255, G: 0, B: 0, A: 255},
			wantOK: true,
		},
		{
			name:   "negative component rejected",
			input:  dbus.Variant{Signature: "(ddd)", Value: []any{-0.01, 0.5, 0.5}},
			wantOK: false,
		},
		{
			name:   "above 1.0 component rejected",
			input:  dbus.Variant{Signature: "(ddd)", Value: []any{0.5, 1.01, 0.5}},
			wantOK: false,
		},
		{
			name:   "NaN component rejected",
			input:  dbus.Variant{Signature: "(ddd)", Value: []any{math.NaN(), 0.5, 0.5}},
			wantOK: false,
		},
		{
			name:   "+Inf component rejected",
			input:  dbus.Variant{Signature: "(ddd)", Value: []any{0.5, math.Inf(1), 0.5}},
			wantOK: false,
		},
		{
			name:   "-Inf component rejected",
			input:  dbus.Variant{Signature: "(ddd)", Value: []any{0.5, 0.5, math.Inf(-1)}},
			wantOK: false,
		},
		{
			name:   "wrong tuple length rejected",
			input:  dbus.Variant{Signature: "(dd)", Value: []any{0.2, 0.4}},
			wantOK: false,
		},
		{
			name:   "wrong element type rejected",
			input:  dbus.Variant{Signature: "(uus)", Value: []any{uint32(1), uint32(2), "x"}},
			wantOK: false,
		},
		{
			name:   "non-tuple variant rejected",
			input:  dbus.Variant{Signature: "s", Value: "#ff0000"},
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParsePortalAccentColor(tc.input)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("ParsePortalAccentColor = (%+v, %v), want (%+v, %v)", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestParsePortalContrast(t *testing.T) {
	cases := []struct {
		name   string
		input  dbus.Variant
		want   bool
		wantOK bool
	}{
		{
			name:   "normal contrast uint32(0)",
			input:  dbus.Variant{Signature: "u", Value: uint32(0)},
			want:   false,
			wantOK: true,
		},
		{
			name:   "higher contrast uint32(1)",
			input:  dbus.Variant{Signature: "u", Value: uint32(1)},
			want:   true,
			wantOK: true,
		},
		{
			name:   "nested higher contrast",
			input:  dbus.Variant{Signature: "v", Value: dbus.Variant{Signature: "u", Value: uint32(1)}},
			want:   true,
			wantOK: true,
		},
		{
			name:   "normal contrast int32(0)",
			input:  dbus.Variant{Signature: "i", Value: int32(0)},
			want:   false,
			wantOK: true,
		},
		{
			name:   "higher contrast int32(1)",
			input:  dbus.Variant{Signature: "i", Value: int32(1)},
			want:   true,
			wantOK: true,
		},
		{
			name:   "out of range uint32(2)",
			input:  dbus.Variant{Signature: "u", Value: uint32(2)},
			wantOK: false,
		},
		{
			name:   "wrong type string",
			input:  dbus.Variant{Signature: "s", Value: "high"},
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParsePortalContrast(tc.input)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("ParsePortalContrast = (%v, %v), want (%v, %v)", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestParsePortalReducedMotion(t *testing.T) {
	cases := []struct {
		name   string
		input  dbus.Variant
		want   bool
		wantOK bool
	}{
		{
			name:   "animations enabled -> reduced false",
			input:  dbus.Variant{Signature: "b", Value: true},
			want:   false,
			wantOK: true,
		},
		{
			name:   "animations disabled -> reduced true",
			input:  dbus.Variant{Signature: "b", Value: false},
			want:   true,
			wantOK: true,
		},
		{
			name:   "nested animations disabled -> reduced true",
			input:  dbus.Variant{Signature: "v", Value: dbus.Variant{Signature: "b", Value: false}},
			want:   true,
			wantOK: true,
		},
		{
			name:   "wrong type uint32",
			input:  dbus.Variant{Signature: "u", Value: uint32(0)},
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParsePortalReducedMotion(tc.input)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("ParsePortalReducedMotion = (%v, %v), want (%v, %v)", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestQueryPortalThemeNilConn(t *testing.T) {
	got, ok := QueryPortalTheme(nil)
	if ok || got != (theme.Theme{}) {
		t.Fatalf("QueryPortalTheme(nil) = (%+v, %v), want zero and false", got, ok)
	}
	if PortalAccentColorKey != "accent-color" ||
		PortalContrastKey != "contrast" ||
		PortalGnomeInterfaceNS != "org.gnome.desktop.interface" ||
		PortalEnableAnimationsKey != "enable-animations" {
		t.Fatal("portal settings constants mismatch")
	}
}
