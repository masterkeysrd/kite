package host

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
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
	Driver     platform.GPUDriver
	Rasterizer platform.Rasterizer
}

// DiagnosticsConfig holds debugging switches.
type DiagnosticsConfig struct {
	GPUValidation platform.Toggle
	// Profiler is reserved: no profiler feature backs it yet.
	Profiler platform.Toggle
	Debug    platform.Toggle
}

// LinuxConfig holds app-level Linux settings.
type LinuxConfig struct {
	DisplayBackend    platform.LinuxDisplayBackend
	WaylandDecoration platform.LinuxWaylandDecoration
}

// AppResolved is the result of resolving [Config] against the [Environment]:
// every value with its [Source], plus the warnings produced on the way.
type AppResolved struct {
	DisplayBackend    Setting[platform.LinuxDisplayBackend]
	WaylandDecoration Setting[platform.LinuxWaylandDecoration]
	Driver            Setting[platform.GPUDriver]
	Rasterizer        Setting[platform.Rasterizer]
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

func parseBackend(s string) (platform.LinuxDisplayBackend, bool) {
	switch normalize(s) {
	case "auto":
		return platform.LinuxBackendAuto, true
	case Wayland:
		return platform.LinuxBackendWayland, true
	case X11:
		return platform.LinuxBackendX11, true
	}
	return 0, false
}

func backendName(b platform.LinuxDisplayBackend) string {
	switch b {
	case platform.LinuxBackendWayland:
		return Wayland
	case platform.LinuxBackendX11:
		return X11
	default:
		return ""
	}
}

func parseDriver(s string) (platform.GPUDriver, bool) {
	switch normalize(s) {
	case "auto":
		return platform.GPUDriverAuto, true
	case "metal":
		return platform.GPUDriverMetal, true
	case "vulkan":
		return platform.GPUDriverVulkan, true
	case "d3d11":
		return platform.GPUDriverD3D11, true
	case "webgl":
		return platform.GPUDriverWebGL, true
	}
	return 0, false
}

func parseRasterizer(s string) (platform.Rasterizer, bool) {
	switch normalize(s) {
	case "auto":
		return platform.RasterizerAuto, true
	case "native":
		return platform.RasterizerNative, true
	case "go":
		return platform.RasterizerGo, true
	}
	return 0, false
}

func parseDecor(s string) (platform.LinuxWaylandDecoration, bool) {
	switch normalize(s) {
	case "auto":
		return platform.LinuxDecorAuto, true
	case "ssd":
		return platform.LinuxDecorSSD, true
	case "libdecor":
		return platform.LinuxDecorLibdecor, true
	case "builtin":
		return platform.LinuxDecorBuiltin, true
	case "none":
		return platform.LinuxDecorNone, true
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
	if c.Renderer.Driver > platform.GPUDriverWebGL {
		errs = append(errs, fmt.Errorf("gfx: unknown Renderer.Driver %d", c.Renderer.Driver))
	}
	if c.Renderer.Rasterizer > platform.RasterizerGo {
		errs = append(errs, fmt.Errorf("gfx: unknown Renderer.Rasterizer %d", c.Renderer.Rasterizer))
	}
	for name, t := range map[string]platform.Toggle{
		"Diagnostics.GPUValidation": c.Diagnostics.GPUValidation,
		"Diagnostics.Profiler":      c.Diagnostics.Profiler,
		"Diagnostics.Debug":         c.Diagnostics.Debug,
	} {
		if t > platform.ToggleOff {
			errs = append(errs, fmt.Errorf("gfx: unknown %s %d", name, t))
		}
	}
	if c.Linux.DisplayBackend > platform.LinuxBackendX11 {
		errs = append(errs, fmt.Errorf("gfx: unknown Linux.DisplayBackend %d (want auto, wayland or x11)", c.Linux.DisplayBackend))
	}
	if c.Linux.WaylandDecoration > platform.LinuxDecorNone {
		errs = append(errs, fmt.Errorf("gfx: unknown Linux.WaylandDecoration %d", c.Linux.WaylandDecoration))
	}
	return errors.Join(errs...)
}

func resolveToggle(opt platform.Toggle, envValue, envName, field string, warns *[]Warning) Setting[bool] {
	switch opt {
	case platform.ToggleOn:
		return Setting[bool]{true, SourceOption}
	case platform.ToggleOff:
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

func resolveApp(env Environment, traits platform.Traits, cfg Config) (AppResolved, error) {
	if err := cfg.validate(); err != nil {
		return AppResolved{}, err
	}
	var r AppResolved
	warns := &r.Warnings
	isLinux := traits.ShortcutOS == "linux"

	switch {
	case cfg.Linux.DisplayBackend != platform.LinuxBackendAuto:
		r.DisplayBackend = Setting[platform.LinuxDisplayBackend]{cfg.Linux.DisplayBackend, SourceOption}
		if !isLinux {
			*warns = append(*warns, Warning{"Linux.DisplayBackend", "ignored: not running on linux"})
		}
	case strings.TrimSpace(env.KiteBackend) != "":
		b, ok := parseBackend(env.KiteBackend)
		switch {
		case !ok:
			*warns = append(*warns, Warning{"Linux.DisplayBackend", fmt.Sprintf("invalid %s %q (want wayland or x11); using auto", envBackend, env.KiteBackend)})
		case isLinux:
			r.DisplayBackend = Setting[platform.LinuxDisplayBackend]{b, SourceEnv}
		}
	}

	switch {
	case cfg.Linux.WaylandDecoration != platform.LinuxDecorAuto:
		r.WaylandDecoration = Setting[platform.LinuxWaylandDecoration]{cfg.Linux.WaylandDecoration, SourceOption}
		if !isLinux {
			*warns = append(*warns, Warning{"Linux.WaylandDecoration", "ignored: not running on linux"})
		}
	case strings.TrimSpace(env.KiteWaylandDecor) != "":
		d, ok := parseDecor(env.KiteWaylandDecor)
		switch {
		case !ok:
			*warns = append(*warns, Warning{"Linux.WaylandDecoration", fmt.Sprintf("invalid %s %q (want ssd, libdecor, builtin or none); using auto", envDecor, env.KiteWaylandDecor)})
		case isLinux:
			r.WaylandDecoration = Setting[platform.LinuxWaylandDecoration]{d, SourceEnv}
		}
	}

	supported := supportedDrivers()
	switch {
	case cfg.Renderer.Driver != platform.GPUDriverAuto:
		if !slices.Contains(supported, cfg.Renderer.Driver) {
			return AppResolved{}, fmt.Errorf("gfx: Renderer.Driver %s is not available on %s (want one of %v)", cfg.Renderer.Driver, traits.ShortcutOS, supported)
		}
		r.Driver = Setting[platform.GPUDriver]{cfg.Renderer.Driver, SourceOption}
	case strings.TrimSpace(env.KiteDriver) != "":
		d, ok := parseDriver(env.KiteDriver)
		switch {
		case !ok:
			*warns = append(*warns, Warning{"Renderer.Driver", fmt.Sprintf("invalid %s %q; using auto", envDriver, env.KiteDriver)})
		case d == platform.GPUDriverAuto:
		case !slices.Contains(supported, d):
			*warns = append(*warns, Warning{"Renderer.Driver", fmt.Sprintf("%s %q is not available on %s (want one of %v); using auto", envDriver, env.KiteDriver, traits.ShortcutOS, supported)})
		default:
			r.Driver = Setting[platform.GPUDriver]{d, SourceEnv}
		}
	}

	switch {
	case cfg.Renderer.Rasterizer != platform.RasterizerAuto:
		r.Rasterizer = Setting[platform.Rasterizer]{cfg.Renderer.Rasterizer, SourceOption}
	case strings.TrimSpace(env.KiteRasterizer) != "":
		rz, ok := parseRasterizer(env.KiteRasterizer)
		switch {
		case !ok:
			*warns = append(*warns, Warning{"Renderer.Rasterizer", fmt.Sprintf("invalid %s %q (want native or go); using auto", envRasterizer, env.KiteRasterizer)})
		case rz != platform.RasterizerAuto:
			r.Rasterizer = Setting[platform.Rasterizer]{rz, SourceEnv}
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

func decorName(d platform.LinuxWaylandDecoration) string {
	switch d {
	case platform.LinuxDecorSSD:
		return "ssd"
	case platform.LinuxDecorLibdecor:
		return "libdecor"
	case platform.LinuxDecorBuiltin:
		return "builtin"
	case platform.LinuxDecorNone:
		return "none"
	default:
		return "auto"
	}
}
