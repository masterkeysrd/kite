//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestWindowCompiledCaps(t *testing.T) {
	want := backend.CapIME | backend.CapAppMenu | backend.CapWindowMenu |
		backend.CapPanel | backend.CapChildPopupWindow | backend.CapTheme |
		backend.CapBackdrop | backend.CapOpacity |
		backend.CapTitleBar | backend.CapWindowControls | backend.CapWindowSize |
		backend.CapFullscreen | backend.CapWindowState | backend.CapActivation |
		backend.CapDisplay | backend.CapOverlayControls
	if got := backend.AssertedCaps((*Window)(nil)); got != want {
		t.Fatalf("compiled caps = %v, want %v", got, want)
	}
}
