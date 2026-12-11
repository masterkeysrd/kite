package theme

import (
	"image/color"

	"github.com/masterkeysrd/kite/core/event"
)

// Scheme represents a resolved light or dark appearance preference.
type Scheme = event.ColorScheme

const (
	// SchemeUnknown indicates that no color scheme preference was reported.
	SchemeUnknown = event.ColorSchemeUnknown
	// SchemeDark indicates a dark appearance.
	SchemeDark = event.ColorSchemeDark
	// SchemeLight indicates a light appearance.
	SchemeLight = event.ColorSchemeLight
)

// Preference selects whether an application follows the OS appearance or
// explicitly forces light or dark mode.
type Preference uint8

const (
	// PreferenceSystem follows the operating system's current appearance.
	PreferenceSystem Preference = iota
	// PreferenceLight forces light mode regardless of the OS appearance.
	PreferenceLight
	// PreferenceDark forces dark mode regardless of the OS appearance.
	PreferenceDark
)

// String returns the canonical lowercase name of the preference.
func (p Preference) String() string {
	switch p {
	case PreferenceLight:
		return "light"
	case PreferenceDark:
		return "dark"
	default:
		return "system"
	}
}

// Resolve computes the effective [Scheme] given the host's system scheme.
func (p Preference) Resolve(system Scheme) Scheme {
	switch p {
	case PreferenceLight:
		return SchemeLight
	case PreferenceDark:
		return SchemeDark
	default:
		return system
	}
}

// Backdrop identifies a semantic native window or panel backdrop role.
// Backends map each value to the platform-idiomatic translucent surface and
// fall back cleanly to an opaque surface where unsupported.
type Backdrop uint8

const (
	// BackdropOpaque uses a standard opaque window surface.
	BackdropOpaque Backdrop = iota
	// BackdropTransparent requests a see-through window without a material:
	// the desktop shows unfiltered wherever content paints nothing.
	BackdropTransparent
	// BackdropPanel requests a popover/utility panel translucent backdrop
	// (macOS 26+ NSGlassEffectView Regular / macOS < 26 Popover vibrancy,
	// Windows 11 Desktop Acrylic, Wayland ext-background-effect-v1 / KDE blur).
	BackdropPanel
	// BackdropWindow requests a primary window translucent backdrop
	// (macOS UnderWindowBackground vibrancy, Windows 11 Mica, Wayland
	// ext-background-effect-v1 / KDE blur).
	BackdropWindow
	// BackdropSidebar requests a sidebar-focused translucent backdrop
	// (macOS Sidebar vibrancy, Windows 11 Mica per Left NavigationView guidance,
	// Wayland ext-background-effect-v1 / KDE blur).
	BackdropSidebar
)

// String returns the canonical lowercase name of the backdrop.
func (b Backdrop) String() string {
	switch b {
	case BackdropPanel:
		return "panel"
	case BackdropWindow:
		return "window"
	case BackdropSidebar:
		return "sidebar"
	case BackdropTransparent:
		return "transparent"
	default:
		return "opaque"
	}
}

// Theme captures the host's OS appearance, application color-scheme override,
// resolved effective scheme, system accent color, and accessibility flags.
type Theme struct {
	// SystemScheme is the raw color scheme reported by the OS or browser.
	SystemScheme Scheme
	// Preference is the app-level override (System, Light, or Dark).
	Preference Preference
	// Scheme is the resolved effective color scheme (Preference.Resolve(SystemScheme)).
	Scheme Scheme
	// Accent is the OS accent color in sRGB RGBA8. A == 0 indicates no accent was reported.
	Accent color.RGBA
	// ReducedMotion reports whether the user enabled OS reduce-motion accessibility.
	ReducedMotion bool
	// HighContrast reports whether the user enabled OS high-contrast accessibility.
	HighContrast bool
	// ReducedTransparency reports whether the user enabled OS reduce-transparency
	// accessibility (macOS accessibilityDisplayShouldReduceTransparency, Windows
	// EnableTransparency == 0 or Energy Saver, Linux portal/settings when
	// available). The signal is strictly informational: the OS reports the
	// preference and the application decides how to adapt (e.g. replacing
	// translucent backdrops with solid surfaces).
	ReducedTransparency bool
}

// HasAccent reports whether Accent carries a valid non-transparent OS accent color.
func (t Theme) HasAccent() bool {
	return t.Accent.A != 0
}

// Normalized returns a copy of t with Scheme recomputed from Preference and SystemScheme.
func (t Theme) Normalized() Theme {
	if t.SystemScheme == SchemeUnknown && t.Scheme != SchemeUnknown && t.Preference == PreferenceSystem {
		t.SystemScheme = t.Scheme
	}
	t.Scheme = t.Preference.Resolve(t.SystemScheme)
	return t
}

// WithPreference returns a copy of t with Preference set to p and Scheme recomputed,
// leaving SystemScheme, Accent, and accessibility flags intact.
func (t Theme) WithPreference(p Preference) Theme {
	t.Preference = p
	t.Scheme = p.Resolve(t.SystemScheme)
	return t
}

// WithSystem merges updated OS-reported fields (SystemScheme, Accent,
// ReducedMotion, HighContrast, ReducedTransparency) from sys into t while
// preserving t.Preference and recomputing the effective Scheme.
func (t Theme) WithSystem(sys Theme) Theme {
	sysScheme := sys.SystemScheme
	if sysScheme == SchemeUnknown && sys.Scheme != SchemeUnknown {
		sysScheme = sys.Scheme
	}
	t.SystemScheme = sysScheme
	t.Accent = sys.Accent
	t.ReducedMotion = sys.ReducedMotion
	t.HighContrast = sys.HighContrast
	t.ReducedTransparency = sys.ReducedTransparency
	t.Scheme = t.Preference.Resolve(t.SystemScheme)
	return t
}

// Equal reports whether t and other have identical theme fields.
func (t Theme) Equal(other Theme) bool {
	return t == other
}

// ChangeEvent is dispatched on the document whenever the resolved [Theme] changes.
type ChangeEvent struct {
	event.BaseEvent
	Theme Theme
}

var _ event.Event = (*ChangeEvent)(nil)
var _ event.InternalEvent = (*ChangeEvent)(nil)

// NewChangeEvent constructs a [ChangeEvent] carrying snapshot t.
func NewChangeEvent(t Theme) *ChangeEvent {
	return &ChangeEvent{
		BaseEvent: *event.NewBaseEvent(event.EventThemeChange, nil, false),
		Theme:     t,
	}
}

// BackdropEvent is dispatched on the document whenever native backdrop
// activation or effective material changes on a window or panel.
type BackdropEvent struct {
	event.BaseEvent
	Active   bool
	Backdrop Backdrop
}

var _ event.Event = (*BackdropEvent)(nil)
var _ event.InternalEvent = (*BackdropEvent)(nil)

// NewBackdropEvent constructs a [BackdropEvent] reporting active and the
// optional effective backdrop material. When active is false, Backdrop is
// always [BackdropOpaque].
func NewBackdropEvent(active bool, backdrop ...Backdrop) *BackdropEvent {
	var b Backdrop
	if active && len(backdrop) > 0 {
		b = backdrop[0]
	}
	return &BackdropEvent{
		BaseEvent: *event.NewBaseEvent(event.EventBackdropChange, nil, false),
		Active:    active,
		Backdrop:  b,
	}
}
