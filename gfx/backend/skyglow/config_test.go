package skyglow

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
)

func linuxTraits() backend.Traits { return backend.Traits{ShortcutOS: "linux"} }

func TestResolveConfigPrecedence(t *testing.T) {
	driver := supportedDrivers()
	tests := []struct {
		name   string
		env    backend.Environment
		cfg    Config
		get    func(resolved) (any, resolve.Source)
		want   any
		source resolve.Source
	}{
		{
			"backend option beats env",
			backend.Environment{KiteBackend: "x11"},
			Config{DisplayBackend: backend.LinuxBackendWayland},
			func(r resolved) (any, resolve.Source) {
				return r.displayBackend.Value, r.displayBackend.Source
			},
			backend.LinuxBackendWayland, resolve.SourceOption,
		},
		{
			"backend env beats auto",
			backend.Environment{KiteBackend: " X11 "},
			Config{},
			func(r resolved) (any, resolve.Source) {
				return r.displayBackend.Value, r.displayBackend.Source
			},
			backend.LinuxBackendX11, resolve.SourceEnv,
		},
		{
			"backend auto",
			backend.Environment{},
			Config{},
			func(r resolved) (any, resolve.Source) {
				return r.displayBackend.Value, r.displayBackend.Source
			},
			backend.LinuxBackendAuto, resolve.SourceAuto,
		},
		{
			"decor option beats env",
			backend.Environment{KiteWaylandDecor: "none"},
			Config{WaylandDecoration: backend.LinuxDecorSSD},
			func(r resolved) (any, resolve.Source) {
				return r.waylandDecoration.Value, r.waylandDecoration.Source
			},
			backend.LinuxDecorSSD, resolve.SourceOption,
		},
		{
			"decor env beats auto",
			backend.Environment{KiteWaylandDecor: "libdecor"},
			Config{},
			func(r resolved) (any, resolve.Source) {
				return r.waylandDecoration.Value, r.waylandDecoration.Source
			},
			backend.LinuxDecorLibdecor, resolve.SourceEnv,
		},
		{
			"decor auto",
			backend.Environment{},
			Config{},
			func(r resolved) (any, resolve.Source) {
				return r.waylandDecoration.Value, r.waylandDecoration.Source
			},
			backend.LinuxDecorAuto, resolve.SourceAuto,
		},
		{
			"validation off option beats env",
			backend.Environment{KiteVulkanValidation: "1"},
			Config{GPUValidation: backend.ToggleOff},
			func(r resolved) (any, resolve.Source) {
				return r.gpuValidation.Value, r.gpuValidation.Source
			},
			false, resolve.SourceOption,
		},
		{
			"validation env beats auto",
			backend.Environment{KiteVulkanValidation: "1"},
			Config{},
			func(r resolved) (any, resolve.Source) {
				return r.gpuValidation.Value, r.gpuValidation.Source
			},
			true, resolve.SourceEnv,
		},
		{
			"validation auto",
			backend.Environment{},
			Config{},
			func(r resolved) (any, resolve.Source) {
				return r.gpuValidation.Value, r.gpuValidation.Source
			},
			false, resolve.SourceAuto,
		},
		{
			"driver option beats env",
			backend.Environment{KiteDriver: "vulkan"},
			Config{Driver: driver[0]},
			func(r resolved) (any, resolve.Source) { return r.driver.Value, r.driver.Source },
			driver[0], resolve.SourceOption,
		},
		{
			"driver env beats auto",
			backend.Environment{KiteDriver: driver[0].String()},
			Config{},
			func(r resolved) (any, resolve.Source) { return r.driver.Value, r.driver.Source },
			driver[0], resolve.SourceEnv,
		},
		{
			"driver auto",
			backend.Environment{},
			Config{},
			func(r resolved) (any, resolve.Source) { return r.driver.Value, r.driver.Source },
			backend.GPUDriverAuto, resolve.SourceAuto,
		},
	}
	if len(driver) == 0 {
		t.Skip("no GPU driver on this platform")
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, err := resolveConfig(tc.env, linuxTraits(), tc.cfg)
			if err != nil {
				t.Fatalf("resolveConfig: %v", err)
			}
			got, src := tc.get(r)
			if got != tc.want || src != tc.source {
				t.Errorf("got (%v, %s), want (%v, %s)", got, src, tc.want, tc.source)
			}
			if len(r.warnings) != 0 {
				t.Errorf("unexpected warnings: %v", r.warnings)
			}
		})
	}
}

func TestResolveConfigInvalidEnvWarns(t *testing.T) {
	tests := []struct {
		name  string
		env   backend.Environment
		field string
		check func(resolved) bool
	}{
		{
			"backend", backend.Environment{KiteBackend: "mir"}, "DisplayBackend",
			func(r resolved) bool {
				return r.displayBackend == resolve.Setting[backend.LinuxDisplayBackend]{}
			},
		},
		{
			"decor", backend.Environment{KiteWaylandDecor: "fancy"}, "WaylandDecoration",
			func(r resolved) bool {
				return r.waylandDecoration == resolve.Setting[backend.LinuxWaylandDecoration]{}
			},
		},
		{
			"driver unknown", backend.Environment{KiteDriver: "bogus"}, "Driver",
			func(r resolved) bool { return r.driver == resolve.Setting[backend.GPUDriver]{} },
		},
		{
			"driver unsupported", backend.Environment{KiteDriver: "webgl"}, "Driver",
			func(r resolved) bool { return r.driver == resolve.Setting[backend.GPUDriver]{} },
		},
		{
			"validation", backend.Environment{KiteVulkanValidation: "maybe"}, "GPUValidation",
			func(r resolved) bool { return r.gpuValidation == resolve.Setting[bool]{} },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, err := resolveConfig(tc.env, linuxTraits(), Config{})
			if err != nil {
				t.Fatalf("resolveConfig: %v", err)
			}
			if len(r.warnings) != 1 || r.warnings[0].Field != tc.field {
				t.Fatalf("warnings = %v, want one for %s", r.warnings, tc.field)
			}
			if !tc.check(r) {
				t.Errorf("value did not fall back to auto: %+v", r)
			}
		})
	}
}

func TestResolveConfigInvalidOptionErrors(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want string
	}{
		{"driver out of range", Config{Driver: 99}, "Driver"},
		{"driver unsupported on os", Config{Driver: backend.GPUDriverWebGL}, "not available"},
		{"toggle out of range", Config{GPUValidation: 7}, "GPUValidation"},
		{"backend out of range", Config{DisplayBackend: 9}, "DisplayBackend"},
		{"decor out of range", Config{WaylandDecoration: 9}, "WaylandDecoration"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resolveConfig(backend.Environment{}, linuxTraits(), tc.cfg)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want mention of %q", err, tc.want)
			}
		})
	}
}

func TestResolveConfigLinuxOnlySettingsOffLinux(t *testing.T) {
	windows := backend.Traits{ShortcutOS: "windows"}
	env := backend.Environment{KiteBackend: "x11", KiteWaylandDecor: "ssd"}
	r, err := resolveConfig(env, windows, Config{})
	if err != nil {
		t.Fatalf("resolveConfig: %v", err)
	}
	if r.displayBackend.Source != resolve.SourceAuto ||
		r.waylandDecoration.Source != resolve.SourceAuto {
		t.Errorf("linux env vars must not apply off linux: %+v", r)
	}

	r, err = resolveConfig(
		backend.Environment{}, windows, Config{DisplayBackend: backend.LinuxBackendX11},
	)
	if err != nil {
		t.Fatalf("resolveConfig: %v", err)
	}
	if w := r.warnings; len(w) != 1 || w[0].Field != "DisplayBackend" {
		t.Errorf("warnings = %v, want DisplayBackend ignored", w)
	}
}
