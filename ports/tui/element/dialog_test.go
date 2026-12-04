package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/ports/tui/backend/mock"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/engine"
)

func TestDialog_Lifecycle(t *testing.T) {
	be := mock.New(80, 24)
	eng := engine.New(be, engine.Options{})

	dialog := element.Dialog(element.Box()).ZIndex(100)

	// Mount triggers OnConnected
	eng.Document().AppendChild(dialog)

	doc := eng.Document()

	// Verify Focus Scope was pushed
	activeScope := doc.ActiveScope()
	if activeScope == nil {
		t.Fatal("expected active focus scope")
	}
	if activeScope.Root != dialog {
		t.Errorf("expected dialog to be focus scope root")
	}

	// Verify it was added to overlays
	found := false
	for ovl := range eng.Document().Overlays() {
		if ovl == dialog {
			found = true
			break
		}
	}
	if !found {
		t.Error("dialog should be in document overlays")
	}

	eng.Document().RemoveChild(dialog)
	eng.Frame()

	// Verify it was removed from overlays
	found = false
	for ovl := range eng.Document().Overlays() {
		if ovl == dialog {
			found = true
			break
		}
	}
	if found {
		t.Error("expected dialog to be removed from document overlays after unmount")
	}

	// Verify Focus Scope was popped
	activeScope = doc.ActiveScope()
	if activeScope == nil {
		t.Fatal("expected active focus scope")
	}
	if activeScope.Root == dialog {
		t.Error("dialog focus scope should have been popped")
	}
}

func TestDialog_ScrollTrapping(t *testing.T) {
	dialog := element.Dialog(element.Box()).ZIndex(100)

	ev := event.NewWheelEvent(geom.Point{X: 10, Y: 10}, 0, 1, 0)
	dialog.OnWheel(ev)

	if !ev.PropagationStopped() {
		t.Error("expected wheel event to be stopped (trapped) by the dialog element")
	}
}

func TestDialog_VariadicChildren(t *testing.T) {
	dialog := element.Dialog("Hello", element.Box("World"))
	count := 0
	for range dialog.ChildNodes() {
		count++
	}
	if count != 2 {
		t.Fatalf("expected 2 children, got %d", count)
	}
}
