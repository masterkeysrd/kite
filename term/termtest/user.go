package termtest

import (
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/internal/testutil"
	"github.com/masterkeysrd/kite/term/backend"
)

// User returns the terminal's persistent input driver.
func (e *Environment) User() domtest.User {
	if e.user == nil {
		e.user = testutil.NewDriver(e.tb, e.pointer, e.SendKey, e.settle)
	}
	return e.user
}

func (e *Environment) settle() {
	if e.tb != nil {
		e.tb.Helper()
	}
	deadline := time.Now().Add(2 * time.Second)
	e.Frame()
	for !e.Idle() {
		if time.Now().After(deadline) {
			e.tb.Fatalf("terminal document loop did not become idle")
			return
		}
		e.Frame()
	}
}

func (e *Environment) pointer(
	el dom.Element,
	button event.MouseButton,
	mod key.Mod,
) (geom.Point, error) {
	p, err := testutil.Center(el)
	if err != nil {
		return p, err
	}
	x, y := int(p.X), int(p.Y)
	if err := testutil.CheckHit(el, p, e.HitTest(x, y)); err != nil {
		return p, err
	}
	raw := backend.RawMouseEvent{X: x, Y: y, Button: button, Mod: mod}
	if button == event.ButtonNone {
		raw.Action = event.MouseMove
	}
	e.ProcessRawEvent(&raw)
	if raw.Action == event.MouseDown {
		up := raw
		up.Action = event.MouseUp
		e.ProcessRawEvent(&up)
	}
	return p, nil
}
