//go:build js

package main

import (
	"context"

	"github.com/masterkeysrd/kite/gfx"
)

func installDevTools(context.Context, map[string]gfx.Window) (string, bool) {
	return "", false
}
