//go:build !js

package preview

import (
	"errors"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/skyglow"
)

func newBackend() (backend.Backend, error) { return skyglow.New(skyglow.Config{}) }

func unsupportedPlatform(err error) bool {
	return errors.Is(err, skyglow.ErrUnsupportedPlatform)
}
