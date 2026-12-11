//go:build !(js && wasm)

package web

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestOpenAppUnsupportedOnHost(t *testing.T) {
	if _, err := OpenApp(backend.AppOptions{}); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("OpenApp err = %v, want ErrUnsupportedPlatform", err)
	}
}
