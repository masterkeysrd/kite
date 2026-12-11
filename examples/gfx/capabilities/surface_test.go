package main

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
)

// TestCardGlassFollowsBackgroundOpacity verifies the card fill is derived from
// the single background opacity knob: more transparent page, more see-through
// cards, and solid cards whenever no window or panel backdrop is active.
func TestCardGlassFollowsBackgroundOpacity(t *testing.T) {
	viewport := geom.Size{Width: mainWindowWidth, Height: mainWindowHeight}
	glassCtx := style.MediaContext{
		Viewport:    viewport,
		ColorScheme: style.ColorSchemeLight,
		Backdrop:    gfx.BackdropWindow,
	}

	prev := 256.0
	for _, op := range []bgOpacity{
		bgOpacity100, bgOpacity85, bgOpacityAuto, bgOpacity40, bgOpacity0,
	} {
		bg := cardSurfaceFor(op).EvaluateMediaContext(glassCtx).BackgroundOpt().Value()
		if got := float64(bg.A); got > prev {
			t.Fatalf("card alpha for %q = %v, want <= %v", op, got, prev)
		} else {
			prev = got
		}
	}

	solidCtx := glassCtx
	solidCtx.Backdrop = gfx.BackdropOpaque
	for _, op := range []bgOpacity{bgOpacityAuto, bgOpacity0} {
		got := cardSurfaceFor(op).EvaluateMediaContext(solidCtx).BackgroundOpt().Value()
		if got != demoutil.SurfaceBg {
			t.Fatalf("card background for %q without a backdrop = %+v, want SurfaceBg", op, got)
		}
	}
}
