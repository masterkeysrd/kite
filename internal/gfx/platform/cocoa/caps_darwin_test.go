package cocoa

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestWindowCompiledCaps(t *testing.T) {
	want := platform.CapIME | platform.CapAppMenu | platform.CapContextMenu |
		platform.CapPanel | platform.CapScreenCoords | platform.CapTheme |
		platform.CapBackdrop | platform.CapTransparentSurface | platform.CapOpacity |
		platform.CapTitleBar | platform.CapWindowControls | platform.CapOverlayControls |
		platform.CapWindowSize | platform.CapWindowPosition | platform.CapDisplay |
		platform.CapAlwaysOnTop | platform.CapFullscreen | platform.CapWindowState |
		platform.CapActivation
	if got := platform.AssertedCaps((*Window)(nil)); got != want {
		t.Fatalf("compiled caps = %v, want %v", got, want)
	}
}
