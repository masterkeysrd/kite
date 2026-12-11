package cocoa

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestWindowCompiledCaps(t *testing.T) {
	want := backend.CapIME | backend.CapAppMenu | backend.CapContextMenu |
		backend.CapPanel | backend.CapScreenCoords | backend.CapTheme |
		backend.CapBackdrop | backend.CapTransparentSurface | backend.CapOpacity |
		backend.CapTitleBar | backend.CapWindowControls | backend.CapOverlayControls |
		backend.CapWindowSize | backend.CapWindowPosition | backend.CapDisplay |
		backend.CapAlwaysOnTop | backend.CapFullscreen | backend.CapWindowState |
		backend.CapActivation
	if got := backend.AssertedCaps((*Window)(nil)); got != want {
		t.Fatalf("compiled caps = %v, want %v", got, want)
	}
}
