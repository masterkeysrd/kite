//go:build darwin

package cocoa

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/darwin/appkit"
)

func TestBackdropMaterialConstantsMatchAppKit(t *testing.T) {
	if nsVisualEffectMaterialPopover != appkit.VisualEffectMaterialPopover {
		t.Fatalf("popover = %d, want %d", nsVisualEffectMaterialPopover, appkit.VisualEffectMaterialPopover)
	}
	if nsVisualEffectMaterialSidebar != appkit.VisualEffectMaterialSidebar {
		t.Fatalf("sidebar = %d, want %d", nsVisualEffectMaterialSidebar, appkit.VisualEffectMaterialSidebar)
	}
	if nsVisualEffectMaterialUnderWindowBackground != appkit.VisualEffectMaterialUnderWindowBackground {
		t.Fatalf("underWindowBackground = %d, want %d", nsVisualEffectMaterialUnderWindowBackground, appkit.VisualEffectMaterialUnderWindowBackground)
	}
	// NSVisualEffectMaterialHUDWindow = 13 per <AppKit/NSVisualEffectView.h>.
	if nsVisualEffectMaterialHUDWindow != 13 {
		t.Fatalf("hudWindow = %d, want 13", nsVisualEffectMaterialHUDWindow)
	}
	if nsGlassEffectStyleRegular != appkit.GlassEffectStyleRegular {
		t.Fatalf("glass regular = %d, want %d", nsGlassEffectStyleRegular, appkit.GlassEffectStyleRegular)
	}
	if nsGlassEffectStyleClear != appkit.GlassEffectStyleClear {
		t.Fatalf("glass clear = %d, want %d", nsGlassEffectStyleClear, appkit.GlassEffectStyleClear)
	}
}
