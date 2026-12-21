// Regression tests for Scrollbars — covers terminal scrollbar rendering, interaction, hover/active styling, and inheritance.
package regressions

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTermScrollbarRange(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mode   style.Overflow
		width  int
		gutter float32
		first  string
	}{
		{"auto", style.OverflowAuto, 9, 0, ""},
		{"forced", style.OverflowScroll, 9, 1, "─"},
		{"mixed", style.OverflowScroll, 20, 1, "━"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
			defer env.Close()
			child := element.Box().Style(style.S().
				Width(style.Cells(tc.width)).Height(style.Cells(4)))
			box := element.Box(child).Style(style.S().Width(style.Cells(10)).Height(style.Cells(5)).
				OverflowX(tc.mode).OverflowY(tc.mode).ScrollbarX(true).ScrollbarY(true))
			downs := 0
			box.OnEvent(event.EventMouseDown, func(event.Event) { downs++ })
			env.Mount(box)
			env.Flush()
			rect, ok := box.GetBoundingClientRect()
			if !ok {
				t.Fatal("box has no bounds")
			}
			barWidth := rect.Size.Width - box.ClientWidth() - 2*box.ClientLeft()
			barHeight := rect.Size.Height - box.ClientHeight() - 2*box.ClientTop()
			if barWidth != tc.gutter || barHeight != tc.gutter {
				t.Errorf(
					"gutter = (%g,%g), want %g on both axes",
					barWidth,
					barHeight,
					tc.gutter,
				)
			}
			cell := env.Backend.LastFrame().Surface.CellAt
			if cell(0, 4).Content != tc.first || cell(9, 4).Content != "" {
				t.Errorf("unexpected horizontal bar or corner:\n%s", env.DumpText())
			}
			if tc.gutter == 0 {
				if cell(9, 0).Content != "" {
					t.Error("unexpected auto track")
				}
				return
			}
			env.Click(9, 3)
			env.MouseMove(9, 0)
			env.MouseDown(9, 0, event.ButtonLeft)
			env.Flush()
			for y := range 4 {
				c := env.Backend.LastFrame().Surface.CellAt(9, y)
				if c.Content != "│" || c.Style != backend.CellFaint {
					t.Errorf("disabled cell %d = %+v", y, c)
				}
			}
			env.MouseMove(9, 3)
			env.MouseUp(9, 3, event.ButtonLeft)
			env.Flush()
			if x, y := box.Scroll(); x != 0 || y != 0 || downs != 0 {
				t.Errorf("disabled track: scroll=(%g,%g), downs=%d", x, y, downs)
			}
		})
	}
}

func TestPaint_ScrollbarRendering(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer env.Close()

	// Create a scrollable box with a scrollbar.
	// We use a large inner box to ensure overflow.
	box := element.Box(
		element.Box().Style(style.S().Width(style.Cells(10)).Height(style.Cells(20))),
	).Style(style.S().Width(style.Cells(10)).Height(style.Cells(5)).OverflowY(style.OverflowScroll)).ScrollbarY(true)

	env.Mount(box)
	env.Flush()

	// Initial state: thumb should be at the top.
	// The track is at X=9 (width 10, index 9).
	termtest.ExpectScreen(t, env).
		CellAt(9, 0).ToHaveContent("┃").
		CellAt(9, 1).ToHaveContent("│").
		CellAt(9, 2).ToHaveContent("│").
		CellAt(9, 3).ToHaveContent("│").
		CellAt(9, 4).ToHaveContent("│")

	// Scroll down.
	env.ScrollTo(box, 0, 15)
	env.Flush()

	// After scroll: thumb should be at the bottom.
	termtest.ExpectScreen(t, env).
		CellAt(9, 0).ToHaveContent("│").
		CellAt(9, 1).ToHaveContent("│").
		CellAt(9, 2).ToHaveContent("│").
		CellAt(9, 3).ToHaveContent("│").
		CellAt(9, 4).ToHaveContent("┃")
}

func TestPaint_HorizontalScrollbarRendering(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer env.Close()

	// Create a horizontally scrollable box.
	box := element.Box(
		element.Box().Style(style.S().Width(style.Cells(20)).Height(style.Cells(5))),
	).Style(style.S().Width(style.Cells(10)).Height(style.Cells(5)).OverflowX(style.OverflowScroll)).ScrollbarX(true)

	env.Mount(box)
	env.Flush()

	// Initial state: thumb at the left.
	// The track is at Y=4 (height 5, index 4).
	// viewWidth = 10, extentWidth = 20 -> thumbWidth = 10*10/20 = 5.
	termtest.ExpectScreen(t, env).
		CellAt(0, 4).ToHaveContent("━").
		CellAt(1, 4).ToHaveContent("━").
		CellAt(2, 4).ToHaveContent("━").
		CellAt(3, 4).ToHaveContent("━").
		CellAt(4, 4).ToHaveContent("━").
		CellAt(5, 4).ToHaveContent("─")

	// Scroll right.
	env.ScrollTo(box, 10, 0)
	env.Flush()

	// After scroll: thumb at the right.
	termtest.ExpectScreen(t, env).
		CellAt(4, 4).ToHaveContent("─").
		CellAt(5, 4).ToHaveContent("━").
		CellAt(6, 4).ToHaveContent("━").
		CellAt(7, 4).ToHaveContent("━").
		CellAt(8, 4).ToHaveContent("━").
		CellAt(9, 4).ToHaveContent("━")
}

func TestPaint_ScrollbarAutoHidden(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer env.Close()

	// Create a box with OverflowAuto and ScrollbarY=true, but NO overflow.
	box := element.Box(
		element.Box().Style(style.S().Width(style.Cells(10)).Height(style.Cells(2))),
	).Style(style.S().Width(style.Cells(10)).Height(style.Cells(5)).OverflowY(style.OverflowAuto)).ScrollbarY(true)

	env.Mount(box)
	env.Flush()

	// Should NOT have a scrollbar at X=9.
	// We check if it is empty.
	termtest.ExpectScreen(t, env).
		CellAt(9, 0).ToHaveContent("")
}

func TestPaint_ScrollbarAutoShown(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer env.Close()

	// Create a box with OverflowAuto and ScrollbarY=true, WITH overflow.
	box := element.Box(
		element.Box().Style(style.S().Width(style.Cells(10)).Height(style.Cells(10))),
	).Style(style.S().Width(style.Cells(10)).Height(style.Cells(5)).OverflowY(style.OverflowAuto)).ScrollbarY(true)

	env.Mount(box)
	env.Flush()

	// SHOULD have a scrollbar at X=9.
	termtest.ExpectScreen(t, env).
		CellAt(9, 0).ToHaveContent("┃")
}

func TestPaint_ScrollbarWithBorderPadding(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer env.Close()

	// Create a box with border, padding and overflow.
	box := element.Box(
		element.Box().Style(style.S().Width(style.Cells(10)).Height(style.Cells(20))),
	).Style(style.S().Width(style.Cells(10)).Height(style.Cells(5)).Border(style.SingleBorder()).Padding(1).OverflowY(style.OverflowAuto)).ScrollbarY(true)

	env.Mount(box)
	env.Flush()

	// Fragment width = 10.
	// Border width = 1 on each side.
	// trackX = origin.X + 10 - 1 (right border) - 1 = 8.
	// The track should be at X=8.
	termtest.ExpectScreen(t, env).
		CellAt(8, 1).ToHaveContent("┃") // Y=1 because Y=0 is top border
}

func TestTerm_ScrollbarThumbDragAndPointerCapture(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer env.Close()

	clicks := 0
	box := element.Box(
		element.Box().Style(style.S().Width(style.Cells(9)).Height(style.Cells(20))),
	).Style(style.S().Width(style.Cells(10)).Height(style.Cells(5)).OverflowY(style.OverflowScroll)).ScrollbarY(true)
	box.AddEventListener(event.EventClick, func(event.Event) { clicks++ })

	env.Mount(box)
	env.Flush()

	// Track is at X=9, Y in [0, 5); thumb height is 1 at Y=0, maxOffset=4, maxScroll=15.
	// Press on thumb at (9, 0), drag outside horizontally to (2, 4), then release.
	env.MouseDown(9, 0, event.ButtonLeft)
	env.MouseMove(2, 4)
	env.Flush()

	if _, sy := box.Scroll(); sy != 15 {
		t.Fatalf("scroll Y after dragging thumb to bottom = %v, want 15", sy)
	}
	termtest.ExpectScreen(t, env).CellAt(9, 4).ToHaveContent("┃")

	env.MouseUp(2, 4, event.ButtonLeft)
	env.Flush()

	// Further motion after release must not scroll.
	env.MouseMove(2, 0)
	env.Flush()
	if _, sy := box.Scroll(); sy != 15 {
		t.Fatalf("scroll Y changed after release: got %v, want 15", sy)
	}
	if clicks != 0 {
		t.Fatalf("expected scrollbar drag to suppress DOM click, got %d", clicks)
	}
}

func TestTerm_ScrollbarTrackClickToPage(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer env.Close()

	clicks := 0
	box := element.Box(
		element.Box().Style(style.S().Width(style.Cells(9)).Height(style.Cells(20))),
	).Style(style.S().Width(style.Cells(10)).Height(style.Cells(5)).OverflowY(style.OverflowScroll)).ScrollbarY(true)
	box.AddEventListener(event.EventClick, func(event.Event) { clicks++ })

	env.Mount(box)
	env.Flush()

	// Thumb is at (9, 0). Click track below thumb at (9, 4) -> page down by viewport height (5).
	env.Click(9, 4)
	env.Flush()
	if _, sy := box.Scroll(); sy != 5 {
		t.Fatalf("scroll Y after page down = %v, want 5", sy)
	}

	// Click track below thumb again -> page down to 10.
	env.Click(9, 4)
	env.Flush()
	if _, sy := box.Scroll(); sy != 10 {
		t.Fatalf("scroll Y after second page down = %v, want 10", sy)
	}

	// Click track above thumb at (9, 0) -> page up to 5.
	env.Click(9, 0)
	env.Flush()
	if _, sy := box.Scroll(); sy != 5 {
		t.Fatalf("scroll Y after page up = %v, want 5", sy)
	}
	if clicks != 0 {
		t.Fatalf("expected track clicks to suppress DOM click, got %d", clicks)
	}
}

func TestTerm_ScrollbarHorizontalDragAndPage(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer env.Close()

	box := element.Box(
		element.Box().Style(style.S().Width(style.Cells(20)).Height(style.Cells(4))),
	).Style(style.S().Width(style.Cells(10)).Height(style.Cells(5)).OverflowX(style.OverflowScroll)).ScrollbarX(true)

	env.Mount(box)
	env.Flush()

	// Horizontal track is at Y=4, X in [0, 10); thumb is [0, 5), maxOffset=5, maxScroll=10.
	// Click track right of thumb at (8, 4) -> page right by 10 (clamped to 10).
	env.Click(8, 4)
	env.Flush()
	if sx, _ := box.Scroll(); sx != 10 {
		t.Fatalf("scroll X after page right = %v, want 10", sx)
	}

	// Drag thumb left by 5 cells from (6, 4) to (1, 4) -> back to 0.
	env.MouseDown(6, 4, event.ButtonLeft)
	env.MouseMove(1, 4)
	env.MouseUp(1, 4, event.ButtonLeft)
	env.Flush()
	if sx, _ := box.Scroll(); sx != 0 {
		t.Fatalf("scroll X after dragging thumb left = %v, want 0", sx)
	}
}

func TestTerm_ScrollbarHoverActiveColorsAndInheritance(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer env.Close()

	baseThumb := color.RGBA{R: 100, G: 100, B: 100, A: 255}
	baseTrack := color.RGBA{R: 50, G: 50, B: 50, A: 255}
	hoverThumb := color.RGBA{R: 0, G: 200, B: 200, A: 255}
	activeThumb := color.RGBA{R: 255, G: 180, B: 0, A: 255}

	child := element.Box(
		element.Box().Style(style.S().Width(style.Cells(9)).Height(style.Cells(20))),
	).Style(style.S().Width(style.Cells(10)).Height(style.Cells(5)).OverflowY(style.OverflowScroll)).ScrollbarY(true)

	// Theme scrollbars on the parent; child inherits colors.
	root := element.Box(child).Style(
		style.S().
			Width(style.Cells(20)).
			Height(style.Cells(10)).
			ScrollbarColor(baseThumb, baseTrack).
			ScrollbarThumbHover(hoverThumb).
			ScrollbarThumbActive(activeThumb),
	)

	env.Mount(root)
	env.Flush()

	cell := env.Backend.LastFrame().Surface.CellAt(9, 0)
	if cell.Fg != baseThumb {
		t.Fatalf("resting thumb fg = %v, want inherited %v", cell.Fg, baseThumb)
	}
	trackCell := env.Backend.LastFrame().Surface.CellAt(9, 1)
	if trackCell.Fg != baseTrack {
		t.Fatalf("track fg = %v, want inherited %v", trackCell.Fg, baseTrack)
	}

	// Hover thumb -> hover color.
	env.MouseMove(9, 0)
	env.Flush()
	if got := env.Backend.LastFrame().Surface.CellAt(9, 0).Fg; got != hoverThumb {
		t.Fatalf("hovered thumb fg = %v, want %v", got, hoverThumb)
	}

	// Press thumb -> active color.
	env.MouseDown(9, 0, event.ButtonLeft)
	env.Flush()
	if got := env.Backend.LastFrame().Surface.CellAt(9, 0).Fg; got != activeThumb {
		t.Fatalf("active thumb fg = %v, want %v", got, activeThumb)
	}

	// Release while still over thumb -> returns to hover color.
	env.MouseUp(9, 0, event.ButtonLeft)
	env.Flush()
	if got := env.Backend.LastFrame().Surface.CellAt(9, 0).Fg; got != hoverThumb {
		t.Fatalf("post-release hovered thumb fg = %v, want %v", got, hoverThumb)
	}

	// Move away -> back to base color.
	env.MouseMove(0, 0)
	env.Flush()
	if got := env.Backend.LastFrame().Surface.CellAt(9, 0).Fg; got != baseThumb {
		t.Fatalf("unhovered thumb fg = %v, want %v", got, baseThumb)
	}
}

func TestTerm_ScrollbarDefaultBoldHoverFallback(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer env.Close()

	box := element.Box(
		element.Box().Style(style.S().Width(style.Cells(9)).Height(style.Cells(20))),
	).Style(style.S().Width(style.Cells(10)).Height(style.Cells(5)).OverflowY(style.OverflowScroll)).ScrollbarY(true)

	env.Mount(box)
	env.Flush()
	termtest.ExpectScreen(t, env).CellAt(9, 0).ToNotHaveAttribute(backend.CellBold)

	env.MouseMove(9, 0)
	env.Flush()
	termtest.ExpectScreen(t, env).CellAt(9, 0).ToHaveAttribute(backend.CellBold)
}

func TestTerm_ScrollbarOverlayBlocksUnderlyingHit(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer env.Close()

	box := element.Box(
		element.Box().Style(style.S().Width(style.Cells(9)).Height(style.Cells(20))),
	).Style(style.S().Width(style.Cells(10)).Height(style.Cells(5)).OverflowY(style.OverflowScroll)).ScrollbarY(true)

	env.Mount(box)

	overlay := element.Box().Style(style.S().Width(style.Cells(20)).Height(style.Cells(10)))
	internaldom.AddTopLayer(env.Document(), overlay, 10)
	env.Flush()

	// Clicking where the underlying track sits must not scroll the covered box.
	env.Click(9, 4)
	env.Flush()
	if _, sy := box.Scroll(); sy != 0 {
		t.Fatalf("covered scrollbar scrolled to %v, want 0", sy)
	}
}

func TestTerm_ScrollbarDualAxisDefaultGlyphs(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer env.Close()

	box := element.Box(
		element.Box().Style(style.S().Width(style.Cells(20)).Height(style.Cells(20))),
	).Style(style.S().
		Width(style.Cells(10)).
		Height(style.Cells(5)).
		OverflowX(style.OverflowScroll).
		OverflowY(style.OverflowScroll)).
		ScrollbarX(true).
		ScrollbarY(true)

	env.Mount(box)
	env.Flush()

	// Vertical scrollbar at X=9 uses vertical glyphs, horizontal at Y=4 uses horizontal glyphs.
	termtest.ExpectScreen(t, env).
		CellAt(9, 0).ToHaveContent("┃").
		CellAt(9, 3).ToHaveContent("│").
		CellAt(0, 4).ToHaveContent("━").
		CellAt(8, 4).ToHaveContent("─")
}
