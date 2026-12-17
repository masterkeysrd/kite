package integration_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	g "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	s "github.com/masterkeysrd/kite/term/element"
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
	cover := g.NewOverlay(doc, g.Box().Style(style.S().Width(style.Px(500)).Height(style.Px(300))))
	doc.ShowOverlay(cover, 1)
	env.Flush()
	spy := domtest.SpyEvents(t, btn, event.EventClick)
	if err := env.User().TryClick(btn); err == nil {
		t.Error("covered button accepted a click")
	}
	spy.AssertFiredCount(0)
}
