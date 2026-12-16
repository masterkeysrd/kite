package termtest

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

// ClickElement computes the center coordinates of el's bounding rect, sends a
// left mouse click there, and flushes a frame.
func (e *Environment) ClickElement(el dom.Element) {
	if e == nil || el == nil {
		return
	}
	if e.Backend != nil && e.Backend.LastFrame().Surface == nil {
		e.Flush()
	}
	r, ok := el.GetBoundingClientRect()
	if !ok {
		e.Flush()
		r, _ = el.GetBoundingClientRect()
	}
	cx := r.Origin.X + max(0, r.Size.Width/2)
	cy := r.Origin.Y + max(0, r.Size.Height/2)
	e.Click(int(cx), int(cy))
	e.Flush()
}

// ClickByID resolves the element with id and clicks it via ClickElement, failing
// the test if no element with id exists.
func (e *Environment) ClickByID(tb testing.TB, id string) {
	tb.Helper()
	if e == nil {
		tb.Fatalf("termtest.ClickByID(%q): environment is nil", id)
		return
	}
	el := e.GetNodeByID(id)
	if el == nil {
		tb.Fatalf("termtest.ClickByID(%q): no element found with id %q.\nScreen:\n%s", id, id, e.safeDumpText())
		return
	}
	e.ClickElement(el)
}

// ClickByText resolves the element matching text via GetByText and clicks it
// via ClickElement.
func (e *Environment) ClickByText(tb testing.TB, text string) {
	tb.Helper()
	if e == nil {
		tb.Fatalf("termtest.ClickByText(%q): environment is nil", text)
		return
	}
	el := e.GetByText(tb, text)
	if el == nil {
		return
	}
	e.ClickElement(el)
}

func (e *Environment) safeDumpText() string {
	if e == nil || e.Backend == nil {
		return ""
	}
	return e.DumpText()
}
