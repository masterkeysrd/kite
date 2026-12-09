package wayland

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func TestResolveWaylandDecorOverride(t *testing.T) {
	tests := []struct {
		name string
		env  string
		cfg  contract.LinuxWaylandDecoration
		want string
	}{
		{"auto config empty env", "", contract.LinuxDecorAuto, ""},
		{"ssd config", "", contract.LinuxDecorSSD, "ssd"},
		{"libdecor config", "", contract.LinuxDecorLibdecor, "libdecor"},
		{"builtin config", "", contract.LinuxDecorBuiltin, "builtin"},
		{"none config", "", contract.LinuxDecorNone, "none"},
		{"env wins over config", "none", contract.LinuxDecorSSD, "none"},
		{"whitespace env ignored", "   ", contract.LinuxDecorBuiltin, "builtin"},
		{"env used verbatim when set", " libdecor ", contract.LinuxDecorNone, " libdecor "},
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
		opts contract.WindowOptions
		want bool
	}{
		{"default opaque", contract.WindowOptions{}, false},
		{"explicit transparent", contract.WindowOptions{Transparent: true}, true},
		{"custom titlebar", contract.WindowOptions{TitleBarStyle: contract.TitleBarCustom}, true},
		{"custom titlebar panel not transparent", contract.WindowOptions{TitleBarStyle: contract.TitleBarCustom, Role: contract.WindowRolePanel}, false},
		{"partial opacity", contract.WindowOptions{Opacity: 0.5}, true},
		{"full opacity", contract.WindowOptions{Opacity: 1}, false},
		{"zero opacity means opaque", contract.WindowOptions{}, false},
		{"transparent panel", contract.WindowOptions{Transparent: true, Role: contract.WindowRolePanel}, true},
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
	if !wantsNativeBackdrop(contract.LinuxBackdropAuto) {
		t.Error("LinuxBackdropAuto should permit native backdrop")
	}
	if !wantsNativeBackdrop(contract.LinuxBackdropBlur) {
		t.Error("LinuxBackdropBlur should permit native backdrop")
	}
	if wantsNativeBackdrop(contract.LinuxBackdropNone) {
		t.Error("LinuxBackdropNone must suppress native backdrop")
	}
}
