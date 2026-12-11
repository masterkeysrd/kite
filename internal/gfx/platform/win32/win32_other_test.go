//go:build !windows

package win32

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestUnsupportedPlatformStubs(t *testing.T) {
	if _, err := CreateWindow(backend.DefaultWindowOptions()); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("OpenWindow err = %v, want ErrUnsupportedPlatform", err)
	}
}
