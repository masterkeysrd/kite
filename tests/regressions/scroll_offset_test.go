// Regression tests for Scroll — covers offsets and hits inside scrolled padding.
package regressions

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestScrolledPaddingHit(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 16, Height: 8})
	defer env.Close()
	child := element.Box("abcdefghij").Style(
		style.S().Width(style.Cells(10)).Height(style.Cells(8)),
	)
	field := style.S().Width(style.Cells(8)).Height(style.Cells(6)).Padding(1).
		Overflow(style.OverflowAuto).ScrollbarX(false).ScrollbarY(false)
	box := element.Box(child).Style(field)
	env.Mount(box)
	env.Flush()
	layout := dom.LayoutOf(env.Document())
	if x, y := layout.MaxScroll(box); x != 4 || y != 4 {
		t.Errorf("maximum scroll = (%g,%g), want (4,4)", x, y)
	}
	clicked := false
	child.OnClick(func(*event.MouseEvent) {
		clicked = true
	})
	box.ScrollTo(1, 1)
	env.Flush()
	for _, x := range []int{0, 4, 7} {
		clicked = false
		env.Click(x, 0)
		if !clicked {
			t.Errorf("missed child in padding at (%d,0)", x)
		}
	}
	if got := env.DumpText(); !strings.HasPrefix(got, "abcdefgh") {
		t.Errorf("expected scrolled text in padding, got %q", got)
	}
}

func TestScroll_PreservedAcrossMoves(t *testing.T) {
	doc := term.NewDocument()
	parent1 := doc.CreateElement("div")
	parent2 := doc.CreateElement("div")
	el := doc.CreateElement("div")

	parent1.AppendChild(el)
	el.ScrollTo(10, 20)

	// Move to another parent
	parent1.RemoveChild(el)
	parent2.AppendChild(el)

	termtest.Expect(t, el).ToHaveScroll(10, 20)
}

func TestScroll_PreservedAcrossOverflowToggle(t *testing.T) {
	doc := term.NewDocument()
	// Using element package for easier style setting
	el := element.Box().Style(style.S().Overflow(style.OverflowScroll))
	doc.AppendChild(el)

	el.ScrollTo(10, 20)

	// Toggle overflow to visible (non-container)
	el.Style(style.S().Overflow(style.OverflowVisible))

	termtest.Expect(t, el).ToHaveScroll(10, 20)
}

func TestScroll_EventBubbling(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 16, Height: 8})
	defer env.Close()
	content := element.Box().Style(style.S().Width(style.Cells(10)).Height(style.Cells(8)))
	child := element.Box(content).Style(
		style.S().Width(style.Cells(6)).Height(style.Cells(4)).Overflow(style.OverflowAuto),
	)
	parent := element.Box(child)
	env.Mount(parent)
	env.Flush()

	parent.AddEventListener(event.EventScroll, func(event.Event) {
		t.Error("element scroll bubbled")
	})
	parent.AddEventListener(event.EventScroll, func(e event.Event) {
		if e.Target() != child || e.Bubbles() || !e.IsTrusted() {
			t.Error("unexpected scroll target or flags")
		}
	}, event.Capture())
	domtest.ExpectEvent(t, child, event.EventScroll).ToFireWhen(func() {
		child.ScrollTo(1, 1)
		env.Flush()
	})
}
