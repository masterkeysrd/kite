package termtest_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

const (
	anchorWidth  = 10
	anchorHeight = 3
	popoverSize  = 6
	anchorTop    = 8
	anchorLeft   = 12
)

// popoverScene is a positioned anchor and a popover in a headless terminal.
type popoverScene struct {
	env    *termtest.Environment
	anchor dom.Element
	pop    dom.Element
}

func newPopoverScene(t *testing.T, popStyle style.Style) *popoverScene {
	t.Helper()

	env := termtest.New(t, termtest.Config{})
	doc := env.Document()

	anchor := element.Box()
	anchor.SetStyle(style.S().
		Width(style.Cells(anchorWidth)).
		Height(style.Cells(anchorHeight)).
		Margin(anchorTop, 0, 0, anchorLeft).
		AnchorName("--a"))

	pop := element.Box()
	pop.SetPopover(dom.PopoverAuto)
	pop.SetStyle(popStyle.
		Width(style.Cells(popoverSize)).
		Height(style.Cells(popoverSize)))

	doc.Body().AppendChild(anchor)
	doc.Body().AppendChild(pop)
	env.Flush()

	return &popoverScene{env: env, anchor: anchor, pop: pop}
}

func (s *popoverScene) origin(t *testing.T, el dom.Element) (x, y float32) {
	t.Helper()

	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("element is not rendered")
	}

	return r.Origin.X, r.Origin.Y
}

func (s *popoverScene) show(source dom.Element) {
	_ = s.pop.ShowPopover(dom.PopoverOptions{Source: source})
	s.env.Flush()
}

func TestPopoverClosedIsUnrendered(t *testing.T) {
	s := newPopoverScene(t, style.S())

	if _, ok := s.pop.GetBoundingClientRect(); ok {
		t.Error("closed popover is rendered")
	}

	s.show(nil)

	if _, ok := s.pop.GetBoundingClientRect(); !ok {
		t.Error("open popover is not rendered")
	}
}

func TestPopoverOpenStyling(t *testing.T) {
	open := style.S().Width(style.Cells(popoverSize + 2))
	s := newPopoverScene(t, style.S().PopoverOpen(open))

	s.show(nil)

	r, ok := s.pop.GetBoundingClientRect()
	if !ok {
		t.Fatal("open popover is not rendered")
	}

	if r.Size.Width != popoverSize+2 {
		t.Errorf("width = %v, want :popover-open override %v", r.Size.Width, popoverSize+2)
	}
}

func TestPopoverNamedAnchorPositioning(t *testing.T) {
	s := newPopoverScene(t, style.S().
		PositionAnchor("--a").
		PositionArea(style.PositionAreaBottomStart))

	s.show(nil)

	ax, ay := s.origin(t, s.anchor)
	px, py := s.origin(t, s.pop)

	if px != ax || py != ay+anchorHeight {
		t.Errorf("popover at (%v,%v), want (%v,%v)", px, py, ax, ay+anchorHeight)
	}
}

func TestPopoverImplicitSourcePositioning(t *testing.T) {
	s := newPopoverScene(t, style.S().PositionArea(style.PositionAreaBottomStart))

	s.show(s.anchor)

	ax, ay := s.origin(t, s.anchor)
	px, py := s.origin(t, s.pop)

	if px != ax || py != ay+anchorHeight {
		t.Errorf("popover at (%v,%v), want (%v,%v)", px, py, ax, ay+anchorHeight)
	}
}

func TestPopoverFallbackFlipsWhenOverflowing(t *testing.T) {
	s := newPopoverScene(t, style.S().
		PositionAnchor("--a").
		PositionArea(style.PositionAreaBottomStart).
		PositionTryFallbacks(style.AnchorFallbackFlipBlock))

	s.env.Resize(60, anchorTop+anchorHeight+popoverSize/2)
	s.show(nil)

	_, ay := s.origin(t, s.anchor)
	_, py := s.origin(t, s.pop)

	if py != ay-popoverSize {
		t.Errorf("popover y = %v, want flipped above anchor at %v", py, ay-popoverSize)
	}
}

func TestPopoverEscapeDismisses(t *testing.T) {
	s := newPopoverScene(t, style.S())

	var toggles []string
	s.pop.AddEventListener(event.EventToggle, func(ev dom.Event) {
		te, _ := ev.(*event.ToggleEvent)
		toggles = append(toggles, te.NewState.String())
	})

	s.show(nil)
	s.env.Play("<Esc>")
	s.env.Flush()

	if _, ok := s.pop.GetBoundingClientRect(); ok {
		t.Error("popover is still rendered after Escape")
	}

	if len(toggles) != 2 || toggles[0] != "open" || toggles[1] != "closed" {
		t.Errorf("toggle events = %v, want [open closed]", toggles)
	}
}

func TestPopoverOutsideClickDismisses(t *testing.T) {
	s := newPopoverScene(t, style.S().Margin(12, 0, 0, 30))

	s.show(nil)

	px, py := s.origin(t, s.pop)
	s.env.Click(int(px)+popoverSize/2, int(py)+popoverSize/2)

	if _, ok := s.pop.GetBoundingClientRect(); !ok {
		t.Fatal("click inside dismissed the popover")
	}

	s.env.Click(0, 0)

	if _, ok := s.pop.GetBoundingClientRect(); ok {
		t.Error("click outside left the popover rendered")
	}
}
