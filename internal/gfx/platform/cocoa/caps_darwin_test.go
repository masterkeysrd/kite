package cocoa

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestWindowCompiledCaps(t *testing.T) {
	want := backend.CapIME | backend.CapAppMenu | backend.CapContextMenu |
		backend.CapPanel | backend.CapScreenCoords | backend.CapTheme |
		backend.CapBackdrop | backend.CapOpacity |
		backend.CapTitleBar | backend.CapWindowControls | backend.CapOverlayControls |
		backend.CapWindowSize | backend.CapWindowPosition | backend.CapDisplay |
		backend.CapAlwaysOnTop | backend.CapFullscreen | backend.CapWindowState |
		backend.CapActivation | backend.CapOutboundDrag | backend.CapAccessibility
	if got := new(Window).Capabilities(); got != want {
		t.Fatalf("compiled caps = %v, want %v", got, want)
	}
}
