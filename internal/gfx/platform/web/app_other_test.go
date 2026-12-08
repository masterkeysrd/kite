//go:build !(js && wasm)

package web

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func TestOpenAppUnsupportedOnHost(t *testing.T) {
	if _, err := OpenApp(contract.AppOptions{}); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("OpenApp err = %v, want ErrUnsupportedPlatform", err)
	}
}
