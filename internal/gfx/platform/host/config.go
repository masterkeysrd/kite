package host

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// Source records where a resolved setting came from.
type Source uint8

const (
	// SourceAuto means neither the config nor the environment set a value.
	SourceAuto Source = iota
	// SourceEnv means a KITE_* environment variable supplied the value.
	SourceEnv
	// SourceOption means the explicit config field supplied the value.
	SourceOption
)

// String returns "auto", "env" or "option".
func (s Source) String() string {
	switch s {
	case SourceEnv:
		return "env"
	case SourceOption:
		return "option"
	default:
		return "auto"
	}
}

// Setting is a resolved value and the source that decided it.
type Setting[T comparable] struct {
	Value  T
	Source Source
}

// Warning reports a setting the host ignored or downgraded, such as an invalid
// environment value or a feature the running backend cannot provide.
type Warning struct {
	Field   string
	Message string
}

// String formats the warning as "Field: Message".
func (w Warning) String() string { return w.Field + ": " + w.Message }

// Config is the app-level configuration [Open] resolves. Every zero value is
// Auto: the environment may then decide, and failing that the platform
// default applies.
type Config struct {
	Renderer    RendererConfig
	Diagnostics DiagnosticsConfig
	Linux       LinuxConfig
}

// RendererConfig selects the GPU driver and glyph rasterizer.
type RendererConfig struct {
	Driver     backend.GPUDriver
	Rasterizer backend.Rasterizer
}

// DiagnosticsConfig holds debugging switches.
type DiagnosticsConfig struct {
	GPUValidation backend.Toggle
	// Profiler is reserved: no profiler feature backs it yet.
	Profiler backend.Toggle
	Debug    backend.Toggle
}

// LinuxConfig holds app-level Linux settings.
type LinuxConfig struct {
	DisplayBackend    backend.LinuxDisplayBackend
	WaylandDecoration backend.LinuxWaylandDecoration
}

// AppResolved is the result of resolving [Config] against the [Environment]:
// every value with its [Source], plus the warnings produced on the way.
type AppResolved struct {
	DisplayBackend    Setting[backend.LinuxDisplayBackend]
	WaylandDecoration Setting[backend.LinuxWaylandDecoration]
	Driver            Setting[backend.GPUDriver]
	Rasterizer        Setting[backend.Rasterizer]
	GPUValidation     Setting[bool]
	Profiler          Setting[bool]
	Debug             Setting[bool]
	Warnings          []Warning
}

const (
	envBackend    = "KITE_GFX_BACKEND"
	envDriver     = "KITE_GFX_DRIVER"
	envRasterizer = "KITE_GFX_RASTERIZER"
	envDecor      = "KITE_WAYLAND_DECOR"
	envValidation = "KITE_VULKAN_VALIDATION"
	envDebug      = "KITE_GFX_DEBUG"
)

func normalize(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func parseBackend(s string) (backend.LinuxDisplayBackend, bool) {
	switch normalize(s) {
	case "auto":
		return backend.LinuxBackendAuto, true
	case Wayland:
		return backend.LinuxBackendWayland, true
	case X11:
		return backend.LinuxBackendX11, true
	}
	return 0, false
}

func backendName(b backend.LinuxDisplayBackend) string {
	switch b {
	case backend.LinuxBackendWayland:
		return Wayland
	case backend.LinuxBackendX11:
		return X11
	default:
		return ""
	}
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

func parseRasterizer(s string) (backend.Rasterizer, bool) {
	switch normalize(s) {
	case "auto":
		return backend.RasterizerAuto, true
	case "native":
		return backend.RasterizerNative, true
	case "go":
		return backend.RasterizerGo, true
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

func parseSwitch(s string) (value, ok bool) {
	switch normalize(s) {
	case "1", "true", "on", "yes":
		return true, true
	case "0", "false", "off", "no":
		return false, true
	}
	return false, false
}

func (c Config) validate() error {
	var errs []error
	if c.Renderer.Driver > backend.GPUDriverWebGL {
		errs = append(errs, fmt.Errorf("gfx: unknown Renderer.Driver %d", c.Renderer.Driver))
	}
	if c.Renderer.Rasterizer > backend.RasterizerGo {
		errs = append(errs, fmt.Errorf("gfx: unknown Renderer.Rasterizer %d", c.Renderer.Rasterizer))
	}
	for name, t := range map[string]backend.Toggle{
		"Diagnostics.GPUValidation": c.Diagnostics.GPUValidation,
		"Diagnostics.Profiler":      c.Diagnostics.Profiler,
		"Diagnostics.Debug":         c.Diagnostics.Debug,
	} {
		if t > backend.ToggleOff {
			errs = append(errs, fmt.Errorf("gfx: unknown %s %d", name, t))
		}
	}
	if c.Linux.DisplayBackend > backend.LinuxBackendX11 {
		errs = append(errs, fmt.Errorf("gfx: unknown Linux.DisplayBackend %d (want auto, wayland or x11)", c.Linux.DisplayBackend))
	}
	if c.Linux.WaylandDecoration > backend.LinuxDecorNone {
		errs = append(errs, fmt.Errorf("gfx: unknown Linux.WaylandDecoration %d", c.Linux.WaylandDecoration))
	}
	return errors.Join(errs...)
}

func resolveToggle(opt backend.Toggle, envValue, envName, field string, warns *[]Warning) Setting[bool] {
	switch opt {
	case backend.ToggleOn:
		return Setting[bool]{true, SourceOption}
	case backend.ToggleOff:
		return Setting[bool]{false, SourceOption}
	}
	if strings.TrimSpace(envValue) == "" {
		return Setting[bool]{}
	}
	v, ok := parseSwitch(envValue)
	if !ok {
		*warns = append(*warns, Warning{field, fmt.Sprintf("invalid %s %q (want 1 or 0); using auto", envName, envValue)})
		return Setting[bool]{}
	}
	return Setting[bool]{v, SourceEnv}
}

func resolveApp(env Environment, traits backend.Traits, cfg Config) (AppResolved, error) {
	if err := cfg.validate(); err != nil {
		return AppResolved{}, err
	}
	var r AppResolved
	warns := &r.Warnings
	isLinux := traits.ShortcutOS == "linux"

	switch {
	case cfg.Linux.DisplayBackend != backend.LinuxBackendAuto:
		r.DisplayBackend = Setting[backend.LinuxDisplayBackend]{cfg.Linux.DisplayBackend, SourceOption}
		if !isLinux {
			*warns = append(*warns, Warning{"Linux.DisplayBackend", "ignored: not running on linux"})
		}
	case strings.TrimSpace(env.KiteBackend) != "":
		b, ok := parseBackend(env.KiteBackend)
		switch {
		case !ok:
			*warns = append(*warns, Warning{"Linux.DisplayBackend", fmt.Sprintf("invalid %s %q (want wayland or x11); using auto", envBackend, env.KiteBackend)})
		case isLinux:
			r.DisplayBackend = Setting[backend.LinuxDisplayBackend]{b, SourceEnv}
		}
	}

	switch {
	case cfg.Linux.WaylandDecoration != backend.LinuxDecorAuto:
		r.WaylandDecoration = Setting[backend.LinuxWaylandDecoration]{cfg.Linux.WaylandDecoration, SourceOption}
		if !isLinux {
			*warns = append(*warns, Warning{"Linux.WaylandDecoration", "ignored: not running on linux"})
		}
	case strings.TrimSpace(env.KiteWaylandDecor) != "":
		d, ok := parseDecor(env.KiteWaylandDecor)
		switch {
		case !ok:
			*warns = append(*warns, Warning{"Linux.WaylandDecoration", fmt.Sprintf("invalid %s %q (want ssd, libdecor, builtin or none); using auto", envDecor, env.KiteWaylandDecor)})
		case isLinux:
			r.WaylandDecoration = Setting[backend.LinuxWaylandDecoration]{d, SourceEnv}
		}
	}

	supported := supportedDrivers()
	switch {
	case cfg.Renderer.Driver != backend.GPUDriverAuto:
		if !slices.Contains(supported, cfg.Renderer.Driver) {
			return AppResolved{}, fmt.Errorf("gfx: Renderer.Driver %s is not available on %s (want one of %v)", cfg.Renderer.Driver, traits.ShortcutOS, supported)
		}
		r.Driver = Setting[backend.GPUDriver]{cfg.Renderer.Driver, SourceOption}
	case strings.TrimSpace(env.KiteDriver) != "":
		d, ok := parseDriver(env.KiteDriver)
		switch {
		case !ok:
			*warns = append(*warns, Warning{"Renderer.Driver", fmt.Sprintf("invalid %s %q; using auto", envDriver, env.KiteDriver)})
		case d == backend.GPUDriverAuto:
		case !slices.Contains(supported, d):
			*warns = append(*warns, Warning{"Renderer.Driver", fmt.Sprintf("%s %q is not available on %s (want one of %v); using auto", envDriver, env.KiteDriver, traits.ShortcutOS, supported)})
		default:
			r.Driver = Setting[backend.GPUDriver]{d, SourceEnv}
		}
	}

	switch {
	case cfg.Renderer.Rasterizer != backend.RasterizerAuto:
		r.Rasterizer = Setting[backend.Rasterizer]{cfg.Renderer.Rasterizer, SourceOption}
	case strings.TrimSpace(env.KiteRasterizer) != "":
		rz, ok := parseRasterizer(env.KiteRasterizer)
		switch {
		case !ok:
			*warns = append(*warns, Warning{"Renderer.Rasterizer", fmt.Sprintf("invalid %s %q (want native or go); using auto", envRasterizer, env.KiteRasterizer)})
		case rz != backend.RasterizerAuto:
			r.Rasterizer = Setting[backend.Rasterizer]{rz, SourceEnv}
		}
	}

	r.GPUValidation = resolveToggle(cfg.Diagnostics.GPUValidation, env.KiteVulkanValidation, envValidation, "Diagnostics.GPUValidation", warns)
	r.Debug = resolveToggle(cfg.Diagnostics.Debug, env.KiteDebug, envDebug, "Diagnostics.Debug", warns)
	r.Profiler = resolveToggle(cfg.Diagnostics.Profiler, "", "", "Diagnostics.Profiler", warns)
	return r, nil
}

// String formats the resolved settings and warnings for diagnostics, one
// setting per line with its source.
func (r AppResolved) String() string {
	var b strings.Builder
	line := func(name string, value any, s Source) {
		fmt.Fprintf(&b, "  %-24s %v (%s)\n", name, value, s)
	}
	b.WriteString("gfx: resolved config\n")
	backend := "auto"
	if n := backendName(r.DisplayBackend.Value); n != "" {
		backend = n
	}
	line("Linux.DisplayBackend", backend, r.DisplayBackend.Source)
	line("Linux.WaylandDecoration", decorName(r.WaylandDecoration.Value), r.WaylandDecoration.Source)
	line("Renderer.Driver", r.Driver.Value, r.Driver.Source)
	line("Renderer.Rasterizer", r.Rasterizer.Value, r.Rasterizer.Source)
	line("Diagnostics.GPUValidation", r.GPUValidation.Value, r.GPUValidation.Source)
	line("Diagnostics.Profiler", r.Profiler.Value, r.Profiler.Source)
	line("Diagnostics.Debug", r.Debug.Value, r.Debug.Source)
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "  warning: %s\n", w)
	}
	return b.String()
}

func decorName(d backend.LinuxWaylandDecoration) string {
	switch d {
	case backend.LinuxDecorSSD:
		return "ssd"
	case backend.LinuxDecorLibdecor:
		return "libdecor"
	case backend.LinuxDecorBuiltin:
		return "builtin"
	case backend.LinuxDecorNone:
		return "none"
	default:
		return "auto"
	}
}
