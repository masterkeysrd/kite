package termtest

import (
	"cmp"
	"fmt"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/style"
)

// ElementAssertion wraps a node and the testing context for fluent assertions.
type ElementAssertion struct {
	t    testing.TB
	node dom.Node
}

// Expect starts a chain of terminal layout and screen checks.
func Expect(t testing.TB, node dom.Node) *ElementAssertion {
	t.Helper()
	if node == nil {
		t.Fatalf("expected a DOM node, got nil")
	}
	return &ElementAssertion{t: t, node: node}
}

// Caret identifies controls with a local cursor.
type Caret interface {
	// CaretPosition returns the local cursor position on the document loop.
	CaretPosition() geom.Point
}

// ExpectCursor checks the local caret in terminal cells.
func ExpectCursor(tb testing.TB, control Caret, x, y float32) {
	tb.Helper()
	if control == nil {
		tb.Fatalf("expected a text control")
		return
	}
	if p := control.CaretPosition(); p.X != x || p.Y != y {
		tb.Errorf("cursor = %v, want (%v,%v)", p, x, y)
	}
}

func (a *ElementAssertion) layout() internaldom.Geometry {
	a.t.Helper()

	var layout internaldom.Geometry
	if doc := a.node.OwnerDocument(); doc != nil {
		layout = internaldom.GeometryFor(doc)
	} else if doc, ok := a.node.(dom.Document); ok {
		layout = internaldom.GeometryFor(doc)
	}
	if layout == nil {
		a.t.Fatal("node has no host layout")
	}

	return layout
}

// ToHaveFragmentHeight asserts that the node's render fragment has the
// expected height in layout units (cells/rows). Useful for verifying
// that elements respect their configured height and do not overflow.
func (a *ElementAssertion) ToHaveFragmentHeight(expected int, msgs ...any) *ElementAssertion {
	a.t.Helper()
	bounds, ok := a.layout().BoundingClientRect(a.node)
	if !ok {
		a.t.Fatalf("layout fragment is nil for node")
	}
	size := bounds.Size

	if int(size.Height) != expected {
		suffix := ""
		if len(msgs) > 0 {
			suffix = ": " + fmt.Sprint(msgs...)
		}
		a.t.Fatalf("fragment height = %v, want %d%s", size.Height, expected, suffix)
	}

	return a
}

// ExpectHardwareCursorVisible asserts that the backend's hardware cursor is visible.
func (a *ElementAssertion) ExpectHardwareCursorVisible(env *Environment, msgs ...any) *ElementAssertion {
	a.t.Helper()
	if env == nil || env.Backend == nil {
		a.t.Fatalf("environment or backend is nil")
	}
	if !env.Backend.Cursor.Visible {
		suffix := ""
		if len(msgs) > 0 {
			suffix = ": " + fmt.Sprint(msgs...)
		}
		a.t.Errorf("hardware cursor not visible%s", suffix)
	}
	return a
}

// ExpectHardwareCursorY asserts the Y position of the backend cursor.
func (a *ElementAssertion) ExpectHardwareCursorY(env *Environment, want int, msgs ...any) *ElementAssertion {
	a.t.Helper()
	if env == nil || env.Backend == nil {
		a.t.Fatalf("environment or backend is nil")
	}
	got := env.Backend.Cursor.Y
	if got != want {
		suffix := ""
		if len(msgs) > 0 {
			suffix = ": " + fmt.Sprint(msgs...)
		}
		a.t.Errorf("hardware cursor Y = %d, want %d%s", got, want, suffix)
	}
	return a
}

// ToHaveTableStructure verifies that the table's section fragments appear in
// the specified order (e.g. "thead", "tbody", "tfoot"). It returns the
// same ElementAssertion to allow chaining further table-related checks.
func (a *ElementAssertion) ToHaveTableStructure(expected []string, msgs ...any) *ElementAssertion {
	a.t.Helper()
	layout := a.layout()
	type section struct {
		display style.Display
		y       float32
	}
	host := term.TerminalFrom(a.node.OwnerDocument())
	var sections []section
	for child := range a.node.ChildNodes() {
		bounds, ok := layout.BoundingClientRect(child)
		if !ok {
			continue
		}
		if cs, ok := host.GetComputedStyle(child); ok {
			sections = append(sections, section{cs.Display, bounds.Origin.Y})
		}
	}
	slices.SortStableFunc(sections, func(a, b section) int { return cmp.Compare(a.y, b.y) })
	displays := map[string]style.Display{
		"thead": style.DisplayTableHeaderGroup,
		"tbody": style.DisplayTableRowGroup,
		"tfoot": style.DisplayTableFooterGroup,
	}
	for i, name := range expected {
		want, ok := displays[name]
		if !ok || i >= len(sections) || sections[i].display != want {
			a.t.Fatalf("expected %s at rendered section %d: %v", name, i, msgs)
		}
	}
	return a
}

// ColumnAssertion provides fluent assertions for a single table column.
type ColumnAssertion struct {
	t      testing.TB
	widths []int
}

// CellsInColumn collects the physical widths of cells in the given column
// index across all rows in the table's fragment and returns a ColumnAssertion
// for further checks (e.g. ToHaveEqualWidth).
func (a *ElementAssertion) CellsInColumn(col int) *ColumnAssertion {
	a.t.Helper()
	var widths []int
	layout := a.layout()
	for section := range a.node.ChildNodes() {
		for row := range section.ChildNodes() {
			index := 0
			for cell := range row.ChildNodes() {
				bounds, ok := layout.BoundingClientRect(cell)
				if !ok {
					continue
				}
				if index == col {
					widths = append(widths, int(bounds.Size.Width))
					break
				}
				index++
			}
		}
	}
	return &ColumnAssertion{t: a.t, widths: widths}
}

// ToHaveEqualWidth asserts that all collected cell widths are equal.
func (c *ColumnAssertion) ToHaveEqualWidth(msgs ...any) *ColumnAssertion {
	c.t.Helper()
	if len(c.widths) == 0 {
		c.t.Fatalf("no cells collected for column")
	}
	want := c.widths[0]
	for i, w := range c.widths[1:] {
		if w != want {
			suffix := ""
			if len(msgs) > 0 {
				suffix = ": " + fmt.Sprint(msgs...)
			}
			c.t.Fatalf("column widths differ at index %d: %d vs %d%s", i+1, w, want, suffix)
		}
	}
	return c
}

// ToHaveCellContentInFrame scans the last painted framebuffer for a cell whose
// content equals the expected string. Useful for asserting border junctions
// and other painted characters.
func (a *ElementAssertion) ToHaveCellContentInFrame(env *Environment, expected string, msgs ...any) *ElementAssertion {
	a.t.Helper()
	if env == nil || env.Backend == nil {
		a.t.Fatalf("environment or backend is nil")
	}
	fr := env.Backend.LastFrame()
	if fr.Surface == nil {
		a.t.Fatalf("no frame produced by backend")
	}
	fb := fr.Surface
	bounds := fb.Bounds()
	found := false
	for y := bounds.Origin.Y; y < bounds.Origin.Y+bounds.Size.Height; y++ {
		for x := bounds.Origin.X; x < bounds.Origin.X+bounds.Size.Width; x++ {
			if fb.CellAt(x, y).Content == expected {
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		suffix := ""
		if len(msgs) > 0 {
			suffix = ": " + fmt.Sprint(msgs...)
		}
		a.t.Fatalf("expected to find %q in last frame%s", expected, suffix)
	}
	return a
}

// ToHaveScroll asserts that the element reports the given scroll offsets.
func (a *ElementAssertion) ToHaveScroll(x, y float32, msgs ...any) *ElementAssertion {
	a.t.Helper()
	if a.node == nil {
		a.t.Fatalf("node is nil")
	}

	el, ok := a.node.(dom.Element)
	if !ok {
		a.t.Errorf("node does not implement dom.Element (cannot check scroll)")
		return a
	}

	cx, cy := el.Scroll()
	if cx != x || cy != y {
		suffix := ""
		if len(msgs) > 0 {
			suffix = ": " + fmt.Sprint(msgs...)
		}
		a.t.Fatalf("expected scroll (%v, %v), got (%v, %v)%s", x, y, cx, cy, suffix)
	}
	return a
}
