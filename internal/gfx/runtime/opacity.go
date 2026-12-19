package runtime

// OpacityDriver holds the callbacks that wire a [Window] to
// a native whole-window fade target.
type OpacityDriver struct {
	// OnSetTransparency asks the driver to apply the fade natively and returns
	// at once. The driver calls applied, from any goroutine, with whether the OS
	// handled the fade; when it did not, the engine fades the scene
	// client-side through a root layer. Until then the engine assumes the OS
	// handles it. The value is on the scale of gfx/backend: 0 is fully visible
	// and 1 is invisible, the inverse of the CSS-style opacity the engine's
	// API takes.
	OnSetTransparency func(transparency float32, applied func(native bool))
}

// ConfigureOpacityDriver wires driver to receive whole-window fade updates from
// e. This package-level helper keeps driver plumbing off [Window]'s public API
// surface.
func ConfigureOpacityDriver(e *Window, driver *OpacityDriver) {
	if e == nil {
		return
	}
	e.opacityMu.Lock()
	if driver == nil {
		e.opacityDriver = OpacityDriver{}
	} else {
		e.opacityDriver = *driver
	}
	e.opacityMu.Unlock()
}

// Opacity returns e's current whole-window opacity in [0, 1].
func Opacity(e *Window) float32 {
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
func (e *Window) currentOpacityLocked() float32 {
	if !e.opacitySet && e.opacity == 0 {
		return 1
	}
	return e.opacity
}

// Opacity returns the engine's current whole-window opacity in [0, 1],
// matching the [Window.Backdrop] pattern for per-surface visual state.
func (e *Window) Opacity() float32 {
	return Opacity(e)
}

// SetOpacity updates the engine's whole-window opacity (clamped to [0, 1])
// and reports a state change when the effective opacity changes, matching the
// [Window.SetBackdrop] pattern for runtime visual state.
func (e *Window) SetOpacity(opacity float32) {
	SetOpacity(e, opacity)
}

// ClientOpacityActive reports whether e is fading the whole window
// client-side (through a root layer) because the OS could not apply the fade
// natively.
func ClientOpacityActive(e *Window) bool {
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

// SetOpacity updates e's whole-window opacity, clamped to [0, 1]. When a driver
// [OpacityDriver.OnSetTransparency] is bound the OS is asked to apply the fade
// without waiting; if it reports that it cannot, the engine fades the scene
// through a root layer then. Without a driver the engine always fades the scene.
// Reports a state change and requests a frame when the effective opacity
// changes.
func SetOpacity(e *Window, opacity float32) {
	if e == nil {
		return
	}
	clamped := clampOpacity(opacity)
	transparency := TransparencyOf(clamped)

	e.opacityMu.Lock()
	prev := e.currentOpacityLocked()
	hostFn := e.opacityDriver.OnSetTransparency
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
func (e *Window) applyNativeFade(opacity float32, native bool) {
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
// client-side fallback, used when a driver detaches its fade target.
func ResetOpacity(e *Window) {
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
