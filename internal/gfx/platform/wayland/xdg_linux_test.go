//go:build linux

package wayland

import (
	"path/filepath"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestXDGEnvMapsEnvironment(t *testing.T) {
	home := t.TempDir()
	config := filepath.Join(home, "cfg")
	got := xdgEnv(backend.Environment{
		Home:              home,
		XDGConfigHome:     config,
		XDGRuntimeDir:     filepath.Join(home, "run"),
		XDGCurrentDesktop: "KDE",
		GTKTheme:          "Adwaita:dark",
	})
	if got.UserConfigHome() != config {
		t.Errorf("UserConfigHome = %q, want %q", got.UserConfigHome(), config)
	}
	if want := filepath.Join(home, ".local", "share"); got.UserDataHome() != want {
		t.Errorf("UserDataHome = %q, want the home fallback %q", got.UserDataHome(), want)
	}
	if want := filepath.Join(home, "run"); got.UserRuntimeDir() != want {
		t.Errorf("UserRuntimeDir = %q, want %q", got.UserRuntimeDir(), want)
	}
	if got.CurrentDesktop != "KDE" || got.GTKTheme != "Adwaita:dark" {
		t.Errorf("desktop = %q, GTK theme = %q", got.CurrentDesktop, got.GTKTheme)
	}
}
