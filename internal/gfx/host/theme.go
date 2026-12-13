package host

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/render"
)

// ThemeHost receives app-level color-scheme preference changes from an [Window]
// so the hosting native window or multi-surface app can synchronize native
// chrome and backdrop tinting (e.g. NSWindow.setAppearance:, DWM dark mode,
// Wayland CSD titlebars).
type ThemeHost interface {
	SetColorSchemePreference(pref theme.Preference)
}

// ConfigureThemeHost wires host to receive app-level color-scheme preference
// updates from e. This package-level helper keeps host plumbing off [Window]'s
// public API surface.
func ConfigureThemeHost(e *Window, host ThemeHost) {
	if e == nil {
		return
	}
	e.themeMu.Lock()
	e.themeHost = host
	e.themeMu.Unlock()
}

// BackdropHost receives runtime backdrop material changes from an [Window]
// so the hosting native window or panel can switch or disable its native
// translucent material (e.g. NSVisualEffectView, DWM/DirectComposition, KDE blur).
//
// SetBackdrop returns at once. The host reports what the window actually did
// with [Window.SetBackdropActive], from the engine's loop.
type BackdropHost interface {
	SetBackdrop(b theme.Backdrop)
}

// ConfigureBackdropHost wires host to receive runtime backdrop changes from e.
func ConfigureBackdropHost(e *Window, host BackdropHost) {
	if e == nil {
		return
	}
	e.themeMu.Lock()
	e.backdropHost = host
	e.themeMu.Unlock()
}

// SyncInitialTheme initializes e's OS theme snapshot and backdrop activation
// from a native window before the first frame is presented, notifying any
// mounted listeners (such as UseTheme, UseColorScheme, UseBackdrop, and
// UseBackdropActive) when the native values differ from the engine's
// pre-window defaults.
func SyncInitialTheme(e *Window, t theme.Theme, backdropActive bool) {
	if e == nil {
		return
	}
	e.themeMu.Lock()
	prev := e.theme
	prevBackdrop := e.backdropActive
	prevEffective := e.effectiveBackdropLocked()
	next := prev.WithSystem(t)
	e.theme = next
	e.options.ColorScheme = next.Scheme
	e.backdropActive = backdropActive
	nextEffective := e.effectiveBackdropLocked()
	e.themeMu.Unlock()

	e.syncCanvas()

	themeChanged := !prev.Equal(next)
	schemeChanged := prev.Scheme != next.Scheme
	backdropChanged := prevBackdrop != backdropActive || prevEffective != nextEffective

	if schemeChanged || themeChanged || backdropChanged {
		e.tree.InvalidateMediaStyles()
	}
	if themeChanged {
		e.deliverFacts(&input.RawTheme{Theme: next})
	}
	if backdropChanged {
		e.tree.MarkDirty(render.DirtyPaint)
		e.deliverFacts(&input.RawBackdrop{Active: backdropActive, Material: nextEffective})
	}
	if themeChanged || backdropChanged {
		e.notifyState()
		e.RequestFrame()
	}
}

// canvasColor returns the theme's canvas color for scheme: the color an opaque
// window shows wherever the root element has no background.
func canvasColor(scheme theme.Scheme) backend.Color {
	if scheme == theme.SchemeDark {
		return backend.RGBA8(0x0e, 0x1a, 0x1f, 0xff)
	}
	return backend.RGBA8(0xed, 0xf3, 0xf5, 0xff)
}

func (e *Window) effectiveBackdropLocked() theme.Backdrop {
	if !e.backdropActive {
		return theme.BackdropOpaque
	}
	return e.backdrop
}

// syncCanvas gives the painter the theme canvas color of an opaque window, or
// a transparent one when something shows through the window (any effective
// backdrop other than [theme.BackdropOpaque]).
func (e *Window) syncCanvas() {
	e.themeMu.RLock()
	seeThrough := e.effectiveBackdropLocked() != theme.BackdropOpaque
	scheme := e.theme.Scheme
	e.themeMu.RUnlock()

	var c backend.Color
	if !seeThrough {
		c = canvasColor(scheme)
	}
	if e.painter != nil {
		e.painter.SetCanvasColor(c)
	}
	if target, ok := e.target.(interface{ SetCanvasColor(backend.Color) }); ok {
		target.SetCanvasColor(c)
	}
}

// Theme returns the engine's current resolved OS theme snapshot, including the
// app's color-scheme preference, effective scheme, accent color, and
// accessibility flags.
func (e *Window) Theme() theme.Theme {
	e.themeMu.RLock()
	defer e.themeMu.RUnlock()
	return e.theme
}

// Backdrop returns the engine's configured [theme.Backdrop] preference.
func (e *Window) Backdrop() theme.Backdrop {
	e.themeMu.RLock()
	defer e.themeMu.RUnlock()
	return e.backdrop
}

// EffectiveBackdrop returns the active native backdrop material, or
// [theme.BackdropOpaque] when no native backdrop is currently active.
func (e *Window) EffectiveBackdrop() theme.Backdrop {
	e.themeMu.RLock()
	defer e.themeMu.RUnlock()
	return e.effectiveBackdropLocked()
}

// BackdropActive reports whether the host's native translucent backdrop is
// currently active for this engine's surface.
func (e *Window) BackdropActive() bool {
	e.themeMu.RLock()
	defer e.themeMu.RUnlock()
	return e.backdropActive
}

// MaterialActive reports whether a native material (Panel, Window or Sidebar)
// is currently showing behind the surface. Chrome clears its background only
// then: on a [theme.BackdropTransparent] surface nothing would fill it.
func (e *Window) MaterialActive() bool {
	e.themeMu.RLock()
	defer e.themeMu.RUnlock()
	b := e.effectiveBackdropLocked()
	return b != theme.BackdropOpaque && b != theme.BackdropTransparent
}

// SetBackdrop requests a live change to the surface's native backdrop material
// ([theme.BackdropTransparent] for a see-through one, or [theme.BackdropOpaque]
// to return to an opaque surface), updates the canvas and
// backdrop-dependent @media rules, and dispatches
// [theme.BackdropEvent] when the effective backdrop changes.
//
// The native window applies the material without the engine waiting for it.
// Whether a translucent backdrop became active is [Window.BackdropActive],
// updated through [Window.SetBackdropActive] when the window reports. Without
// a host, or for [theme.BackdropOpaque], no backdrop is active.
func (e *Window) SetBackdrop(b theme.Backdrop) {
	e.themeMu.Lock()
	prevActive := e.backdropActive
	prevEffective := e.effectiveBackdropLocked()
	host := e.backdropHost
	e.backdrop = b
	active := prevActive
	if host == nil || b == theme.BackdropOpaque {
		active = false
	}
	e.backdropActive = active
	nextEffective := e.effectiveBackdropLocked()
	e.themeMu.Unlock()

	e.syncCanvas()
	if prevActive != active || prevEffective != nextEffective {
		e.tree.InvalidateMediaStyles()
		e.tree.MarkDirty(render.DirtyPaint)
		e.deliverFacts(&input.RawBackdrop{Active: active, Material: nextEffective})
		e.notifyState()
		e.RequestFrame()
	}
	if host != nil {
		host.SetBackdrop(b)
	}
}

// SetTheme replaces the engine's theme snapshot (recomputing effective Scheme
// from Preference and SystemScheme), invalidates media rules if the effective
// scheme changed, and dispatches [theme.ChangeEvent] (plus
// [event.ColorSchemeEvent] on scheme change).
func (e *Window) SetTheme(t theme.Theme) {
	next := t.Normalized()
	e.themeMu.RLock()
	prevPref := e.theme.Preference
	host := e.themeHost
	e.themeMu.RUnlock()
	if host != nil && next.Preference != prevPref {
		host.SetColorSchemePreference(next.Preference)
	}
	e.applyTheme(next)
}

// SetColorSchemePreference updates the app-level color-scheme override
// (System, Light, or Dark), synchronizes native window chrome when hosted,
// restyles media-dependent nodes when the effective scheme changes, and
// dispatches theme and color-scheme change events.
func (e *Window) SetColorSchemePreference(pref theme.Preference) {
	e.themeMu.RLock()
	cur := e.theme
	host := e.themeHost
	e.themeMu.RUnlock()

	next := cur.WithPreference(pref)
	if host != nil && pref != cur.Preference {
		host.SetColorSchemePreference(pref)
	}
	e.applyTheme(next)
}

// SetBackdropActive updates whether a native translucent backdrop is currently
// active, updates the canvas, invalidates backdrop-dependent @media styles, and
// dispatches [theme.BackdropEvent] when the state changes.
func (e *Window) SetBackdropActive(active bool) {
	e.themeMu.Lock()
	if e.backdropActive == active {
		e.themeMu.Unlock()
		return
	}
	e.backdropActive = active
	effective := e.effectiveBackdropLocked()
	e.themeMu.Unlock()

	e.syncCanvas()
	e.tree.InvalidateMediaStyles()
	e.tree.MarkDirty(render.DirtyPaint)
	e.deliverFacts(&input.RawBackdrop{Active: active, Material: effective})
	e.notifyState()
	e.RequestFrame()
}

func (e *Window) applySystemTheme(sys theme.Theme) {
	e.themeMu.RLock()
	cur := e.theme
	e.themeMu.RUnlock()
	e.applyTheme(cur.WithSystem(sys))
}

func (e *Window) applySystemColorScheme(scheme event.ColorScheme) {
	e.themeMu.RLock()
	cur := e.theme
	e.themeMu.RUnlock()
	next := cur
	next.SystemScheme = scheme
	next.Scheme = next.Preference.Resolve(scheme)
	e.applyTheme(next)
}

func (e *Window) applyTheme(next theme.Theme) {
	e.themeMu.Lock()
	prev := e.theme
	if prev.Equal(next) {
		e.themeMu.Unlock()
		return
	}
	e.theme = next
	e.options.ColorScheme = next.Scheme
	e.themeMu.Unlock()

	schemeChanged := prev.Scheme != next.Scheme
	transparencyChanged := prev.ReducedTransparency != next.ReducedTransparency
	if schemeChanged || transparencyChanged {
		e.syncCanvas()
		e.tree.InvalidateMediaStyles()
	}
	e.deliverFacts(&input.RawTheme{Theme: next})
	e.notifyState()
	e.RequestFrame()
}
