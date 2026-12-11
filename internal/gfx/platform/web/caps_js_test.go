package web

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestWindowCompiledCaps(t *testing.T) {
	want := backend.CapTheme | backend.CapDisplay | backend.CapOverlayControls |
		backend.CapBackdrop | backend.CapOpacity
	if got := backend.AssertedCaps((*Window)(nil)); got != want {
		t.Fatalf("compiled caps = %v, want %v", got, want)
	}
}
