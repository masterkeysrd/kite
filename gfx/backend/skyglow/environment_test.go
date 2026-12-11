package skyglow

import (
	"path/filepath"
	"testing"
)

func TestCaptureEnvironmentReadsDesktopVariables(t *testing.T) {
	home := t.TempDir()
	config := filepath.Join(home, "cfg")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	t.Setenv("GTK_THEME", "Adwaita:dark")
	t.Setenv("KITE_GFX_BACKEND", "x11")

	got := captureEnvironment()
	if got.Home != home || got.XDGConfigHome != config {
		t.Errorf("Home = %q, XDGConfigHome = %q", got.Home, got.XDGConfigHome)
	}
	if got.XDGDataHome != "" {
		t.Errorf("XDGDataHome = %q, want empty", got.XDGDataHome)
	}
	if want := filepath.Join(home, "run"); got.XDGRuntimeDir != want {
		t.Errorf("XDGRuntimeDir = %q, want %q", got.XDGRuntimeDir, want)
	}
	if got.XDGCurrentDesktop != "KDE" || got.GTKTheme != "Adwaita:dark" {
		t.Errorf("desktop = %q, GTK theme = %q", got.XDGCurrentDesktop, got.GTKTheme)
	}
	if got.KiteBackend != "x11" {
		t.Errorf("KiteBackend = %q, want x11", got.KiteBackend)
	}
}
