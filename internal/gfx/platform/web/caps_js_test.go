package web

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestWindowCompiledCaps(t *testing.T) {
	want := platform.CapTheme | platform.CapBackdrop | platform.CapTransparentSurface | platform.CapOpacity
	if got := platform.AssertedCaps((*Window)(nil)); got != want {
		t.Fatalf("compiled caps = %v, want %v", got, want)
	}
}
