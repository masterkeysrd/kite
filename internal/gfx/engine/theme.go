package engine

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/render"
)

// ThemeHost receives app-level color-scheme preference changes from an [Engine]
// so the hosting native window or multi-surface app can synchronize native
// chrome and backdrop tinting (e.g. NSWindow.setAppearance:, DWM dark mode,
// Wayland CSD titlebars).
type ThemeHost interface {
	SetColorSchemePreference(pref theme.Preference)
}

// ConfigureThemeHost wires host to receive app-level color-scheme preference
// updates from e. This package-level helper keeps host plumbing off [Engine]'s
// public API surface.
func ConfigureThemeHost(e *Engine, host ThemeHost) {
	if e == nil {
		return
	}
	e.themeMu.Lock()
	e.themeHost = host
	e.themeMu.Unlock()
}

// BackdropHost receives runtime backdrop material changes from an [Engine]
// so the hosting native window or panel can switch or disable its native
// translucent material (e.g. NSVisualEffectView, DWM/DirectComposition, KDE blur).
type BackdropHost interface {
	SetBackdrop(b theme.Backdrop) bool
}

// ConfigureBackdropHost wires host to receive runtime backdrop changes from e.
func ConfigureBackdropHost(e *Engine, host BackdropHost) {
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
func SyncInitialTheme(e *Engine, t theme.Theme, backdropActive bool) {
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

	e.syncAutoClearColor()

	themeChanged := !prev.Equal(next)
	schemeChanged := prev.Scheme != next.Scheme
	backdropChanged := prevBackdrop != backdropActive || prevEffective != nextEffective

	if schemeChanged || themeChanged || backdropChanged {
		e.tree.InvalidateMediaStyles()
	}
	if schemeChanged {
		e.deliver(e.doc, event.NewColorSchemeEvent(next.Scheme))
	}
	if themeChanged {
		e.deliver(e.doc, theme.NewChangeEvent(next))
	}
	if backdropChanged {
		e.tree.MarkDirty(render.DirtyPaint)
		e.deliver(e.doc, theme.NewBackdropEvent(backdropActive, nextEffective))
	}
	if themeChanged || backdropChanged {
		e.notifyState()
		e.RequestFrame()
	}
}

// ExplicitClearColor reports whether the engine's clear color was set
// explicitly by the host (an author-chosen color rather than the automatic
// backdrop-driven default).
func ExplicitClearColor(e *Engine) bool {
	if e == nil {
		return false
	}
	e.themeMu.RLock()
	defer e.themeMu.RUnlock()
	return e.explicitClear
}

func defaultBackdropFallbackClearColor(scheme theme.Scheme) style.Color {
	if scheme == theme.SchemeDark {
		return style.Hex("#0e1a1f")
	}
	return style.Hex("#edf3f5")
}

func (e *Engine) effectiveBackdropLocked() theme.Backdrop {
	if !e.backdropActive {
		return theme.BackdropNone
	}
	return e.backdrop
}

// SetTransparentSurface marks e's surface as per-pixel transparent (host
// requested via gfx.WindowConfig.Transparent), so automatic clear color management keeps
// the clear color fully transparent across theme and backdrop changes without
// marking it as author-explicit.
func SetTransparentSurface(e *Engine, transparent bool) {
	if e == nil {
		return
	}
	e.themeMu.Lock()
	e.transparentSurface = transparent
	e.themeMu.Unlock()
	e.syncAutoClearColor()
}

func (e *Engine) syncAutoClearColor() {
	e.themeMu.Lock()
	explicit := e.explicitClear
	backdrop := e.backdrop
	active := e.backdropActive
	transparentSurface := e.transparentSurface
	scheme := e.theme.Scheme
	autoCleared := e.autoCleared
	if explicit || (backdrop == theme.BackdropNone && !autoCleared && !transparentSurface) {
		e.themeMu.Unlock()
		return
	}
	var c style.Color
	if active || transparentSurface {
		c = style.Transparent
		e.autoCleared = true
	} else {
		c = defaultBackdropFallbackClearColor(scheme)
		e.autoCleared = backdrop != theme.BackdropNone
	}
	e.themeMu.Unlock()

	e.options.ClearColor = c
	if e.painter != nil {
		e.painter.Scene.SetClearColor(backend.RGBA8(c.R, c.G, c.B, c.A))
		e.syncClearOpacity()
	}
}

// Theme returns the engine's current resolved OS theme snapshot, including the
// app's color-scheme preference, effective scheme, accent color, and
// accessibility flags.
func (e *Engine) Theme() theme.Theme {
	e.themeMu.RLock()
	defer e.themeMu.RUnlock()
	return e.theme
}

// Backdrop returns the engine's configured [theme.Backdrop] preference.
func (e *Engine) Backdrop() theme.Backdrop {
	e.themeMu.RLock()
	defer e.themeMu.RUnlock()
	return e.backdrop
}

// EffectiveBackdrop returns the active native backdrop material, or
// [theme.BackdropNone] when no native backdrop is currently active.
func (e *Engine) EffectiveBackdrop() theme.Backdrop {
	e.themeMu.RLock()
	defer e.themeMu.RUnlock()
	return e.effectiveBackdropLocked()
}

// BackdropActive reports whether the host's native translucent backdrop is
// currently active for this engine's surface.
func (e *Engine) BackdropActive() bool {
	e.themeMu.RLock()
	defer e.themeMu.RUnlock()
	return e.backdropActive
}

// SetBackdrop requests a live change to the surface's native backdrop material
// (or [theme.BackdropNone] to return to an opaque surface), updates automatic
// clear color and backdrop-dependent @media rules, and dispatches
// [theme.BackdropEvent] when the effective backdrop changes.
//
// Returns true when a native translucent backdrop is active after the change.
func (e *Engine) SetBackdrop(b theme.Backdrop) bool {
	e.themeMu.Lock()
	prevActive := e.backdropActive
	prevEffective := e.effectiveBackdropLocked()
	host := e.backdropHost
	e.backdrop = b
	e.themeMu.Unlock()

	active := false
	if host != nil {
		active = host.SetBackdrop(b)
	}
	if b == theme.BackdropNone {
		active = false
	}

	e.themeMu.Lock()
	e.backdropActive = active
	nextEffective := e.effectiveBackdropLocked()
	e.themeMu.Unlock()

	e.syncAutoClearColor()
	if prevActive != active || prevEffective != nextEffective {
		e.tree.InvalidateMediaStyles()
		e.tree.MarkDirty(render.DirtyPaint)
		e.deliver(e.doc, theme.NewBackdropEvent(active, nextEffective))
		e.notifyState()
		e.RequestFrame()
	}
	return active
}

// SetTheme replaces the engine's theme snapshot (recomputing effective Scheme
// from Preference and SystemScheme), invalidates media rules if the effective
// scheme changed, and dispatches [theme.ChangeEvent] (plus
// [event.ColorSchemeEvent] on scheme change).
func (e *Engine) SetTheme(t theme.Theme) {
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
func (e *Engine) SetColorSchemePreference(pref theme.Preference) {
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
// active, adjusts the automatic clear color when no explicit ClearColor was
// set, invalidates backdrop-dependent @media styles, and dispatches
// [theme.BackdropEvent] when the state changes.
func (e *Engine) SetBackdropActive(active bool) {
	e.themeMu.Lock()
	if e.backdropActive == active {
		e.themeMu.Unlock()
		return
	}
	e.backdropActive = active
	effective := e.effectiveBackdropLocked()
	e.themeMu.Unlock()

	e.syncAutoClearColor()
	e.tree.InvalidateMediaStyles()
	e.tree.MarkDirty(render.DirtyPaint)
	e.deliver(e.doc, theme.NewBackdropEvent(active, effective))
	e.notifyState()
	e.RequestFrame()
}

func (e *Engine) applySystemTheme(sys theme.Theme) {
	e.themeMu.RLock()
	cur := e.theme
	e.themeMu.RUnlock()
	e.applyTheme(cur.WithSystem(sys))
}

func (e *Engine) applySystemColorScheme(scheme event.ColorScheme) {
	e.themeMu.RLock()
	cur := e.theme
	e.themeMu.RUnlock()
	next := cur
	next.SystemScheme = scheme
	next.Scheme = next.Preference.Resolve(scheme)
	e.applyTheme(next)
}

func (e *Engine) applyTheme(next theme.Theme) {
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
		e.syncAutoClearColor()
		e.tree.InvalidateMediaStyles()
		if schemeChanged {
			e.deliver(e.doc, event.NewColorSchemeEvent(next.Scheme))
		}
	}
	e.deliver(e.doc, theme.NewChangeEvent(next))
	e.notifyState()
	e.RequestFrame()
}
