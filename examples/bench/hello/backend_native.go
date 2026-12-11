//go:build !js

package main

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/skyglow"
)

func newBackend() (backend.Backend, error) { return skyglow.New(skyglow.Config{}) }
