package main

import (
	"testing"

	"github.com/masterkeysrd/kite/desktop/desktoptest"
)

func TestProfileInputWidthsAndGlyphs(t *testing.T) {
	env := desktoptest.New(t, 440, 390)
	env.Render(App())
	frame := env.LastScene()
	for _, id := range []string{"name", "passphrase"} {
		t.Run(id, func(t *testing.T) {
			el := env.GetNodeByID(id)
			if el == nil {
				t.Fatal("missing input")
			}
			r, ok := el.GetBoundingClientRect()
			if !ok || r.Size.Width <= 300 {
				t.Errorf("input bounds = %+v, want full card content width (>300 px)", r)
			}
			for _, g := range frame.Glyphs {
				b := g.Bounds
				if b.Size.Width > 0 && b.Size.Height > 0 && b.Intersect(r) == b {
					return
				}
			}
			t.Error("no glyph painted inside input bounds")
		})
	}
}

func TestProfileValidation(t *testing.T) {
	env := desktoptest.New(t, 440, 390)
	env.Render(App())
	env.Play("Grace", "<Tab>", "<Tab>", "<Enter>")
	desktoptest.Expect(t, env.GetNodeByID("name")).ToHaveValue("Grace")
	desktoptest.Expect(t, env.GetNodeByID("feedback")).ToHaveTextContent("Use at least eight characters.")
	env.Play("<Shift+Tab>")
	desktoptest.Expect(t, env.GetNodeByID("passphrase")).ToBeFocused()
	env.Play("a test phrase")
	desktoptest.Expect(t, env.GetNodeByID("passphrase")).ToHaveValue("a test phrase")
	env.Play("<Tab>")
	desktoptest.Expect(t, env.GetNodeByID("save")).ToBeFocused()
	env.Play("<Enter>")
	desktoptest.Expect(t, env.GetNodeByID("feedback")).ToHaveTextContent("Profile saved for Grace.")
}
