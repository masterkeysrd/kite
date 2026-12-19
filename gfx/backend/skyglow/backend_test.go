package skyglow

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
)

func TestConfigResolution(t *testing.T) {
	tests := []struct {
		name       string
		cfg        Config
		env        map[string]string
		wantErr    bool
		wantValid  bool
		wantSource resolve.Source
	}{
		{name: "zero config auto-detects", wantSource: resolve.SourceAuto},
		{
			name:       "explicit validation wins",
			cfg:        Config{GPUValidation: backend.ToggleOn},
			wantValid:  true,
			wantSource: resolve.SourceOption,
		},
		{
			name:       "explicit validation beats the environment",
			cfg:        Config{GPUValidation: backend.ToggleOn},
			env:        map[string]string{"KITE_VULKAN_VALIDATION": "0"},
			wantValid:  true,
			wantSource: resolve.SourceOption,
		},
		{
			name:       "environment validation applies without an explicit value",
			env:        map[string]string{"KITE_VULKAN_VALIDATION": "1"},
			wantValid:  true,
			wantSource: resolve.SourceEnv,
		},
		{
			name:       "invalid environment value falls back to auto",
			env:        map[string]string{"KITE_VULKAN_VALIDATION": "maybe"},
			wantSource: resolve.SourceAuto,
		},
		{name: "unknown explicit driver is an error", cfg: Config{Driver: 99}, wantErr: true},
		{
			name:    "unknown explicit display backend is an error",
			cfg:     Config{DisplayBackend: 99},
			wantErr: true,
		},
		{
			name:    "unknown explicit decoration is an error",
			cfg:     Config{WaylandDecoration: 99},
			wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, key := range []string{
				"KITE_VULKAN_VALIDATION", "KITE_GFX_DRIVER", "KITE_GFX_BACKEND", "KITE_WAYLAND_DECOR",
			} {
				t.Setenv(key, tc.env[key])
			}
			b, err := New(tc.cfg)
			if tc.wantErr {
				if err == nil {
					t.Fatal("New succeeded, want an error")
				}
				if !strings.HasPrefix(err.Error(), "skyglow:") {
					t.Fatalf("error %q does not name the backend", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			got := b.cfg.gpuValidation
			if got.Value != tc.wantValid || got.Source != tc.wantSource {
				t.Fatalf("GPUValidation = %+v, want value %v from %v",
					got, tc.wantValid, tc.wantSource)
			}
		})
	}
}

type stubPlatform struct{}

func (stubPlatform) SupportsTray() bool           { return false }
func (stubPlatform) OpenTray() (tray.Tray, error) { return tray.NewMemoryTray(), nil }

func (stubPlatform) Start(backend.StartOptions) error { return nil }
func (stubPlatform) Close()                           {}
func (stubPlatform) CreateWindow(
	backend.WindowOptions, backend.Inbox, platform.Target,
) (platform.Window, error) {
	return nil, nil
}
func (stubPlatform) PollEvents(_ time.Time, buf []backend.RawEvent) []backend.RawEvent {
	return buf
}
func (stubPlatform) Wake() {}

type nopInbox struct{}

func (nopInbox) Post(backend.RawEvent) {}

type trayPlatform struct {
	stubPlatform
	supported bool
}

func (p trayPlatform) SupportsTray() bool { return p.supported }

func TestSupportsTrayAsksThePlatform(t *testing.T) {
	tests := []struct {
		name string
		app  platform.WindowSystem
		want bool
	}{
		{"not started", nil, false},
		{"platform cannot tell", stubPlatform{}, false},
		{"platform has a tray", trayPlatform{supported: true}, true},
		{"platform has no tray", trayPlatform{supported: false}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := &Backend{app: tc.app}
			if got := b.SupportsTray(); got != tc.want {
				t.Errorf("SupportsTray() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCreateWindowInheritsResolvedLinuxSettings(t *testing.T) {
	var got backend.WindowOptions
	env := backend.Environment{GTKTheme: "dark"}
	b := &Backend{
		env: env,
		cfg: resolved{
			displayBackend:    resolve.Setting[backend.LinuxDisplayBackend]{Value: backend.LinuxBackendX11},
			waylandDecoration: resolve.Setting[backend.LinuxWaylandDecoration]{Value: backend.LinuxDecorNone},
		},
		app: capturePlatform{opts: &got},
	}
	if _, err := b.CreateWindow(backend.WindowOptions{}, nopInbox{}); err != nil {
		t.Fatal(err)
	}
	if got.Env != env || got.Linux.DisplayBackend != backend.LinuxBackendX11 ||
		got.Linux.WaylandDecoration != backend.LinuxDecorNone {
		t.Errorf("auto settings did not inherit the backend's: %+v", got)
	}

	explicit := backend.WindowOptions{Linux: backend.LinuxWindowConfig{
		DisplayBackend:    backend.LinuxBackendWayland,
		WaylandDecoration: backend.LinuxDecorSSD,
	}}
	if _, err := b.CreateWindow(explicit, nopInbox{}); err != nil {
		t.Fatal(err)
	}
	if got.Linux.DisplayBackend != backend.LinuxBackendWayland ||
		got.Linux.WaylandDecoration != backend.LinuxDecorSSD {
		t.Errorf("explicit window settings must beat the backend's: %+v", got.Linux)
	}
}

type capturePlatform struct {
	stubPlatform
	opts *backend.WindowOptions
	in   *backend.Inbox
}

func (p capturePlatform) CreateWindow(
	opts backend.WindowOptions,
	in backend.Inbox,
	_ platform.Target,
) (platform.Window, error) {
	*p.opts = opts
	if p.in != nil {
		*p.in = in
	}
	return nil, nil
}

// recordInbox keeps every event posted to it, in order.
type recordInbox struct{ posted []backend.RawEvent }

func (r *recordInbox) Post(raw backend.RawEvent) { r.posted = append(r.posted, raw) }

func TestCreateWindowForwardsTheInbox(t *testing.T) {
	var opts backend.WindowOptions
	var got backend.Inbox
	b := &Backend{app: capturePlatform{opts: &opts, in: &got}}
	want := new(recordInbox)
	if _, err := b.CreateWindow(backend.WindowOptions{}, want); err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("platform got no inbox")
	}
	resize := &backend.RawResizeEvent{Width: 10, Height: 20, Scale: 1}
	got.Post(resize)
	if len(want.posted) != 1 || want.posted[0] != backend.RawEvent(resize) {
		t.Fatalf("platform event reached the app as %v, want %v at once", want.posted, resize)
	}
	got.Post(&backend.RawCapsChangeEvent{Caps: backend.CapAppMenu})
	if len(want.posted) != 1 {
		t.Errorf("caps change reached the app before the window published it: %v",
			want.posted)
	}
}

func TestOperationsBeforeStartFailCleanly(t *testing.T) {
	b, err := New(Config{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	tests := []struct {
		name string
		call func() error
	}{
		{"texture surface", func() error {
			win, err := b.CreateWindow(backend.WindowOptions{}, nopInbox{})
			if win != nil {
				t.Error("unstarted backend returned a window for texture definitions")
			}
			return err
		}},
		{"CreateWindow", func() error {
			_, err := b.CreateWindow(backend.WindowOptions{}, nopInbox{})
			return err
		}},
		{"CreateTray", func() error {
			_, err := b.CreateTray(backend.TrayOptions{})
			return err
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(); err == nil {
				t.Errorf("%s before Start succeeded, want an error", tc.name)
			}
		})
	}
	if b.SupportsTray() {
		t.Error("an unstarted backend reports a tray")
	}
	b.Wake()
	buf := []backend.RawEvent{&backend.RawQuitRequestEvent{}}
	if got := b.PollEvents(time.Now().Add(time.Hour), buf); len(got) != 1 {
		t.Errorf("PollEvents before Start returned %d events, want the buffer back", len(got))
	}
	if err := b.Close(); err != nil {
		t.Errorf("Close before Start = %v, want nil", err)
	}
}

func TestStartWithoutDisplayReportsAnError(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Setenv("KITE_GFX_BACKEND", "")
		t.Setenv("WAYLAND_DISPLAY", "")
		t.Setenv("DISPLAY", "")
	}
	b, err := New(Config{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	err = b.Start(backend.StartOptions{})
	if err != nil {
		if !strings.HasPrefix(err.Error(), "skyglow:") {
			t.Fatalf("Start error %q does not name the backend", err)
		}
		if again := b.Close(); again != nil {
			t.Fatalf("Close after a failed Start = %v, want nil", again)
		}
		return
	}
	t.Cleanup(func() { _ = b.Close() })
	if err := b.Start(backend.StartOptions{}); err == nil {
		t.Error("second Start succeeded, want an error")
	}
	start := time.Now()
	b.PollEvents(time.Time{}, nil)
	if time.Since(start) > 5*time.Second {
		t.Error("PollEvents with the zero until waited")
	}
}
