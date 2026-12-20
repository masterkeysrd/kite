package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

// TestUnmountFocusReset verifies that if the currently focused element is
// unmounted and no other element remains in the document, focus is cleared to nil.
func TestUnmountFocusReset(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
	defer env.Close()

	doc := env.App.Document()
	container := element.Box()
	btn := element.Button("Click Me")
	container.AppendChild(btn)
	doc.AppendChild(container)
	env.Flush()

	// 1. Focus the button
	btn.Focus()
	if doc.ActiveElement() != btn {
		t.Fatalf("expected button to be focused, got %v", doc.ActiveElement())
	}

	// 2. Remove the container (which contains the focused button)
	doc.RemoveChild(container)
	env.Flush()

	if doc.ActiveElement() != doc.Body() || env.HasFocus(doc.Body()) {
		t.Fatalf("expected body fallback after unmount, got %v", doc.ActiveElement())
	}
}

// TestUnmountFocusResetsToNilIfNoFocusableAncestor verifies that if a focused element is unmounted
// and no focusable parent exists in its ancestry, focus is cleared to nil (allowing autofocus recovery).
func TestUnmountFocusResetsToNilIfNoFocusableAncestor(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
	defer env.Close()

	doc := env.App.Document()
	rootBox := element.Box()
	subContainer := element.Box()
	btn := element.Button("Click Me")

	subContainer.AppendChild(btn)
	rootBox.AppendChild(subContainer)
	doc.AppendChild(rootBox)
	env.Flush()

	// 1. Focus the button
	btn.Focus()
	if doc.ActiveElement() != btn {
		t.Fatalf("expected button to be focused, got %v", doc.ActiveElement())
	}

	// 2. Remove the subContainer containing the button (rootBox remains connected but is not focusable)
	rootBox.RemoveChild(subContainer)
	env.Flush()

	if doc.ActiveElement() != doc.Body() || env.HasFocus(doc.Body()) {
		t.Fatalf("expected body fallback without a focusable ancestor, got %v", doc.ActiveElement())
	}
}

// TestUnmountFocusFallbackToFocusableAncestor verifies that if a focused element is unmounted
// but a parent container in the unmounted path's parent chain is focusable, focus falls back
// to that nearest focusable ancestor instead of the root Box.
func TestUnmountFocusFallbackToFocusableAncestor(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
	defer env.Close()

	doc := env.App.Document()
	rootBox := element.Box()

	// Create an ancestor container that is focusable (TabIndex = 0)
	focusableAncestor := element.Box()
	focusableAncestor.SetTabIndex(0)

	subContainer := element.Box()
	btn := element.Button("Click Me")

	subContainer.AppendChild(btn)
	focusableAncestor.AppendChild(subContainer)
	rootBox.AppendChild(focusableAncestor)
	doc.AppendChild(rootBox)
	env.Flush()

	// 1. Focus the button
	btn.Focus()
	if doc.ActiveElement() != btn {
		t.Fatalf("expected button to be focused, got %v", doc.ActiveElement())
	}

	// 2. Remove the subContainer containing the button (focusableAncestor remains connected)
	focusableAncestor.RemoveChild(subContainer)
	env.Flush()

	// 3. Verify that focus falls back to the nearest focusable ancestor (focusableAncestor)
	if got := doc.ActiveElement(); got != focusableAncestor {
		t.Fatalf("focus = %p, want ancestor %p under %p", got, focusableAncestor, rootBox)
	}
}
