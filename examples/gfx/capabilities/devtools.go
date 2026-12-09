//go:build !js

package main

import (
	"log"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
)

func installDevTools(eng *gfx.Engine) (string, bool) {
	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		log.Printf("devtools: %v", err)
		return "", false
	}
	kitexdt.Register(insp)
	return insp.ServerAddr(), true
}
