package integration_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/mouse"
	gfxelement "github.com/masterkeysrd/kite/gfx/element"
	gfxruntime "github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	termruntime "github.com/masterkeysrd/kite/internal/term/runtime"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	termelement "github.com/masterkeysrd/kite/term/element"
)

// captureHost mounts one element and drives the left button at absolute
// coordinates. frame settles queued work after a DOM change.
type captureHost struct {
	doc   dom.Document
	el    dom.Element
	mouse func(action mouse.Action, x, y int)
	frame func()

	// pressX and insideY lie inside the text of a text input, dragX is the
	// column the drag reaches, and outsideY is a row below the element.
	pressX, dragX, insideY, outsideY int
}

// newCaptureHost mounts the element make builds on the named port.
func newCaptureHost(t *testing.T, port string, text bool) captureHost {
	t.Helper()

	if port == "term" {
		app := termruntime.New(headless.New(80, 24), termruntime.Options{})
		t.Cleanup(app.Stop)

		var el dom.Element = termelement.Box("Hello World")
		if text {
			el = termelement.Input("Hello World")
		}

		app.Mount(el)
		app.Frame()

		return captureHost{
			doc: app.Document(),
			el:  el,
			mouse: func(action mouse.Action, x, y int) {
				app.ProcessRawEvent(&backend.RawMouseEvent{
					X:      x,
					Y:      y,
					Button: mouse.ButtonLeft,
					Action: action,
				})
			},
			frame:    app.Frame,
			pressX:   0,
			dragX:    6,
			insideY:  0,
			outsideY: 10,
		}
	}

	win := gfxruntime.New(gfxruntime.Options{Width: 400, Height: 120, ScaleFactor: 1})
	win.Bind(new(gputest.Recorder))
	t.Cleanup(win.Close)

	var el dom.Element = gfxelement.Box("Hello World")
	if text {
		el = gfxelement.TextInput("Hello World")
	}

	win.Mount(el)
	win.StepFrame()

	return captureHost{
		doc: win.Document(),
		el:  el,
		mouse: func(action mouse.Action, x, y int) {
			win.SendMouse(float32(x), float32(y), mouse.ButtonLeft, action)
		},
		frame:    func() { win.StepFrame() },
		pressX:   20,
		dragX:    60,
		insideY:  15,
		outsideY: 110,
	}
}

func TestHostPointerCapture(t *testing.T) {
	for _, tc := range pointerPorts {
		t.Run(tc.port, func(t *testing.T) {
			h := newCaptureHost(t, tc.port, false)

			var got []event.EventType

			for _, typ := range []event.EventType{
				event.EventPointerDown, event.EventPointerMove, event.EventPointerUp,
				event.EventGotPointerCapture, event.EventLostPointerCapture,
			} {
				h.el.AddEventListener(typ, func(ev event.Event) {
					got = append(got, ev.Type())
					pe, ok := ev.(*event.PointerEvent)
					if !ok || ev.Type() != event.EventPointerDown {
						return
					}

					if err := h.el.SetPointerCapture(pe.PointerID); err != nil {
						t.Errorf("SetPointerCapture = %v", err)
					}
				})
			}

			h.mouse(mouse.ActionDown, tc.start, h.insideY)
			h.mouse(mouse.ActionMove, tc.end, h.outsideY)

			if !h.el.HasPointerCapture(1) {
				t.Error("element lost the capture while the button is held")
			}

			h.mouse(mouse.ActionUp, tc.end, h.outsideY)

			want := []event.EventType{
				event.EventPointerDown,
				event.EventGotPointerCapture,
				event.EventPointerMove,
				event.EventPointerUp,
				event.EventLostPointerCapture,
			}
			if !slices.Equal(got, want) {
				t.Errorf("events = %v, want %v", got, want)
			}
			if h.el.HasPointerCapture(1) {
				t.Error("capture survived pointerup")
			}
		})
	}
}

func TestHostPointerCaptureDisconnect(t *testing.T) {
	for _, tc := range pointerPorts {
		t.Run(tc.port, func(t *testing.T) {
			h := newCaptureHost(t, tc.port, false)

			var lostOnDoc, lostOnEl int

			h.doc.AddEventListener(event.EventLostPointerCapture, func(ev event.Event) {
				if ev.Target() == dom.EventTarget(h.doc) {
					lostOnDoc++
				}
			})
			h.el.AddEventListener(event.EventLostPointerCapture, func(event.Event) { lostOnEl++ })
			h.el.AddEventListener(event.EventPointerDown, func(ev event.Event) {
				_ = h.el.SetPointerCapture(ev.(*event.PointerEvent).PointerID)
			})

			h.mouse(mouse.ActionDown, tc.start, h.insideY)
			h.mouse(mouse.ActionMove, tc.end, h.insideY)
			h.el.Remove()
			h.frame()

			if lostOnDoc != 1 || lostOnEl != 0 {
				t.Errorf("lostpointercapture on doc/el = %d/%d, want 1/0", lostOnDoc, lostOnEl)
			}

			h.mouse(mouse.ActionUp, tc.end, h.insideY)
			h.frame()

			if lostOnDoc != 1 {
				t.Errorf("lostpointercapture fired again after release: %d", lostOnDoc)
			}
		})
	}
}

func TestHostTextInputDragOutsideBounds(t *testing.T) {
	for _, tc := range pointerPorts {
		t.Run(tc.port, func(t *testing.T) {
			h := newCaptureHost(t, tc.port, true)
			input, ok := h.el.(interface{ SelectionRange() (int, int) })
			if !ok {
				t.Fatalf("%T has no SelectionRange", h.el)
			}

			h.mouse(mouse.ActionDown, h.pressX, h.insideY)
			h.mouse(mouse.ActionMove, h.dragX, h.outsideY)

			h.frame()

			start, end := input.SelectionRange()
			if start == end {
				t.Fatalf("drag outside the input selected nothing (%d, %d)", start, end)
			}

			h.mouse(mouse.ActionUp, h.dragX, h.outsideY)
			h.mouse(mouse.ActionMove, 0, h.outsideY)

			h.frame()

			if s, e := input.SelectionRange(); s != start || e != end {
				t.Errorf("selection moved after release: (%d, %d), was (%d, %d)", s, e, start, end)
			}
		})
	}
}
