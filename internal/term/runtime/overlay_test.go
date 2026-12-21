package runtime_test

import (
	"strings"
	"testing"

	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func TestEngine_SyncOverlays(t *testing.T) {
	e, _ := newTestEngine(t)
	defer e.Stop()

	doc := e.Document()
	overlayEl := doc.CreateElement("dialog")
	internaldom.AddTopLayer(doc, overlayEl, 100)

	// Trigger sync phase.
	e.Frame()

	rv := e.RenderView()
	overlays := rv.TopLayer()

	if len(overlays) != 1 {
		t.Fatalf("expected 1 overlay in RenderView, got %d", len(overlays))
	}

	if overlays[0].LogicalNode() != overlayEl {
		t.Errorf("overlay render object logical node mismatch")
	}

	// Verify it has a fragment (meaning layout ran).
	if overlays[0].Fragment() == nil {
		t.Error("overlay render object should have a fragment after layout")
	}

	// Hide overlay.
	internaldom.RemoveTopLayer(doc, overlayEl)
	e.Frame()

	overlays = rv.TopLayer()
	if len(overlays) != 0 {
		t.Errorf("expected 0 overlays in RenderView after HideOverlay, got %d", len(overlays))
	}
}

func TestEngine_SyncOverlaySubtree(t *testing.T) {
	e, _ := newTestEngine(t)
	defer e.Stop()

	doc := e.Document()
	overlayEl := doc.CreateElement("dialog")
	childEl := doc.CreateElement("span")
	overlayEl.AppendChild(childEl)

	internaldom.AddTopLayer(doc, overlayEl, 100)

	// Trigger sync phase.
	e.Frame()

	rv := e.RenderView()
	overlays := rv.TopLayer()

	if len(overlays) != 1 {
		t.Fatalf("expected 1 overlay in RenderView, got %d", len(overlays))
	}

	overlayRO := overlays[0]

	// Verify child was synced.
	found := false
	for child := range overlayRO.Children() {
		if child.LogicalNode() == childEl {
			found = true
			break
		}
	}
	if !found {
		t.Error("overlay child was not synced to render tree")
	}
}

func TestEngine_OverlayNotRenderedInFlow(t *testing.T) {
	e, _ := newTestEngine(t)
	defer e.Stop()

	doc := e.Document()
	parentEl := doc.CreateElement("box")
	overlayEl := doc.CreateElement("dialog")
	parentEl.AppendChild(overlayEl)
	doc.AppendChild(parentEl)
	internaldom.AddTopLayer(doc, overlayEl, 100)

	e.Frame()

	parentRO := e.RenderObject(parentEl)
	if parentRO == nil {
		t.Fatal("expected parent render object to exist")
	}
	for child := range parentRO.Children() {
		if child.LogicalNode() == overlayEl {
			t.Fatal("overlay should not remain in the normal render tree while shown in the top layer")
		}
	}

	overlays := e.RenderView().TopLayer()
	if len(overlays) != 1 || overlays[0].LogicalNode() != overlayEl {
		t.Fatal("overlay should be present in the render view top layer")
	}

	internaldom.RemoveTopLayer(doc, overlayEl)
	e.Frame()

	found := false
	for child := range parentRO.Children() {
		if child.LogicalNode() == overlayEl {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("overlay should return to the normal render tree after HideOverlay")
	}
}

func TestEngine_SyncUnparentedOverlayTextMutation(t *testing.T) {
	e, b := newTestEngine(t)
	defer e.Stop()

	doc := e.Document()
	overlayEl := doc.CreateElement("box")
	textNode := doc.CreateTextNode("Alpha: 128")
	overlayEl.AppendChild(textNode)
	internaldom.AddTopLayer(doc, overlayEl, 100)

	e.Frame()

	textNode.SetData("Alpha: 148")
	e.Frame()

	if b.FrameCount() == 0 {
		t.Fatal("expected rendered frame")
	}
	frame := b.LastFrame()

	var rendered strings.Builder
	bounds := frame.Surface.Bounds()
	for y := 0; y < bounds.Size.Height; y++ {
		for x := 0; x < bounds.Size.Width; x++ {
			if c := frame.Surface.CellAt(x, y).Content; c != "" {
				rendered.WriteString(c)
			}
		}
	}
	if !strings.Contains(rendered.String(), "Alpha: 148") {
		t.Fatalf("expected updated overlay text in rendered frame, got %q", rendered.String())
	}
}
