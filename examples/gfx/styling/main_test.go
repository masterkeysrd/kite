package main

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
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
	env := gfxtest.New(t, windowWidth, windowHeight)
	env.Render(App())
	env.Flush()

	// 1. Opacity & RGBA tab.
	gfxtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("RGBA Blending & Subtree Opacity")
	gfxtest.Expect(t, env.GetNodeByID("opacity-status")).ToHaveTextContent("Alpha: 140/255 · Opacity: 0.55")
	clickID(t, env, "op-p25")
	clickID(t, env, "tint-cyan")
	gfxtest.Expect(t, env.GetNodeByID("opacity-status")).ToHaveTextContent("Alpha: 64/255 · Opacity: 0.25")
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
	gfxtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("BackdropFilter & MixBlendMode")
	if len(env.LastScene().BackdropFilters) == 0 {
		t.Fatal("expected BackdropFilter command emitted on Filters tab")
	}
	if len(env.LastScene().Blends) == 0 {
		t.Fatal("expected MixBlendMode command emitted on Filters tab")
	}
	clickID(t, env, "gfx-bf-dark")
	gfxtest.Expect(t, env.GetNodeByID("gfx-bf-label")).ToHaveTextContent("Backdrop: Dark Glass")
	clickID(t, env, "gfx-bm-diff")
	gfxtest.Expect(t, env.GetNodeByID("gfx-bm-badge")).ToHaveTextContent("Active: difference")
	clickID(t, env, "gfx-bf-modal-open")
	if env.GetNodeByID("gfx-bf-modal") == nil {
		t.Fatal("expected gfx-bf-modal to open")
	}
	clickID(t, env, "gfx-bf-modal-next")
	gfxtest.Expect(t, env.GetNodeByID("gfx-bf-modal-label")).ToHaveTextContent("Active filter: Gray + Blur")
	clickID(t, env, "gfx-bf-modal-close")
	if env.GetNodeByID("gfx-bf-modal") != nil {
		t.Fatal("expected gfx-bf-modal to close")
	}

	// 3. Overlays tab: anchored popover + frosted modal dialog.
	clickID(t, env, "nav-overlays")
	gfxtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("Modal Dialogs & Anchored Popovers")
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

	// 4. Surfaces tab: outline toggle preserves neighbor bounds.
	clickID(t, env, "nav-surfaces")
	gfxtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("Borders, Shadows, Outlines & Scroll")
	before := boundsOf(t, env, "outline-neighbor")
	clickID(t, env, "toggle-outline")
	after := boundsOf(t, env, "outline-neighbor")
	if before != after {
		t.Fatalf("toggling outline shifted neighbor from %+v to %+v", before, after)
	}
	clickID(t, env, "surf-sb-overlay")

	// 5. Pseudo & Themes tab: button presses + Kitex theme context switcher.
	clickID(t, env, "nav-pseudo")
	gfxtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("Pseudo-States & Theme Context")
	clickID(t, env, "pseudo-action")
	gfxtest.Expect(t, env.GetNodeByID("pseudo-action")).ToHaveTextContent("Presses: 1")
	clickID(t, env, "theme-Ocean")
	gfxtest.Expect(t, env.GetNodeByID("theme-name")).ToHaveTextContent("Theme: Ocean")
	clickID(t, env, "theme-ping-btn")
	gfxtest.Expect(t, env.GetNodeByID("theme-ping-btn")).ToHaveTextContent("Pings: 1")

	// 6. Motion tab: transformed button remains clickable at its translated coordinates.
	clickID(t, env, "nav-motion")
	gfxtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("Transforms & Animations")
	baseRect := boundsOf(t, env, "transformed-btn")
	clickID(t, env, "tx-180")
	env.Click(baseRect.Origin.X+180+baseRect.Size.Width/2, baseRect.Origin.Y+baseRect.Size.Height/2)
	env.Flush()
	gfxtest.Expect(t, env.GetNodeByID("transformed-btn")).ToHaveTextContent("Click transformed button (1)")
}
