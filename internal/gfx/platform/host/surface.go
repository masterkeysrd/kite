package host

import (
	"errors"
	"fmt"
	"math"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// SurfaceSpec is the role-independent description of one native surface.
// Windows, panels and popups all convert to it so validation and fallbacks
// are written once.
type SurfaceSpec struct {
	Width, Height         float32
	MinWidth, MinHeight   float32
	Transparent           bool
	Opacity               float32
	Backdrop              theme.Backdrop
	ColorSchemePreference theme.Preference
	TitleBarStyle         platform.TitleBarStyle
	MacOS                 platform.MacOSWindowConfig
	Windows               platform.WindowsWindowConfig
	Linux                 platform.LinuxWindowConfig
}

// SpecFromOptions extracts the [SurfaceSpec] from native window options.
func SpecFromOptions(opts platform.WindowOptions) SurfaceSpec {
	return SurfaceSpec{
		Width:                 opts.Width,
		Height:                opts.Height,
		MinWidth:              opts.MinWidth,
		MinHeight:             opts.MinHeight,
		Transparent:           opts.Transparent,
		Opacity:               opts.Opacity,
		Backdrop:              opts.Backdrop,
		ColorSchemePreference: opts.ColorSchemePreference,
		TitleBarStyle:         opts.TitleBarStyle,
		MacOS:                 opts.MacOS,
		Windows:               opts.Windows,
		Linux:                 opts.Linux,
	}
}

// Resolved is the outcome of [Host.Resolve]: the spec after app defaults and
// capability fallbacks, plus the app-level choices every surface shares.
type Resolved struct {
	Spec              SurfaceSpec
	DisplayBackend    platform.LinuxDisplayBackend
	WaylandDecoration platform.LinuxWaylandDecoration
	Driver            platform.GPUDriver
}

func validFinite(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0) && v >= 0
}

func validateSpec(s SurfaceSpec) error {
	var errs []error
	for name, v := range map[string]float32{
		"Width": s.Width, "Height": s.Height, "MinWidth": s.MinWidth, "MinHeight": s.MinHeight,
	} {
		if !validFinite(v) {
			errs = append(errs, fmt.Errorf("gfx: %s must be a finite non-negative number, got %v", name, v))
		}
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
	if s.TitleBarStyle > platform.TitleBarCustom {
		errs = append(errs, fmt.Errorf("gfx: unknown TitleBarStyle %d", s.TitleBarStyle))
	}
	if s.MacOS.BackdropMaterial > platform.MacOSBackdropHUDWindow {
		errs = append(errs, errors.New("gfx: unknown MacOS window setting"))
	}
	if s.Windows.BackdropMaterial > platform.WindowsBackdropAcrylic || s.Windows.CornerPreference > platform.WindowsCornerDoNotRound {
		errs = append(errs, errors.New("gfx: unknown Windows window setting"))
	}
	if s.Linux.DisplayBackend > platform.LinuxBackendX11 ||
		s.Linux.WaylandDecoration > platform.LinuxDecorNone ||
		s.Linux.BackdropMode > platform.LinuxBackdropNone {
		errs = append(errs, errors.New("gfx: unknown Linux window setting"))
	}
	return errors.Join(errs...)
}

// Resolve computes the effective settings for one surface. It is a pure
// function of spec and the state held by h: it inherits the app-level display
// backend and Wayland decoration unless the spec sets its own, and reports
// capability fallbacks as warnings. Invalid values return an error.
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
	if spec.Linux.DisplayBackend != platform.LinuxBackendAuto {
		res.DisplayBackend = spec.Linux.DisplayBackend
	}
	if spec.Linux.WaylandDecoration != platform.LinuxDecorAuto {
		res.WaylandDecoration = spec.Linux.WaylandDecoration
	}

	os := h.traits.ShortcutOS
	if spec.MacOS != (platform.MacOSWindowConfig{}) && os != "darwin" {
		warns = append(warns, Warning{"MacOS", "settings ignored on " + os})
		res.Spec.MacOS = platform.MacOSWindowConfig{}
	}
	if spec.Windows != (platform.WindowsWindowConfig{}) && os != "windows" {
		warns = append(warns, Warning{"Windows", "settings ignored on " + os})
		res.Spec.Windows = platform.WindowsWindowConfig{}
	}
	if spec.Linux != (platform.LinuxWindowConfig{}) && os != "linux" {
		warns = append(warns, Warning{"Linux", "settings ignored on " + os})
		res.Spec.Linux = platform.LinuxWindowConfig{}
		res.DisplayBackend = platform.LinuxBackendAuto
		res.WaylandDecoration = platform.LinuxDecorAuto
	}

	caps, capsKnown := h.Caps()
	if capsKnown {
		if spec.Backdrop != theme.BackdropNone && !caps.Has(platform.CapBackdrop) {
			warns = append(warns, Warning{"Backdrop", fmt.Sprintf("Backdrop=%s requested, no backdrop support → solid color", spec.Backdrop)})
			res.Spec.Backdrop = theme.BackdropNone
		}
		if spec.Transparent && !caps.Has(platform.CapTransparentSurface) {
			warns = append(warns, Warning{"Transparent", "transparent surface requested, no transparent surface support → opaque"})
			res.Spec.Transparent = false
		}
		if spec.Opacity > 0 && spec.Opacity < 1 && !caps.Has(platform.CapOpacity) {
			warns = append(warns, Warning{"Opacity", "no native opacity support → applied by the client"})
		}
	}
	return res, warns, nil
}

// ResolveLive resolves a change made to a surface that is already open. spec
// is the surface's current settings with the change applied; field names the
// setting being changed. It goes through [Host.Resolve], so live changes get
// the same checks and fallbacks as creation-time settings, and records the
// resulting warnings exactly like the open path.
//
// It returns the settings the caller should apply and true. An invalid value
// cannot be reported to the caller of a setter, so it is recorded as a
// warning on field and ResolveLive returns false: the caller keeps its
// current state.
func (h *Host) ResolveLive(field string, spec SurfaceSpec) (SurfaceSpec, bool) {
	res, warns, err := h.Resolve(spec)
	if err != nil {
		h.record([]Warning{{Field: field, Message: "invalid value ignored: " + err.Error()}})
		return spec, false
	}
	h.record(warns)
	return res.Spec, true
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
