package engine

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// EventOpacityChange is dispatched on the document when whole-window opacity
// changes so [gfx.UseWindowOpacity]-backed UI re-renders.
const EventOpacityChange event.EventType = "opacitychange"

// OpacityHost holds the internal host-side callbacks that wire an [Engine] to
// a native whole-window opacity target.
type OpacityHost struct {
	// OnSetOpacity applies opacity natively; returns true if the OS handled
	// it natively, or false to apply client-side scene opacity in Painter.
	OnSetOpacity func(opacity float32) bool
}

// ConfigureOpacityHost wires host to receive whole-window opacity updates from
// e. This package-level helper keeps host plumbing off [Engine]'s public API
// surface.
func ConfigureOpacityHost(e *Engine, host *OpacityHost) {
	if e == nil {
		return
	}
	e.opacityMu.Lock()
	if host == nil {
		e.opacityHost = OpacityHost{}
	} else {
		e.opacityHost = *host
	}
	e.opacityMu.Unlock()
}

// Opacity returns e's current whole-window opacity in [0, 1].
func Opacity(e *Engine) float32 {
	if e == nil {
		return 1
	}
	e.opacityMu.RLock()
	defer e.opacityMu.RUnlock()
	return e.currentOpacityLocked()
}

// currentOpacityLocked returns e's runtime opacity, defaulting an unset
// zero-value to fully opaque (1.0). An explicit SetOpacity(0) is preserved,
// unlike [resolveInitialOpacity] which is reserved for initial config values.
func (e *Engine) currentOpacityLocked() float32 {
	if !e.opacitySet && e.opacity == 0 {
		return 1
	}
	return e.opacity
}

// Opacity returns the engine's current whole-window opacity in [0, 1],
// matching the [Engine.Backdrop] pattern for per-surface visual state.
func (e *Engine) Opacity() float32 {
	return Opacity(e)
}

// SetOpacity updates the engine's whole-window opacity (clamped to [0, 1])
// and dispatches [EventOpacityChange] when the effective opacity changes,
// matching the [Engine.SetBackdrop] pattern for runtime visual state.
func (e *Engine) SetOpacity(opacity float32) {
	SetOpacity(e, opacity)
}

// ClientOpacityActive reports whether e is applying whole-window opacity
// client-side (scaling painted scene alpha) because the OS could not apply it
// natively.
func ClientOpacityActive(e *Engine) bool {
	if e == nil {
		return false
	}
	e.opacityMu.RLock()
	defer e.opacityMu.RUnlock()
	return e.clientOpacity
}

// clampOpacity clamps a runtime opacity request to [0, 1].
func clampOpacity(v float32) float32 {
	if v != v {
		return 1
	}
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// SetOpacity updates e's whole-window opacity, clamped to [0, 1]. When a host
// [OpacityHost.OnSetOpacity] is bound and reports native handling, the OS owns
// the opacity; otherwise the engine applies client-side scene opacity (scaling
// the painter's fragment alpha and the clear color's alpha). Dispatches
// [EventOpacityChange] on e's document and requests a frame when the effective
// opacity changes.
func SetOpacity(e *Engine, opacity float32) {
	if e == nil {
		return
	}
	clamped := clampOpacity(opacity)

	e.opacityMu.Lock()
	prev := e.currentOpacityLocked()
	hostFn := e.opacityHost.OnSetOpacity
	e.opacityMu.Unlock()

	native := false
	if hostFn != nil {
		native = hostFn(clamped)
	}

	e.opacityMu.Lock()
	e.opacity = clamped
	e.opacitySet = true
	if native {
		e.clientOpacity = false
	} else {
		e.clientOpacity = clamped < 1
	}
	e.opacityMu.Unlock()

	if e.painter != nil {
		if native {
			e.painter.SetSceneOpacity(1)
		} else {
			e.painter.SetSceneOpacity(clamped)
		}
	}
	e.syncClearOpacity()

	if prev != clamped && !e.IsClosed() {
		e.deliver(e.doc, event.NewBaseEvent(EventOpacityChange, e.doc, false))
		e.RequestFrame()
	}
}

// syncClearOpacity restores or applies the scene clear color, scaling its
// alpha by the current client-side opacity so the window background fades with
// the scene. The unscaled base color is read from e.options.ClearColor (never
// the painter's already-scaled clear color) so repeated calls do not compound
// alpha and returning to opacity 1 restores the original clear color. The clear
// color is stored straight-alpha, so scaling only A preserves the hue.
func (e *Engine) syncClearOpacity() {
	e.opacityMu.RLock()
	opacity := e.currentOpacityLocked()
	client := e.clientOpacity
	e.opacityMu.RUnlock()
	if e.painter == nil {
		return
	}
	e.themeMu.RLock()
	c := e.options.ClearColor
	e.themeMu.RUnlock()
	base := gpu.RGBA8(c.R, c.G, c.B, c.A)
	if client && opacity < 1 {
		base.A *= opacity
	}
	e.painter.Scene.SetClearColor(base)
}

// ResetOpacity restores e's opacity state to fully opaque with no
// client-side fallback, used when a host detaches its opacity target.
func ResetOpacity(e *Engine) {
	if e == nil {
		return
	}
	e.opacityMu.Lock()
	e.opacity = 1
	e.opacitySet = true
	e.clientOpacity = false
	e.opacityMu.Unlock()
	if e.painter != nil {
		e.painter.SetSceneOpacity(1)
	}
	e.syncClearOpacity()
}
