package gfx

import (
	"fmt"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/internal/gfx/apphook"
)

func init() {
	apphook.Bind = bindBackends
}

// bindBackends implements [apphook.Bind]. It keeps test-only backend
// injection out of the public configuration structs.
func bindBackends(target any, b apphook.Backends) {
	switch t := target.(type) {
	case *App:
		t.hooks.Platform = b.Platform
		t.hooks.Driver = b.Driver
		t.hooks.SurfaceFactory = b.SurfaceFactory
	case *TrayHandle:
		if b.Tray != nil {
			t.setBackend(b.Tray)
		}
	case *trayPanelHost:
		t.hooks = b
	default:
		panic(fmt.Sprintf("gfx: apphook.Bind: unsupported target %T", target))
	}
}

// setBackend replaces the tray backend with a caller-provided one, bypassing
// the platform's OpenTray and the in-app custom tray menu.
func (th *TrayHandle) setBackend(t tray.Tray) {
	th.mu.Lock()
	th.tray = t
	th.customBackend = t != nil
	th.mu.Unlock()
}
