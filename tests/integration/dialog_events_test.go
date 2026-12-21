package integration_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx"
	gfxelement "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/term"
	termelement "github.com/masterkeysrd/kite/term/element"
)

func TestDialogEvents(t *testing.T) {
	t.Run("term", func(t *testing.T) {
		doc := term.NewDocument()
		dialog := termelement.NewDialog(doc)
		button := termelement.NewButton(doc)
		box := termelement.NewBox(doc)
		box.AppendChild(button)
		dialog.AppendChild(box)
		checkDialogEvents(t, dialog, box, button)
	})
	t.Run("gfx", func(t *testing.T) {
		doc := gfx.NewDocument()
		dialog := gfxelement.NewDialog(doc)
		button := gfxelement.NewButton(doc)
		box := gfxelement.NewBox(doc, button)
		dialog.AppendChild(box)
		checkDialogEvents(t, dialog, box, button)
	})
}

func checkDialogEvents(
	t *testing.T,
	dialog dom.Element,
	box dom.Element,
	button interface {
		dom.Element
		dom.Disableable
	},
) {
	t.Helper()
	doc := dialog.OwnerDocument()
	doc.Body().AppendChild(dialog)

	cancels := 0
	dialog.AddEventListener(event.EventClick, func(e event.Event) {
		if e.Target() == dialog {
			cancels++
		}
	})

	var target event.EventTarget
	doc.Body().AddEventListener(event.EventClick, func(e event.Event) { target = e.Target() })
	button.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if target != button || cancels != 0 {
		t.Errorf("content click: target %T, backdrop clicks %d", target, cancels)
	}
	dialog.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if cancels != 1 {
		t.Errorf("direct dialog click: backdrop clicks %d, want 1", cancels)
	}

	text := doc.CreateTextNode("selectable")
	doc.Body().AppendChild(text)
	layout := &staleLayout{node: text}
	button.SetDisabled(true)
	var drag engine.SelectionDrag
	for _, hit := range []dom.Element{box, button} {
		down := event.NewMouseEvent(event.EventMouseDown, geom.Point{}, event.ButtonLeft, 0)
		hit.DispatchEvent(down)
		if down.DefaultPrevented() {
			t.Fatal("press was canceled before the selection default")
		}
		drag.Handle(doc, layout, hit, down)
		if selected := doc.Selection().RangeCount() != 0; selected != (hit == box) {
			t.Errorf("hit %T, selection started = %v", hit, selected)
		}
	}
}
