package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

func mountShowcase(t *testing.T, width, height int) (*uitest.Harness, *headless.Backend) {
	t.Helper()
	h := uitest.Render(t, AppWithBar(), termtest.Config{Width: width, Height: height})
	return h, h.Env.Backend
}

func mustNode(t *testing.T, h *uitest.Harness, id string) dom.Element {
	t.Helper()
	el := h.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q\n%s", id, h.DumpText())
	}
	return el
}

func scrollIntoView(t *testing.T, h *uitest.Harness, id string) dom.Element {
	t.Helper()
	scroll := mustNode(t, h, "main-scroll")
	el := mustNode(t, h, id)
	for range 120 {
		sr, ok1 := scroll.GetBoundingClientRect()
		er, ok2 := el.GetBoundingClientRect()
		if !ok1 || !ok2 {
			t.Fatalf("missing bounding rect for scroll=%v el=%v", ok1, ok2)
		}
		if er.Size.Height > sr.Size.Height {
			// Element is taller than viewport: align its top inside the viewport.
			switch {
			case er.Origin.Y < sr.Origin.Y:
				scroll.ScrollBy(0, -3)
			case er.Origin.Y > sr.Origin.Y+2:
				scroll.ScrollBy(0, 3)
			default:
				return el
			}
		} else {
			switch {
			case er.Origin.Y+er.Size.Height > sr.Origin.Y+sr.Size.Height:
				scroll.ScrollBy(0, 3)
			case er.Origin.Y < sr.Origin.Y:
				scroll.ScrollBy(0, -3)
			default:
				return el
			}
		}
		h.Flush()
	}
	t.Fatalf("could not scroll %q into view\n%s", id, h.DumpText())
	return el
}

func TestMountsAndRendersAcrossTerminalSizes(t *testing.T) {
	for _, sz := range []struct {
		name          string
		width, height int
	}{
		{"standard_100x36", 100, 36},
		{"compact_60x24", 60, 24},
	} {
		t.Run(sz.name, func(t *testing.T) {
			h, b := mountShowcase(t, sz.width, sz.height)
			if b.EndFrameCalls == 0 || b.LastFrame().Surface == nil {
				t.Fatalf("expected mock backend to record at least one frame")
			}

			screen := h.ExpectScreen()
			screen.ToContainText("Terminal Text & Unicode Showcase")
			screen.ToContainText("KITE / TERM")
			screen.ToContainText("[F12] devtools")
			screen.ToContainText("[Ctrl+D] x-ray")
			screen.ToContainText("[Ctrl+Shift+C] pick")
		})
	}
}

func TestAttributesAndSelectionRendered(t *testing.T) {
	h, _ := mountShowcase(t, 100, 36)

	checks := []struct {
		id   string
		text string
		attr backend.CellStyle
	}{
		{"attr-bold", "Bold", backend.CellBold},
		{"attr-italic", "Italic", backend.CellItalic},
		{"attr-underline", "Underline", backend.CellUnderline},
		{"attr-strike", "Strikethrough", backend.CellStrikethrough},
		{"attr-reverse", "Reverse", backend.CellReverse},
	}

	screen := h.ExpectScreen()
	for _, tc := range checks {
		el := mustNode(t, h, tc.id)
		r, ok := el.GetBoundingClientRect()
		if !ok || r.Size.Width == 0 {
			t.Fatalf("%s has invalid bounding rect %+v (ok=%v)", tc.id, r, ok)
		}
		screen.ToContainText(tc.text)
		screen.CellAt(int(r.Origin.X), int(r.Origin.Y)).ToHaveAttribute(tc.attr)
	}

	selDemo := mustNode(t, h, "selection-demo")
	if got := selDemo.TextContent(); !strings.Contains(got, "inline spans") || !strings.Contains(got, "::selection") {
		t.Errorf("unexpected selection-demo text: %q", got)
	}
}

func TestUnicodeAndCJKBorderAlignment(t *testing.T) {
	h, b := mountShowcase(t, 100, 36)
	tbl := scrollIntoView(t, h, "unicode-table")

	tr, ok := tbl.GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounding rect for unicode-table")
	}

	fb := b.LastFrame().Surface
	leftX := int(tr.Origin.X)
	rightX := int(tr.Origin.X + tr.Size.Width - 1)
	topY := int(tr.Origin.Y)
	bottomY := int(tr.Origin.Y + tr.Size.Height - 1)

	var tableText strings.Builder
	for y := topY; y <= bottomY; y++ {
		tableText.WriteString(readRectRow(fb, leftX, y, int(tr.Size.Width)))
		tableText.WriteByte('\n')
	}
	rendered := tableText.String()
	for _, want := range []string{
		"日本語のテキスト",
		"한국어 테스트",
		"中文排版",
		"🚀 🎨 ✨",
		"👨‍👩‍👧‍👦",
		"🇺🇸",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("unicode-table missing %q\n%s", want, rendered)
		}
	}

	dividerX := -1
	for x := leftX + 1; x < rightX; x++ {
		if fb.CellAt(x, topY).Content == "┬" {
			dividerX = x
			break
		}
	}
	if dividerX < 0 {
		t.Fatalf("could not find column divider ┬ on top border row %d\n%s", topY, h.DumpText())
	}

	for y := topY + 1; y < bottomY; y++ {
		leftCell := fb.CellAt(leftX, y).Content
		midCell := fb.CellAt(dividerX, y).Content
		rightCell := fb.CellAt(rightX, y).Content
		if leftCell != "│" && leftCell != "├" && leftCell != "└" {
			t.Errorf("row %d left border drifted: got %q at x=%d", y, leftCell, leftX)
		}
		if midCell != "│" && midCell != "┼" && midCell != "┴" {
			t.Errorf("row %d column divider drifted: got %q at x=%d", y, midCell, dividerX)
		}
		if rightCell != "│" && rightCell != "┤" && rightCell != "┘" {
			t.Errorf("row %d right border drifted: got %q at x=%d\n%s", y, rightCell, rightX, h.DumpText())
		}
	}
}

func TestAlignmentOverflowWhiteSpaceAndWidthToggle(t *testing.T) {
	h, b := mountShowcase(t, 100, 36)

	scrollIntoView(t, h, "section-layout")

	// Verify initial width label and ellipsis vs clip truncation.
	if got := mustNode(t, h, "width-label").TextContent(); got != "Demo width: 32 cells" {
		t.Errorf("width-label = %q, want %q", got, "Demo width: 32 cells")
	}

	ellEl := scrollIntoView(t, h, "overflow-ellipsis")
	er, _ := ellEl.GetBoundingClientRect()
	fb := b.LastFrame().Surface
	ellLine := readRectRow(fb, int(er.Origin.X)+1, int(er.Origin.Y)+1, int(er.Size.Width)-2)
	if !strings.Contains(ellLine, "…") {
		t.Errorf("expected ellipsis in %q\n%s", ellLine, h.DumpText())
	}

	clipEl := scrollIntoView(t, h, "overflow-clip")
	cr, _ := clipEl.GetBoundingClientRect()
	clipLine := readRectRow(fb, int(cr.Origin.X)+1, int(cr.Origin.Y)+1, int(cr.Size.Width)-2)
	if strings.Contains(clipLine, "…") {
		t.Errorf("expected clip without ellipsis, got %q", clipLine)
	}

	// Verify TextAlign Left < Center < Right positions inside their boxes.
	leftEl := scrollIntoView(t, h, "align-left")
	centerEl := scrollIntoView(t, h, "align-center")
	rightEl := scrollIntoView(t, h, "align-right")
	fb = b.LastFrame().Surface

	lr, _ := leftEl.GetBoundingClientRect()
	cenr, _ := centerEl.GetBoundingClientRect()
	rr, _ := rightEl.GetBoundingClientRect()

	leftRow := readRectRow(fb, int(lr.Origin.X)+1, int(lr.Origin.Y)+1, int(lr.Size.Width)-2)
	centerRow := readRectRow(fb, int(cenr.Origin.X)+1, int(cenr.Origin.Y)+1, int(cenr.Size.Width)-2)
	rightRow := readRectRow(fb, int(rr.Origin.X)+1, int(rr.Origin.Y)+1, int(rr.Size.Width)-2)

	leftPad := len(leftRow) - len(strings.TrimLeft(leftRow, " "))
	centerPad := len(centerRow) - len(strings.TrimLeft(centerRow, " "))
	rightPad := len(rightRow) - len(strings.TrimLeft(rightRow, " "))
	if leftPad >= centerPad || centerPad >= rightPad {
		t.Errorf("expected increasing leading spaces left(%d) < center(%d) < right(%d): %q | %q | %q",
			leftPad, centerPad, rightPad, leftRow, centerRow, rightRow)
	}

	// Verify OverflowWrapNormal stays 1 content line tall while BreakWord wraps onto multiple lines.
	wnEl := scrollIntoView(t, h, "wrap-normal")
	wbEl := scrollIntoView(t, h, "wrap-breakword")
	wnr, _ := wnEl.GetBoundingClientRect()
	wbr, _ := wbEl.GetBoundingClientRect()
	if wbr.Size.Height <= wnr.Size.Height {
		t.Errorf("expected wrap-breakword height (%g) > wrap-normal height (%g)", wbr.Size.Height, wnr.Size.Height)
	}

	// Toggle demo width to 24 and verify box width updates.
	scrollIntoView(t, h, "width-24")
	h.User().Click(h.Screen().GetByID("width-24"))
	if got := mustNode(t, h, "width-label").TextContent(); got != "Demo width: 24 cells" {
		t.Errorf("after click width-24, width-label = %q", got)
	}
	erAfter, _ := mustNode(t, h, "overflow-ellipsis").GetBoundingClientRect()
	if int(erAfter.Size.Width) != 24 {
		t.Errorf("expected overflow-ellipsis width = 24, got %g", erAfter.Size.Width)
	}
}

func TestInteractiveSandboxUpdatesCountersAndResets(t *testing.T) {
	h, _ := mountShowcase(t, 100, 36)

	scrollIntoView(t, h, "sandbox-input")
	wantInitial := formatInputStats(initialInputText)
	if got := mustNode(t, h, "sandbox-input-stats").TextContent(); got != wantInitial {
		t.Errorf("initial input stats = %q, want %q", got, wantInitial)
	}

	wantAreaInitial := formatAreaStats(initialAreaText)
	scrollIntoView(t, h, "sandbox-textarea-stats")
	if got := mustNode(t, h, "sandbox-textarea-stats").TextContent(); got != wantAreaInitial {
		t.Errorf("initial textarea stats = %q, want %q", got, wantAreaInitial)
	}

	scrollIntoView(t, h, "sandbox-input")
	h.User().Click(h.Screen().GetByID("sandbox-input"))
	h.Play("<End>", "!")
	updated := initialInputText + "!"
	wantUpdated := formatInputStats(updated)
	if got := mustNode(t, h, "sandbox-input-stats").TextContent(); got != wantUpdated {
		t.Errorf("updated input stats = %q, want %q", got, wantUpdated)
	}

	scrollIntoView(t, h, "sandbox-reset")
	h.User().Click(h.Screen().GetByID("sandbox-reset"))
	if got := mustNode(t, h, "sandbox-input-stats").TextContent(); got != wantInitial {
		t.Errorf("after reset input stats = %q, want %q", got, wantInitial)
	}
}

func TestCompactViewportFitsSectionsWithoutHorizontalOverflow(t *testing.T) {
	h, _ := mountShowcase(t, 60, 24)
	ell := scrollIntoView(t, h, "overflow-ellipsis")
	r, ok := ell.GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounding rect for overflow-ellipsis")
	}
	if r.Origin.X+r.Size.Width > 60 {
		t.Errorf("overflow-ellipsis extends past compact width 60: %+v", r)
	}
}

func readRectRow(fb *backend.Buffer, x, y, width int) string {
	var sb strings.Builder
	for i := 0; i < width; {
		c := fb.CellAt(x+i, y)
		content := c.Content
		if content == "" {
			content = " "
		}
		sb.WriteString(content)
		step := max(c.Width, 1)
		i += step
	}
	return sb.String()
}

func formatInputStats(s string) string {
	r, b, g, w := textStats(s)
	return fmt.Sprintf("Input: %d runes · %d bytes · %d graphemes · %d cells", r, b, g, w)
}

func formatAreaStats(s string) string {
	r, b, g, _ := textStats(s)
	lines := strings.Count(s, "\n") + 1
	return fmt.Sprintf("TextArea: %d runes · %d bytes · %d graphemes · %d lines", r, b, g, lines)
}
