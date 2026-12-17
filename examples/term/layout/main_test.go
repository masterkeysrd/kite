package main

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

func mountLayout(t *testing.T, w, h int) *uitest.Harness {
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

func TestLayoutShowcase_TwoAxisScrollOnWideTerminals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		width  int
		height int
	}{
		{"narrow", 100, 42},
		{"wide", 200, 45},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := mountLayout(t, tc.width, tc.height)
			h.KeyPress("5")
			h.Flush()

			if row := boundsOf(t, h, "wide-row-0"); row.Size.Height != 1 {
				t.Fatalf("wide canvas row wraps: height %g, want 1", row.Size.Height)
			}
			box := boundsOf(t, h, "scroll-both")
			el := h.Env.Engine.Document().GetElementByID("scroll-both")
			trackY := int(box.Origin.Y + box.Size.Height - 2)
			h.Env.DragAndDrop(int(box.Origin.X+2), trackY,
				int(box.Origin.X+box.Size.Width-4), trackY)
			h.Flush()
			if sx, _ := el.Scroll(); sx <= 0 {
				t.Fatalf("expected horizontal scroll at %dx%d, got scrollX=%g",
					tc.width, tc.height, sx)
			}
		})
	}
}

func TestLayoutShowcase_TabsAndInteractiveControls(t *testing.T) {
	h := mountLayout(t, 100, 42)

	// 1. Flex tab & DevTools bar.
	h.ExpectScreen().
		ToContainText("Layout Algorithms & Responsive Showcase").
		ToContainText("KITE / LAYOUT").
		ToContainText("1: Flex").
		ToContainText("5: Scrollbars").
		ToContainText("6: Responsive").
		ToContainText("[F12] devtools").
		ToContainText("[Ctrl+D] x-ray").
		ToContainText("[Ctrl+Shift+C] pick").
		ToContainText("Distribution, Direction & Grow").
		ToContainText("Wrapping & Explicit Order")

	rowH := boundsOf(t, h, "flex-dist-stage").Size.Height
	h.User().Click(h.Screen().GetByID("flex-dir-col"))
	h.Flush()
	colH := boundsOf(t, h, "flex-dist-stage").Size.Height
	if colH <= rowH {
		t.Fatalf("expected column flex stage height (%g) > row height (%g)", colH, rowH)
	}
	h.User().Click(h.Screen().GetByID("flex-justify-center"))
	h.User().Click(h.Screen().GetByID("flex-wrap-off"))
	h.User().Click(h.Screen().GetByID("flex-order-flip"))
	h.Flush()
	h.ExpectScreen().ToContainText("DOM #1 (order 1)")

	// 2. Grid tab: presets, shortcuts, and gap geometry.
	h.KeyPress("2")
	h.Flush()
	h.ExpectScreen().
		ToContainText("PRESET 1/3").
		ToContainText("Hero (col span 2)")

	h.User().Click(h.Screen().GetByID("grid-gap-0"))
	h.Flush()
	h0 := boundsOf(t, h, "grid-stage").Size.Height
	h.User().Click(h.Screen().GetByID("grid-gap-2"))
	h.Flush()
	h2 := boundsOf(t, h, "grid-stage").Size.Height
	if h2 <= h0 {
		t.Fatalf("expected gap=2 grid height (%g) > gap=0 height (%g)", h2, h0)
	}

	// Keyboard preset switching (n / p) works without Space stealing button activation.
	h.KeyPress("n")
	h.Flush()
	h.ExpectScreen().
		ToContainText("PRESET 2/3").
		ToContainText("(2,2)")

	h.User().Click(h.Screen().GetByID("grid-preset-2"))
	h.Flush()
	h.ExpectScreen().
		ToContainText("PRESET 3/3").
		ToContainText("HEADER").
		ToContainText("FOOTER")
	if gh := boundsOf(t, h, "grid-grail-head").Size.Height; gh < 4 {
		t.Fatalf("expected Grail header height >= 4 to fit border + 2 lines, got %g", gh)
	}
	if gf := boundsOf(t, h, "grid-grail-foot").Size.Height; gf < 4 {
		t.Fatalf("expected Grail footer height >= 4 to fit border + 2 lines, got %g", gf)
	}
	grailStage := boundsOf(t, h, "grid-stage")
	grailHead := boundsOf(t, h, "grid-grail-head")
	if grailHead.Origin.Y <= grailStage.Origin.Y {
		t.Fatalf("expected vertical top padding on grid-stage (stageY=%g, headY=%g)", grailStage.Origin.Y, grailHead.Origin.Y)
	}

	// 3. Table tab: Collapse vs Separate height difference + border styles.
	h.KeyPress("3")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Table Border Collapse & Cell Spanning").
		ToContainText("Release")

	for _, col := range []struct{ first, second string }{
		{"cell-gfx", "cell-term"},
		{"cell-gpu", "cell-tty"},
		{"cell-st1", "cell-st2"},
	} {
		a, b := boundsOf(t, h, col.first), boundsOf(t, h, col.second)
		if a.Origin.X != b.Origin.X || a.Size.Width != b.Size.Width {
			t.Fatalf("%s %+v not in the column of %s %+v under the row span",
				col.second, b, col.first, a)
		}
	}

	table := boundsOf(t, h, "layout-table")
	left, top := int(table.Origin.X), int(table.Origin.Y)
	right := left + int(table.Size.Width) - 1
	for _, tc := range []struct {
		id              string
		border, padding bool
	}{
		{"", true, true},
		{"table-clip-padding", false, true},
		{"table-clip-content", false, false},
		{"table-clip-border", true, true},
	} {
		if tc.id != "" {
			h.User().Click(h.Screen().GetByID(tc.id))
			h.Flush()
		}
		surface := h.Env.Backend.LastFrame().Surface
		if got := surface.CellAt(left+1, top+1).Bg; (got == tableHead) != tc.padding {
			t.Errorf("%q: header padding background = %v, want fill=%t", tc.id, got, tc.padding)
		}
		if got := surface.CellAt(left+2, top+1).Bg; got != tableHead {
			t.Errorf("%q: header content background = %v, want %v", tc.id, got, tableHead)
		}
		for x := left; x <= right; x++ {
			if (surface.CellAt(x, top).Bg == tableHead) != tc.border {
				t.Errorf("%q: top border x=%d, want fill=%t", tc.id, x, tc.border)
			}
		}
		for _, x := range []int{left, right} {
			if (surface.CellAt(x, top+1).Bg == tableHead) != tc.border {
				t.Errorf("%q: side border x=%d, want fill=%t", tc.id, x, tc.border)
			}
		}
	}
	collapsedH := table.Size.Height
	h.User().Click(h.Screen().GetByID("table-separate"))
	h.Flush()
	separateH := boundsOf(t, h, "layout-table").Size.Height
	if separateH <= collapsedH {
		t.Fatalf("expected BorderSeparate height (%g) > BorderCollapse height (%g)", separateH, collapsedH)
	}
	h.User().Click(h.Screen().GetByID("table-collapse"))
	h.User().Click(h.Screen().GetByID("table-border-rounded"))
	h.User().Click(h.Screen().GetByID("table-border-double"))
	h.Flush()

	// 4. List tab: marker selection and item add/remove.
	h.KeyPress("4")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Virtual List Markers & Nested Lists").
		ToContainText("Dynamic List (3 items)").
		ToContainText("Nested Step A")

	h.User().Click(h.Screen().GetByID("list-square"))
	h.User().Click(h.Screen().GetByID("list-add"))
	h.Flush()
	h.ExpectScreen().
		ToContainText("Dynamic List (4 items)").
		ToContainText("Run line breaking and fragment placement")

	h.User().Click(h.Screen().GetByID("list-remove"))
	h.User().Click(h.Screen().GetByID("list-remove"))
	h.Flush()
	h.ExpectScreen().ToContainText("Dynamic List (2 items)")

	// 5. Scrollbars tab: palette switching, vertical thumb drag, and two-axis scroll.
	h.KeyPress("5")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Overflow & Interactive Scrollbars").
		ToContainText("Two-Axis Scrolling with Corner Clearance")

	h.User().Click(h.Screen().GetByID("sb-amber"))
	h.Flush()
	sbBox := boundsOf(t, h, "scroll-box")
	scrollEl := h.Env.Engine.Document().GetElementByID("scroll-box")
	trackX := int(sbBox.Origin.X + sbBox.Size.Width - 2)
	startY := int(sbBox.Origin.Y + 2)
	endY := int(sbBox.Origin.Y + sbBox.Size.Height - 2)
	h.Env.DragAndDrop(trackX, startY, trackX, endY)
	h.Flush()
	if _, sy := scrollEl.Scroll(); sy <= 0 {
		t.Fatalf("expected vertical scrollbar drag to scroll container, got scrollY=%g", sy)
	}

	bothBox := boundsOf(t, h, "scroll-both")
	bothEl := h.Env.Engine.Document().GetElementByID("scroll-both")
	hTrackY := int(bothBox.Origin.Y + bothBox.Size.Height - 2)
	hStartX := int(bothBox.Origin.X + 2)
	hEndX := int(bothBox.Origin.X + bothBox.Size.Width - 4)
	h.Env.DragAndDrop(hStartX, hTrackY, hEndX, hTrackY)
	h.Flush()
	if sx, _ := bothEl.Scroll(); sx <= 0 {
		t.Fatalf("expected horizontal scrollbar drag to scroll container, got scrollX=%g", sx)
	}

	// 6. Responsive tab: @media breakpoint switches FlexRow <-> FlexColumn.
	h.KeyPress("6")
	h.Flush()
	h.ExpectScreen().
		ToContainText("WIDE (>= 80 cols)").
		ToContainText("Viewport: 100x42")

	wideH := boundsOf(t, h, "resp-media-stage").Size.Height
	h.Resize(70, 30)
	h.ExpectScreen().
		ToContainText("COMPACT (< 80 cols)").
		ToContainText("Viewport: 70x30")
	compactH := boundsOf(t, h, "resp-media-stage").Size.Height
	if compactH <= wideH {
		t.Fatalf("expected compact FlexColumn stage height (%g) > wide FlexRow height (%g)", compactH, wideH)
	}
}
