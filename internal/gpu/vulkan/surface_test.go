//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestPresentResult(t *testing.T) {
	for _, tc := range []struct {
		result vkResult
		state  swapchainState
		err    error
	}{
		{success, swapchainReady, nil},
		{suboptimalKhr, swapchainSuboptimal, nil},
		{errorOutOfDateKhr, swapchainOutOfDate, backend.ErrFrameNotShown},
	} {
		state, err := presentResult(tc.result)
		if state != tc.state || !errors.Is(err, tc.err) {
			t.Errorf("presentResult(%v) = %v, %v; want %v, %v",
				tc.result, state, err, tc.state, tc.err)
		}
	}
}
