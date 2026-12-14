package web

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestWindowCompiledCaps(t *testing.T) {
	want := backend.CapTheme | backend.CapBackdrop | backend.CapOpacity
	if got := new(Window).Capabilities(); got != want {
		t.Fatalf("compiled caps = %v, want %v", got, want)
	}
}
