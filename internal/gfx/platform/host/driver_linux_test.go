package host

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

type stubWaylandWindow struct {
	backend.Window
	display, surface uintptr
}

func (w stubWaylandWindow) WaylandSurface() (uintptr, uintptr) { return w.display, w.surface }

type stubX11Window struct {
	backend.Window
	display, window uintptr
}

func (w stubX11Window) X11Surface() (uintptr, uintptr) { return w.display, w.window }

type stubUnsupportedWindow struct{ backend.Window }

func TestNewDriverLinuxSelection(t *testing.T) {
	_, err := NewDriver(stubWaylandWindow{}, DriverSettings{})
	if err == nil || !strings.Contains(err.Error(), "Wayland") {
		t.Fatalf("stubWaylandWindow(0,0) err = %v, want Wayland error", err)
	}
	_, err = NewDriver(stubX11Window{}, DriverSettings{})
	if err == nil || !strings.Contains(err.Error(), "X11") {
		t.Fatalf("stubX11Window(0,0) err = %v, want X11 error", err)
	}
	if _, err := NewDriver(stubUnsupportedWindow{}, DriverSettings{}); err == nil {
		t.Fatal("expected error for unsupported Linux window")
	}
}
