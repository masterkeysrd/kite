package skyglow

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
)

func TestConfigResolution(t *testing.T) {
	tests := []struct {
		name       string
		cfg        Config
		env        map[string]string
		wantErr    bool
		wantValid  bool
		wantSource host.Source
	}{
		{name: "zero config auto-detects", wantSource: host.SourceAuto},
		{
			name:       "explicit validation wins",
			cfg:        Config{GPUValidation: backend.ToggleOn},
			wantValid:  true,
			wantSource: host.SourceOption,
		},
		{
			name:       "explicit validation beats the environment",
			cfg:        Config{GPUValidation: backend.ToggleOn},
			env:        map[string]string{"KITE_VULKAN_VALIDATION": "0"},
			wantValid:  true,
			wantSource: host.SourceOption,
		},
		{
			name:       "environment validation applies without an explicit value",
			env:        map[string]string{"KITE_VULKAN_VALIDATION": "1"},
			wantValid:  true,
			wantSource: host.SourceEnv,
		},
		{
			name:       "invalid environment value falls back to auto",
			env:        map[string]string{"KITE_VULKAN_VALIDATION": "maybe"},
			wantSource: host.SourceAuto,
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
			got := b.host.Resolved().GPUValidation
			if got.Value != tc.wantValid || got.Source != tc.wantSource {
				t.Fatalf("GPUValidation = %+v, want value %v from %v",
					got, tc.wantValid, tc.wantSource)
			}
		})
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
		{"UploadTextures", func() error { return b.UploadTextures(nil) }},
		{"CreateWindow", func() error {
			_, err := b.CreateWindow(backend.WindowOptions{})
			return err
		}},
		{"AddTray", func() error {
			_, err := b.AddTray(backend.TrayOptions{})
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
	b.SetModalDelivery(func([]backend.Event) {})
	buf := []backend.Event{{Window: 1}}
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
