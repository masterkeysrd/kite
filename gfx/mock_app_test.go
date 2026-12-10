package gfx_test

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
)

// newMockApp builds an App whose windows, panels and trays open on p, a
// platform double that implements specific optional capabilities these tests
// exercise. Simple tests should prefer gfxtest.FakePlatform.
func newMockApp(t testing.TB, cfg gfx.AppConfig, p platform.App) *gfx.App {
	t.Helper()
	return newMockAppBackend(t, cfg, &host.Backend{App: p})
}

func newMockAppBackend(t testing.TB, cfg gfx.AppConfig, b *host.Backend) *gfx.App {
	t.Helper()
	app, err := gfx.NewAppOnBackend(cfg, b)
	if err != nil {
		t.Fatalf("NewAppOnBackend: %v", err)
	}
	return app
}
