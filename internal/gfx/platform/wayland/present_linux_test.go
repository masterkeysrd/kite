//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

type testPresent struct{ result error }

var _ platform.Frame = testPresent{}

func (testPresent) TakeFrameLatency() (uintptr, bool) { return 0, false }

func (f testPresent) Present() error { return f.result }

func (f testPresent) TryPresent(platform.PresentWake) (bool, error) { return true, f.Present() }

func TestPresentCommit(t *testing.T) {
	for _, err := range []error{nil, backend.ErrFrameNotShown, errors.New("present failed")} {
		var w Window
		calls := 0
		w.Present(testPresent{err}, func(got error) {
			calls++
			if !errors.Is(got, err) || w.presented.Load() != (err == nil) {
				t.Errorf("result %v, committed %v for %v", got, w.presented.Load(), err)
			}
		})
		if calls != 1 {
			t.Errorf("completion count = %d, want 1", calls)
		}
	}
}
