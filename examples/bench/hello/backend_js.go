//go:build js

package main

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/web"
)

func newBackend() (backend.Backend, error) { return web.New(web.Config{}) }
