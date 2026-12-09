//go:build js

package main

import "github.com/masterkeysrd/kite/gfx"

func installDevTools(*gfx.Engine) (string, bool) { return "", false }
