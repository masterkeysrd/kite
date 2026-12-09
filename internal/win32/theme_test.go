package win32

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
)

func TestParseDwmColorization(t *testing.T) {
	tests := []struct {
		name string
		argb uint32
		want color.RGBA
	}{
		{
			name: "zero reports no accent",
			argb: 0,
			want: color.RGBA{},
		},
		{
			name: "opaque windows blue",
			argb: 0xFF0078D4,
			want: color.RGBA{R: 0x00, G: 0x78, B: 0xD4, A: 0xFF},
		},
		{
			name: "translucent glass alpha normalized to opaque sRGB",
			argb: 0x80AABBCC,
			want: color.RGBA{R: 0xAA, G: 0xBB, B: 0xCC, A: 0xFF},
		},
		{
			name: "black with non-zero alpha",
			argb: 0xFF000000,
			want: color.RGBA{R: 0x00, G: 0x00, B: 0x00, A: 0xFF},
		},
		{
			name: "non-zero RGB with zero alpha byte",
			argb: 0x00123456,
			want: color.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xFF},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseDwmColorization(tc.argb); got != tc.want {
				t.Fatalf("ParseDwmColorization(0x%08X) = %+v, want %+v", tc.argb, got, tc.want)
			}
		})
	}
}

func TestBackdropDwmValue(t *testing.T) {
	tests := []struct {
		name        string
		backdrop    theme.Backdrop
		wantVal     int32
		wantEnabled bool
	}{
		{
			name:        "none",
			backdrop:    theme.BackdropNone,
			wantVal:     1,
			wantEnabled: false,
		},
		{
			name:        "window mica",
			backdrop:    theme.BackdropWindow,
			wantVal:     2,
			wantEnabled: true,
		},
		{
			name:        "panel acrylic",
			backdrop:    theme.BackdropPanel,
			wantVal:     3,
			wantEnabled: true,
		},
		{
			name:        "sidebar mica",
			backdrop:    theme.BackdropSidebar,
			wantVal:     2,
			wantEnabled: true,
		},
		{
			name:        "unknown defaults to none",
			backdrop:    theme.Backdrop(99),
			wantVal:     1,
			wantEnabled: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotVal, gotEnabled := BackdropDwmValue(tc.backdrop)
			if gotVal != tc.wantVal || gotEnabled != tc.wantEnabled {
				t.Fatalf("BackdropDwmValue(%v) = (%d, %v), want (%d, %v)",
					tc.backdrop, gotVal, gotEnabled, tc.wantVal, tc.wantEnabled)
			}
		})
	}
}

func TestParseTransparencyEnabled(t *testing.T) {
	if !ParseTransparencyEnabled(0, false) {
		t.Fatal("missing EnableTransparency should default to true")
	}
	if ParseTransparencyEnabled(0, true) {
		t.Fatal("EnableTransparency=0 should return false")
	}
	if !ParseTransparencyEnabled(1, true) {
		t.Fatal("EnableTransparency=1 should return true")
	}
}
