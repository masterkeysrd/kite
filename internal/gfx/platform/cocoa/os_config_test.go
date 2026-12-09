package cocoa

import (
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func TestWantsMacOSTransparentSurface(t *testing.T) {
	tests := []struct {
		name string
		opts contract.WindowOptions
		want bool
	}{
		{"transparent unset stays opaque", contract.WindowOptions{}, false},
		{"transparent on standard titled window", contract.WindowOptions{Transparent: true}, true},
		{"transparent frameless", contract.WindowOptions{Transparent: true, Frameless: true}, true},
		{"transparent panel", contract.WindowOptions{Transparent: true, Role: contract.WindowRolePanel}, true},
		{"transparent custom titlebar", contract.WindowOptions{Transparent: true, TitleBarStyle: contract.TitleBarCustom}, true},
		{"custom titlebar without transparent stays opaque", contract.WindowOptions{TitleBarStyle: contract.TitleBarCustom}, false},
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
		pref      contract.MacOSBackdropMaterial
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
			pref:     contract.MacOSBackdropAuto,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialUnderWindowBackground,
			wantOK:   true,
		},
		{
			name:     "auto with none backdrop is unsupported",
			pref:     contract.MacOSBackdropAuto,
			backdrop: theme.BackdropNone,
			wantOK:   false,
		},
		{
			name:      "auto panel defaults to liquid glass on macOS 26",
			pref:      contract.MacOSBackdropAuto,
			backdrop:  theme.BackdropPanel,
			isPanel:   true,
			glass:     true,
			wantGlass: true,
			wantStyle: nsGlassEffectStyleRegular,
			wantOK:    true,
		},
		{
			name:     "auto panel falls back to vibrancy below macOS 26",
			pref:     contract.MacOSBackdropAuto,
			backdrop: theme.BackdropPanel,
			isPanel:  true,
			glass:    false,
			wantMat:  nsVisualEffectMaterialPopover,
			wantOK:   true,
		},
		{
			name:      "liquid glass on macOS 26",
			pref:      contract.MacOSBackdropLiquidGlass,
			backdrop:  theme.BackdropWindow,
			glass:     true,
			wantGlass: true,
			wantStyle: nsGlassEffectStyleRegular,
			wantOK:    true,
		},
		{
			name:      "liquid glass clear on macOS 26",
			pref:      contract.MacOSBackdropLiquidGlassClear,
			backdrop:  theme.BackdropPanel,
			glass:     true,
			wantGlass: true,
			wantStyle: nsGlassEffectStyleClear,
			wantOK:    true,
		},
		{
			name:     "liquid glass falls back to vibrancy below macOS 26",
			pref:     contract.MacOSBackdropLiquidGlass,
			backdrop: theme.BackdropPanel,
			glass:    false,
			wantMat:  nsVisualEffectMaterialPopover,
			wantOK:   true,
		},
		{
			name:     "under window background override",
			pref:     contract.MacOSBackdropUnderWindowBackground,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialUnderWindowBackground,
			wantOK:   true,
		},
		{
			name:     "sidebar override",
			pref:     contract.MacOSBackdropSidebar,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialSidebar,
			wantOK:   true,
		},
		{
			name:     "popover override",
			pref:     contract.MacOSBackdropPopover,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialPopover,
			wantOK:   true,
		},
		{
			name:     "hud window override",
			pref:     contract.MacOSBackdropHUDWindow,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialHUDWindow,
			wantOK:   true,
		},
		{
			name:     "unknown override is unsupported",
			pref:     contract.MacOSBackdropMaterial(99),
			backdrop: theme.BackdropWindow,
			wantOK:   false,
		},
		{
			name:     "none backdrop clears even with glass override",
			pref:     contract.MacOSBackdropLiquidGlass,
			backdrop: theme.BackdropNone,
			glass:    true,
			wantOK:   false,
		},
		{
			name:     "none backdrop clears even with material override",
			pref:     contract.MacOSBackdropSidebar,
			backdrop: theme.BackdropNone,
			wantOK:   false,
		},
		{
			name:     "none backdrop clears even for glass panel",
			pref:     contract.MacOSBackdropAuto,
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
