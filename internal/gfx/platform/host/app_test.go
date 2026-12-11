package host

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

type stubPlatform struct{}

func (stubPlatform) CreateWindow(backend.WindowOptions, backend.Handler) (backend.Window, error) {
	return nil, nil
}
func (stubPlatform) Wake()      {}
func (stubPlatform) Run() error { return nil }
func (stubPlatform) Quit()      {}

type trayPlatform struct {
	stubPlatform
	supported bool
}

func (p trayPlatform) SupportsTray() bool { return p.supported }

// TestAppSupportsTrayAsksThePlatform checks that tray support comes from the
// platform, never from the build target: Linux only knows at runtime.
func TestAppSupportsTrayAsksThePlatform(t *testing.T) {
	tests := []struct {
		name string
		win  platformApp
		want bool
	}{
		{"not started", nil, false},
		{"platform cannot tell", stubPlatform{}, false},
		{"platform has a tray", trayPlatform{supported: true}, true},
		{"platform has no tray", trayPlatform{supported: false}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{win: tc.win}
			if got := a.SupportsTray(); got != tc.want {
				t.Errorf("SupportsTray() = %v, want %v", got, tc.want)
			}
		})
	}
}
