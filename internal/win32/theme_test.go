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
			backdrop:    theme.BackdropOpaque,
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

func TestParseReducedTransparency(t *testing.T) {
	tests := []struct {
		name                string
		transparencyEnabled bool
		energySaver         bool
		want                bool
	}{
		{"effects on, saver off", true, false, false},
		{"effects off, saver off", false, false, true},
		{"effects on, saver on", true, true, true},
		{"effects off, saver on", false, true, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseReducedTransparency(tc.transparencyEnabled, tc.energySaver); got != tc.want {
				t.Errorf("ParseReducedTransparency(%v, %v) = %v, want %v",
					tc.transparencyEnabled, tc.energySaver, got, tc.want)
			}
		})
	}
}

func TestBackdropMaterialDwmValue(t *testing.T) {
	tests := []struct {
		name     string
		material uint8
		wantVal  int32
		wantOK   bool
	}{
		{"auto falls back to semantic mapping", 0, 0, false},
		{"mica", 1, dwmsbtMainWindow, true},
		{"mica alt", 2, dwmsbtTabbedWindow, true},
		{"acrylic", 3, dwmsbtTransientWindow, true},
		{"unknown override ignored", 99, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			val, ok := BackdropMaterialDwmValue(tc.material)
			if ok != tc.wantOK || val != tc.wantVal {
				t.Errorf("BackdropMaterialDwmValue(%d) = (%d, %v), want (%d, %v)",
					tc.material, val, ok, tc.wantVal, tc.wantOK)
			}
		})
	}
}

func TestResolveBackdropDwmValue(t *testing.T) {
	tests := []struct {
		name       string
		backdrop   theme.Backdrop
		override   uint8
		wantVal    int32
		wantEnable bool
	}{
		{
			name:       "none ignores material override",
			backdrop:   theme.BackdropOpaque,
			override:   1,
			wantVal:    dwmsbtNone,
			wantEnable: false,
		},
		{
			name:       "none ignores acrylic override",
			backdrop:   theme.BackdropOpaque,
			override:   3,
			wantVal:    dwmsbtNone,
			wantEnable: false,
		},
		{
			name:       "none with auto override",
			backdrop:   theme.BackdropOpaque,
			override:   0,
			wantVal:    dwmsbtNone,
			wantEnable: false,
		},
		{
			name:       "window with auto override uses semantic mapping",
			backdrop:   theme.BackdropWindow,
			override:   0,
			wantVal:    dwmsbtMainWindow,
			wantEnable: true,
		},
		{
			name:       "window with acrylic override",
			backdrop:   theme.BackdropWindow,
			override:   3,
			wantVal:    dwmsbtTransientWindow,
			wantEnable: true,
		},
		{
			name:       "panel with unknown override falls back to semantic mapping",
			backdrop:   theme.BackdropPanel,
			override:   99,
			wantVal:    dwmsbtTransientWindow,
			wantEnable: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			val, enabled := ResolveBackdropDwmValue(tc.backdrop, tc.override)
			if val != tc.wantVal || enabled != tc.wantEnable {
				t.Errorf("ResolveBackdropDwmValue(%v, %d) = (%d, %v), want (%d, %v)",
					tc.backdrop, tc.override, val, enabled, tc.wantVal, tc.wantEnable)
			}
		})
	}
}
