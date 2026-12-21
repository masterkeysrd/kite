package gfxtest_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

const (
	anchorWidth  = 80
	anchorHeight = 30
	popoverSize  = 60
	anchorTop    = 100
	anchorLeft   = 120
)

// popoverScene is a positioned anchor and a popover in a headless window.
type popoverScene struct {
	env    *gfxtest.Environment
	doc    dom.Document
	anchor dom.Element
	pop    dom.Element
}

func newPopoverScene(t *testing.T, popStyle style.Style) *popoverScene {
	t.Helper()

	env := gfxtest.New(t, gfxtest.Config{})
	doc := env.Window.Document()

	anchor := element.Box()
	anchor.SetStyle(style.S().
		Width(style.Px(anchorWidth)).
		Height(style.Px(anchorHeight)).
		Margin(anchorTop, 0, 0, anchorLeft).
		AnchorName("--a"))

	pop := element.Box()
	pop.SetPopover(dom.PopoverAuto)
	pop.SetStyle(popStyle.
		Width(style.Px(popoverSize)).
		Height(style.Px(popoverSize)))

	doc.Body().AppendChild(anchor)
	doc.Body().AppendChild(pop)
	env.Flush()

	return &popoverScene{env: env, doc: doc, anchor: anchor, pop: pop}
}

func (s *popoverScene) rect(t *testing.T, el dom.Element) (x, y float32) {
	t.Helper()

	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("%s is not rendered", el.ID())
	}

	return r.Origin.X, r.Origin.Y
}

func TestPopoverClosedIsUnrendered(t *testing.T) {
	s := newPopoverScene(t, style.S())

	if _, ok := s.pop.GetBoundingClientRect(); ok {
		t.Error("closed popover is rendered")
	}

	got, _ := s.env.GetComputedStyle(s.pop)
	if got.Display != style.DisplayNone {
		t.Errorf("closed Display = %v, want none", got.Display)
	}

	if err := s.pop.ShowPopover(dom.PopoverOptions{}); err != nil {
		t.Fatalf("ShowPopover = %v", err)
	}

	s.env.Flush()

	if _, ok := s.pop.GetBoundingClientRect(); !ok {
		t.Error("open popover is not rendered")
	}
}

func TestPopoverOpenStyling(t *testing.T) {
	open := style.S().Width(style.Px(popoverSize + 10))
	s := newPopoverScene(t, style.S().PopoverOpen(&open))

	_ = s.pop.ShowPopover(dom.PopoverOptions{})
	s.env.Flush()

	r, ok := s.pop.GetBoundingClientRect()
	if !ok {
		t.Fatal("open popover is not rendered")
	}

	if r.Size.Width != popoverSize+10 {
		t.Errorf("width = %v, want :popover-open override %v", r.Size.Width, popoverSize+10)
	}
}

func TestPopoverNamedAnchorPositioning(t *testing.T) {
	s := newPopoverScene(t, style.S().
		PositionAnchor("--a").
		PositionArea(style.PositionAreaBottomStart))

	if err := s.pop.ShowPopover(dom.PopoverOptions{}); err != nil {
		t.Fatalf("ShowPopover = %v", err)
	}

	s.env.Flush()

	ax, ay := s.rect(t, s.anchor)
	px, py := s.rect(t, s.pop)

	if px != ax || py != ay+anchorHeight {
		t.Errorf("popover at (%v,%v), want (%v,%v)", px, py, ax, ay+anchorHeight)
	}
}

func TestPopoverImplicitSourcePositioning(t *testing.T) {
	s := newPopoverScene(t, style.S().PositionArea(style.PositionAreaBottomStart))

	_ = s.pop.ShowPopover(dom.PopoverOptions{Source: s.anchor})
	s.env.Flush()

	ax, ay := s.rect(t, s.anchor)
	px, py := s.rect(t, s.pop)

	if px != ax || py != ay+anchorHeight {
		t.Errorf("popover at (%v,%v), want (%v,%v)", px, py, ax, ay+anchorHeight)
	}
}

func TestPopoverFallbackFlipsWhenOverflowing(t *testing.T) {
	s := newPopoverScene(t, style.S().
		PositionAnchor("--a").
		PositionArea(style.PositionAreaBottomStart).
		PositionTryFallbacks(style.AnchorFallbackFlipBlock))

	s.env.Resize(400, anchorTop+anchorHeight+popoverSize/2, 1)
	_ = s.pop.ShowPopover(dom.PopoverOptions{})
	s.env.Flush()

	_, ay := s.rect(t, s.anchor)
	_, py := s.rect(t, s.pop)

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

	_ = s.pop.ShowPopover(dom.PopoverOptions{})
	s.env.Flush()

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
	s := newPopoverScene(t, style.S().Margin(300, 0, 0, 300))

	_ = s.pop.ShowPopover(dom.PopoverOptions{})
	s.env.Flush()

	px, py := s.rect(t, s.pop)
	s.env.Click(px+popoverSize/2, py+popoverSize/2)

	if _, ok := s.pop.GetBoundingClientRect(); !ok {
		t.Fatal("click inside dismissed the popover")
	}

	s.env.Click(5, 5)

	if _, ok := s.pop.GetBoundingClientRect(); ok {
		t.Error("click outside left the popover rendered")
	}
}
