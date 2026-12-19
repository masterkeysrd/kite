package gfxtest

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

// Driver binds a simulated desktop to the live test harness.
type Driver struct {
	headless.Driver
	loops loopSet
}

// NewDriver prepares a desktop for one NewApp call on the test goroutine.
func NewDriver() *Driver {
	return &Driver{Driver: headless.NewDriver(headless.DriverConfig{})}
}

const desktopCaps = backend.CapTheme | backend.CapDisplay | backend.CapWindowSize |
	backend.CapPanel | backend.CapWindowPosition | backend.CapAlwaysOnTop |
	backend.CapFullscreen | backend.CapWindowState | backend.CapActivation | backend.CapContextMenu

// NewApp creates an app with independent document loops. Call before Run on the
// test goroutine. Use Driver.Harness for live DOM access, not direct reads.
func NewApp(tb testing.TB, cfg gfx.AppConfig, p *Driver) *gfx.App {
	tb.Helper()
	app, err := gfx.New(headless.New(headless.Config{Driver: p.Driver, Caps: desktopCaps}), cfg)
	if err != nil {
		tb.Fatalf("gfxtest.NewApp: %v", err)
	}
	p.loops.tb = tb
	p.loops.driver = p.Driver
	p.loops.documents = make(map[backend.WindowID]*runtime.Window)
	app.ObserveLoops(p.Observer(&p.loops))
	return app
}
