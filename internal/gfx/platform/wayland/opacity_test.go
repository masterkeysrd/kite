//go:build linux

package wayland

import (
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func TestWaylandTransparentSurfaceFlags(t *testing.T) {
	base := func() *Window {
		return &Window{ownsDisplay: true, opacity: 1}
	}

	w := base()
	if w.TransparentSurface() {
		t.Error("default window must not request a transparent surface")
	}
	w.transparent = true
	if !w.TransparentSurface() {
		t.Error("transparent option must request a transparent surface")
	}

	w = base()
	w.opacity = 0.5
	if !w.TransparentSurface() {
		t.Error("partial opacity must request a transparent surface")
	}

	w = base()
	w.titleBarStyle = contract.TitleBarCustom
	if !w.TransparentSurface() {
		t.Error("custom titlebar must request a transparent surface")
	}

	w = base()
	w.backdropActive = true
	if !w.TransparentSurface() {
		t.Error("active backdrop must request a transparent surface")
	}

	w = &Window{ownsDisplay: false, role: contract.WindowRolePanel, opacity: 1}
	if !w.TransparentSurface() {
		t.Error("child panel popups must request a transparent surface")
	}
}

func TestWaylandSetOpacityClamps(t *testing.T) {
	w := &Window{opacity: 1}
	if w.SetOpacity(2) {
		t.Error("SetOpacity must return false so the engine applies client-side opacity")
	}
	if got := w.Opacity(); got != 1 {
		t.Errorf("Opacity() = %v, want 1 after clamping high", got)
	}
	if !w.SetOpacity(-1) || w.Opacity() != 0 {
		t.Errorf("Opacity() = %v, want 0 after clamping low", w.Opacity())
	}
	w.SetOpacity(0.25)
	if got := w.Opacity(); got != 0.25 {
		t.Errorf("Opacity() = %v, want 0.25", got)
	}
	if !w.TransparentSurface() {
		t.Error("partial opacity window must report a transparent surface")
	}

	nan := float32(0)
	nan = nan / nan
	if !w.SetOpacity(nan) || w.Opacity() != 1 {
		t.Errorf("Opacity() = %v after NaN, want 1", w.Opacity())
	}
}

func TestWaylandBackdropModeSuppression(t *testing.T) {
	suppressed := &Window{opacity: 1, linuxCfg: contract.LinuxWindowConfig{BackdropMode: contract.LinuxBackdropNone}}
	if suppressed.SetBackdrop(theme.BackdropWindow) {
		t.Error("LinuxBackdropNone must suppress the native blur backdrop")
	}
	if suppressed.BackdropActive() {
		t.Error("suppressed backdrop must stay inactive")
	}
	if suppressed.backdrop != theme.BackdropNone {
		t.Errorf("stored backdrop = %v, want BackdropNone under LinuxBackdropNone", suppressed.backdrop)
	}

	allowed := &Window{opacity: 1, linuxCfg: contract.LinuxWindowConfig{BackdropMode: contract.LinuxBackdropBlur}}
	if allowed.SetBackdrop(theme.BackdropWindow) {
		t.Error("blur backdrop cannot activate without compositor blur objects")
	}
	if allowed.backdrop != theme.BackdropWindow {
		t.Errorf("stored backdrop = %v, want BackdropWindow under LinuxBackdropBlur", allowed.backdrop)
	}
}
