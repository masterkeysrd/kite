package gfxtest

import (
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/apphook"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// PlatformApp is the native application-loop contract that [AppBackends]
// replaces. Tests implement it to drive a multi-surface [gfx.App]
// deterministically.
type PlatformApp = platform.App

// PlatformWindow is the native window contract handed to
// [AppBackends.SurfaceFactory].
type PlatformWindow = platform.Window

// AppBackends replaces the native backends of an [gfx.App] built by [NewApp].
// A nil Platform leaves the real platform in place.
type AppBackends struct {
	// Platform replaces the native event loop, giving tests deterministic
	// control of windows, panels, trays and menus.
	Platform PlatformApp
	// Driver supplies a shared GPU driver. When nil and Platform is set,
	// windows use a no-op driver.
	Driver gfx.Driver
	// SurfaceFactory overrides per-window surface creation inside Run. When
	// nil and Platform is set, windows use a no-op surface.
	SurfaceFactory func(PlatformWindow) (gfx.Surface, error)
}

// NewApp creates a multi-surface [gfx.App] whose platform, GPU driver and
// surfaces come from b instead of the operating system. Call it before
// [gfx.App.Run].
func NewApp(cfg gfx.AppConfig, b AppBackends) *gfx.App {
	app := gfx.NewApp(cfg)
	apphook.Bind(app, apphook.Backends{
		Platform:       b.Platform,
		Driver:         b.Driver,
		SurfaceFactory: b.SurfaceFactory,
	})
	return app
}

// AddTray registers a tray item on app that is backed by t (for example a
// [tray.MemoryTray]) rather than a native system tray.
func AddTray(app *gfx.App, cfg gfx.TrayConfig, t tray.Tray) *gfx.TrayHandle {
	th := app.AddTray(cfg)
	apphook.Bind(th, apphook.Backends{Tray: t})
	return th
}

// TrayPanelBackends replaces the native backends of a [gfx.TrayPanel] host.
type TrayPanelBackends struct {
	// Platform replaces the native event loop. Nil keeps the real one.
	Platform PlatformApp
	// Tray replaces the system tray. Nil keeps the real one.
	Tray tray.Tray
}

// TrayPanel returns a [gfx.TrayPanel] host backed by b.
func TrayPanel(cfg gfx.TrayPanelConfig, b TrayPanelBackends) gfx.Host {
	h := gfx.TrayPanel(cfg)
	apphook.Bind(h, apphook.Backends{Platform: b.Platform, Tray: b.Tray})
	return h
}
