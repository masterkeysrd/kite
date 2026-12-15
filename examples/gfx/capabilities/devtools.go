//go:build !js

package main

import (
	"context"
	"log"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
)

func installDevTools(ctx context.Context, windows map[string]gfx.Window) (string, bool) {
	targets, err := devtools.InstallWindows(ctx, windows, devtools.Options{})
	if err != nil {
		log.Printf("devtools: %v", err)
		return "", false
	}
	var addr string
	for _, insp := range targets {
		kitexdt.Register(insp)
		addr = insp.ServerAddr()
	}
	return addr, true
}
