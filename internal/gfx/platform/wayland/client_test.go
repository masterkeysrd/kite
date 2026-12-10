package wayland

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestResolveDecorOverride(t *testing.T) {
	tests := []struct {
		name string
		cfg  platform.LinuxWaylandDecoration
		want string
	}{
		{"auto config", platform.LinuxDecorAuto, ""},
		{"ssd config", platform.LinuxDecorSSD, "ssd"},
		{"libdecor config", platform.LinuxDecorLibdecor, "libdecor"},
		{"builtin config", platform.LinuxDecorBuiltin, "builtin"},
		{"none config", platform.LinuxDecorNone, "none"},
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
		opts platform.WindowOptions
		want bool
	}{
		{"default opaque", platform.WindowOptions{}, false},
		{"explicit transparent", platform.WindowOptions{Transparent: true}, true},
		{"custom titlebar", platform.WindowOptions{TitleBarStyle: platform.TitleBarCustom}, true},
		{"custom titlebar panel not transparent", platform.WindowOptions{TitleBarStyle: platform.TitleBarCustom, Role: platform.WindowRolePanel}, false},
		{"partial opacity", platform.WindowOptions{Opacity: 0.5}, true},
		{"full opacity", platform.WindowOptions{Opacity: 1}, false},
		{"zero opacity means opaque", platform.WindowOptions{}, false},
		{"transparent panel", platform.WindowOptions{Transparent: true, Role: platform.WindowRolePanel}, true},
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
	if !wantsNativeBackdrop(platform.LinuxBackdropAuto) {
		t.Error("LinuxBackdropAuto should permit native backdrop")
	}
	if !wantsNativeBackdrop(platform.LinuxBackdropBlur) {
		t.Error("LinuxBackdropBlur should permit native backdrop")
	}
	if wantsNativeBackdrop(platform.LinuxBackdropNone) {
		t.Error("LinuxBackdropNone must suppress native backdrop")
	}
}
