package main

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

func TestProfileInputWidthsAndGlyphs(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 440, Height: 390},
	})
	uitest.Mount(t, env, App())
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
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 440, Height: 390},
	})
	uitest.Mount(t, env, App())
	env.Play("Grace", "<Tab>", "<Tab>", "<Enter>")
	domtest.Expect(t, env.GetNodeByID("name")).ToHaveValue("Grace")
	domtest.Expect(t, env.GetNodeByID("feedback")).
		ToHaveExactTextContent("Use at least eight characters.")
	env.Play("<Shift+Tab>")
	domtest.Expect(t, env.GetNodeByID("passphrase")).ToBeFocused()
	env.Play("a test phrase")
	domtest.Expect(t, env.GetNodeByID("passphrase")).ToHaveValue("a test phrase")
	env.Play("<Tab>")
	domtest.Expect(t, env.GetNodeByID("save")).ToBeFocused()
	env.Play("<Enter>")
	domtest.Expect(t, env.GetNodeByID("feedback")).
		ToHaveExactTextContent("Profile saved for Grace.")
}
