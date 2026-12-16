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

func clickID(t *testing.T, env *gfxtest.Environment, id string) {
	t.Helper()
	r := boundsOf(t, env, id)
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
	env.Flush()
}

func TestGFXStylingShowcase_AllTabs(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: windowWidth, Height: windowHeight},
	})
	uitest.Mount(t, env, App())
	env.Flush()

	// 1. Opacity & RGBA tab.
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveTextContent("RGBA Blending & Subtree Opacity")
	domtest.Expect(t, env.GetNodeByID("opacity-status")).
		ToHaveTextContent("Alpha: 140/255 · Opacity: 0.55")
	clickID(t, env, "op-p25")
	clickID(t, env, "tint-cyan")
	domtest.Expect(t, env.GetNodeByID("opacity-status")).
		ToHaveTextContent("Alpha: 64/255 · Opacity: 0.25")
	if boundsOf(t, env, "op-step-000").Size.Width <= 0 {
		t.Fatal("opacity 0.00 step must reserve layout bounds")
	}
	clickID(t, env, "op-scrim-open")
	if env.GetNodeByID("opacity-scrim-dialog") == nil {
		t.Fatal("expected opacity-scrim-dialog to open")
	}
	clickID(t, env, "op-scrim-close")
	if env.GetNodeByID("opacity-scrim-dialog") != nil {
		t.Fatal("expected opacity-scrim-dialog to close")
	}

	// 2. Filters & Blend tab: BackdropFilter + live filtered modal + MixBlendMode.
	clickID(t, env, "nav-filters")
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveTextContent("BackdropFilter & MixBlendMode")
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
	clickID(t, env, "gfx-bf-dark")
	domtest.Expect(t, env.GetNodeByID("gfx-bf-label")).ToHaveTextContent("Backdrop: Dark Glass")
	clickID(t, env, "gfx-bm-diff")
	domtest.Expect(t, env.GetNodeByID("gfx-bm-badge")).ToHaveTextContent("Active: difference")
	clickID(t, env, "gfx-bf-modal-open")
	if env.GetNodeByID("gfx-bf-modal") == nil {
		t.Fatal("expected gfx-bf-modal to open")
	}
	clickID(t, env, "gfx-bf-modal-next")
	domtest.Expect(t, env.GetNodeByID("gfx-bf-modal-label")).
		ToHaveTextContent("Active filter: Gray + Blur")
	clickID(t, env, "gfx-bf-modal-close")
	if env.GetNodeByID("gfx-bf-modal") != nil {
		t.Fatal("expected gfx-bf-modal to close")
	}

	// 3. Overlays tab: anchored popover + frosted modal dialog.
	clickID(t, env, "nav-overlays")
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveTextContent("Modal Dialogs & Anchored Popovers")
	clickID(t, env, "ov-top")
	if env.GetNodeByID("anchored-popover") == nil {
		t.Fatal("expected anchored-popover to be mounted")
	}
	clickID(t, env, "open-frosted-modal")
	if env.GetNodeByID("frosted-dialog") == nil {
		t.Fatal("expected frosted-dialog to open")
	}
	clickID(t, env, "close-frosted-modal")
	if env.GetNodeByID("frosted-dialog") != nil {
		t.Fatal("expected frosted-dialog to close")
	}

	// 4. Surfaces tab: outline toggle preserves neighbor bounds and dark mode keeps contrast.
	clickID(t, env, "nav-surfaces")
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveTextContent("Borders, Shadows, Outlines & Scroll")
	before := boundsOf(t, env, "outline-neighbor")
	clickID(t, env, "toggle-outline")
	after := boundsOf(t, env, "outline-neighbor")
	if before != after {
		t.Fatalf("toggling outline shifted neighbor from %+v to %+v", before, after)
	}
	clickID(t, env, "surf-sb-overlay")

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
	clickID(t, env, "nav-pseudo")
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveTextContent("Pseudo-States & Theme Context")
	env.SetTheme(gfx.Theme{
		SystemScheme:  gfx.ColorSchemeLight,
		Accent:        color.RGBA{R: 10, G: 132, B: 255, A: 255},
		ReducedMotion: true,
	})
	domtest.Expect(t, env.GetNodeByID("os-theme-summary")).
		ToHaveTextContent("Effective: light · Preference: system · OS: light")
	domtest.Expect(t, env.GetNodeByID("os-theme-a11y")).
		ToHaveTextContent("Accent: #0a84ff · Reduced motion: true · High contrast: false")
	clickID(t, env, "os-pref-dark")
	domtest.Expect(t, env.GetNodeByID("os-theme-summary")).
		ToHaveTextContent("Effective: dark · Preference: dark · OS: light")
	if cs, ok := style.ComputedFor(env.GetNodeByID("os-theme-adaptive")); !ok ||
		cs.Background != style.Hex("#161d2b") {
		t.Fatalf("expected dark @media background #161d2b, got %+v (ok=%v)", cs.Background, ok)
	}
	clickID(t, env, "os-pref-system")
	clickID(t, env, "pseudo-action")
	domtest.Expect(t, env.GetNodeByID("pseudo-action")).ToHaveTextContent("Presses: 1")
	clickID(t, env, "theme-Ocean")
	domtest.Expect(t, env.GetNodeByID("theme-name")).ToHaveTextContent("Theme: Ocean")
	clickID(t, env, "theme-ping-btn")
	domtest.Expect(t, env.GetNodeByID("theme-ping-btn")).ToHaveTextContent("Pings: 1")

	// 6. Motion tab: transformed button remains clickable at its translated coordinates.
	clickID(t, env, "nav-motion")
	domtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("Transforms & Animations")
	baseRect := boundsOf(t, env, "transformed-btn")
	clickID(t, env, "tx-180")
	env.Click(baseRect.Origin.X+180+baseRect.Size.Width/2, baseRect.Origin.Y+baseRect.Size.Height/2)
	env.Flush()
	domtest.Expect(t, env.GetNodeByID("transformed-btn")).
		ToHaveTextContent("Click transformed button (1)")
}
