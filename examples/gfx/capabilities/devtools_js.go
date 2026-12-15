//go:build js

package main

import "github.com/masterkeysrd/kite/gfx"

func installDevTools(*gfx.WindowHandle) (string, bool) {
	return "", false
}
