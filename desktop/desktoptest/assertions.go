package desktoptest

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/testutil"
)

// Assertion checks a DOM node and supports chaining.
type Assertion struct {
	t    testing.TB
	node dom.Node
}

// Expect starts an assertion chain. A nil node stops the test immediately.
func Expect(t testing.TB, node dom.Node) *Assertion {
	t.Helper()
	if node == nil {
		t.Fatal("expected a DOM node, got nil")
	}
	return &Assertion{t, node}
}

// ToHaveID checks the element ID.
func (a *Assertion) ToHaveID(id string) *Assertion {
	a.t.Helper()
	got, ok := testutil.Direct.ID(a.node)
	if !ok || got != id {
		a.t.Errorf("expected element with ID %q, got %v", id, a.node)
	}
	return a
}

// ToHaveTextContent checks the text content of the node and its descendants.
func (a *Assertion) ToHaveTextContent(v string) *Assertion {
	a.t.Helper()
	if got, match := testutil.TextMatches(a.node, v); !match {
		a.t.Errorf("text content = %q, want %q", got, v)
	}
	return a
}

// ToHaveValue checks the string value of a form control.
func (a *Assertion) ToHaveValue(v string) *Assertion {
	a.t.Helper()
	got, ok := testutil.Direct.Value(a.node)
	if !ok || got != v {
		a.t.Errorf("expected form control with value %q", v)
	}
	return a
}

// ToBeDisabled checks the disabled state of a disableable node.
func (a *Assertion) ToBeDisabled(want bool) *Assertion {
	a.t.Helper()
	got, ok := testutil.Direct.Disabled(a.node)
	if !ok || got != want {
		a.t.Errorf("expected disabled = %t", want)
	}
	return a
}

// ToBeFocused checks whether the node has focus in its document.
func (a *Assertion) ToBeFocused() *Assertion {
	a.t.Helper()
	if a.node.OwnerDocument().CurrentFocus() != a.node {
		a.t.Errorf("expected %s to have focus", a.node.NodeName())
	}
	return a
}
