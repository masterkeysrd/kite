// Package web is the Kite GFX backend for browsers (js/wasm). It draws into
// canvas elements with WebGL2 and receives input from DOM events.
//
// [New] returns a backend to hand to gfx.NewApp:
//
//	b, err := web.New(web.Config{Canvas: "app"})
//	app, err := gfx.NewApp(b, gfx.AppConfig{})
//
// The first window draws into the canvas named by [Config.Canvas]; further
// windows get canvases the backend creates. A browser has no system tray, so
// the backend does not implement backend.TrayService.
//
// The package has real code only on js/wasm; on every other target [New]
// returns [ErrUnsupportedPlatform], which keeps programs that choose a
// backend per build vetting everywhere. Examples pick the backend in a pair
// of small files, one per build:
//
//	//go:build js
//
//	func newBackend() (backend.Backend, error) { return web.New(web.Config{}) }
package web
