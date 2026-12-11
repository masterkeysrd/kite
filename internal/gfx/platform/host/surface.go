package host

import (
	"errors"
	"fmt"
	"math"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// SurfaceSpec is the role-independent description of one native surface.
// Windows, panels and popups all convert to it so validation and fallbacks
// are written once.
type SurfaceSpec struct {
	Width, Height       float32
	MinWidth, MinHeight float32
	// MaxWidth and MaxHeight bound the content size. Zero means no limit.
	MaxWidth, MaxHeight float32
	// X and Y are the requested window position in logical screen points. They
	// may be negative on multi-monitor desktops and are only checked for
	// being finite.
	X, Y                  float32
	Transparent           bool
	Opacity               float32
	Backdrop              theme.Backdrop
	ColorSchemePreference theme.Preference
	MacOS                 backend.MacOSWindowConfig
	Windows               backend.WindowsWindowConfig
	Linux                 backend.LinuxWindowConfig

	// ContextMenu is the requested context menu presentation.
	ContextMenu backend.Presentation
	// ContextMenuRenderer reports that a context menu renderer was found by
	// the renderer lookup. It is an input to resolution, never config.
	ContextMenuRenderer bool

	// TitleBarArea is who owns the titlebar area.
	TitleBarArea backend.TitleBarArea
	// TitleBarControls is the requested presentation of the window controls
	// in an overlaid or removed titlebar.
	TitleBarControls backend.Presentation
	// TitleBarRenderer reports that a window controls renderer was found by
	// the renderer lookup. It is an input to resolution, never config.
	TitleBarRenderer bool
}

// SpecFromOptions extracts the [SurfaceSpec] from native window options. The
// spec speaks the opacity of the gfx config while the options speak the
// transparency of gfx/backend, so this is where the two scales meet:
// Opacity = 1 - Transparency, and the zero options are fully visible.
func SpecFromOptions(opts backend.WindowOptions) SurfaceSpec {
	return SurfaceSpec{
		Width:                 opts.Width,
		Height:                opts.Height,
		MinWidth:              opts.MinWidth,
		MinHeight:             opts.MinHeight,
		Transparent:           opts.Transparent,
		Opacity:               1 - opts.Transparency,
		Backdrop:              opts.Backdrop,
		ColorSchemePreference: opts.ColorSchemePreference,
		TitleBarArea:          backend.TitleBarAreaOf(opts),
		MacOS:                 opts.MacOS,
		Windows:               opts.Windows,
		Linux:                 opts.Linux,
	}
}

// Resolved is the outcome of [Host.Resolve]: the spec after app defaults and
// capability fallbacks, plus the app-level choices every surface shares.
type Resolved struct {
	Spec              SurfaceSpec
	DisplayBackend    backend.LinuxDisplayBackend
	WaylandDecoration backend.LinuxWaylandDecoration
	Driver            backend.GPUDriver
}

func validFinite(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0) && v >= 0
}

func validateSpec(s SurfaceSpec) error {
	var errs []error
	for name, v := range map[string]float32{
		"Width": s.Width, "Height": s.Height, "MinWidth": s.MinWidth, "MinHeight": s.MinHeight,
		"MaxWidth": s.MaxWidth, "MaxHeight": s.MaxHeight,
	} {
		if !validFinite(v) {
			errs = append(errs, fmt.Errorf("gfx: %s must be a finite non-negative number, got %v", name, v))
		}
	}
	for name, v := range map[string]float32{"X": s.X, "Y": s.Y} {
		if f := float64(v); math.IsNaN(f) || math.IsInf(f, 0) {
			errs = append(errs, fmt.Errorf("gfx: position %s must be a finite number, got %v", name, v))
		}
	}
	if s.MaxWidth > 0 && s.MinWidth > s.MaxWidth {
		errs = append(errs, fmt.Errorf("gfx: MinWidth %v is larger than MaxWidth %v", s.MinWidth, s.MaxWidth))
	}
	if s.MaxHeight > 0 && s.MinHeight > s.MaxHeight {
		errs = append(errs, fmt.Errorf("gfx: MinHeight %v is larger than MaxHeight %v", s.MinHeight, s.MaxHeight))
	}
	if o := float64(s.Opacity); math.IsNaN(o) || o < 0 || o > 1 {
		errs = append(errs, fmt.Errorf("gfx: Opacity must be in [0, 1], got %v", s.Opacity))
	}
	if s.Backdrop > theme.BackdropSidebar {
		errs = append(errs, fmt.Errorf("gfx: unknown Backdrop %d", s.Backdrop))
	}
	if s.ColorSchemePreference > theme.PreferenceDark {
		errs = append(errs, fmt.Errorf("gfx: unknown ColorSchemePreference %d", s.ColorSchemePreference))
	}
	if !s.TitleBarArea.Valid() {
		errs = append(errs, fmt.Errorf("gfx: unknown TitleBar area %d", s.TitleBarArea))
	}
	if !s.TitleBarControls.Valid() {
		errs = append(errs, fmt.Errorf("gfx: unknown TitleBar controls %d", s.TitleBarControls))
	}
	if !s.ContextMenu.Valid() {
		errs = append(errs, fmt.Errorf("gfx: unknown ContextMenu presentation %d", s.ContextMenu))
	}
	if s.MacOS.BackdropMaterial > backend.MacOSBackdropHUDWindow {
		errs = append(errs, errors.New("gfx: unknown MacOS window setting"))
	}
	if s.Windows.BackdropMaterial > backend.WindowsBackdropAcrylic || s.Windows.CornerPreference > backend.WindowsCornerDoNotRound {
		errs = append(errs, errors.New("gfx: unknown Windows window setting"))
	}
	if s.Linux.DisplayBackend > backend.LinuxBackendX11 ||
		s.Linux.WaylandDecoration > backend.LinuxDecorNone ||
		s.Linux.BackdropMode > backend.LinuxBackdropNone {
		errs = append(errs, errors.New("gfx: unknown Linux window setting"))
	}
	return errors.Join(errs...)
}

// ResolvePresentation resolves one chrome slot's presentation. It is the only
// place the Native/Managed rules are written:
//
//	Auto    + no renderer -> Traits decide (nativePreferred)
//	Auto    + renderer    -> Managed with the renderer
//	Native  + no renderer -> Native; Managed with a warning if unsupported
//	Native  + renderer    -> Native; Managed silently if unsupported
//	Managed               -> Managed
//
// nativeSupported comes from Caps. The result is never PresentAuto. The
// warning is nil unless a requested Native fell back to the built-in look.
func ResolvePresentation(
	field string,
	p backend.Presentation,
	hasRenderer, nativePreferred, nativeSupported bool,
) (backend.Presentation, *Warning) {
	switch p {
	case backend.PresentManaged:
		return backend.PresentManaged, nil
	case backend.PresentNative:
		if nativeSupported {
			return backend.PresentNative, nil
		}
		if hasRenderer {
			return backend.PresentManaged, nil
		}
		return backend.PresentManaged, &Warning{
			Field:   field,
			Message: "Native requested, no native support → Managed with the built-in look",
		}
	default:
		if hasRenderer {
			return backend.PresentManaged, nil
		}
		if nativePreferred && nativeSupported {
			return backend.PresentNative, nil
		}
		return backend.PresentManaged, nil
	}
}

// ResolveContextMenu resolves a context menu presentation against the host's
// Traits and the given window capabilities. Native support is read from
// [backend.CapContextMenu] only.
func (h *Host) ResolveContextMenu(
	p backend.Presentation,
	hasRenderer bool,
	caps backend.Caps,
) (backend.Presentation, *Warning) {
	return ResolvePresentation(
		"ContextMenu",
		p,
		hasRenderer,
		h.traits.PrefersNativeContextMenus,
		caps.Has(backend.CapContextMenu),
	)
}

// ResolveAppMenu resolves an app menu presentation against the given window
// capabilities. Native support is read from [backend.CapAppMenu] only, which
// backends report only while an OS global menu bar is available (macOS, a KDE
// registrar). Where one is available it is the convention, so [PresentAuto]
// without a renderer resolves to native.
func (h *Host) ResolveAppMenu(
	p backend.Presentation,
	hasRenderer bool,
	caps backend.Caps,
) (backend.Presentation, *Warning) {
	return ResolvePresentation("AppMenu", p, hasRenderer, true, caps.Has(backend.CapAppMenu))
}

// ResolveTitleBarControls resolves the presentation of a window's controls.
// With the OS titlebar ([backend.TitleBarAreaNative]) the OS always draws
// them. Otherwise native controls exist only when content is overlaid and the
// backend keeps them there, read from [backend.CapOverlayControls]; where
// they exist they are the convention, so [PresentAuto] without a renderer
// resolves to native.
func (h *Host) ResolveTitleBarControls(
	area backend.TitleBarArea,
	p backend.Presentation,
	hasRenderer bool,
	caps backend.Caps,
) (backend.Presentation, *Warning) {
	if area == backend.TitleBarAreaNative {
		return backend.PresentNative, nil
	}
	overlaid := area == backend.TitleBarAreaOverlay
	return ResolvePresentation(
		"TitleBar",
		p,
		hasRenderer,
		true,
		overlaid && caps.Has(backend.CapOverlayControls),
	)
}

// Resolve computes the effective settings for one surface before it opens. It
// is a pure function of spec and the state held by h: it inherits the
// app-level display backend and Wayland decoration unless the spec sets its
// own, and reports settings the operating system ignores as warnings. The
// capabilities of the surface's backend are not known yet, so capability
// fallbacks wait for [Host.ResolveFor]. Invalid values return an error.
func (h *Host) Resolve(spec SurfaceSpec) (Resolved, []Warning, error) {
	if err := validateSpec(spec); err != nil {
		return Resolved{}, nil, err
	}
	var warns []Warning
	res := Resolved{
		Spec:              spec,
		DisplayBackend:    h.app.DisplayBackend.Value,
		WaylandDecoration: h.app.WaylandDecoration.Value,
		Driver:            h.app.Driver.Value,
	}
	if spec.Linux.DisplayBackend != backend.LinuxBackendAuto {
		res.DisplayBackend = spec.Linux.DisplayBackend
	}
	if spec.Linux.WaylandDecoration != backend.LinuxDecorAuto {
		res.WaylandDecoration = spec.Linux.WaylandDecoration
	}

	os := h.traits.ShortcutOS
	if spec.MacOS != (backend.MacOSWindowConfig{}) && os != "darwin" {
		warns = append(warns, Warning{"MacOS", "settings ignored on " + os})
		res.Spec.MacOS = backend.MacOSWindowConfig{}
	}
	if spec.Windows != (backend.WindowsWindowConfig{}) && os != "windows" {
		warns = append(warns, Warning{"Windows", "settings ignored on " + os})
		res.Spec.Windows = backend.WindowsWindowConfig{}
	}
	if spec.Linux != (backend.LinuxWindowConfig{}) && os != "linux" {
		warns = append(warns, Warning{"Linux", "settings ignored on " + os})
		res.Spec.Linux = backend.LinuxWindowConfig{}
		res.DisplayBackend = backend.LinuxBackendAuto
		res.WaylandDecoration = backend.LinuxDecorAuto
	}

	return res, warns, nil
}

// ResolveFor is [Host.Resolve] for a surface whose backend capabilities are
// known: it also applies the capability fallbacks (context menu, titlebar
// controls, backdrop, transparency) and reports them as warnings. caps are
// the capabilities of that surface alone, because every window can differ.
func (h *Host) ResolveFor(
	spec SurfaceSpec,
	caps backend.Caps,
) (Resolved, []Warning, error) {
	res, warns, err := h.Resolve(spec)
	if err != nil {
		return res, warns, err
	}
	ctx, warn := h.ResolveContextMenu(spec.ContextMenu, spec.ContextMenuRenderer, caps)
	res.Spec.ContextMenu = ctx
	if warn != nil {
		warns = append(warns, *warn)
	}
	controls, warn := h.ResolveTitleBarControls(
		spec.TitleBarArea, spec.TitleBarControls, spec.TitleBarRenderer, caps,
	)
	res.Spec.TitleBarControls = controls
	if warn != nil {
		warns = append(warns, *warn)
	}
	if spec.Backdrop != theme.BackdropNone && !caps.Has(backend.CapBackdrop) {
		warns = append(warns, Warning{"Backdrop", fmt.Sprintf("Backdrop=%s requested, no backdrop support → solid color", spec.Backdrop)})
		res.Spec.Backdrop = theme.BackdropNone
	}
	if spec.Transparent && !caps.Has(backend.CapTransparentSurface) {
		warns = append(warns, Warning{"Transparent", "transparent surface requested, no transparent surface support → opaque"})
		res.Spec.Transparent = false
	}
	if spec.Opacity > 0 && spec.Opacity < 1 && !caps.Has(backend.CapOpacity) {
		warns = append(warns, Warning{"Opacity", "no native opacity support → applied by the client"})
	}
	return res, warns, nil
}

// ResolveLive resolves a change made to a surface that is already open. spec
// is the surface's current settings with the change applied; field names the
// setting being changed; caps are that surface's own capabilities. It goes
// through [Host.ResolveFor], so live changes get the same checks and
// fallbacks as creation-time settings, and records the resulting warnings
// exactly like the open path.
//
// It returns the settings the caller should apply and true. An invalid value
// cannot be reported to the caller of a setter, so it is recorded as a
// warning on field and ResolveLive returns false: the caller keeps its
// current state.
func (h *Host) ResolveLive(
	field string,
	spec SurfaceSpec,
	caps backend.Caps,
) (SurfaceSpec, bool) {
	res, warns, err := h.ResolveFor(spec, caps)
	return h.finishLive(field, spec, res, warns, err)
}

// ResolveUnopened is [Host.ResolveLive] for a surface whose backend window
// does not exist yet, so its capabilities are unknown and only validity is
// checked. [Host.ResolveFor] applies the capability fallbacks once it opens.
func (h *Host) ResolveUnopened(field string, spec SurfaceSpec) (SurfaceSpec, bool) {
	res, warns, err := h.Resolve(spec)
	return h.finishLive(field, spec, res, warns, err)
}

func (h *Host) finishLive(
	field string,
	spec SurfaceSpec,
	res Resolved,
	warns []Warning,
	err error,
) (SurfaceSpec, bool) {
	if err != nil {
		h.record([]Warning{{Field: field, Message: "invalid value ignored: " + err.Error()}})
		return spec, false
	}
	h.record(warns)
	return res.Spec, true
}

// RequireCaps checks that a window with capabilities caps can perform an
// operation that needs every bit of need. When it cannot, the operation is
// recorded as a warning on field and RequireCaps returns false: the caller
// leaves the window unchanged. what names the operation in the warning, for
// example "moving the window".
func (h *Host) RequireCaps(field string, caps, need backend.Caps, what string) bool {
	if caps.Has(need) {
		return true
	}
	h.record([]Warning{{
		Field:   field,
		Message: what + " is not supported by this backend → ignored",
	}})
	return false
}

// ClampOpacity clamps a live opacity request to [0, 1]. NaN is returned
// unchanged so [Host.Resolve] rejects it as invalid.
func ClampOpacity(v float32) float32 {
	switch {
	case v < 0:
		return 0
	case v > 1:
		return 1
	default:
		return v
	}
}
