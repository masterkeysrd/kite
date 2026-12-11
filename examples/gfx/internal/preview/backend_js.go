//go:build js

package preview

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/web"
)

func newBackend() (backend.Backend, error) { return web.New(web.Config{}) }

func unsupportedPlatform(error) bool { return false }
