package cocoa

import (
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestWantsMacOSTransparentSurface(t *testing.T) {
	tests := []struct {
		name string
		opts platform.WindowOptions
		want bool
	}{
		{"transparent unset stays opaque", platform.WindowOptions{}, false},
		{"transparent on standard titled window", platform.WindowOptions{Transparent: true}, true},
		{"transparent frameless", platform.WindowOptions{Transparent: true, Frameless: true}, true},
		{"transparent panel", platform.WindowOptions{Transparent: true, Role: platform.WindowRolePanel}, true},
		{"transparent custom titlebar", platform.WindowOptions{Transparent: true, TitleBarStyle: platform.TitleBarCustom}, true},
		{"custom titlebar without transparent stays opaque", platform.WindowOptions{TitleBarStyle: platform.TitleBarCustom}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := wantsMacOSTransparentSurface(tc.opts); got != tc.want {
				t.Errorf("wantsMacOSTransparentSurface(%+v) = %v, want %v", tc.opts, got, tc.want)
			}
		})
	}
}

func TestResolveMacOSBackdropMaterial(t *testing.T) {
	tests := []struct {
		name      string
		pref      platform.MacOSBackdropMaterial
		backdrop  theme.Backdrop
		isPanel   bool
		glass     bool
		wantGlass bool
		wantMat   int
		wantStyle int
		wantOK    bool
	}{
		{
			name:     "auto maps semantic backdrop",
			pref:     platform.MacOSBackdropAuto,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialUnderWindowBackground,
			wantOK:   true,
		},
		{
			name:     "auto with none backdrop is unsupported",
			pref:     platform.MacOSBackdropAuto,
			backdrop: theme.BackdropNone,
			wantOK:   false,
		},
		{
			name:      "auto panel defaults to liquid glass on macOS 26",
			pref:      platform.MacOSBackdropAuto,
			backdrop:  theme.BackdropPanel,
			isPanel:   true,
			glass:     true,
			wantGlass: true,
			wantStyle: nsGlassEffectStyleRegular,
			wantOK:    true,
		},
		{
			name:     "auto panel falls back to vibrancy below macOS 26",
			pref:     platform.MacOSBackdropAuto,
			backdrop: theme.BackdropPanel,
			isPanel:  true,
			glass:    false,
			wantMat:  nsVisualEffectMaterialPopover,
			wantOK:   true,
		},
		{
			name:      "liquid glass on macOS 26",
			pref:      platform.MacOSBackdropLiquidGlass,
			backdrop:  theme.BackdropWindow,
			glass:     true,
			wantGlass: true,
			wantStyle: nsGlassEffectStyleRegular,
			wantOK:    true,
		},
		{
			name:      "liquid glass clear on macOS 26",
			pref:      platform.MacOSBackdropLiquidGlassClear,
			backdrop:  theme.BackdropPanel,
			glass:     true,
			wantGlass: true,
			wantStyle: nsGlassEffectStyleClear,
			wantOK:    true,
		},
		{
			name:     "liquid glass falls back to vibrancy below macOS 26",
			pref:     platform.MacOSBackdropLiquidGlass,
			backdrop: theme.BackdropPanel,
			glass:    false,
			wantMat:  nsVisualEffectMaterialPopover,
			wantOK:   true,
		},
		{
			name:     "under window background override",
			pref:     platform.MacOSBackdropUnderWindowBackground,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialUnderWindowBackground,
			wantOK:   true,
		},
		{
			name:     "sidebar override",
			pref:     platform.MacOSBackdropSidebar,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialSidebar,
			wantOK:   true,
		},
		{
			name:     "popover override",
			pref:     platform.MacOSBackdropPopover,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialPopover,
			wantOK:   true,
		},
		{
			name:     "hud window override",
			pref:     platform.MacOSBackdropHUDWindow,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialHUDWindow,
			wantOK:   true,
		},
		{
			name:     "unknown override is unsupported",
			pref:     platform.MacOSBackdropMaterial(99),
			backdrop: theme.BackdropWindow,
			wantOK:   false,
		},
		{
			name:     "none backdrop clears even with glass override",
			pref:     platform.MacOSBackdropLiquidGlass,
			backdrop: theme.BackdropNone,
			glass:    true,
			wantOK:   false,
		},
		{
			name:     "none backdrop clears even with material override",
			pref:     platform.MacOSBackdropSidebar,
			backdrop: theme.BackdropNone,
			wantOK:   false,
		},
		{
			name:     "none backdrop clears even for glass panel",
			pref:     platform.MacOSBackdropAuto,
			backdrop: theme.BackdropNone,
			isPanel:  true,
			glass:    true,
			wantOK:   false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := resolveMacOSBackdropMaterial(tc.pref, tc.backdrop, tc.isPanel, tc.glass)
			if ok != tc.wantOK {
				t.Fatalf("resolveMacOSBackdropMaterial ok = %v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if got.glass != tc.wantGlass {
				t.Errorf("glass = %v, want %v", got.glass, tc.wantGlass)
			}
			if !tc.wantGlass && got.material != tc.wantMat {
				t.Errorf("material = %d, want %d", got.material, tc.wantMat)
			}
			if tc.wantGlass && got.style != tc.wantStyle {
				t.Errorf("style = %d, want %d", got.style, tc.wantStyle)
			}
		})
	}
}
