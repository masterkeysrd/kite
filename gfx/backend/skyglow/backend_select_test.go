package skyglow

import (
	"errors"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/platformtest"
)

// stubWindow names the opener that produced it; the selector never calls it.
type stubWindow struct {
	platformtest.Window
	name string
}

var _ backend.Window = stubWindow{}

func TestSelectLinuxWindow(t *testing.T) {
	errWL := errors.New("wl down")
	errX11 := errors.New("x11 down")

	okOpener := func(name string) windowOpener {
		return func(backend.WindowOptions) (backend.Window, error) {
			return stubWindow{name: name}, nil
		}
	}
	failOpener := func(err error) windowOpener {
		return func(backend.WindowOptions) (backend.Window, error) {
			return nil, err
		}
	}

	t.Run("explicit wayland", func(t *testing.T) {
		w, err := selectLinuxWindow(backend.WindowOptions{}, linuxEnv{backend: " Wayland ", x11Display: ":0"}, okOpener("wl"), okOpener("x11"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if w.(stubWindow).name != "wl" {
			t.Fatalf("got %q, want wl", w.(stubWindow).name)
		}
	})

	t.Run("explicit x11", func(t *testing.T) {
		w, err := selectLinuxWindow(backend.WindowOptions{}, linuxEnv{backend: "X11", waylandDisplay: "wayland-0"}, okOpener("wl"), okOpener("x11"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if w.(stubWindow).name != "x11" {
			t.Fatalf("got %q, want x11", w.(stubWindow).name)
		}
	})

	t.Run("unknown backend returns error", func(t *testing.T) {
		_, err := selectLinuxWindow(backend.WindowOptions{}, linuxEnv{backend: "mir"}, okOpener("wl"), okOpener("x11"))
		if err == nil || !strings.Contains(err.Error(), linuxBackendEnvVar) {
			t.Fatalf("err = %v, want error mentioning %s", err, linuxBackendEnvVar)
		}
	})

	t.Run("auto prefers wayland when WAYLAND_DISPLAY set", func(t *testing.T) {
		w, err := selectLinuxWindow(backend.WindowOptions{}, linuxEnv{waylandDisplay: "wayland-0", x11Display: ":0"}, okOpener("wl"), okOpener("x11"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if w.(stubWindow).name != "wl" {
			t.Fatalf("got %q, want wl", w.(stubWindow).name)
		}
	})

	t.Run("auto falls back to x11 when wayland fails", func(t *testing.T) {
		w, err := selectLinuxWindow(backend.WindowOptions{}, linuxEnv{waylandDisplay: "wayland-0", x11Display: ":0"}, failOpener(errWL), okOpener("x11"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if w.(stubWindow).name != "x11" {
			t.Fatalf("got %q, want x11", w.(stubWindow).name)
		}
	})

	t.Run("auto reports combined error if both fail", func(t *testing.T) {
		_, err := selectLinuxWindow(backend.WindowOptions{}, linuxEnv{waylandDisplay: "wayland-0", x11Display: ":0"}, failOpener(errWL), failOpener(errX11))
		if !errors.Is(err, errWL) {
			t.Fatalf("err = %v, want wrapped errWL", err)
		}
	})

	t.Run("auto returns wayland error without DISPLAY", func(t *testing.T) {
		_, err := selectLinuxWindow(backend.WindowOptions{}, linuxEnv{waylandDisplay: "wayland-0"}, failOpener(errWL), okOpener("x11"))
		if !errors.Is(err, errWL) {
			t.Fatalf("err = %v, want %v", err, errWL)
		}
	})

	t.Run("auto uses x11 when only DISPLAY set", func(t *testing.T) {
		w, err := selectLinuxWindow(backend.WindowOptions{}, linuxEnv{x11Display: ":0"}, okOpener("wl"), okOpener("x11"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if w.(stubWindow).name != "x11" {
			t.Fatalf("got %q, want x11", w.(stubWindow).name)
		}
	})

	t.Run("neither display set returns clear error", func(t *testing.T) {
		_, err := selectLinuxWindow(backend.WindowOptions{}, linuxEnv{}, okOpener("wl"), okOpener("x11"))
		if err == nil {
			t.Fatal("expected error when neither WAYLAND_DISPLAY nor DISPLAY is set")
		}
	})

	t.Run("config forces wayland without displays", func(t *testing.T) {
		opts := backend.WindowOptions{Linux: backend.LinuxWindowConfig{DisplayBackend: backend.LinuxBackendWayland}}
		w, err := selectLinuxWindow(opts, linuxEnv{}, okOpener("wl"), okOpener("x11"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if w.(stubWindow).name != "wl" {
			t.Fatalf("got %q, want wl", w.(stubWindow).name)
		}
	})

	t.Run("config forces x11 even when WAYLAND_DISPLAY set", func(t *testing.T) {
		opts := backend.WindowOptions{Linux: backend.LinuxWindowConfig{DisplayBackend: backend.LinuxBackendX11}}
		w, err := selectLinuxWindow(opts, linuxEnv{waylandDisplay: "wayland-0", x11Display: ":0"}, okOpener("wl"), okOpener("x11"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if w.(stubWindow).name != "x11" {
			t.Fatalf("got %q, want x11", w.(stubWindow).name)
		}
	})

	t.Run("env backend overrides config", func(t *testing.T) {
		opts := backend.WindowOptions{Linux: backend.LinuxWindowConfig{DisplayBackend: backend.LinuxBackendWayland}}
		w, err := selectLinuxWindow(opts, linuxEnv{backend: "x11", waylandDisplay: "wayland-0", x11Display: ":0"}, okOpener("wl"), okOpener("x11"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if w.(stubWindow).name != "x11" {
			t.Fatalf("got %q, want x11 (env override)", w.(stubWindow).name)
		}
	})

	t.Run("auto config keeps wayland preference", func(t *testing.T) {
		opts := backend.WindowOptions{Linux: backend.LinuxWindowConfig{DisplayBackend: backend.LinuxBackendAuto}}
		w, err := selectLinuxWindow(opts, linuxEnv{waylandDisplay: "wayland-0", x11Display: ":0"}, okOpener("wl"), okOpener("x11"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if w.(stubWindow).name != "wl" {
			t.Fatalf("got %q, want wl", w.(stubWindow).name)
		}
	})
}
