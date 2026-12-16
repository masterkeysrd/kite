package resolve_test

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
)

func TestPopupSurfaceTrait(t *testing.T) {
	r := resolve.New(backend.Traits{PrefersPopupOverlays: true})
	for _, slot := range []resolve.PopupSurface{resolve.PopupSurfaceAuto, 255} {
		got := r.ResolvePopupSurface(backend.CapScreenCoords, slot, 0, 0)
		if got != resolve.PopupSurfaceOverlay {
			t.Errorf("slot %d: got %v, want overlay", slot, got)
		}
	}
	got := r.ResolvePopupSurface(backend.CapScreenCoords, 0, 0, resolve.PopupSurfaceWindow)
	if got != resolve.PopupSurfaceWindow {
		t.Errorf("explicit window lost to trait: %v", got)
	}
}

func TestPopupSurface(t *testing.T) {
	const window, overlay = resolve.PopupSurfaceWindow, resolve.PopupSurfaceOverlay
	for _, tc := range []struct {
		name                   string
		caps                   backend.Caps
		slot, owner, app, want resolve.PopupSurface
	}{
		{"web", 0, 0, 0, 0, overlay},
		{"unsupported", 0, window, 0, 0, overlay},
		{"child", backend.CapChildPopupWindow, 0, 0, 0, window},
		{"screen", backend.CapScreenCoords, 0, 0, 0, window},
		{"app", backend.CapScreenCoords, 0, 0, overlay, overlay},
		{"window", backend.CapScreenCoords, 0, window, overlay, window},
		{"slot", backend.CapScreenCoords, overlay, window, 0, overlay},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := resolve.New(backend.Traits{})
			if got := r.ResolvePopupSurface(tc.caps, tc.slot, tc.owner, tc.app); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
