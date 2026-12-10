package host

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func linuxTraits() platform.Traits { return platform.Traits{ShortcutOS: "linux"} }

func TestResolveAppPrecedence(t *testing.T) {
	tests := []struct {
		name   string
		env    Environment
		cfg    Config
		get    func(AppResolved) (any, Source)
		want   any
		source Source
	}{
		{"backend option beats env", Environment{KiteBackend: "x11"}, Config{Linux: LinuxConfig{DisplayBackend: platform.LinuxBackendWayland}},
			func(r AppResolved) (any, Source) { return r.DisplayBackend.Value, r.DisplayBackend.Source }, platform.LinuxBackendWayland, SourceOption},
		{"backend env beats auto", Environment{KiteBackend: " X11 "}, Config{},
			func(r AppResolved) (any, Source) { return r.DisplayBackend.Value, r.DisplayBackend.Source }, platform.LinuxBackendX11, SourceEnv},
		{"backend auto", Environment{}, Config{},
			func(r AppResolved) (any, Source) { return r.DisplayBackend.Value, r.DisplayBackend.Source }, platform.LinuxBackendAuto, SourceAuto},
		{"decor option beats env", Environment{KiteWaylandDecor: "none"}, Config{Linux: LinuxConfig{WaylandDecoration: platform.LinuxDecorSSD}},
			func(r AppResolved) (any, Source) { return r.WaylandDecoration.Value, r.WaylandDecoration.Source }, platform.LinuxDecorSSD, SourceOption},
		{"decor env beats auto", Environment{KiteWaylandDecor: "libdecor"}, Config{},
			func(r AppResolved) (any, Source) { return r.WaylandDecoration.Value, r.WaylandDecoration.Source }, platform.LinuxDecorLibdecor, SourceEnv},
		{"decor auto", Environment{}, Config{},
			func(r AppResolved) (any, Source) { return r.WaylandDecoration.Value, r.WaylandDecoration.Source }, platform.LinuxDecorAuto, SourceAuto},
		{"rasterizer option beats env", Environment{KiteRasterizer: "go"}, Config{Renderer: RendererConfig{Rasterizer: platform.RasterizerNative}},
			func(r AppResolved) (any, Source) { return r.Rasterizer.Value, r.Rasterizer.Source }, platform.RasterizerNative, SourceOption},
		{"rasterizer env beats auto", Environment{KiteRasterizer: "GO"}, Config{},
			func(r AppResolved) (any, Source) { return r.Rasterizer.Value, r.Rasterizer.Source }, platform.RasterizerGo, SourceEnv},
		{"rasterizer auto", Environment{}, Config{},
			func(r AppResolved) (any, Source) { return r.Rasterizer.Value, r.Rasterizer.Source }, platform.RasterizerAuto, SourceAuto},
		{"validation off option beats env", Environment{KiteVulkanValidation: "1"}, Config{Diagnostics: DiagnosticsConfig{GPUValidation: platform.ToggleOff}},
			func(r AppResolved) (any, Source) { return r.GPUValidation.Value, r.GPUValidation.Source }, false, SourceOption},
		{"validation env beats auto", Environment{KiteVulkanValidation: "1"}, Config{},
			func(r AppResolved) (any, Source) { return r.GPUValidation.Value, r.GPUValidation.Source }, true, SourceEnv},
		{"validation auto", Environment{}, Config{},
			func(r AppResolved) (any, Source) { return r.GPUValidation.Value, r.GPUValidation.Source }, false, SourceAuto},
		{"debug option beats env", Environment{KiteDebug: "0"}, Config{Diagnostics: DiagnosticsConfig{Debug: platform.ToggleOn}},
			func(r AppResolved) (any, Source) { return r.Debug.Value, r.Debug.Source }, true, SourceOption},
		{"debug env beats auto", Environment{KiteDebug: "1"}, Config{},
			func(r AppResolved) (any, Source) { return r.Debug.Value, r.Debug.Source }, true, SourceEnv},
		{"debug auto", Environment{}, Config{},
			func(r AppResolved) (any, Source) { return r.Debug.Value, r.Debug.Source }, false, SourceAuto},
		{"profiler option", Environment{}, Config{Diagnostics: DiagnosticsConfig{Profiler: platform.ToggleOn}},
			func(r AppResolved) (any, Source) { return r.Profiler.Value, r.Profiler.Source }, true, SourceOption},
		{"driver option beats env", Environment{KiteDriver: "vulkan"}, Config{Renderer: RendererConfig{Driver: supportedDrivers()[0]}},
			func(r AppResolved) (any, Source) { return r.Driver.Value, r.Driver.Source }, supportedDrivers()[0], SourceOption},
		{"driver env beats auto", Environment{KiteDriver: supportedDrivers()[0].String()}, Config{},
			func(r AppResolved) (any, Source) { return r.Driver.Value, r.Driver.Source }, supportedDrivers()[0], SourceEnv},
		{"driver auto", Environment{}, Config{},
			func(r AppResolved) (any, Source) { return r.Driver.Value, r.Driver.Source }, platform.GPUDriverAuto, SourceAuto},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, err := New(State{Env: tc.env, Traits: linuxTraits(), App: tc.cfg})
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			got, src := tc.get(h.Resolved())
			if got != tc.want || src != tc.source {
				t.Errorf("got (%v, %s), want (%v, %s)", got, src, tc.want, tc.source)
			}
			if len(h.Resolved().Warnings) != 0 {
				t.Errorf("unexpected warnings: %v", h.Resolved().Warnings)
			}
		})
	}
}

func TestResolveAppInvalidEnvWarns(t *testing.T) {
	tests := []struct {
		name  string
		env   Environment
		field string
		check func(AppResolved) bool
	}{
		{"backend", Environment{KiteBackend: "mir"}, "Linux.DisplayBackend", func(r AppResolved) bool { return r.DisplayBackend == Setting[platform.LinuxDisplayBackend]{} }},
		{"decor", Environment{KiteWaylandDecor: "fancy"}, "Linux.WaylandDecoration", func(r AppResolved) bool { return r.WaylandDecoration == Setting[platform.LinuxWaylandDecoration]{} }},
		{"driver unknown", Environment{KiteDriver: "bogus"}, "Renderer.Driver", func(r AppResolved) bool { return r.Driver == Setting[platform.GPUDriver]{} }},
		{"driver unsupported", Environment{KiteDriver: "webgl"}, "Renderer.Driver", func(r AppResolved) bool { return r.Driver == Setting[platform.GPUDriver]{} }},
		{"rasterizer", Environment{KiteRasterizer: "cairo"}, "Renderer.Rasterizer", func(r AppResolved) bool { return r.Rasterizer == Setting[platform.Rasterizer]{} }},
		{"validation", Environment{KiteVulkanValidation: "maybe"}, "Diagnostics.GPUValidation", func(r AppResolved) bool { return r.GPUValidation == Setting[bool]{} }},
		{"debug", Environment{KiteDebug: "loud"}, "Diagnostics.Debug", func(r AppResolved) bool { return r.Debug == Setting[bool]{} }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, err := New(State{Env: tc.env, Traits: linuxTraits()})
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			r := h.Resolved()
			if len(r.Warnings) != 1 || r.Warnings[0].Field != tc.field {
				t.Fatalf("warnings = %v, want one for %s", r.Warnings, tc.field)
			}
			if !tc.check(r) {
				t.Errorf("value did not fall back to auto: %+v", r)
			}
			if got := h.Warnings(); len(got) != 1 {
				t.Errorf("Host.Warnings = %v, want the app warning", got)
			}
		})
	}
}

func TestResolveAppInvalidOptionErrors(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want string
	}{
		{"driver out of range", Config{Renderer: RendererConfig{Driver: 99}}, "Renderer.Driver"},
		{"driver unsupported on os", Config{Renderer: RendererConfig{Driver: platform.GPUDriverWebGL}}, "not available"},
		{"rasterizer out of range", Config{Renderer: RendererConfig{Rasterizer: 9}}, "Renderer.Rasterizer"},
		{"toggle out of range", Config{Diagnostics: DiagnosticsConfig{Debug: 7}}, "Diagnostics.Debug"},
		{"backend out of range", Config{Linux: LinuxConfig{DisplayBackend: 9}}, "Linux.DisplayBackend"},
		{"decor out of range", Config{Linux: LinuxConfig{WaylandDecoration: 9}}, "Linux.WaylandDecoration"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := New(State{Traits: linuxTraits(), App: tc.cfg})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want mention of %q", err, tc.want)
			}
		})
	}
}

func TestResolveAppLinuxOnlySettingsOffLinux(t *testing.T) {
	env := Environment{KiteBackend: "x11", KiteWaylandDecor: "ssd"}
	h, err := New(State{Env: env, Traits: platform.Traits{ShortcutOS: "windows"}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if r := h.Resolved(); r.DisplayBackend.Source != SourceAuto || r.WaylandDecoration.Source != SourceAuto {
		t.Errorf("linux env vars must not apply off linux: %+v", r)
	}

	h, err = New(State{Traits: platform.Traits{ShortcutOS: "windows"}, App: Config{Linux: LinuxConfig{DisplayBackend: platform.LinuxBackendX11}}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if w := h.Resolved().Warnings; len(w) != 1 || w[0].Field != "Linux.DisplayBackend" {
		t.Errorf("warnings = %v, want Linux.DisplayBackend ignored", w)
	}
}

func TestParseSwitch(t *testing.T) {
	for in, want := range map[string]bool{"1": true, "TRUE": true, " on ": true, "yes": true, "0": false, "false": false, "off": false, "No": false} {
		if got, ok := parseSwitch(in); !ok || got != want {
			t.Errorf("parseSwitch(%q) = %v, %v; want %v, true", in, got, ok, want)
		}
	}
	if _, ok := parseSwitch("2"); ok {
		t.Error("parseSwitch(2) must be invalid")
	}
}

func TestAppResolvedString(t *testing.T) {
	h, err := New(State{Env: Environment{KiteDriver: "bogus", KiteRasterizer: "go"}, Traits: linuxTraits()})
	if err != nil {
		t.Fatal(err)
	}
	got := h.Resolved().String()
	for _, want := range []string{"Renderer.Rasterizer", "go (env)", "Renderer.Driver", "auto (auto)", "warning: Renderer.Driver"} {
		if !strings.Contains(got, want) {
			t.Errorf("report missing %q:\n%s", want, got)
		}
	}
}

func TestCaptureEnvironment(t *testing.T) {
	t.Setenv("KITE_GFX_BACKEND", "x11")
	t.Setenv("KITE_GFX_DEBUG", "1")
	t.Setenv("GTK_THEME", "Adwaita:dark")
	env := CaptureEnvironment()
	if env.KiteBackend != "x11" || env.KiteDebug != "1" || env.GTKTheme != "Adwaita:dark" {
		t.Errorf("CaptureEnvironment = %+v", env)
	}
}
