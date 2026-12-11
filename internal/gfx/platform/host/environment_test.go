package host

import (
	"path/filepath"
	"testing"
)

func TestCaptureEnvironmentFeedsXDG(t *testing.T) {
	home := t.TempDir()
	config := filepath.Join(home, "cfg")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	t.Setenv("GTK_THEME", "Adwaita:dark")

	got := CaptureEnvironment().XDG()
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
