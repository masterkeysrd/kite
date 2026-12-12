package engine

// OpacityHost holds the internal host-side callbacks that wire an [Engine] to
// a native whole-window fade target.
type OpacityHost struct {
	// OnSetTransparency asks the host to apply the fade natively and returns
	// at once. The host calls applied, from any goroutine, with whether the OS
	// handled the fade; when it did not, the engine fades the scene
	// client-side through a root layer. Until then the engine assumes the OS
	// handles it. The value is on the scale of gfx/backend: 0 is fully visible
	// and 1 is invisible, the inverse of the CSS-style opacity the engine's
	// API takes.
	OnSetTransparency func(transparency float32, applied func(native bool))
}

// ConfigureOpacityHost wires host to receive whole-window fade updates from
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
// and reports a state change when the effective opacity changes, matching the
// [Engine.SetBackdrop] pattern for runtime visual state.
func (e *Engine) SetOpacity(opacity float32) {
	SetOpacity(e, opacity)
}

// ClientOpacityActive reports whether e is fading the whole window
// client-side (through a root layer) because the OS could not apply the fade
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

// TransparencyOf converts a CSS-style opacity to the transparency scale of
// gfx/backend, where 0 is fully visible and 1 is invisible. The opacity is
// clamped to [0, 1] first and NaN is fully opaque. This is the one place the
// two scales meet: the engine's API, like the gfx config, speaks opacity and
// everything below it speaks transparency.
func TransparencyOf(opacity float32) float32 { return 1 - clampOpacity(opacity) }

// SetOpacity updates e's whole-window opacity, clamped to [0, 1]. When a host
// [OpacityHost.OnSetTransparency] is bound the OS is asked to apply the fade
// without waiting; if it reports that it cannot, the engine fades the scene
// through a root layer then. Without a host the engine always fades the scene.
// Reports a state change and requests a frame when the effective opacity
// changes.
func SetOpacity(e *Engine, opacity float32) {
	if e == nil {
		return
	}
	clamped := clampOpacity(opacity)
	transparency := TransparencyOf(clamped)

	e.opacityMu.Lock()
	prev := e.currentOpacityLocked()
	hostFn := e.opacityHost.OnSetTransparency
	e.opacity = clamped
	e.opacitySet = true
	e.clientOpacity = hostFn == nil && clamped < 1
	e.opacityMu.Unlock()

	if e.painter != nil {
		if hostFn != nil {
			e.painter.SetSceneTransparency(0)
		} else {
			e.painter.SetSceneTransparency(transparency)
		}
	}

	if prev != clamped && !e.IsClosed() {
		e.notifyState()
		e.RequestFrame()
	}
	if hostFn != nil {
		hostFn(transparency, func(native bool) {
			e.PostMacro(func() { e.applyNativeFade(clamped, native) })
		})
	}
}

// applyNativeFade records whether the OS handled the fade of opacity. It
// ignores a report for an opacity that was replaced since. It runs on the
// engine's loop.
func (e *Engine) applyNativeFade(opacity float32, native bool) {
	e.opacityMu.Lock()
	if e.opacity != opacity || e.clientOpacity == (!native && opacity < 1) {
		e.opacityMu.Unlock()
		return
	}
	e.clientOpacity = !native && opacity < 1
	e.opacityMu.Unlock()
	if e.painter != nil {
		if native {
			e.painter.SetSceneTransparency(0)
		} else {
			e.painter.SetSceneTransparency(TransparencyOf(opacity))
		}
	}
	e.notifyState()
	e.RequestFrame()
}

// ResetOpacity restores e's opacity state to fully opaque with no
// client-side fallback, used when a host detaches its fade target.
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
		e.painter.SetSceneTransparency(0)
	}
}
