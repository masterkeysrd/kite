//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestWindowCompiledCaps(t *testing.T) {
	want := backend.CapAppMenu | backend.CapPanel | backend.CapScreenCoords | backend.CapTheme | backend.CapBackdrop | backend.CapTransparentSurface | backend.CapOpacity | backend.CapTitleBar | backend.CapWindowControls |
		backend.CapWindowSize | backend.CapWindowPosition | backend.CapDisplay |
		backend.CapAlwaysOnTop | backend.CapFullscreen | backend.CapWindowState |
		backend.CapActivation
	if got := backend.AssertedCaps((*Window)(nil)); got != want {
		t.Fatalf("compiled caps = %v, want %v", got, want)
	}
}
