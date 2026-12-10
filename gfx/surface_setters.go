package gfx

import (
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
)

// SetBackdrop requests a native backdrop material, or [BackdropNone] for an
// opaque surface. The change goes through the same validation and fallbacks
// as the config: where the backend has no backdrop support the surface stays
// opaque and a warning is recorded (see [App.ResolvedConfig]), and an unknown
// value is ignored with a warning. The backdrop in effect is
// [WindowState.Backdrop].
//
// It may be called from any goroutine; the change is applied on the platform
// thread.
func (s *surface) SetBackdrop(b Backdrop) {
	spec := s.liveSpec()
	spec.Backdrop = b
	res, ok := s.resolveLive("Backdrop", spec)
	if !ok {
		return
	}
	s.mu.Lock()
	s.opts.Backdrop = b
	s.mu.Unlock()
	s.post(func() {
		s.eng.SetBackdrop(res.Backdrop)
		s.notify()
	})
}

// SetColorSchemePreference overrides the OS appearance for this surface and
// synchronizes its native chrome. An unknown preference is ignored and
// recorded as a warning. It may be called from any goroutine.
func (s *surface) SetColorSchemePreference(pref Preference) {
	spec := s.liveSpec()
	spec.ColorSchemePreference = pref
	if res, ok := s.resolveLive("ColorSchemePreference", spec); ok {
		s.applyColorSchemePreference(res.ColorSchemePreference)
	}
}

func (s *surface) applyColorSchemePreference(pref Preference) {
	s.mu.Lock()
	s.opts.ColorSchemePreference = pref
	s.mu.Unlock()
	s.post(func() {
		s.eng.SetColorSchemePreference(pref)
		s.notify()
	})
}

// SetOpacity sets the whole-window opacity, clamped to [0, 1]. The OS applies
// it natively where supported (NSWindow.setAlphaValue:, WS_EX_LAYERED,
// _NET_WINDOW_OPACITY, canvas.style.opacity); otherwise the engine fades the
// rendered scene client-side and records a warning. The value in effect is
// [WindowState.Opacity].
//
// NaN is invalid: it is ignored and recorded as a warning (see
// [App.ResolvedConfig]). It may be called from any goroutine.
func (s *surface) SetOpacity(opacity float32) {
	spec := s.liveSpec()
	spec.Opacity = host.ClampOpacity(opacity)
	res, ok := s.resolveLive("Opacity", spec)
	if !ok {
		return
	}
	s.mu.Lock()
	s.opacity, s.opacitySet = res.Opacity, true
	s.mu.Unlock()
	s.post(func() {
		engine.SetOpacity(s.eng, res.Opacity)
		s.notify()
	})
}
