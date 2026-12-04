package main

import (
	"testing"

	"github.com/masterkeysrd/kite/desktop/desktoptest"
	"github.com/masterkeysrd/kite/kites"
)

func TestSessionActions(t *testing.T) {
	env := desktoptest.New(t, 460, 260)
	store := kites.Create(session{})
	env.Render(App.Props(store))
	for _, id := range []string{"increment", "theme"} {
		el := env.GetNodeByID(id)
		desktoptest.Expect(t, el).ToHaveID(id)
		r, ok := el.GetBoundingClientRect()
		if !ok {
			t.Fatalf("missing bounds for %s", id)
		}
		env.Click(r.Origin.X+4, r.Origin.Y+4)
	}
	if got := store.Get(); got != (session{Count: 1, Dark: true}) {
		t.Errorf("after clicking both buttons: %+v", got)
	}
	desktoptest.Expect(t, env.GetNodeByID("count")).ToHaveTextContent("01")
	frame := env.LastScene()
	if len(frame.Shadows) == 0 || len(frame.Glyphs) == 0 {
		t.Fatal("card shadow or text missing")
	}
}
