package gfxtest

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
)

// NewApp creates a multi-surface [gfx.App] whose windows, panels and trays are
// opened on p instead of the operating system, with a no-op GPU. Call it
// before [gfx.App.Run]. It fails the test if cfg is invalid.
func NewApp(tb testing.TB, cfg gfx.AppConfig, p *FakePlatform) *gfx.App {
	tb.Helper()
	app, err := gfx.NewAppOnBackend(cfg, &host.Backend{App: p.app})
	if err != nil {
		tb.Fatalf("gfxtest.NewApp: %v", err)
	}
	return app
}
