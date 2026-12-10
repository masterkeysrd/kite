package wayland

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestResolveWaylandDecorOverride(t *testing.T) {
	tests := []struct {
		name string
		env  string
		cfg  platform.LinuxWaylandDecoration
		want string
	}{
		{"auto config empty env", "", platform.LinuxDecorAuto, ""},
		{"ssd config", "", platform.LinuxDecorSSD, "ssd"},
		{"libdecor config", "", platform.LinuxDecorLibdecor, "libdecor"},
		{"builtin config", "", platform.LinuxDecorBuiltin, "builtin"},
		{"none config", "", platform.LinuxDecorNone, "none"},
		{"env wins over config", "none", platform.LinuxDecorSSD, "none"},
		{"whitespace env ignored", "   ", platform.LinuxDecorBuiltin, "builtin"},
		{"env used verbatim when set", " libdecor ", platform.LinuxDecorNone, " libdecor "},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveWaylandDecorOverride(tc.env, tc.cfg); got != tc.want {
				t.Errorf("resolveWaylandDecorOverride(%q, %v) = %q, want %q", tc.env, tc.cfg, got, tc.want)
			}
		})
	}
}

func TestWantsWaylandTransparentSurface(t *testing.T) {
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
			if got := wantsWaylandTransparentSurface(tc.opts); got != tc.want {
				t.Errorf("wantsWaylandTransparentSurface(%+v) = %v, want %v", tc.opts, got, tc.want)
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
