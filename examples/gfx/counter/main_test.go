package main

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	"github.com/masterkeysrd/kite/kites"
)

func TestSessionActions(t *testing.T) {
	store := kites.Create(session{})
	env := uitest.Render(t, SessionCounter.Props(store), gfxtest.Config{
		Offscreen: offscreen.Config{Width: 460, Height: 260},
	})
	for _, id := range []string{"increment", "theme"} {
		el := env.GetNodeByID(id)
		domtest.Expect(t, el).ToHaveID(id)
		r, ok := el.GetBoundingClientRect()
		if !ok {
			t.Fatalf("missing bounds for %s", id)
		}
		env.Click(r.Origin.X+4, r.Origin.Y+4)
	}
	if got := store.Get(); got != (session{Count: 1, Dark: true}) {
		t.Errorf("after clicking both buttons: %+v", got)
	}
	domtest.Expect(t, env.GetNodeByID("count")).ToHaveTextContent("01")
	frame := env.LastScene()
	if len(frame.Shadows) == 0 || len(frame.Glyphs) == 0 {
		t.Fatal("card shadow or text missing")
	}
}
