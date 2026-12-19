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

func TestOverlayEvents(t *testing.T) {
	t.Run("term", func(t *testing.T) {
		doc := term.NewDocument()
		dialog := termelement.NewDialog(doc)
		cancels := 0
		dialog.AddEventListener(event.EventClick, func(e event.Event) {
			if e.Target() == dialog {
				cancels++
			}
		})
		button := termelement.NewButton(doc)
		overlay := termelement.NewOverlay(doc, dialog, button)
		checkOverlayEvents(t, dialog, overlay, button, &cancels)
	})
	t.Run("gfx", func(t *testing.T) {
		doc := gfx.NewDocument()
		cancels := 0
		dialog := gfxelement.NewDialog(doc).OnCancel(func() { cancels++ })
		button := gfxelement.NewButton(doc)
		overlay := gfxelement.NewOverlay(doc, button).WithAnchor(dialog)
		checkOverlayEvents(t, dialog, overlay, button, &cancels)
	})
}

func checkOverlayEvents(
	t *testing.T,
	dialog dom.Element,
	overlay dom.Element,
	button interface {
		dom.Element
		dom.Disableable
	},
	cancels *int,
) {
	t.Helper()
	doc := dialog.OwnerDocument()
	doc.Body().AppendChild(dialog)
	doc.ShowOverlay(overlay, 1001)
	if overlay.Parent() != nil {
		t.Fatal("overlay must propagate through its anchor, not a tree parent")
	}
	var target event.EventTarget
	doc.Body().AddEventListener(event.EventClick, func(e event.Event) { target = e.Target() })
	button.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if target != button || *cancels != 0 {
		t.Errorf("overlay click: target %T, cancellations %d", target, *cancels)
	}
	dialog.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if *cancels != 1 {
		t.Errorf("direct dialog click: cancellations %d, want 1", *cancels)
	}

	text := doc.CreateTextNode("selectable", nil)
	doc.Body().AppendChild(text)
	layout := &staleLayout{node: text}
	button.SetDisabled(true)
	var drag engine.SelectionDrag
	for _, hit := range []dom.Element{overlay, button} {
		down := event.NewMouseEvent(event.EventMouseDown, geom.Point{}, event.ButtonLeft, 0)
		hit.DispatchEvent(down)
		if down.DefaultPrevented() {
			t.Fatal("press was canceled before the selection default")
		}
		drag.Handle(doc, layout, hit, down)
		if selected := doc.Selection().RangeCount() != 0; selected != (hit == overlay) {
			t.Errorf("hit %T, selection started = %v", hit, selected)
		}
	}
}
