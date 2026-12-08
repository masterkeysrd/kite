//go:build !windows

package win32

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func TestUnsupportedPlatformStubs(t *testing.T) {
	if _, err := OpenWindow(contract.DefaultWindowOptions()); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("OpenWindow err = %v, want ErrUnsupportedPlatform", err)
	}
	if _, err := OpenApp(contract.AppOptions{}); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("OpenApp err = %v, want ErrUnsupportedPlatform", err)
	}
}
