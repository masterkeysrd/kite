package gfx

import (
	"context"
	"errors"
)

// Run opens one window described by cfg and blocks until ctx is cancelled, the
// window closes, or an error occurs. It is a thin wrapper over [NewApp],
// [App.AddWindow] and [App.Run]; use those directly to run several surfaces.
//
// mount is called once, before the window opens, with the window's handle so
// the caller can mount a UI tree: for an imperative tree call
// h.Engine().Mount, for a Kitex tree call [CreateRoot] with h.Engine(). A nil
// mount opens an empty window. On macOS, call Run on the main OS thread.
func Run(ctx context.Context, cfg WindowConfig, mount func(*WindowHandle)) error {
	app, err := NewApp(AppConfig{})
	if err != nil {
		return err
	}
	h := app.AddWindow(cfg)
	if mount != nil {
		mount(h)
	}
	return app.Run(ctx)
}

// RunTray runs a tray-panel-only application: an accessory [App] with one
// system tray item from tray and one floating panel from panel. A left click on
// the tray toggles the panel, anchored to the tray icon. It blocks until ctx is
// cancelled, the panel's engine stops, [PanelHandle.Engine] closes, or an error
// occurs.
//
// mount is called once, before the app runs, with the panel's handle so the
// caller can mount a UI tree (see [Run]). A nil mount opens an empty panel.
func RunTray(
	ctx context.Context,
	tray TrayConfig,
	panel PanelConfig,
	mount func(*PanelHandle),
) error {
	app, err := NewApp(AppConfig{Accessory: true})
	if err != nil {
		return err
	}
	return runTrayOn(ctx, app, tray, panel, mount)
}

func runTrayOn(
	ctx context.Context,
	app *App,
	tray TrayConfig,
	panel PanelConfig,
	mount func(*PanelHandle),
) error {
	if app == nil {
		return errors.New("gfx: nil app")
	}
	p := app.AddPanel(panel)
	th := app.AddTray(tray)
	th.BindPanel(p)
	if mount != nil {
		mount(p)
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-p.Engine().Stopping():
			app.Quit()
		case <-done:
		}
	}()
	return app.Run(ctx)
}
