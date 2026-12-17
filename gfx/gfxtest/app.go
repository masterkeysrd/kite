package gfxtest

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx"
)

// NewApp creates a multi-surface [gfx.App] whose windows, panels and trays are
// opened on p instead of the operating system, with no GPU. Call it before
// [gfx.App.Run]. It fails the test if cfg is invalid.
func NewApp(tb testing.TB, cfg gfx.AppConfig, p *FakePlatform) *gfx.App {
	tb.Helper()
	app, err := gfx.New(p.app, cfg)
	if err != nil {
		tb.Fatalf("gfxtest.NewApp: %v", err)
	}
	app.ObserveLoops(p.app.loops.observe(tb))
	return app
}
