package resolve

import "github.com/masterkeysrd/kite/gfx/backend"

// PopupSurface selects the destination of managed content.
type PopupSurface uint8

const (
	// PopupSurfaceAuto inherits a preference or follows the backend.
	PopupSurfaceAuto PopupSurface = iota
	// PopupSurfaceWindow requests a floating window.
	PopupSurfaceWindow
	// PopupSurfaceOverlay keeps content in the owning document.
	PopupSurfaceOverlay
)

// ResolvePopupSurface resolves a slot once at binding, from any goroutine.
func (h *Resolver) ResolvePopupSurface(
	caps backend.Caps,
	preference, window, app PopupSurface,
) PopupSurface {
	slot := PopupSurfaceAuto
	for _, p := range [...]PopupSurface{preference, window, app} {
		if p == PopupSurfaceAuto {
			continue
		}
		if p > PopupSurfaceOverlay {
			h.Warn("PopupSurface", "invalid popup surface; using auto")
			continue
		}
		slot = p
		break
	}
	if slot == PopupSurfaceOverlay || slot == PopupSurfaceAuto && h.traits.PrefersPopupOverlays {
		return PopupSurfaceOverlay
	}
	if caps.Has(backend.CapChildPopupWindow) || caps.Has(backend.CapScreenCoords) {
		return PopupSurfaceWindow
	}
	if slot == PopupSurfaceWindow {
		h.Warn("PopupSurface", "popup windows unavailable; using overlay")
	}
	return PopupSurfaceOverlay
}

// WarnPopupGrab records the shared light-dismiss fallback from any goroutine.
func (h *Resolver) WarnPopupGrab() {
	h.Warn("PopupConfig.Dismiss", "popup grab unavailable; using in-app light dismissal")
}
