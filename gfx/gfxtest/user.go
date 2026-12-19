package gfxtest

import (
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/testutil"
)

// User returns the window's persistent input driver.
func (e *Environment) User() domtest.User {
	if e.user == nil {
		e.user = testutil.NewDriver(e.t, e.pointer, e.eng.SendKey, e.settle)
	}
	return e.user
}

func (e *Environment) settle() {
	e.t.Helper()
	deadline := time.Now().Add(idleTimeout)
	e.Flush()
	for !runtime.FrameSettled(e.eng) {
		if time.Now().After(deadline) {
			e.t.Fatalf("offscreen window document loop did not become idle")
			return
		}
		e.Flush()
	}
}

func (e *Environment) pointer(
	el dom.Element,
	button event.MouseButton,
	mod key.Mod,
) (geom.Point, error) {
	if _, ok := e.projection.items[el]; ok {
		fn, err := e.projection.action(el, button)
		if err == nil && fn != nil {
			e.eng.PostMacro(fn)
		}
		return geom.Point{}, err
	}
	return pointAt(e.eng, el, button, mod)
}

func pointAt(
	eng *runtime.Window,
	el dom.Element,
	button event.MouseButton,
	mod key.Mod,
) (geom.Point, error) {
	p, err := testutil.Center(el)
	if err != nil {
		return p, err
	}
	if err := testutil.CheckHit(el, p, eng.HitTest(p)); err != nil {
		return p, err
	}
	raw := input.RawMouse{X: p.X, Y: p.Y, Button: button, Mod: mod}
	if button == event.ButtonNone {
		raw.Action = event.MouseMove
	}
	eng.HandleInput(&raw)
	if raw.Action == event.MouseDown {
		up := raw
		up.Action = event.MouseUp
		eng.HandleInput(&up)
	}
	return p, nil
}
