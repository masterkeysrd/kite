package engine

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func TestInertHitTestingPrunesSubtree(t *testing.T) {
	f := newIXFixture(t)
	f.pipeline.TextHitTester = benchTextHitTester{}
	wrapper := f.box(f.root, map[string]string{"w": "50", "h": "50"})
	child := f.box(wrapper, map[string]string{"w": "50", "h": "50"})
	f.render(t)

	if got := f.doc.ElementFromPoint(10, 10); got != child {
		t.Fatalf("before inert: ElementFromPoint = %v, want child", got)
	}

	wrapper.SetInert(true)
	f.render(t)

	if got := f.doc.ElementFromPoint(10, 10); got == wrapper || got == child {
		t.Errorf("inert subtree hit: ElementFromPoint = %v", got)
	}

	for _, el := range f.doc.ElementsFromPoint(10, 10) {
		if el == wrapper || el == child {
			t.Errorf("inert element %v in ElementsFromPoint", el.TagName())
		}
	}

	if hit := f.pipeline.DocumentLayout().HitTestPoint(10, 10); hit.Target == child {
		t.Error("HitTestPoint returned an inert target")
	}

	if _, ok := f.doc.CaretPositionFromPoint(10, 10); ok {
		t.Error("CaretPositionFromPoint resolved inside an inert subtree")
	}

	wrapper.SetInert(false)
	f.render(t)

	if got := f.doc.ElementFromPoint(10, 10); got != child {
		t.Errorf("after clearing inert: ElementFromPoint = %v, want child", got)
	}
}

func TestInertDescendantsCannotOptBackIn(t *testing.T) {
	f := newIXFixture(t)
	wrapper := f.box(f.root, map[string]string{"w": "50", "h": "50", "inert": ""})
	child := f.box(wrapper, map[string]string{"w": "50", "h": "50"})
	child.SetInert(false)
	f.render(t)

	if got := f.doc.ElementFromPoint(10, 10); got == child {
		t.Error("descendant of an inert subtree was hit")
	}
}

func TestInertBlocksFocusAndBlursDescendant(t *testing.T) {
	f := newIXFixture(t)
	wrapper := f.box(f.root, map[string]string{"w": "50", "h": "20"})
	inner := f.box(wrapper, map[string]string{"w": "50", "h": "10"})
	inner.SetTabIndex(0)
	other := f.box(f.root, map[string]string{"w": "50", "h": "10"})
	other.SetTabIndex(0)
	f.render(t)

	inner.Focus()
	if !f.doc.IsElementFocused(inner) {
		t.Fatal("inner did not take focus")
	}

	blurred := false
	inner.AddEventListener(event.EventBlur, func(event.Event) { blurred = true })

	wrapper.SetInert(true)

	if f.doc.IsElementFocused(inner) || !blurred {
		t.Errorf("focus stayed in an inert subtree (focused=%v blurred=%v)",
			f.doc.IsElementFocused(inner), blurred)
	}

	inner.Focus()
	if f.doc.IsElementFocused(inner) {
		t.Error("inert element accepted programmatic focus")
	}

	for range 3 {
		f.doc.FocusNext()

		if f.doc.IsElementFocused(inner) {
			t.Fatal("Tab navigation reached an inert element")
		}
	}
}

func TestInertStillReceivesDispatchedEvents(t *testing.T) {
	f := newIXFixture(t)
	el := f.box(f.root, map[string]string{"w": "10", "h": "10"})
	el.SetInert(true)

	count := 0
	el.AddEventListener(event.EventClick, func(event.Event) { count++ })
	el.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))

	if count != 1 {
		t.Errorf("click listeners ran %d times, want 1", count)
	}
}

func TestInertIsNotUserSelectable(t *testing.T) {
	f := newIXFixture(t)
	wrapper := f.box(f.root, map[string]string{"w": "50", "h": "50"})
	child := f.box(wrapper, map[string]string{"w": "50", "h": "50"})
	f.render(t)

	layout := f.pipeline.DocumentLayout()
	if !layout.IsUserSelectable(child) {
		t.Fatal("rendered element is not selectable before inert")
	}

	wrapper.SetInert(true)

	if layout.IsUserSelectable(child) {
		t.Error("inert descendant is selectable")
	}
}

func TestInertRejectsSelectionDrag(t *testing.T) {
	f := newIXFixture(t)
	el := f.box(f.root, map[string]string{"w": "50", "h": "50"})
	el.SetInert(true)
	f.render(t)

	var drag SelectionDrag

	down := event.NewMouseEvent(event.EventMouseDown, geom.Point{}, event.ButtonLeft, 0)
	drag.Handle(f.doc, f.pipeline.DocumentLayout(), el, down)

	if drag.anchor != nil {
		t.Error("press on an inert node started a selection")
	}
}

func TestInertExcludedFromAccessibilityTree(t *testing.T) {
	f := newA11yFixture(t)
	visible := f.element(f.root, map[string]string{"role": "button", "aria-label": "Visible"})
	wrapper := f.element(f.root, nil)
	hidden := f.element(wrapper, map[string]string{"role": "button", "aria-label": "Inert"})
	wrapper.SetInert(true)

	tree, _ := f.project(t)

	f.nodeOf(t, tree, visible)

	root, ok := tree.Node(tree.Root)
	if !ok || len(root.Children) != 1 {
		t.Errorf("root = %+v, %v; want only the visible child", root, ok)
	}

	for _, el := range []dom.Element{wrapper, hidden} {
		if id, seen := f.projector.ids[el]; seen {
			if _, projected := tree.Node(id); projected {
				t.Errorf("inert %s projected into the accessibility tree", el.TagName())
			}
		}
	}
}

func TestModalMakesOutsideInertButKeepsOverlayAbove(t *testing.T) {
	f := newIXFixture(t)
	outside := f.box(f.root, map[string]string{"w": "50", "h": "50"})
	modal := f.box(f.root, map[string]string{"w": "50", "h": "50"})
	inside := f.box(modal, map[string]string{"w": "50", "h": "50"})
	f.render(t)

	internaldom.AddTopLayer(f.doc, modal, 1)
	internaldom.PushModal(f.doc, modal)

	if !internaldom.IsInert(outside) {
		t.Error("element outside the modal is interactive")
	}

	if internaldom.IsInert(inside) || internaldom.IsInert(modal) {
		t.Error("modal content is inert")
	}

	if got := f.doc.ElementFromPoint(10, 10); got == outside {
		t.Error("hit test reached content behind the modal")
	}

	internaldom.PopModal(f.doc, modal)

	if internaldom.IsInert(outside) {
		t.Error("outside content stayed inert after the modal closed")
	}
}
