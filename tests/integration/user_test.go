package integration_test

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	g "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	s "github.com/masterkeysrd/kite/term/element"
	tstyle "github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestUser(t *testing.T) {
	term := termtest.New(t, termtest.Config{})
	term.Mount(s.Box(s.Input(""), s.Button("Submit")))
	term.Flush()
	gfx := gfxtest.New(t, gfxtest.Config{})
	gfx.Window.Body().AppendChild(g.Box(g.TextInput(""), g.Button("Submit")))
	gfx.Flush()
	for _, tc := range []struct {
		name   string
		screen domtest.Screen
		user   domtest.User
	}{
		{"terminal", term.Screen(), term.User()},
		{"gfx", gfx.Screen(), gfx.User()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			field := tc.screen.GetByRole(dom.RoleTextbox, "")
			button := tc.screen.GetByRole(dom.RoleButton, "Submit")
			tc.user.Type(field, "Hi")
			domtest.Expect(t, field).ToHaveValue("Hi").ToBeFocused()
			tc.user.Keyboard("{Backspace}")
			domtest.Expect(t, field).ToHaveValue("H")
			tc.user.Tab()
			domtest.Expect(t, button).ToBeFocused()
			spy := domtest.SpyEvents(t, button, event.EventClick)
			tc.user.Hover(button)
			tc.user.DoubleClick(button)
			spy.AssertFiredCount(2)
			button.SetAttribute("aria-disabled", "true")
			if err := tc.user.TryClick(button); err == nil {
				t.Error("accepted disabled target")
			}
			spy.AssertFiredCount(2)
		})
	}
}

func TestUserRejectsCoveredTarget(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	btn := g.Button("Save")
	doc := env.Window.Document()
	doc.Body().AppendChild(btn)
	env.Flush()
	domtest.Expect(t, btn).ToBeVisible()
	cover := g.NewBox(doc, g.Box().Style(style.S().Width(style.Px(500)).Height(style.Px(300))))
	internaldom.AddTopLayer(doc, cover, 1)
	env.Flush()
	spy := domtest.SpyEvents(t, btn, event.EventClick)
	if err := env.User().TryClick(btn); err == nil {
		t.Error("covered button accepted a click")
	}
	spy.AssertFiredCount(0)
}

// interactionFixture is one port's tree for the visibility, pointer-events and
// user-select tests. Both ports build the same shape.
type interactionFixture struct {
	doc    dom.Document
	screen domtest.Screen
	user   domtest.User

	hiddenBox, mirrorBox dom.Element
	ghost, shown         dom.Element
	passive, tap         dom.Element
	locked, open, whole  dom.Element
	hiddenPaints         func() bool
	shownPaints          func() bool
}

func newInteractionPorts(t *testing.T) map[string]interactionFixture {
	t.Helper()

	return map[string]interactionFixture{
		"terminal": newTermInteraction(t),
		"gfx":      newGfxInteraction(t),
	}
}

func newTermInteraction(t *testing.T) interactionFixture {
	env := termtest.New(t, termtest.Config{Width: 60, Height: 24})
	ghost, shown := s.Button("Ghost"), s.Button("Shown").Style(
		tstyle.S().Visibility(tstyle.VisibilityVisible),
	)
	hiddenBox := s.Box(ghost, shown).Style(tstyle.S().Visibility(tstyle.VisibilityHidden))
	mirrorBox := s.Box(s.Button("Gh0st"), s.Button("Sh0wn"))
	tap := s.Button("Tap").Style(tstyle.S().PointerEvents(tstyle.PointerEventsAuto))
	passive := s.Box("pad ", tap).Style(tstyle.S().PointerEvents(tstyle.PointerEventsNone))
	open := s.Box("open").Style(tstyle.S().UserSelect(tstyle.UserSelectText))
	locked := s.Box("locked ", open).Style(tstyle.S().UserSelect(tstyle.UserSelectNone))
	whole := s.Box("whole").Style(tstyle.S().UserSelect(tstyle.UserSelectAll))
	env.Mount(s.Box(hiddenBox, mirrorBox, passive, locked, whole))
	env.Flush()

	return interactionFixture{
		doc: env.Document(), screen: env.Screen(), user: env.User(),
		hiddenBox: hiddenBox, mirrorBox: mirrorBox, ghost: ghost, shown: shown,
		passive: passive, tap: tap, locked: locked, open: open, whole: whole,
		hiddenPaints: func() bool { return strings.Contains(env.DumpText(), "Ghost") },
		shownPaints:  func() bool { return strings.Contains(env.DumpText(), "Shown") },
	}
}

func newGfxInteraction(t *testing.T) interactionFixture {
	env := gfxtest.New(t, gfxtest.Config{})
	red := style.RGB(200, 20, 20)
	ghost := g.Button("Ghost")
	shown := g.Button("Shown").Style(
		style.S().Visibility(style.VisibilityVisible).Background(red),
	)
	hiddenBox := g.Box(ghost, shown).Style(
		style.S().Visibility(style.VisibilityHidden).Background(red),
	)
	mirrorBox := g.Box(g.Button("Gh0st"), g.Button("Sh0wn")).Style(style.S().Background(red))
	tap := g.Button("Tap").Style(style.S().PointerEvents(style.PointerEventsAuto))
	passive := g.Box("pad ", tap).Style(style.S().PointerEvents(style.PointerEventsNone))
	open := g.Box("open").Style(style.S().UserSelect(style.UserSelectText))
	locked := g.Box("locked ", open).Style(style.S().UserSelect(style.UserSelectNone))
	whole := g.Box("whole").Style(style.S().UserSelect(style.UserSelectAll))
	env.Window.Body().AppendChild(g.Box(hiddenBox, mirrorBox, passive, locked, whole))
	env.Flush()

	return interactionFixture{
		doc: env.Window.Document(), screen: env.Screen(), user: env.User(),
		hiddenBox: hiddenBox, mirrorBox: mirrorBox, ghost: ghost, shown: shown,
		passive: passive, tap: tap, locked: locked, open: open, whole: whole,
		hiddenPaints: func() bool { return env.PaintOf(hiddenBox).Background.A > 0 },
		shownPaints:  func() bool { return env.PaintOf(shown).Background.A > 0 },
	}
}

func TestVisibilityHiddenKeepsLayoutAndAllowsVisibleChild(t *testing.T) {
	for name, f := range newInteractionPorts(t) {
		t.Run(name, func(t *testing.T) {
			hidden, ok := f.hiddenBox.GetBoundingClientRect()
			mirror, mirrorOK := f.mirrorBox.GetBoundingClientRect()
			if !ok || !mirrorOK || hidden.Size != mirror.Size || hidden.Size.Width <= 0 {
				t.Errorf("hidden rect %v (%v) must match the visible one %v", hidden, ok, mirror)
			}
			if name == "gfx" && f.hiddenPaints() {
				t.Error("a hidden box must not paint its background")
			}
			if name == "terminal" && f.hiddenPaints() {
				t.Error("a hidden button's text must not be painted")
			}
			if !f.shownPaints() {
				t.Error("a visible child of a hidden box must paint")
			}

			f.user.Tab()
			domtest.Expect(t, f.shown).ToBeFocused()

			clicks := domtest.SpyEvents(t, f.shown, event.EventClick)
			f.user.Click(f.shown)
			clicks.AssertFiredCount(1)

			ghostClicks := domtest.SpyEvents(t, f.ghost, event.EventClick)
			if err := f.user.TryClick(f.ghost); err == nil {
				t.Error("a hidden element accepted a click")
			}
			ghostClicks.AssertFiredCount(0)
		})
	}
}

func TestPointerEventsNoneFallsThroughButKeepsFocus(t *testing.T) {
	for name, f := range newInteractionPorts(t) {
		t.Run(name, func(t *testing.T) {
			passiveClicks := domtest.SpyEvents(t, f.passive, event.EventClick)
			if err := f.user.TryClick(f.passive); err == nil {
				t.Error("pointer-events: none accepted a click")
			}
			passiveClicks.AssertFiredCount(0)

			tapClicks := domtest.SpyEvents(t, f.tap, event.EventClick)
			f.user.Click(f.tap)
			tapClicks.AssertFiredCount(1)

			for range 4 {
				f.user.Tab()
			}
			domtest.Expect(t, f.tap).ToBeFocused()
		})
	}
}

func TestUserSelectFiltersSelectionString(t *testing.T) {
	for name, f := range newInteractionPorts(t) {
		t.Run(name, func(t *testing.T) {
			sel := f.doc.Selection()
			if err := sel.SelectAllChildren(f.doc.Body()); err != nil {
				t.Fatal(err)
			}

			got, pure := sel.String(), sel.GetRangeAt(0).String()
			if !strings.Contains(got, "open") || !strings.Contains(got, "whole") {
				t.Errorf("selectable text missing from %q", got)
			}
			for _, hidden := range []string{"locked", "Tap", "Ghost"} {
				if strings.Contains(got, hidden) {
					t.Errorf("Selection.String() = %q must skip %q", got, hidden)
				}
			}
			if !strings.Contains(pure, "locked") || !strings.Contains(pure, "pad") {
				t.Errorf("Range.String() = %q must stay pure DOM", pure)
			}
		})
	}
}

func TestUserSelectPointerBehaviour(t *testing.T) {
	for name, f := range newInteractionPorts(t) {
		t.Run(name, func(t *testing.T) {
			sel := f.doc.Selection()

			f.user.Click(f.whole)
			if got := sel.String(); got != "whole" {
				t.Errorf("clicking user-select: all selected %q, want %q", got, "whole")
			}

			f.user.Click(f.locked)
			if sel.RangeCount() != 0 {
				t.Errorf("clicking user-select: none left a selection %q", sel.String())
			}
		})
	}
}
