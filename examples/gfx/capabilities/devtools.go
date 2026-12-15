//go:build !js

package main

import (
	"log"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
)

func installDevTools(win *gfx.WindowHandle) (string, bool) {
	insp, err := devtools.InstallWindow(win, devtools.Options{})
	if err != nil {
		log.Printf("devtools: %v", err)
		return "", false
	}
	kitexdt.Register(insp)
	return insp.ServerAddr(), true
}
