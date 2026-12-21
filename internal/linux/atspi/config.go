package atspi

import (
	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
)

// Config describes the application a [Bridge] publishes.
type Config struct {
	// AppName names the application root object.
	AppName string

	// Dispatch receives requests from assistive technology, such as DoAction
	// and GrabFocus. It must not block; it runs on the D-Bus reader goroutine.
	Dispatch func(request a11y.ActionRequest)

	// Origin returns the screen position of the window's top-left corner in
	// the units of node bounds. Nil, or a false result, reports screen
	// coordinates relative to the window.
	Origin func() (geom.Point, bool)
}
