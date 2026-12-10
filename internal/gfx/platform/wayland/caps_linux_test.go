package wayland

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestWindowCompiledCaps(t *testing.T) {
	want := platform.CapIME | platform.CapAppMenu | platform.CapWindowMenu | platform.CapPanel | platform.CapFrameSync | platform.CapChildPopups | platform.CapChildPopupWindow | platform.CapTheme | platform.CapBackdrop | platform.CapTransparentSurface | platform.CapOpacity | platform.CapTitleBar | platform.CapWindowControls | platform.CapWindowSize | platform.CapFullscreen | platform.CapWindowState | platform.CapActivation
	if got := platform.AssertedCaps((*Window)(nil)); got != want {
		t.Fatalf("compiled caps = %v, want %v", got, want)
	}
}
