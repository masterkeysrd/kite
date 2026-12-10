package x11

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestWindowCompiledCaps(t *testing.T) {
	want := platform.CapAppMenu | platform.CapPanel | platform.CapScreenCoords | platform.CapTheme | platform.CapBackdrop | platform.CapTransparentSurface | platform.CapOpacity | platform.CapTitleBar | platform.CapWindowControls |
		platform.CapWindowSize | platform.CapWindowPosition | platform.CapDisplay |
		platform.CapAlwaysOnTop | platform.CapFullscreen | platform.CapWindowState |
		platform.CapActivation
	if got := platform.AssertedCaps((*Window)(nil)); got != want {
		t.Fatalf("compiled caps = %v, want %v", got, want)
	}
}
