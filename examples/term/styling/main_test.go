package main

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

func mountStyling(t *testing.T, w, h int) *uitest.Harness {
	t.Helper()
	return uitest.Render(t, AppWithBar(), termtest.Config{Width: w, Height: h})
}

func boundsOf(t *testing.T, h *uitest.Harness, id string) geom.Rect {
	t.Helper()
	el := h.Env.Engine.Document().GetElementByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("missing bounds for %q", id)
	}
	return r
}

func TestStylingShowcase_AllTabs(t *testing.T) {
	h := mountStyling(t, 100, 42)

	// 1. Opacity & Colors tab
	h.ExpectScreen().
		ToContainText("Kite Term Styling").
		ToContainText("STYLING").
		ToContainText("[F12] devtools").
		ToContainText("[Ctrl+D] x-ray").
		ToContainText("[Ctrl+Shift+C] pick").
		ToContainText("RGBA Color Blending & Scrim Tints").
		ToContainText("RED BAND").
		ToContainText("AMBER BAND").
		ToContainText("Alpha: 140/255 · Opacity: 0.55").
		ToContainText("Subtree Opacity & Hover Alpha Blends").
		ToContainText("CHILD BADGE")

	// All 4 color bands must have identical width and height.
	redRect := boundsOf(t, h, "band-red")
	for _, id := range []string{"band-green", "band-blue", "band-amber"} {
		r := boundsOf(t, h, id)
		if r.Size != redRect.Size {
			t.Fatalf("%s size = %+v, want identical to band-red %+v", id, r.Size, redRect.Size)
		}
	}

	h.KeyPress("+")
	h.Flush()
	h.ExpectScreen().ToContainText("Alpha: 165/255 · Opacity: 0.65")

	h.User().Click(h.Screen().GetByID("opacity-p25"))
	h.User().Click(h.Screen().GetByID("tint-cyan"))
	h.Flush()
	h.ExpectScreen().
		ToContainText("Alpha: 64/255 · Opacity: 0.25").
		ToContainText("Bg RGBA(64)").
		ToContainText("Fg RGBA(64)")

	// Opacity(0) hides parent and nested child while preserving layout box space.
	zeroRect := boundsOf(t, h, "opacity-step-000")
	if zeroRect.Size.Width <= 0 || zeroRect.Size.Height <= 0 {
		t.Fatalf("opacity-step-000 should reserve layout space, got rect=%+v", zeroRect)
	}
	h.ExpectScreen().
		ToNotContainText("Opacity 0.00").
		ToNotContainText("KEEPS SPACE")

	// Toggle full-screen backdrop scrim driven by live tint + alpha.
	h.KeyPress("o")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Translucent Backdrop Overlay").
		ToContainText("RGBA(40, 220, 245, 64)")

	h.KeyPress("+")
	h.Flush()
	h.ExpectScreen().ToContainText("RGBA(40, 220, 245, 89)")

	h.User().Click(h.Screen().GetByID("opacity-backdrop-close"))
	h.Flush()
	h.ExpectScreen().ToNotContainText("Translucent Backdrop Overlay")

	// 2. Overlays tab (plus Right-Edge Flip verification & Top-Layer Dialog)
	h.KeyPress("2")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Top-Layer Dialog & Anchored Overlays").
		ToContainText("Anchor: Center | Placement: Bottom | Flip: true").
		ToContainText("ANCHOR").
		ToContainText("I am an Overlay")

	h.User().Click(h.Screen().GetByID("overlay-edge"))
	h.User().Click(h.Screen().GetByID("overlay-right"))
	h.Flush()
	h.ExpectScreen().ToContainText("Anchor: Right Edge | Placement: Right | Flip: true")

	anchorRect := boundsOf(t, h, "overlay-anchor")
	ovRectFlipped := boundsOf(t, h, "overlay-anchored")
	if ovRectFlipped.Origin.X >= anchorRect.Origin.X {
		t.Fatalf("expected Flip=true on Right Edge to place overlay left of anchor: ov=%+v anchor=%+v", ovRectFlipped, anchorRect)
	}

	h.User().Click(h.Screen().GetByID("overlay-flip"))
	h.Flush()
	h.ExpectScreen().ToContainText("Anchor: Right Edge | Placement: Right | Flip: false")

	ovRectUnflipped := boundsOf(t, h, "overlay-anchored")
	if ovRectUnflipped.Origin.X <= anchorRect.Origin.X {
		t.Fatalf("expected Flip=false on Right Edge to keep overlay right of anchor: ov=%+v anchor=%+v", ovRectUnflipped, anchorRect)
	}

	h.User().Click(h.Screen().GetByID("overlay-centered-btn"))
	h.Flush()
	h.ExpectScreen().ToContainText("I am a Top-Layer Dialog!")

	h.User().Click(h.Screen().GetByID("overlay-dialog-close"))
	h.Flush()
	h.ExpectScreen().ToNotContainText("I am a Top-Layer Dialog!")

	// 3. Borders & Scroll tab
	h.KeyPress("3")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Border Styles, Custom Glyphs & Precedence").
		ToContainText("Single").
		ToContainText("Rounded").
		ToContainText("Double").
		ToContainText("Thick").
		ToContainText("Custom").
		ToContainText("+~~~~~~~~+").
		ToContainText("! Custom !").
		ToContainText("Per-Edge").
		ToContainText("Top-Left (Double)").
		ToContainText("Log entry #01").
		ToContainText("ScrollY: 0")

	singleRect := boundsOf(t, h, "border-single")
	for _, id := range []string{"border-rounded", "border-double", "border-thick", "border-ascii", "border-custom", "border-per-edge"} {
		r := boundsOf(t, h, id)
		if r.Size.Height != singleRect.Size.Height {
			t.Fatalf("%s height = %v, want %v", id, r.Size.Height, singleRect.Size.Height)
		}
	}

	collapsedRect := boundsOf(t, h, "borders-junction-table")
	h.User().Click(h.Screen().GetByID("border-collapse-toggle"))
	h.Flush()
	separateRect := boundsOf(t, h, "borders-junction-table")
	if separateRect.Size.Height <= collapsedRect.Size.Height {
		t.Fatalf("BorderSeparate height (%v) should exceed BorderCollapse height (%v)", separateRect.Size.Height, collapsedRect.Size.Height)
	}

	h.User().Click(h.Screen().GetByID("scroll-theme-glyphs"))
	h.User().Click(h.Screen().GetByID("scroll-down-btn"))
	h.Flush()
	h.ExpectScreen().
		ToContainText("ScrollY: 3").
		ToContainText("Log entry #04").
		ToContainText("Log entry #06")

	h.User().Click(h.Screen().GetByID("scroll-top-btn"))
	h.Flush()
	h.ExpectScreen().
		ToContainText("ScrollY: 0").
		ToContainText("Log entry #01")

	// 4. Pseudo-States tab
	h.KeyPress("4")
	h.Flush()
	h.ExpectScreen().
		ToContainText(":hover, :focus, :focus-visible & :active").
		ToContainText(":focus-visible Only (Tab)").
		ToContainText(":focus-within Container").
		ToContainText("Disabled Action")

	h.User().Click(h.Screen().GetByID("pseudo-action-btn"))
	h.Flush()
	h.ExpectScreen().ToContainText("Presses: 1")

	h.User().Click(h.Screen().GetByID("pseudo-toggle-disabled"))
	h.Flush()
	h.ExpectScreen().ToContainText("Enabled Action")

	h.User().Click(h.Screen().GetByID("pseudo-checkbox"))
	h.Flush()
	h.ExpectScreen().ToContainText("Notifications enabled (:checked)")

	// 5. Themes & Cascade tab
	h.KeyPress("5")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Theme Context Provider").
		ToContainText("Theme: Midnight").
		ToContainText("Host ColorScheme Media Rules").
		ToContainText("Cascade, Inheritance & Conditional Merge").
		ToContainText("BUILD PASSING (When=false)")

	h.User().Click(h.Screen().GetByID("theme-ocean"))
	h.Flush()
	h.ExpectScreen().ToContainText("Theme: Ocean")

	h.User().Click(h.Screen().GetByID("theme-ping-btn"))
	h.Flush()
	h.ExpectScreen().ToContainText("Pings: 1")

	h.User().Click(h.Screen().GetByID("scheme-light"))
	h.Flush()
	h.ExpectScreen().
		ToContainText("Host Scheme: Light").
		ToContainText("active scheme: Light")

	h.User().Click(h.Screen().GetByID("scheme-dark"))
	h.Flush()
	h.ExpectScreen().
		ToContainText("Host Scheme: Dark").
		ToContainText("active scheme: Dark")

	h.User().Click(h.Screen().GetByID("cascade-alert-toggle"))
	h.Flush()
	h.ExpectScreen().ToContainText("BUILD FAILED (When=true)")

	// 6. Filters & Blend tab
	h.KeyPress("6")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Cell-Level BackdropFilter").
		ToContainText("CSS MixBlendMode").
		ToContainText("Backdrop: Gray").
		ToContainText("Cyan (overlay)")

	h.User().Click(h.Screen().GetByID("bf-chain"))
	h.User().Click(h.Screen().GetByID("bm-diff"))
	h.Flush()
	h.ExpectScreen().
		ToContainText("Backdrop: Dim+Gray").
		ToContainText("Cyan (difference)")

	// Open filtered backdrop overlay over the live bands, cycle filter, and close.
	h.KeyPress("f")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Filtered Backdrop Overlay").
		ToContainText("Active Filter: Dim+Gray")

	h.User().Click(h.Screen().GetByID("bf-backdrop-prev"))
	h.Flush()
	h.ExpectScreen().ToContainText("Active Filter: Hue 140°")

	h.User().Click(h.Screen().GetByID("bf-backdrop-close"))
	h.Flush()
	h.ExpectScreen().ToNotContainText("Filtered Backdrop Overlay")

	// 7. Motion tab (paint-only Transform & declarative Animation)
	h.KeyPress("7")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Paint-Only Transform").
		ToContainText("Declarative Visibility-Gated style.Animation").
		ToContainText("Transform: none · Hits: 0").
		ToContainText("Animated Bar")

	trailingBefore := boundsOf(t, h, "motion-trailing-box")
	targetBefore := boundsOf(t, h, "motion-target-btn")

	h.User().Click(h.Screen().GetByID("motion-tr-right"))
	h.Flush()
	h.ExpectScreen().ToContainText("Transform: translate(4, 0) · Hits: 0")

	// Layout bounds of siblings and target itself must not shift under paint-only Transform.
	if got := boundsOf(t, h, "motion-trailing-box"); got != trailingBefore {
		t.Fatalf("trailing sibling shifted under paint-only Transform: got %+v, want %+v", got, trailingBefore)
	}
	if got := boundsOf(t, h, "motion-target-btn"); got != targetBefore {
		t.Fatalf("target layout bounds shifted under paint-only Transform: got %+v, want %+v", got, targetBefore)
	}

	// Click at the translated visual center (+4 cells to the right of layout center).
	translatedX := int(targetBefore.Origin.X) + int(targetBefore.Size.Width)/2 + 4
	translatedY := int(targetBefore.Origin.Y) + int(targetBefore.Size.Height)/2
	h.Env.Click(translatedX, translatedY)
	h.Flush()
	h.ExpectScreen().ToContainText("Transform: translate(4, 0) · Hits: 1")

	h.User().Click(h.Screen().GetByID("motion-anim-keyframes"))
	h.User().Click(h.Screen().GetByID("motion-anim-toggle"))
	h.Flush()
	h.ExpectScreen().ToContainText("keyframes · Paused")
}
