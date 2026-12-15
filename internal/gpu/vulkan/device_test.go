//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestResultErrorScope(t *testing.T) {
	for _, tc := range []struct {
		result vkResult
		fatal  bool
	}{
		{errorSurfaceLostKhr, false},
		{errorDeviceLost, true},
		{errorOutOfDeviceMemory, true},
		{errorOutOfHostMemory, true},
	} {
		t.Run(resultName(tc.result), func(t *testing.T) {
			err := resultError("present", tc.result)
			_, fatal := errors.AsType[*backend.BackendError](err)
			if err == nil || fatal != tc.fatal {
				t.Errorf("resultError = %v, fatal = %v, want %v", err, fatal, tc.fatal)
			}
		})
	}
}
