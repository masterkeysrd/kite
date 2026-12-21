package domtest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

// Assertion checks one public node. Its methods return the same assertion.
type Assertion struct {
	tb   testing.TB
	node dom.Node
}

// Expect starts a chain, stopping the test immediately for a nil node.
func Expect(tb testing.TB, node dom.Node) *Assertion {
	tb.Helper()
	if node == nil {
		tb.Fatalf("expected a DOM node, got nil")
	}
	return &Assertion{tb, node}
}

func state[T any](a *Assertion) (T, bool) {
	a.tb.Helper()
	value, ok := a.node.(T)
	if !ok {
		a.tb.Errorf("%T does not implement %T", a.node, new(T))
	}
	return value, ok
}

func suffix(msgs []any) string {
	if len(msgs) == 0 {
		return ""
	}
	return ": " + fmt.Sprint(msgs...)
}

func (a *Assertion) check(name string, got, want any, msgs []any) {
	a.tb.Helper()
	defer func() {
		if recover() != nil {
			a.tb.Errorf("cannot compare %s of types %T and %T%s", name, got, want, suffix(msgs))
		}
	}()
	if got != want {
		a.tb.Errorf("%s = %#v, want %#v%s", name, got, want, suffix(msgs))
	}
}

// ToHaveID checks the element ID.
func (a *Assertion) ToHaveID(want string, msgs ...any) *Assertion {
	a.tb.Helper()
	if id, ok := readState.ID(a.node); !ok || id != want {
		a.tb.Errorf("ID = %q (element: %t), want %q%s", id, ok, want, suffix(msgs))
	}
	return a
}

// ToHaveClass checks the entire class string.
func (a *Assertion) ToHaveClass(want string, msgs ...any) *Assertion {
	a.tb.Helper()
	if el, ok := state[dom.Element](a); ok {
		a.check("class", el.Class(), want, msgs)
	}
	return a
}

// ToHaveValue checks the control's value using Go equality. Values that
// cannot be compared are reported as errors.
func (a *Assertion) ToHaveValue(want any, msgs ...any) *Assertion {
	a.tb.Helper()
	if v, ok := readState.Value(a.node); ok {
		a.check("value", v, want, msgs)
	} else {
		a.tb.Errorf("%T is not a form control%s", a.node, suffix(msgs))
	}
	return a
}

// ToHaveValueContaining checks a substring of a string-valued form control.
func (a *Assertion) ToHaveValueContaining(want string, msgs ...any) *Assertion {
	a.tb.Helper()
	v, ok := readState.Value(a.node)
	if !ok {
		a.tb.Errorf("%T is not a form control%s", a.node, suffix(msgs))
		return a
	}
	if text, ok := v.(string); !ok || !strings.Contains(text, want) {
		a.tb.Errorf("value = %#v, want a string containing %q%s", v, want, suffix(msgs))
	}
	return a
}

func (a *Assertion) aria(name string, want bool, msgs []any) {
	a.tb.Helper()
	el, ok := state[dom.Element](a)
	if !ok {
		return
	}
	v, ok := el.Attribute("aria-" + name)
	if !ok || (v != "true" && v != "false") {
		a.tb.Errorf("%T has no %s state%s", a.node, name, suffix(msgs))
		return
	}
	a.check(name, v == "true", want, msgs)
}

// ToBeChecked checks the checked state, not the submission value.
func (a *Assertion) ToBeChecked(want bool, msgs ...any) *Assertion {
	a.tb.Helper()
	if c, ok := a.node.(dom.Checkable); ok {
		a.check("checked", c.Checked(), want, msgs)
	} else {
		a.aria("checked", want, msgs)
	}
	return a
}

// ToBeDisabled checks whether the control is disabled.
func (a *Assertion) ToBeDisabled(want bool, msgs ...any) *Assertion {
	a.tb.Helper()
	if v, ok := readState.Disabled(a.node); ok {
		a.check("disabled", v, want, msgs)
	} else {
		a.aria("disabled", want, msgs)
	}
	return a
}

// ExpectNone reports a non-nil query result without stopping the test.
func ExpectNone(tb testing.TB, node dom.Node) {
	tb.Helper()
	if node != nil {
		tb.Errorf("expected no node, got %T", node)
	}
}

// ToBeInTheDocument checks that the node is connected.
func (a *Assertion) ToBeInTheDocument(msgs ...any) *Assertion {
	a.tb.Helper()
	a.check("connected", a.node.IsConnected(), true, msgs)
	return a
}

// ToBeVisible checks for a connected, non-hidden box intersecting the viewport.
func (a *Assertion) ToBeVisible(msgs ...any) *Assertion {
	a.tb.Helper()
	if el, ok := state[dom.Element](a); ok {
		a.check("visible", visible(el), true, msgs)
	}
	return a
}

func visible(el dom.Element) bool {
	if !el.IsConnected() {
		return false
	}
	for n := el; n != nil; n = n.ParentElement() {
		if _, hidden := n.Attribute("hidden"); hidden {
			return false
		}
	}
	r, ok := el.GetBoundingClientRect()
	if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 {
		return false
	}
	doc := el.OwnerDocument()
	if doc == nil || doc.Host() == nil {
		return false
	}
	v := doc.Host().ViewportSize()
	return r.Origin.X < v.Width && r.Origin.Y < v.Height &&
		r.Origin.X+r.Size.Width > 0 && r.Origin.Y+r.Size.Height > 0
}

// ToHaveAccessibleName checks the computed accessible name.
func (a *Assertion) ToHaveAccessibleName(want string, msgs ...any) *Assertion {
	a.tb.Helper()
	if el, ok := state[dom.Element](a); ok {
		a.check("accessible name", dom.AccessibleName(el), want, msgs)
	}
	return a
}

// ToHaveTextContent checks for a literal substring of the subtree text.
func (a *Assertion) ToHaveTextContent(want string, msgs ...any) *Assertion {
	a.tb.Helper()
	if got := a.node.TextContent(); !strings.Contains(got, want) {
		a.tb.Errorf("text content = %q, want substring %q%s", got, want, suffix(msgs))
	}
	return a
}

// ToHaveExactTextContent checks the entire subtree text.
func (a *Assertion) ToHaveExactTextContent(want string, msgs ...any) *Assertion {
	a.tb.Helper()
	if got, ok := textMatches(a.node, want); !ok {
		a.check("text content", got, want, msgs)
	}
	return a
}

// ToHaveChildCount checks the number of direct public children.
func (a *Assertion) ToHaveChildCount(want int, msgs ...any) *Assertion {
	a.tb.Helper()
	n := 0
	for range a.node.ChildNodes() {
		n++
	}
	a.check("child count", n, want, msgs)
	return a
}

// ToHaveChildrenText checks each direct child's text in document order.
func (a *Assertion) ToHaveChildrenText(want []string, msgs ...any) *Assertion {
	a.tb.Helper()
	var got []string
	for child := range a.node.ChildNodes() {
		got = append(got, child.TextContent())
	}
	if !slices.Equal(got, want) {
		a.tb.Errorf("children text = %q, want %q%s", got, want, suffix(msgs))
	}
	return a
}

func (a *Assertion) focused() bool {
	el, ok := a.node.(dom.Element)
	if !ok {
		return false
	}
	doc := el.OwnerDocument()

	return doc != nil && doc.IsElementFocused(el)
}

// ToBeFocused checks that the owning document gives this node focus.
func (a *Assertion) ToBeFocused(msgs ...any) *Assertion {
	a.tb.Helper()
	a.check("focused", a.focused(), true, msgs)
	return a
}

// ToNotBeFocused checks that this node does not hold focus.
func (a *Assertion) ToNotBeFocused(msgs ...any) *Assertion {
	a.tb.Helper()
	a.check("focused", a.focused(), false, msgs)
	return a
}

// ariaState snapshots the element's ARIA state, reporting non-elements.
func (a *Assertion) ariaState() (dom.AriaState, bool) {
	a.tb.Helper()
	el, ok := state[dom.Element](a)
	if !ok {
		return dom.AriaState{}, false
	}

	return dom.AriaOf(el), true
}

// ToHaveRole checks the explicit or implicit role.
func (a *Assertion) ToHaveRole(want dom.Role, msgs ...any) *Assertion {
	a.tb.Helper()
	if s, ok := a.ariaState(); ok {
		a.check("role", s.Role, want, msgs)
	}

	return a
}

// ToHaveAccessibleDescription checks the computed accessible description.
func (a *Assertion) ToHaveAccessibleDescription(want string, msgs ...any) *Assertion {
	a.tb.Helper()
	if el, ok := state[dom.Element](a); ok {
		a.check("accessible description", dom.AccessibleDescription(el), want, msgs)
	}

	return a
}

// ToBeExpanded checks that the element is expandable and expanded.
func (a *Assertion) ToBeExpanded(msgs ...any) *Assertion {
	a.tb.Helper()
	if s, ok := a.ariaState(); ok {
		a.check("expanded", s.Expanded, dom.ExpandedTrue, msgs)
	}

	return a
}

// ToBeCollapsed checks that the element is expandable and collapsed.
func (a *Assertion) ToBeCollapsed(msgs ...any) *Assertion {
	a.tb.Helper()
	if s, ok := a.ariaState(); ok {
		a.check("expanded", s.Expanded, dom.ExpandedFalse, msgs)
	}

	return a
}

// ToBeSelected checks that the element is selected.
func (a *Assertion) ToBeSelected(msgs ...any) *Assertion {
	a.tb.Helper()
	if s, ok := a.ariaState(); ok {
		a.check("selected", s.Selected, dom.SelectedTrue, msgs)
	}

	return a
}

// ToBeMixed checks that the checked state is mixed.
func (a *Assertion) ToBeMixed(msgs ...any) *Assertion {
	a.tb.Helper()
	if s, ok := a.ariaState(); ok {
		a.check("checked", s.Checked, dom.CheckedMixed, msgs)
	}

	return a
}

// ToBePressed checks that the toggle button is pressed.
func (a *Assertion) ToBePressed(msgs ...any) *Assertion {
	a.tb.Helper()
	if s, ok := a.ariaState(); ok {
		a.check("pressed", s.Pressed, dom.PressedTrue, msgs)
	}

	return a
}

// ToBeEnabled checks that the element is not disabled.
func (a *Assertion) ToBeEnabled(msgs ...any) *Assertion {
	a.tb.Helper()
	if s, ok := a.ariaState(); ok {
		a.check("disabled", s.Disabled, false, msgs)
	}

	return a
}

// ToBeBusy checks that aria-busy is true.
func (a *Assertion) ToBeBusy(msgs ...any) *Assertion {
	a.tb.Helper()
	if s, ok := a.ariaState(); ok {
		a.check("busy", s.Busy, true, msgs)
	}

	return a
}

// ToHaveValueNow checks aria-valuenow.
func (a *Assertion) ToHaveValueNow(want float64, msgs ...any) *Assertion {
	a.tb.Helper()
	s, ok := a.ariaState()
	if !ok {
		return a
	}

	if !s.HasValueNow {
		a.tb.Errorf("%T has no aria-valuenow%s", a.node, suffix(msgs))

		return a
	}

	a.check("value now", s.ValueNow, want, msgs)

	return a
}
