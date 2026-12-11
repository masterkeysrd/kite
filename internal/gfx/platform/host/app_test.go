package host

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
)

type stubPlatform struct{}

func (stubPlatform) CreateWindow(backend.WindowOptions) (backend.Window, error) {
	return nil, nil
}
func (stubPlatform) PollEvents(_ time.Time, buf []backend.Event) []backend.Event { return buf }
func (stubPlatform) Wake()                                                       {}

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
