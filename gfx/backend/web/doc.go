// Package web is the Kite GFX backend for browsers (js/wasm). It draws into
// canvas elements with WebGL2 and receives input from DOM events.
//
// [New] returns a backend to hand to gfx.New:
//
//	b, err := web.New(web.Config{Canvas: "app"})
//	app, err := gfx.New(b, gfx.AppConfig{})
//
// The first window uses [Config.Canvas] or the page's first canvas. Place
// additional <canvas data-kite-window> elements anywhere on the page. Each
// further window takes the first unused slot in document order. If no canvas
// is available, the backend appends one to the body. Closing a window frees
// its slot and removes only canvases created by the backend.
//
// Popups are overlays in the owning window. A browser has no system tray,
// so the backend creates in-memory tray items.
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
