// Regression tests for Table text selection — covers RowSpan cells ("Release" in doc-layout-table) in Terminal and GFX.
package regressions

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/offscreen"

	"github.com/masterkeysrd/kite/core/event"
	gfxel "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	gfxstyle "github.com/masterkeysrd/kite/gfx/style"
	termel "github.com/masterkeysrd/kite/term/element"
	termstyle "github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTable_Term_RowSpanCellReleaseTextSelection(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 12})
	defer env.Close()

	selBg := color.RGBA{R: 60, G: 130, B: 240, A: 255}
	cellStyle := termstyle.S().
		Border(termstyle.SingleBorder()).
		Padding(0, 1).
		Selection(termstyle.S().Background(selBg))

	releaseCell := termel.TD("Release").SetRowSpan(2).Style(cellStyle)
	buildCell := termel.TD("Build").Style(cellStyle)

	root := termel.Box(
		termel.Table(
			termel.TBody(
				termel.TR(
					termel.TD("Queue").SetColSpan(2).Style(cellStyle),
				),
				termel.TR(
					releaseCell,
					buildCell,
				),
				termel.TR(
					termel.TD("Publish").Style(cellStyle),
				),
			),
		).Style(termstyle.S().BorderCollapse(termstyle.BorderCollapse)),
	)

	env.Mount(root)
	env.Flush()

	relBounds, ok := releaseCell.GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for Release cell")
	}
	// Text "Release" starts inside border (1) + padding (1) = +2 on X, +1 on Y.
	startX := int(relBounds.Origin.X) + 2
	startY := int(relBounds.Origin.Y) + 1
	endX := startX + len("Release")

	// Drag-select across "Release".
	env.MouseDown(startX, startY, event.ButtonLeft)
	env.MouseMove(endX, startY)
	env.MouseUp(endX, startY, event.ButtonLeft)
	env.Flush()

	if got := env.Document().Selection().String(); got != "Release" {
		t.Fatalf("selected text = %q, want %q", got, "Release")
	}

	// Verify selection highlight actually painted on the cells of "Release".
	fb := env.Backend.LastFrame().Surface
	for dx := range len("Release") {
		cell := fb.CellAt(startX+dx, startY)
		if cell.Bg != selBg {
			t.Fatalf("cell (%d,%d) content=%q bg=%v, want selection bg %v",
				startX+dx, startY, cell.Content, cell.Bg, selBg)
		}
	}

	// Also verify drag-selecting across "Release" -> "Build" highlights BOTH cells.
	buildBounds, ok := buildCell.GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for Build cell")
	}
	bStartX := int(buildBounds.Origin.X) + 2
	bEndX := bStartX + len("Build")

	env.MouseDown(startX, startY, event.ButtonLeft)
	env.MouseMove(bEndX, startY)
	env.MouseUp(bEndX, startY, event.ButtonLeft)
	env.Flush()

	fb = env.Backend.LastFrame().Surface
	if got := fb.CellAt(startX, startY).Bg; got != selBg {
		t.Fatalf("cross-cell selection missed Release cell (%d,%d): bg=%v, want %v", startX, startY, got, selBg)
	}
	if got := fb.CellAt(bStartX, startY).Bg; got != selBg {
		t.Fatalf("cross-cell selection missed Build cell (%d,%d): bg=%v, want %v", bStartX, startY, got, selBg)
	}
}

func TestTable_GFX_RowSpanCellReleaseTextSelection(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 360, Height: 220},
	})

	selColor := gfxstyle.RGBA(60, 130, 240, 180)
	selRule := gfxstyle.S().Background(selColor)
	cellStyle := gfxstyle.S().
		Border(gfxstyle.BorderAll(1, gfxstyle.Hex("#c9d9df"))).
		Padding(6, 10).
		Selection(&selRule)

	releaseCell := gfxel.TD("Release").SetRowSpan(2).Style(cellStyle)
	buildCell := gfxel.TD("Build").Style(cellStyle)

	root := gfxel.Box(
		gfxel.Table(
			gfxel.TBody(
				gfxel.TR(
					gfxel.TD("Queue").SetColSpan(2).Style(cellStyle),
				),
				gfxel.TR(
					releaseCell,
					buildCell,
				),
				gfxel.TR(
					gfxel.TD("Publish").Style(cellStyle),
				),
			),
		).Style(gfxstyle.S().BorderCollapse(gfxstyle.BorderCollapse)),
	).Style(gfxstyle.S().Padding(10))

	env.Window.Body().AppendChild(root)
	env.Flush()

	relBounds, ok := releaseCell.GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for Release cell")
	}
	startX := relBounds.Origin.X + 8
	midY := relBounds.Origin.Y + 14
	endX := relBounds.Origin.X + relBounds.Size.Width - 4

	// Drag-select across "Release".
	env.Window.SendMouse(startX, midY, event.ButtonLeft, false, false)
	env.Window.SendMouse(endX, midY, event.ButtonLeft, false, true)
	env.Window.SendMouse(endX, midY, event.ButtonLeft, true, false)
	env.Flush()

	if got := env.Window.Document().Selection().String(); got != "Release" {
		t.Fatalf("selected text = %q, want %q", got, "Release")
	}

	wantGPU := backend.Color{
		R: float32(selColor.R) / 255,
		G: float32(selColor.G) / 255,
		B: float32(selColor.B) / 255,
		A: float32(selColor.A) / 255,
	}
	foundSelQuad := false
	for _, q := range env.LastScene().Rects {
		if q.Background == wantGPU && q.Bounds.Overlaps(relBounds) && q.Bounds.Size.Width > 0 {
			foundSelQuad = true
			break
		}
	}
	if !foundSelQuad {
		t.Fatalf("expected selection highlight quad overlapping Release bounds %+v, none found in %d quads",
			relBounds, len(env.LastScene().Rects))
	}

	// Also verify drag-selecting across "Release" -> "Build" highlights BOTH cells.
	buildBounds, ok := buildCell.GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for Build cell")
	}
	bEndX := buildBounds.Origin.X + buildBounds.Size.Width - 4

	env.Window.SendMouse(startX, midY, event.ButtonLeft, false, false)
	env.Window.SendMouse(bEndX, midY, event.ButtonLeft, false, true)
	env.Window.SendMouse(bEndX, midY, event.ButtonLeft, true, false)
	env.Flush()

	hitRel, hitBuild := false, false
	for _, q := range env.LastScene().Rects {
		if q.Background == wantGPU && q.Bounds.Size.Width > 0 {
			if q.Bounds.Overlaps(relBounds) {
				hitRel = true
			}
			if q.Bounds.Overlaps(buildBounds) {
				hitBuild = true
			}
		}
	}
	if !hitRel || !hitBuild {
		t.Fatalf("cross-cell selection quads: hitRel=%v hitBuild=%v (want both true)", hitRel, hitBuild)
	}
}
