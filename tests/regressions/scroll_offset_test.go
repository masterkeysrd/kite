package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestScroll_PreservedAcrossMoves(t *testing.T) {
	doc := dom.NewDocument()
	parent1 := doc.CreateElement("div", nil)
	parent2 := doc.CreateElement("div", nil)
	el := doc.CreateElement("div", nil)

	parent1.AppendChild(el)
	el.ScrollTo(10, 20)

	// Move to another parent
	parent1.RemoveChild(el)
	parent2.AppendChild(el)

	termtest.Expect(t, el).ToHaveScroll(10, 20)
}

func TestScroll_PreservedAcrossOverflowToggle(t *testing.T) {
	doc := dom.NewDocument()
	// Using element package for easier style setting
	el := element.Box().Style(style.S().Overflow(style.OverflowScroll))
	doc.AppendChild(el.Unwrap().(dom.Element))

	el.Unwrap().(dom.Element).ScrollTo(10, 20)

	// Toggle overflow to visible (non-container)
	el.Style(style.S().Overflow(style.OverflowVisible))

	termtest.Expect(t, el.Unwrap().(dom.Element)).ToHaveScroll(10, 20)
}

func TestScroll_EventBubbling(t *testing.T) {
	doc := dom.NewDocument()
	parent := doc.CreateElement("div", nil)
	child := doc.CreateElement("div", nil)
	parent.AppendChild(child)

	termtest.ExpectEvent(t, parent, event.EventScroll).ToFireWhen(func() {
		child.ScrollTo(1, 1)
	})
}
