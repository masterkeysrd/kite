package main

import "github.com/masterkeysrd/kite/gfx"

func selectAppMenuHosted(s gfx.WindowState) bool {
	return s.AppMenu == gfx.PresentNative
}

func selectBackdrop(s gfx.WindowState) gfx.Backdrop {
	return s.Backdrop
}

func selectOpacity(s gfx.WindowState) float32 {
	return s.Opacity
}

func selectVisible(s gfx.WindowState) bool {
	return s.Visible
}

func selectWindowState(s gfx.WindowState) gfx.WindowState {
	return s
}
