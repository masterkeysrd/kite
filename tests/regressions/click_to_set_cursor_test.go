// Regression tests for cursor placement — covers clicks in fields and overlays.
package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

func TestInput_ClickToSetCursor(t *testing.T) {
	be := headless.New(80, 24)
	eng := term.New(be)
	defer eng.Stop()

	inp := element.NewInput(eng.Document(), "hello world")
	eng.Document().Body().AppendChild(inp)

	// Layout and Paint
	eng.Frame()

	// Click at the start (offset 0)
	eng.ProcessRawEvent(&backend.RawMouseEvent{X: 0, Y: 0, Button: event.ButtonLeft})
	if off := inp.Buffer().ByteOffset(); off != 0 {
		t.Errorf("Click at (0,0) expected offset 0, got %d", off)
	}

	// Click on 'e' (offset 1)
	eng.ProcessRawEvent(&backend.RawMouseEvent{X: 1, Y: 0, Button: event.ButtonLeft})
	if off := inp.Buffer().ByteOffset(); off != 1 {
		t.Errorf("Click at (1,0) expected offset 1, got %d", off)
	}

	// Click on ' ' (offset 5)
	eng.ProcessRawEvent(&backend.RawMouseEvent{X: 5, Y: 0, Button: event.ButtonLeft})
	if off := inp.Buffer().ByteOffset(); off != 5 {
		t.Errorf("Click at (5,0) expected offset 5, got %d", off)
	}

	// Click past the end of text but inside element
	eng.ProcessRawEvent(&backend.RawMouseEvent{X: 15, Y: 0, Button: event.ButtonLeft})
	if off := inp.Buffer().ByteOffset(); off != 11 {
		t.Errorf("Click at (15,0) expected offset 11, got %d", off)
	}
}

func TestTextArea_ClickToSetCursor(t *testing.T) {
	be := headless.New(80, 24)
	eng := term.New(be)
	defer eng.Stop()

	txa := element.NewTextArea(eng.Document(), "line1\nline2")
	eng.Document().Body().AppendChild(txa)

	// Layout and Paint
	eng.Frame()

	// Click on line 1, 'l' (offset 0)
	eng.ProcessRawEvent(&backend.RawMouseEvent{X: 0, Y: 0, Button: event.ButtonLeft})
	if off := txa.Buffer().ByteOffset(); off != 0 {
		t.Errorf("Click at (0,0) expected offset 0, got %d", off)
	}

	// Click on line 1, 'i' (offset 1)
	eng.ProcessRawEvent(&backend.RawMouseEvent{X: 1, Y: 0, Button: event.ButtonLeft})
	if off := txa.Buffer().ByteOffset(); off != 1 {
		t.Errorf("Click at (1,0) expected offset 1, got %d", off)
	}

	// Click on line 2, 'l' (offset 6)
	eng.ProcessRawEvent(&backend.RawMouseEvent{X: 0, Y: 1, Button: event.ButtonLeft})
	if off := txa.Buffer().ByteOffset(); off != 6 {
		t.Errorf("Click at (0,1) expected offset 6, got %d", off)
	}

	// Click past the end of line 2
	eng.ProcessRawEvent(&backend.RawMouseEvent{X: 10, Y: 1, Button: event.ButtonLeft})
	if off := txa.Buffer().ByteOffset(); off != 11 {
		t.Errorf("Click at (10,1) expected offset 11, got %d", off)
	}

	// Click on a third (empty) line - should be clamped to end of buffer
	eng.ProcessRawEvent(&backend.RawMouseEvent{X: 0, Y: 2, Button: event.ButtonLeft})
	if off := txa.Buffer().ByteOffset(); off != 11 {
		t.Errorf("Click at (0,2) expected offset 11, got %d", off)
	}
}

func TestOverlay_ClickToSetCursor(t *testing.T) {
	be := headless.New(80, 24)
	eng := term.New(be)
	defer eng.Stop()

	// 1. Create a main background input
	bgInp := element.NewInput(eng.Document(), "background text")
	bgInp.Style(style.S().
		Width(style.Cells(20)).
		Height(style.Cells(1)))
	eng.Document().Body().AppendChild(bgInp)

	// 2. Create an overlay input and wrap it in Overlay
	overlayInp := element.NewInput(eng.Document(), "overlay text")
	overlayInp.Style(style.S().
		Width(style.Cells(20)).
		Height(style.Cells(1)))

	overlay := element.Box(overlayInp).Style(style.S().
		Display(style.DisplayInlineBlock).
		PositionArea(style.PositionAreaBottomStart))
	overlay.SetPopover(dom.PopoverManual)

	eng.Document().Body().AppendChild(overlay)
	if err := overlay.ShowPopover(dom.PopoverOptions{Source: bgInp}); err != nil {
		t.Fatalf("ShowPopover = %v", err)
	}

	// Layout and Paint
	eng.Frame()

	// Get overlay bounds to ensure we click inside it
	overlayRect, _ := overlayInp.GetBoundingClientRect()
	ox := overlayRect.Origin.X
	oy := overlayRect.Origin.Y

	// Click at (0, 0) which is on the background input
	eng.ProcessRawEvent(&backend.RawMouseEvent{X: 0, Y: 0, Button: event.ButtonLeft})
	if off := bgInp.Buffer().ByteOffset(); off != 0 {
		t.Errorf("Click on bg expected offset 0, got %d", off)
	}

	// Click at (ox + 1, oy) which is on the overlay input (offset 1 'v')
	eng.ProcessRawEvent(&backend.RawMouseEvent{
		X: int(ox + 1), Y: int(oy), Button: event.ButtonLeft,
	})

	if off := overlayInp.Buffer().ByteOffset(); off != 1 {
		t.Errorf("Click on overlay expected offset 1, got %d", off)
	}
}
