package main

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

const (
	windowWidth  = 960
	windowHeight = 680
)

func boundsOf(t *testing.T, env *gfxtest.Environment, id string) geom.Rect {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("missing bounds for %q", id)
	}
	return r
}

func TestGFXStylingShowcase_AllTabs(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: windowWidth, Height: windowHeight},
	})
	uitest.Mount(t, env, App())
	env.Flush()

	// 1. Opacity & RGBA tab.
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveExactTextContent("RGBA Blending & Subtree Opacity")
	domtest.Expect(t, env.GetNodeByID("opacity-status")).
		ToHaveExactTextContent("Alpha: 140/255 · Opacity: 0.55")
	env.User().Click(env.Screen().GetByID("op-p25"))
	env.User().Click(env.Screen().GetByID("tint-cyan"))
	domtest.Expect(t, env.GetNodeByID("opacity-status")).
		ToHaveExactTextContent("Alpha: 64/255 · Opacity: 0.25")
	if boundsOf(t, env, "op-step-000").Size.Width <= 0 {
		t.Fatal("opacity 0.00 step must reserve layout bounds")
	}
	env.User().Click(env.Screen().GetByID("op-scrim-open"))
	if env.GetNodeByID("opacity-scrim-dialog") == nil {
		t.Fatal("expected opacity-scrim-dialog to open")
	}
	env.User().Click(env.Screen().GetByID("op-scrim-close"))
	if env.GetNodeByID("opacity-scrim-dialog") != nil {
		t.Fatal("expected opacity-scrim-dialog to close")
	}

	// 2. Filters & Blend tab: BackdropFilter + live filtered modal + MixBlendMode.
	env.User().Click(env.Screen().GetByID("nav-filters"))
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveExactTextContent("BackdropFilter & MixBlendMode")
	if len(env.LastScene().BackdropFilters) == 0 {
		t.Fatal("expected BackdropFilter command emitted on Filters tab")
	}
	blended := false
	for _, layer := range env.LastScene().Layers {
		blended = blended || layer.Options.Blend != backend.BlendNormal
	}
	if !blended {
		t.Fatal("expected a blended layer emitted on Filters tab")
	}
	env.User().Click(env.Screen().GetByID("gfx-bf-dark"))
	domtest.Expect(t, env.GetNodeByID("gfx-bf-label")).
		ToHaveExactTextContent("Backdrop: Dark Glass")
	env.User().Click(env.Screen().GetByID("gfx-bm-diff"))
	domtest.Expect(t, env.GetNodeByID("gfx-bm-badge")).ToHaveExactTextContent("Active: difference")
	env.User().Click(env.Screen().GetByID("gfx-bf-modal-open"))
	if env.GetNodeByID("gfx-bf-modal") == nil {
		t.Fatal("expected gfx-bf-modal to open")
	}
	env.User().Click(env.Screen().GetByID("gfx-bf-modal-next"))
	domtest.Expect(t, env.GetNodeByID("gfx-bf-modal-label")).
		ToHaveExactTextContent("Active filter: Gray + Blur")
	env.User().Click(env.Screen().GetByID("gfx-bf-modal-close"))
	if env.GetNodeByID("gfx-bf-modal") != nil {
		t.Fatal("expected gfx-bf-modal to close")
	}

	// 3. Overlays tab: anchored popover + frosted modal dialog.
	env.User().Click(env.Screen().GetByID("nav-overlays"))
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveExactTextContent("Modal Dialogs & Anchored Popovers")
	env.User().Click(env.Screen().GetByID("ov-top"))
	if env.GetNodeByID("anchored-popover") == nil {
		t.Fatal("expected anchored-popover to be mounted")
	}
	env.User().Click(env.Screen().GetByID("open-frosted-modal"))
	if env.GetNodeByID("frosted-dialog") == nil {
		t.Fatal("expected frosted-dialog to open")
	}
	env.User().Click(env.Screen().GetByID("close-frosted-modal"))
	if env.GetNodeByID("frosted-dialog") != nil {
		t.Fatal("expected frosted-dialog to close")
	}

	// 4. Surfaces tab: outline toggle preserves neighbor bounds and dark mode keeps contrast.
	env.User().Click(env.Screen().GetByID("nav-surfaces"))
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveExactTextContent("Borders, Shadows, Outlines & Scroll")
	before := boundsOf(t, env, "outline-neighbor")
	env.User().Click(env.Screen().GetByID("toggle-outline"))
	after := boundsOf(t, env, "outline-neighbor")
	if before != after {
		t.Fatalf("toggling outline shifted neighbor from %+v to %+v", before, after)
	}
	env.User().Click(env.Screen().GetByID("surf-sb-overlay"))

	env.Window.SetColorScheme(gfx.ColorSchemeDark)
	env.Flush()
	for _, id := range []string{
		"shadow-low", "shadow-medium", "shadow-high", "outline-card", "outline-neighbor",
	} {
		cs, ok := style.ComputedFor(env.GetNodeByID(id))
		if !ok {
			t.Fatalf("missing computed style for %s", id)
		}
		if cs.Background == style.White || cs.Background == cs.Color {
			t.Fatalf("%s has poor dark-mode contrast: bg=%v fg=%v", id, cs.Background, cs.Color)
		}
	}
	env.Window.SetColorScheme(gfx.ColorSchemeLight)
	env.Flush()

	// 5. Pseudo & Themes tab: OS theme (UseTheme + @media) + button presses + Kitex theme context.
	env.User().Click(env.Screen().GetByID("nav-pseudo"))
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveExactTextContent("Pseudo-States & Theme Context")
	env.SetTheme(gfx.Theme{
		SystemScheme:  gfx.ColorSchemeLight,
		Accent:        color.RGBA{R: 10, G: 132, B: 255, A: 255},
		ReducedMotion: true,
	})
	domtest.Expect(t, env.GetNodeByID("os-theme-summary")).
		ToHaveExactTextContent("Effective: light · Preference: system · OS: light")
	domtest.Expect(t, env.GetNodeByID("os-theme-a11y")).
		ToHaveExactTextContent("Accent: #0a84ff · Reduced motion: true · High contrast: false")
	env.User().Click(env.Screen().GetByID("os-pref-dark"))
	domtest.Expect(t, env.GetNodeByID("os-theme-summary")).
		ToHaveExactTextContent("Effective: dark · Preference: dark · OS: light")
	if cs, ok := style.ComputedFor(env.GetNodeByID("os-theme-adaptive")); !ok ||
		cs.Background != style.Hex("#161d2b") {
		t.Fatalf("expected dark @media background #161d2b, got %+v (ok=%v)", cs.Background, ok)
	}
	env.User().Click(env.Screen().GetByID("os-pref-system"))
	env.User().Click(env.Screen().GetByID("pseudo-action"))
	domtest.Expect(t, env.GetNodeByID("pseudo-action")).ToHaveExactTextContent("Presses: 1")
	env.User().Click(env.Screen().GetByID("theme-Ocean"))
	domtest.Expect(t, env.GetNodeByID("theme-name")).ToHaveExactTextContent("Theme: Ocean")
	env.User().Click(env.Screen().GetByID("theme-ping-btn"))
	domtest.Expect(t, env.GetNodeByID("theme-ping-btn")).ToHaveExactTextContent("Pings: 1")

	// 6. Motion tab: transformed button remains clickable at its translated coordinates.
	env.User().Click(env.Screen().GetByID("nav-motion"))
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveExactTextContent("Transforms & Animations")
	baseRect := boundsOf(t, env, "transformed-btn")
	env.User().Click(env.Screen().GetByID("tx-180"))
	env.Click(baseRect.Origin.X+180+baseRect.Size.Width/2, baseRect.Origin.Y+baseRect.Size.Height/2)
	env.Flush()
	domtest.Expect(t, env.GetNodeByID("transformed-btn")).
		ToHaveExactTextContent("Click transformed button (1)")
}
