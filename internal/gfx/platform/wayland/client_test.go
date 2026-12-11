package wayland

import (
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestResolveDecorOverride(t *testing.T) {
	tests := []struct {
		name string
		cfg  backend.LinuxWaylandDecoration
		want string
	}{
		{"auto config", backend.LinuxDecorAuto, ""},
		{"ssd config", backend.LinuxDecorSSD, "ssd"},
		{"libdecor config", backend.LinuxDecorLibdecor, "libdecor"},
		{"builtin config", backend.LinuxDecorBuiltin, "builtin"},
		{"none config", backend.LinuxDecorNone, "none"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveDecorOverride(tc.cfg); got != tc.want {
				t.Errorf("resolveDecorOverride(%v) = %q, want %q", tc.cfg, got, tc.want)
			}
		})
	}
}

func TestWantsTransparentSurface(t *testing.T) {
	tests := []struct {
		name string
		opts backend.WindowOptions
		want bool
	}{
		{"default opaque", backend.WindowOptions{}, false},
		{"transparent backdrop", backend.WindowOptions{Backdrop: theme.BackdropTransparent}, true},
		{"material backdrop is not a bare alpha surface", backend.WindowOptions{Backdrop: theme.BackdropWindow}, false},
		{"custom titlebar", backend.WindowOptions{TitleBarStyle: backend.TitleBarCustom}, true},
		{"custom titlebar panel not transparent", backend.WindowOptions{TitleBarStyle: backend.TitleBarCustom, Role: backend.WindowRolePanel}, false},
		{"partial transparency", backend.WindowOptions{Transparency: 0.5}, true},
		{"invisible", backend.WindowOptions{Transparency: 1}, true},
		{"zero transparency means opaque", backend.WindowOptions{}, false},
		{"transparent panel", backend.WindowOptions{Backdrop: theme.BackdropTransparent, Role: backend.WindowRolePanel}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := wantsTransparentSurface(tc.opts); got != tc.want {
				t.Errorf("wantsTransparentSurface(%+v) = %v, want %v", tc.opts, got, tc.want)
			}
		})
	}
}

func TestWantsNativeBackdrop(t *testing.T) {
	if !wantsNativeBackdrop(backend.LinuxBackdropAuto) {
		t.Error("LinuxBackdropAuto should permit native backdrop")
	}
	if !wantsNativeBackdrop(backend.LinuxBackdropBlur) {
		t.Error("LinuxBackdropBlur should permit native backdrop")
	}
	if wantsNativeBackdrop(backend.LinuxBackdropNone) {
		t.Error("LinuxBackdropNone must suppress native backdrop")
	}
}
