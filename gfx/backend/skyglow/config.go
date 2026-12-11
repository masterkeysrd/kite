package skyglow

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
)

// Config configures the native backend. The zero value auto-detects
// everything: every field falls back to its KITE_* environment variable and
// then to the platform default.
type Config struct {
	// Driver selects the GPU driver. The zero value lets KITE_GFX_DRIVER or
	// the platform pick.
	Driver backend.GPUDriver
	// GPUValidation turns on the driver's validation layers. The zero value
	// defers to KITE_VULKAN_VALIDATION.
	GPUValidation backend.Toggle
	// DisplayBackend selects the Linux display server. The zero value defers
	// to KITE_GFX_BACKEND, then prefers Wayland and falls back to X11.
	DisplayBackend backend.LinuxDisplayBackend
	// WaylandDecoration selects how Wayland windows are decorated. The zero
	// value defers to KITE_WAYLAND_DECOR, then the platform default.
	WaylandDecoration backend.LinuxWaylandDecoration
}

const (
	envBackend    = "KITE_GFX_BACKEND"
	envDriver     = "KITE_GFX_DRIVER"
	envDecor      = "KITE_WAYLAND_DECOR"
	envValidation = "KITE_VULKAN_VALIDATION"
)

// resolved is [Config] merged with the environment: every value with the
// source that decided it, plus the warnings produced on the way.
type resolved struct {
	displayBackend    resolve.Setting[backend.LinuxDisplayBackend]
	waylandDecoration resolve.Setting[backend.LinuxWaylandDecoration]
	driver            resolve.Setting[backend.GPUDriver]
	gpuValidation     resolve.Setting[bool]
	warnings          []resolve.Warning
}

func normalize(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func parseBackend(s string) (backend.LinuxDisplayBackend, bool) {
	switch normalize(s) {
	case "auto":
		return backend.LinuxBackendAuto, true
	case displayWayland:
		return backend.LinuxBackendWayland, true
	case displayX11:
		return backend.LinuxBackendX11, true
	}
	return 0, false
}

func parseDriver(s string) (backend.GPUDriver, bool) {
	switch normalize(s) {
	case "auto":
		return backend.GPUDriverAuto, true
	case "metal":
		return backend.GPUDriverMetal, true
	case "vulkan":
		return backend.GPUDriverVulkan, true
	case "d3d11":
		return backend.GPUDriverD3D11, true
	case "webgl":
		return backend.GPUDriverWebGL, true
	}
	return 0, false
}

func parseDecor(s string) (backend.LinuxWaylandDecoration, bool) {
	switch normalize(s) {
	case "auto":
		return backend.LinuxDecorAuto, true
	case "ssd":
		return backend.LinuxDecorSSD, true
	case "libdecor":
		return backend.LinuxDecorLibdecor, true
	case "builtin":
		return backend.LinuxDecorBuiltin, true
	case "none":
		return backend.LinuxDecorNone, true
	}
	return 0, false
}

func (c Config) validate() error {
	var errs []error
	if c.Driver > backend.GPUDriverWebGL {
		errs = append(errs, fmt.Errorf("unknown Driver %d", c.Driver))
	}
	if c.GPUValidation > backend.ToggleOff {
		errs = append(errs, fmt.Errorf("unknown GPUValidation %d", c.GPUValidation))
	}
	if c.DisplayBackend > backend.LinuxBackendX11 {
		errs = append(errs, fmt.Errorf(
			"unknown DisplayBackend %d (want auto, wayland or x11)", c.DisplayBackend,
		))
	}
	if c.WaylandDecoration > backend.LinuxDecorNone {
		errs = append(errs, fmt.Errorf("unknown WaylandDecoration %d", c.WaylandDecoration))
	}
	return errors.Join(errs...)
}

func resolveConfig(
	env backend.Environment,
	traits backend.Traits,
	cfg Config,
) (resolved, error) {
	if err := cfg.validate(); err != nil {
		return resolved{}, err
	}
	var r resolved
	warns := &r.warnings
	isLinux := traits.ShortcutOS == "linux"

	switch {
	case cfg.DisplayBackend != backend.LinuxBackendAuto:
		r.displayBackend = resolve.Setting[backend.LinuxDisplayBackend]{
			Value: cfg.DisplayBackend, Source: resolve.SourceOption,
		}
		if !isLinux {
			*warns = append(*warns, resolve.Warning{
				Field: "DisplayBackend", Message: "ignored: not running on linux",
			})
		}
	case strings.TrimSpace(env.KiteBackend) != "":
		b, ok := parseBackend(env.KiteBackend)
		switch {
		case !ok:
			*warns = append(*warns, resolve.Warning{
				Field: "DisplayBackend",
				Message: fmt.Sprintf(
					"invalid %s %q (want wayland or x11); using auto", envBackend, env.KiteBackend,
				),
			})
		case isLinux:
			r.displayBackend = resolve.Setting[backend.LinuxDisplayBackend]{
				Value: b, Source: resolve.SourceEnv,
			}
		}
	}

	switch {
	case cfg.WaylandDecoration != backend.LinuxDecorAuto:
		r.waylandDecoration = resolve.Setting[backend.LinuxWaylandDecoration]{
			Value: cfg.WaylandDecoration, Source: resolve.SourceOption,
		}
		if !isLinux {
			*warns = append(*warns, resolve.Warning{
				Field: "WaylandDecoration", Message: "ignored: not running on linux",
			})
		}
	case strings.TrimSpace(env.KiteWaylandDecor) != "":
		d, ok := parseDecor(env.KiteWaylandDecor)
		switch {
		case !ok:
			*warns = append(*warns, resolve.Warning{
				Field: "WaylandDecoration",
				Message: fmt.Sprintf(
					"invalid %s %q (want ssd, libdecor, builtin or none); using auto",
					envDecor, env.KiteWaylandDecor,
				),
			})
		case isLinux:
			r.waylandDecoration = resolve.Setting[backend.LinuxWaylandDecoration]{
				Value: d, Source: resolve.SourceEnv,
			}
		}
	}

	supported := supportedDrivers()
	switch {
	case cfg.Driver != backend.GPUDriverAuto:
		if !slices.Contains(supported, cfg.Driver) {
			return resolved{}, fmt.Errorf(
				"driver %s is not available on %s (want one of %v)",
				cfg.Driver, traits.ShortcutOS, supported,
			)
		}
		r.driver = resolve.Setting[backend.GPUDriver]{
			Value: cfg.Driver, Source: resolve.SourceOption,
		}
	case strings.TrimSpace(env.KiteDriver) != "":
		d, ok := parseDriver(env.KiteDriver)
		switch {
		case !ok:
			*warns = append(*warns, resolve.Warning{
				Field:   "Driver",
				Message: fmt.Sprintf("invalid %s %q; using auto", envDriver, env.KiteDriver),
			})
		case d == backend.GPUDriverAuto:
		case !slices.Contains(supported, d):
			*warns = append(*warns, resolve.Warning{
				Field: "Driver",
				Message: fmt.Sprintf(
					"%s %q is not available on %s (want one of %v); using auto",
					envDriver, env.KiteDriver, traits.ShortcutOS, supported,
				),
			})
		default:
			r.driver = resolve.Setting[backend.GPUDriver]{
				Value: d, Source: resolve.SourceEnv,
			}
		}
	}

	r.gpuValidation = resolve.Toggle(
		cfg.GPUValidation, env.KiteVulkanValidation, envValidation, "GPUValidation", warns,
	)
	return r, nil
}
