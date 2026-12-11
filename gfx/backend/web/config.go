package web

import "errors"

// ErrUnsupportedPlatform is returned by [New] on a target that is not
// js/wasm: the browser backend only runs in a browser.
var ErrUnsupportedPlatform = errors.New("web: the browser backend needs js/wasm")

// Config configures the browser backend. The zero value draws into the first
// canvas of the page.
type Config struct {
	// Canvas is the id of the canvas element the first window draws into.
	// The empty value uses the first canvas of the page, or creates one when
	// the page has none. Further windows get canvases the backend creates
	// and appends to the page.
	Canvas string
}
