package integration_test

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/mouse"
	gfxelement "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/internal/engine"
	gfxruntime "github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	"github.com/masterkeysrd/kite/internal/layout"
	termruntime "github.com/masterkeysrd/kite/internal/term/runtime"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	termelement "github.com/masterkeysrd/kite/term/element"
)

type dragHost struct {
	doc   dom.Document
	mouse func(mouse.Action, int)
}

type staleLayout struct {
	engine.InputLayout
	node   dom.Node
	offset int
}

var _ engine.InputLayout = (*staleLayout)(nil)

func (s *staleLayout) NodeAtPoint(float32, float32) (dom.Node, int) {
	return s.node, s.offset
}

func (s *staleLayout) EffectiveUserSelect(dom.Node) layout.UserSelect {
	return layout.UserSelectAuto
}

func (s *staleLayout) UserSelectAllRoot(dom.Node) dom.Node { return nil }

func newDragHost(t *testing.T, port string) dragHost {
	if port == "term" {
		app := termruntime.New(headless.New(80, 24), termruntime.Options{})
		t.Cleanup(app.Stop)
		app.Mount(termelement.Box("Hello World"))
		app.Frame()

		return dragHost{
			doc: app.Document(),
			mouse: func(action mouse.Action, x int) {
				app.ProcessRawEvent(&backend.RawMouseEvent{
					X:      x,
					Button: mouse.ButtonLeft,
					Action: action,
				})
			},
		}
	}

	win := gfxruntime.New(gfxruntime.Options{Width: 400, Height: 120, ScaleFactor: 1})
	win.Bind(new(gputest.Recorder))
	t.Cleanup(win.Close)
	win.Mount(gfxelement.Box("Hello World"))
	win.StepFrame()

	return dragHost{
		doc: win.Document(),
		mouse: func(action mouse.Action, x int) {
			win.SendMouse(float32(x), 5, mouse.ButtonLeft, action)
		},
	}
}

func TestHostSelectionDrag(t *testing.T) {
	for _, tc := range []struct {
		port       string
		start, end int
	}{
		{port: "term", start: 0, end: 6},
		{port: "gfx", start: 5, end: 40},
	} {
		t.Run(tc.port+"/outside", func(t *testing.T) {
			h := newDragHost(t, tc.port)
			h.mouse(mouse.ActionDown, tc.start)
			h.mouse(mouse.ActionMove, tc.end)
			if got := h.doc.Selection().String(); got != "Hello " {
				t.Fatalf("drag selected %q, want Hello followed by a space", got)
			}
			h.mouse(mouse.ActionUp, -10)
			h.mouse(mouse.ActionMove, tc.start)
			if got := h.doc.Selection().String(); got != "Hello " {
				t.Fatalf("drag continued after release: %q", got)
			}
		})
		t.Run(tc.port+"/prevented", func(t *testing.T) {
			h := newDragHost(t, tc.port)
			called := false
			h.doc.AddEventListener(event.EventMouseDown, func(ev event.Event) {
				called = true
				if h.doc.Selection().RangeCount() != 0 {
					t.Error("selection started before dispatch ended")
				}
				ev.PreventDefault()
			})
			h.mouse(mouse.ActionDown, tc.start)
			h.mouse(mouse.ActionMove, tc.end)
			if !called || h.doc.Selection().RangeCount() != 0 {
				t.Fatal("expected a canceled press without selection")
			}
		})
		t.Run(tc.port+"/stale", func(t *testing.T) {
			h := newDragHost(t, tc.port)
			checkStaleOffsets(t, h.doc)
		})
	}
}

func checkStaleOffsets(t *testing.T, doc dom.Document) {
	body := doc.Body()
	text := doc.CreateTextNode(strings.Repeat("a", 63))
	body.AppendChild(text)
	layout := &staleLayout{node: text, offset: 63}
	var drag engine.SelectionDrag
	down := event.NewMouseEvent(event.EventMouseDown, geom.Point{}, mouse.ButtonLeft, 0)
	down.Buttons = 1
	move := event.NewMouseEvent(event.EventMouseMove, geom.Point{}, mouse.ButtonNone, 0)
	move.Buttons = 1
	drag.Handle(doc, layout, layout.node, down)
	text.SetData(strings.Repeat("b", 33))
	layout.offset = 40
	drag.Handle(doc, layout, layout.node, move)
	checkOffsets(t, doc.Selection(), 33, 33)
	layout.offset = 10
	drag.Handle(doc, layout, layout.node, move)
	checkOffsets(t, doc.Selection(), 10, 33)

	sel := doc.Selection()
	if sel.Direction() != dom.SelectionDirectionBackward || sel.AnchorOffset() != 33 {
		t.Fatalf("reverse drag: direction=%s anchor=%d", sel.Direction(), sel.AnchorOffset())
	}
	if sel.AnchorNode() != text || sel.FocusNode() != text || sel.FocusOffset() != 10 {
		t.Fatal("reverse drag did not keep focus at the pointer")
	}

	body.RemoveChild(text)
	if !sel.IsCollapsed() || sel.AnchorNode() != body {
		t.Fatal("removal should collapse the live range at the former child position")
	}
	index := sel.AnchorOffset()
	drag.Handle(doc, layout, layout.node, move)
	body.AppendChild(text)
	layout.offset = 2
	drag.Handle(doc, layout, layout.node, move)
	checkOffsets(t, sel, index, index)
	if sel.AnchorNode() != body {
		t.Fatal("reattachment resumed a canceled drag")
	}

	short := doc.CreateTextNode("short")
	body.AppendChild(short)
	layout.node, layout.offset = short, 99
	drag.Handle(doc, layout, layout.node, down)
	checkOffsets(t, doc.Selection(), 5, 5)
}

func checkOffsets(t *testing.T, sel dom.Selection, start, end int) {
	t.Helper()
	if sel.RangeCount() != 1 {
		t.Fatalf("RangeCount = %d, want 1", sel.RangeCount())
	}
	r := sel.GetRangeAt(0)
	if r.StartOffset() != start || r.EndOffset() != end {
		t.Fatalf("offsets = (%d,%d), want (%d,%d)", r.StartOffset(), r.EndOffset(), start, end)
	}
}
