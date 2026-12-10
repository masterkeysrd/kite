//go:build !windows

package win32

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestUnsupportedPlatformStubs(t *testing.T) {
	if _, err := OpenWindow(platform.DefaultWindowOptions()); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("OpenWindow err = %v, want ErrUnsupportedPlatform", err)
	}
	if _, err := OpenApp(platform.AppOptions{}); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("OpenApp err = %v, want ErrUnsupportedPlatform", err)
	}
}
