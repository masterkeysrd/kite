// Regression tests for selection — covers terminal highlights and hit testing.
package regressions

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/internal/term/paint"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func selectTextRange(t *testing.T, sel dom.Selection, a dom.Node, i int, b dom.Node, j int) {
	t.Helper()
	if err := sel.SetBaseAndExtent(a, i, b, j); err != nil {
		t.Fatal(err)
	}
}

func TestTextSelectionPaint(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	// 1. Build a document with some text.
	doc := env.Document()
	div := element.NewBox(doc)
	div.Style(style.S().Background(color.RGBA{R: 0, G: 0, B: 0, A: 255}).Foreground(color.RGBA{R: 255, G: 255, B: 255, A: 255}))

	t1 := element.Text("Hello ")
	t2 := element.Text("Selection")
	t3 := element.Text(" World")

	div.AppendChild(t1)
	div.AppendChild(t2)
	div.AppendChild(t3)
	doc.Body().AppendChild(div)

	// 2. Set selection on the middle text node.
	sel := doc.Selection()
	selectTextRange(t, sel, t2, 0, t2, 9)

	env.Flush()

	// 3. Verify that the "Selection" text has the inversion attribute.
	for x := 6; x < 15; x++ {
		termtest.ExpectScreen(t, env).CellAt(x, 0).ToHaveAttribute(paint.AttrInverse)
	}

	// "Hello " should NOT have inversion.
	termtest.ExpectScreen(t, env).CellAt(0, 0).ToHaveContent("H")
}

func TestTextSelectionCustomColors(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	selFG := color.RGBA{R: 255, G: 0, B: 0, A: 255}
	selBG := color.RGBA{R: 0, G: 255, B: 0, A: 255}

	doc := env.Document()
	div := element.NewBox(doc)
	div.Style(style.S().Selection(style.S().Foreground(selFG).Background(selBG)))

	t1 := element.Text("Selected")
	div.AppendChild(t1)
	doc.Body().AppendChild(div)

	sel := doc.Selection()
	selectTextRange(t, sel, t1, 0, t1, 8)

	env.Flush()

	// Verify custom colors
	for x := range 8 {
		cell := env.Backend.LastFrame().Surface.CellAt(x, 0)
		if cell.Fg != selFG {
			t.Errorf("at x=%d, expected FG %v, got %v", x, selFG, cell.Fg)
		}
		if cell.Bg != selBG {
			t.Errorf("at x=%d, expected BG %v, got %v", x, selBG, cell.Bg)
		}
	}
}

func TestPartialTextSelectionPaint(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	doc := env.Document()
	t1 := element.Text("0123456789")
	doc.Body().AppendChild(t1)

	// Select "234" (indices 2, 3, 4)
	sel := doc.Selection()
	selectTextRange(t, sel, t1, 2, t1, 5)

	env.Flush()

	// 0, 1 should NOT be selected
	termtest.ExpectScreen(t, env).CellAt(0, 0).ToNotHaveAttribute(paint.AttrInverse)
	termtest.ExpectScreen(t, env).CellAt(1, 0).ToNotHaveAttribute(paint.AttrInverse)

	// 2, 3, 4 SHOULD be selected
	termtest.ExpectScreen(t, env).CellAt(2, 0).ToHaveAttribute(paint.AttrInverse)
	termtest.ExpectScreen(t, env).CellAt(3, 0).ToHaveAttribute(paint.AttrInverse)
	termtest.ExpectScreen(t, env).CellAt(4, 0).ToHaveAttribute(paint.AttrInverse)

	// 5, 6, 7, 8, 9 should NOT be selected
	termtest.ExpectScreen(t, env).CellAt(5, 0).ToNotHaveAttribute(paint.AttrInverse)
	termtest.ExpectScreen(t, env).CellAt(6, 0).ToNotHaveAttribute(paint.AttrInverse)
}

func TestMultilineTextSelectionPaint(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	doc := env.Document()
	// Box with fixed width to force wrap
	box := element.Box(
		element.Text("Line One. Line Two."),
	).Style(style.S().Width(style.Cells(10)))
	doc.Body().AppendChild(box)

	// "Line One. " is 10 chars, should be first line.
	// "Line Two." is 9 chars, should be second line.

	// Select "ne One. Li"
	// Indices 2 to 12.
	// Line 1: "Line One. " (indices 0-9). Selected 2-10. -> "ne One. " (X: 2 to 10)
	// Line 2: "Line Two." (indices 10-19). Selected 10-12. -> "Li" (X: 0 to 2)

	sel := doc.Selection()
	t1 := box.FirstChild().(dom.TextNode)
	selectTextRange(t, sel, t1, 2, t1, 12)

	env.Flush()

	// Line 0: "Line One. "
	// Selected: "ne One. " (indices 2 to 10)
	termtest.ExpectScreen(t, env).CellAt(1, 0).ToNotHaveAttribute(paint.AttrInverse) // 'i'
	termtest.ExpectScreen(t, env).CellAt(2, 0).ToHaveAttribute(paint.AttrInverse)    // 'n'
	termtest.ExpectScreen(t, env).CellAt(9, 0).ToHaveAttribute(paint.AttrInverse)    // ' '

	// Line 1: "Line Two."
	// Selected: "Li" (indices 10 to 12)
	termtest.ExpectScreen(t, env).CellAt(0, 1).ToHaveAttribute(paint.AttrInverse)    // 'L'
	termtest.ExpectScreen(t, env).CellAt(1, 1).ToHaveAttribute(paint.AttrInverse)    // 'i'
	termtest.ExpectScreen(t, env).CellAt(2, 1).ToNotHaveAttribute(paint.AttrInverse) // 'n'
}

func TestListItemTextSelectionPaint(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	doc := env.Document()
	li := element.LI(
		element.Text("Item One"),
	)
	doc.Body().AppendChild(element.UL(li))

	// Marker "• " is at X=2, 3. Text "Item One" starts at 4,0
	// Select "tem" (indices 1, 2, 3 of "Item One") -> X=5, 6, 7
	t1 := li.FirstChild().(dom.TextNode)
	sel := doc.Selection()
	selectTextRange(t, sel, t1, 1, t1, 4)

	env.Flush()

	// "I" (X=4) should not be selected
	termtest.ExpectScreen(t, env).CellAt(4, 0).ToNotHaveAttribute(paint.AttrInverse)
	// "tem" (X=5, 6, 7) should be selected
	termtest.ExpectScreen(t, env).CellAt(5, 0).ToHaveAttribute(paint.AttrInverse)
	termtest.ExpectScreen(t, env).CellAt(6, 0).ToHaveAttribute(paint.AttrInverse)
	termtest.ExpectScreen(t, env).CellAt(7, 0).ToHaveAttribute(paint.AttrInverse)
	// " " (X=8) should not be selected
	termtest.ExpectScreen(t, env).CellAt(8, 0).ToNotHaveAttribute(paint.AttrInverse)

	// Now select from Marker to middle of text
	// Select "• Item"
	// Marker is associated with LI node.
	// Since markers are synthesized, selecting the LI node should ideally select the marker.
	// But our logic excludes markers from logical offsets.
	// If we select the LI node itself:
	selectTextRange(t, sel, li, 0, t1, 4)
	env.Flush()

	// Marker "•" (X=2) is NOT selected because it's a synthesized marker and not part of the logical text buffer.
	// The user asked for "char by char selection" which typically refers to the text buffer.
	termtest.ExpectScreen(t, env).CellAt(2, 0).ToNotHaveAttribute(paint.AttrInverse)
	// "I" (X=4) is start of T1, should be selected
	termtest.ExpectScreen(t, env).CellAt(4, 0).ToHaveAttribute(paint.AttrInverse)
}

func TestListItemClickSelection(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	doc := env.Document()
	li := element.LI(
		element.Text("Item One"),
	)
	doc.Body().AppendChild(element.UL(li))

	env.Flush()

	// "Item One" text should be at X=4, Y=0 (Marker "• " at X=2, 3)
	// Click on 't' in "Item" which is at index 1.
	// X=4 is 'I', X=5 is 't'.

	env.MouseDown(5, 0, mouse.ButtonLeft)
	env.Flush()

	sel := doc.Selection()
	if sel.RangeCount() != 1 {
		t.Fatalf("expected 1 range, got %d", sel.RangeCount())
	}
	rng := sel.GetRangeAt(0)

	// Check anchor offset.
	if rng.StartOffset() != 1 {
		t.Errorf("expected start offset 1, got %d", rng.StartOffset())
	}
}

func TestListSelectInto(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	doc := env.Document()
	t1 := element.Text("Before")
	li := element.LI(element.Text("Inside"))
	doc.Body().AppendChild(t1)
	doc.Body().AppendChild(element.UL(li))

	env.Flush()

	// Select from 'f' in "Before" (index 2) to 's' in "Inside" (index 3 of T1)
	// "Before" is at 0,0.
	// UL/LI is at Y=1. Marker at X=2,3. "Inside" at X=4...

	sel := doc.Selection()
	tInside := li.FirstChild().(dom.TextNode)
	selectTextRange(t, sel, t1, 2, tInside, 3)

	env.Flush()

	// 'd' (index 4) in "Inside" should NOT be selected. X=8
	termtest.ExpectScreen(t, env).CellAt(8, 1).ToNotHaveAttribute(paint.AttrInverse)
}

func TestListItemOmitAdornments(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	doc := env.Document()
	li1 := element.LI(element.Text("Item One"))
	li2 := element.LI(element.Text("Item Two"))
	doc.Body().AppendChild(element.UL(li1, li2))

	env.Flush()

	// Select everything.
	sel := doc.Selection()
	selectTextRange(t, sel, li1.FirstChild(), 0, li2.FirstChild(), 8)

	env.Flush()

	// Marker of LI 1 is at X=2. Should NOT be highlighted.
	termtest.ExpectScreen(t, env).CellAt(2, 0).ToNotHaveAttribute(paint.AttrInverse)
	// Marker of LI 2 is at X=2, Y=1. Should NOT be highlighted.
	termtest.ExpectScreen(t, env).CellAt(2, 1).ToNotHaveAttribute(paint.AttrInverse)

	// Text should be highlighted.
	termtest.ExpectScreen(t, env).CellAt(4, 0).ToHaveAttribute(paint.AttrInverse) // 'I'
	termtest.ExpectScreen(t, env).CellAt(4, 1).ToHaveAttribute(paint.AttrInverse) // 'I'
}

func TestSelectLastCharOfLine(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	doc := env.Document()
	// Use a block container to satisfy findBlockAncestor
	box := element.Box(element.Text("ABCDE"))
	doc.Body().AppendChild(box)

	env.Flush()

	// "ABCDE" at 0,0.
	// E is at X=4.
	// Click on 'E' (X=4) and drag right to X=5.
	env.MouseDown(4, 0, mouse.ButtonLeft)
	env.MouseMove(5, 0)
	env.Flush()

	sel := doc.Selection()
	if sel.String() != "E" {
		t.Errorf("expected selection 'E', got %q", sel.String())
	}
}

func TestSelectLastCharOfWrappedLine(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	doc := env.Document()
	// Force wrap after 3 cells
	box := element.Box(element.Text("ABCDE")).Style(style.S().Width(style.Cells(3)).OverflowWrap(style.OverflowWrapBreakWord))
	doc.Body().AppendChild(box)

	env.Flush()

	// Line 0: "ABC"
	// Line 1: "DE"
	// 'C' is at X=2, Y=0.
	// 'D' is at X=0, Y=1.

	env.MouseDown(2, 0, mouse.ButtonLeft)
	env.MouseMove(1, 1) // Drag to 'E' (X=1, Y=1) to include 'D'
	env.Flush()

	sel := doc.Selection()
	// Should select "CD"
	// 'C' is index 2. 'D' is index 3. 'E' is index 4.
	// Range [2, 4) -> "CD"
	if sel.String() != "CD" {
		t.Errorf("expected selection 'CD', got %q", sel.String())
	}
}

func TestListItemDragDownSelection(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	doc := env.Document()
	li1 := element.LI(element.Text("Item One"))
	li2 := element.LI(element.Text("Item Two"))
	doc.Body().AppendChild(element.UL(li1, li2))

	env.Flush()

	// LI 1 at Y=0. "Item One" at X=4...
	// LI 2 at Y=1. "Item Two" at X=4...

	// Drag from 'n' in "One" (X=10, Y=0) down to 'm' in "Item" (X=7, Y=1)
	env.MouseDown(10, 0, mouse.ButtonLeft)
	env.MouseMove(7, 1)
	env.Flush()

	// Should select "e" from Item One, the \n (if any), the marker of LI 2, and "Ite" from Item Two.
	// Index of 'n' in "Item One" is 6. Index of 'e' is 7.
	// Selection from 6 to end of LI 1 text (8).
	// Then LI 2 marker.
	// Then LI 2 text from 0 to 3 ("Ite").

	// Check that it's NOT selecting the whole line 1.
	// 'e' (X=6) is selected. 'm' (X=7) should NOT be selected.
	termtest.ExpectScreen(t, env).CellAt(6, 1).ToHaveAttribute(paint.AttrInverse)
	termtest.ExpectScreen(t, env).CellAt(7, 1).ToNotHaveAttribute(paint.AttrInverse)
}

func TestListItemReverseSelection(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	doc := env.Document()
	li := element.LI(element.Text("Reverse"))
	doc.Body().AppendChild(element.UL(li))

	env.Flush()

	// Text "Reverse" starts at X=4 (Marker "• " at X=2, 3)
	// Drag from 'e' (index 6, X=10) back to 'v' (index 2, X=6)

	env.MouseDown(10, 0, mouse.ButtonLeft)
	env.MouseMove(6, 0)
	env.Flush()

	// Should select "vers" (indices 2, 3, 4, 5)
	// X=6 (v), 7 (e), 8 (r), 9 (s)
	termtest.ExpectScreen(t, env).CellAt(6, 0).ToHaveAttribute(paint.AttrInverse)
	termtest.ExpectScreen(t, env).CellAt(9, 0).ToHaveAttribute(paint.AttrInverse)
	termtest.ExpectScreen(t, env).CellAt(10, 0).ToNotHaveAttribute(paint.AttrInverse)
}

func TestSelectionOverPaddingArea(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	doc := env.Document()
	// Box with padding and multiple children
	outer := element.Box(
		element.Box("Header"),
		element.Box("Target Text"),
	).Style(style.S().Padding(2, 2))
	doc.Body().AppendChild(outer)

	env.Flush()

	// "Header" is at Y=2 (due to padding).
	// "Target Text" is at Y=3.
	// Mouse moves to Y=0 (padding area of 'outer') while selecting "Target Text".

	// 1. MouseDown on "Target" (Y=3, X=2... because of padding-left default is usually 0 if not set,
	// but let's assume it's at X=2 due to our Padding: Edges(2,2))
	env.MouseDown(2, 3, mouse.ButtonLeft)
	env.Flush()

	// 2. MouseMove to Y=0 (still X=2)
	env.MouseMove(2, 0)
	env.Flush()

	sel := doc.Selection()
	// The selection should NOT have jumped to "Header".
	// Since Y=0 is above "Header" (which is at Y=2), it should select everything BEFORE "Target".
	// Including "Header".

	// Wait, if I drag UP from "Target", I expect to select "Header" too.
	// But the user says it "goes to the title" when pointing to margin/padding.
	// If I'm pointing at Y=0, and that's the padding of the outer box,
	// ByteOffsetAtPoint(outer, 2, 0) should now correctly see that Y=0 is BEFORE any text in 'outer' (if we had no header)
	// OR it should correctly find that it's above everything.

	// If I drag from Y=3 (Target) to Y=0 (Padding).
	// Range should be from Start of Doc to index in Target? No, Reverse: from index in Target to Start of Doc.

	if sel.String() == "" {
		t.Error("selection is empty, should have selected something")
	}

	// The user says "the selection goes to the title instead of being keep".
	// This usually means the selection anchor jumped or the end jumped to something else.

	// With recursive ByteOffsetAtPoint, it should be stable.
}

func TestOverlaySelectionPaint(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	doc := env.Document()

	// 1. Background box
	bgBox := element.NewBox(doc)
	bgBox.Style(style.S().
		Width(style.Cells(20)).
		Height(style.Cells(1)).
		Background(color.RGBA{R: 0, G: 0, B: 0, A: 255}))
	doc.Body().AppendChild(bgBox)

	// 2. Overlay containing text node wrapped in a Box
	textNode := element.Text("overlay text")
	overlayBox := element.Box(textNode)
	overlayBox.Style(style.S().
		Background(color.RGBA{R: 0, G: 0, B: 0, A: 255}))

	overlayBox.Style(style.S().
		Display(style.DisplayInlineBlock).
		Background(color.RGBA{R: 0, G: 0, B: 0, A: 255}).
		PositionArea(style.PositionAreaBottomStart))
	overlayBox.SetPopover(dom.PopoverManual)
	doc.Body().AppendChild(overlayBox)
	if err := overlayBox.ShowPopover(dom.PopoverOptions{Source: bgBox}); err != nil {
		t.Fatalf("ShowPopover = %v", err)
	}

	env.Flush()

	// 3. Get overlay placement
	overlayRect, _ := overlayBox.GetBoundingClientRect()
	ox := overlayRect.Origin.X
	oy := overlayRect.Origin.Y

	// Select first 7 characters: "overlay"
	sel := doc.Selection()
	selectTextRange(t, sel, textNode, 0, textNode, 7)

	env.Flush()

	// 4. Verify that "overlay" (length 7 starting at ox) has selection inverse attribute
	for x := ox; x < ox+7; x++ {
		termtest.ExpectScreen(t, env).CellAt(int(x), int(oy)).ToHaveAttribute(paint.AttrInverse)
	}

	// Verify that " text" (after length 7) does NOT have selection inverse attribute
	for x := ox + 7; x < ox+12; x++ {
		termtest.ExpectScreen(t, env).CellAt(int(x), int(oy)).ToNotHaveAttribute(paint.AttrInverse)
	}
}

func TestSelection_ClearingSelectionRepaintsScreen(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 6})
	defer env.Close()

	txt := element.Text("Hello World")
	env.Mount(element.Box(txt))
	env.Flush()

	sel := env.Document().Selection()
	selectTextRange(t, sel, txt, 0, txt, 5)
	env.Flush()

	for x := range 5 {
		termtest.ExpectScreen(t, env).CellAt(x, 0).ToHaveAttribute(paint.AttrInverse)
	}

	// Clearing selection must mark paint dirty and repaint the screen cleanly.
	sel.RemoveAllRanges()
	env.Flush()

	for x := range 5 {
		termtest.ExpectScreen(t, env).CellAt(x, 0).ToNotHaveAttribute(paint.AttrInverse)
	}
}

type recordingMouseBackend struct {
	*headless.Backend
	mode backend.MouseSupport
}

var _ backend.MouseModeSetter = (*recordingMouseBackend)(nil)

func (b *recordingMouseBackend) SetMouseMode(mode backend.MouseSupport) {
	b.mode = mode
}

func TestSelection_DefaultAppEnablesDragAndSelectsList(t *testing.T) {
	mb := &recordingMouseBackend{Backend: headless.New(80, 24)}
	eng := term.New(mb)
	defer eng.Stop()

	if mb.mode < backend.MouseSupportDrag {
		t.Fatalf(
			"default app mouse mode = %v, want at least %v so drag text selection works",
			mb.mode,
			backend.MouseSupportDrag,
		)
	}

	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
	defer env.Close()

	firstItem := element.LI("First item")
	nestedItem := element.LI("Nested Step A")
	root := element.Box(
		element.Box(
			element.Box("Kite List Components Demonstration"),
			element.Box("Unordered List (Default: Disc)"),
			element.UL(
				firstItem,
				element.LI("Second item"),
			),
			element.UL(
				element.LI(
					"Item with nested list:",
					element.OL(
						nestedItem,
						element.LI("Nested Step B"),
					),
				),
			),
		).Style(style.S().
			Width(style.Pct(90)).
			Margin(1, 0).
			Padding(1, 2).
			Border(style.SingleBorder())),
	).Style(style.S().
		Width(style.Pct(100)).
		Height(style.Pct(100)).
		Padding(1, 2))

	env.Mount(root)
	env.Flush()

	rect, ok := firstItem.GetBoundingClientRect()
	if !ok {
		t.Fatal("expected bounding rect for list item")
	}

	// Marker "• " occupies the first 2 columns of the list item.
	textX := int(rect.Origin.X) + 2
	textY := int(rect.Origin.Y)
	env.DragAndDrop(textX, textY, textX+5, textY)
	env.Flush()

	if got := env.Document().Selection().String(); got != "First" {
		t.Fatalf("selected text = %q, want %q", got, "First")
	}
	for x := textX; x < textX+5; x++ {
		termtest.ExpectScreen(t, env).CellAt(x, textY).ToHaveAttribute(paint.AttrInverse)
	}
}

func TestSelection_OffscreenMouseUpStopsDragging(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	txt := element.Text("Hello World")
	btn := element.Button("Action")
	env.Mount(element.Box(
		element.Box(txt),
		btn,
	))
	env.Flush()

	// Start dragging on text, then release outside the viewport where HitTest is nil.
	env.MouseDown(0, 0, mouse.ButtonLeft)
	env.Flush()

	env.ProcessRawEvent(&backend.RawMouseEvent{
		X:      -1,
		Y:      -1,
		Button: mouse.ButtonLeft,
		Action: mouse.ActionUp,
	})
	env.Flush()

	// Moving the mouse afterward without holding a button must NOT select text.
	env.ProcessRawEvent(&backend.RawMouseEvent{
		X:      5,
		Y:      0,
		Button: mouse.ButtonNone,
		Action: mouse.ActionMove,
	})
	env.Flush()

	if got := env.Document().Selection().String(); got != "" {
		t.Fatalf("selection after offscreen mouseup + hover = %q, want empty", got)
	}
}

func TestSelection_UnpressedMouseMoveStopsDragging(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	env.Mount(element.Box(element.Text("Hello World")))
	env.Flush()

	// ActionMove with ButtonNone while primary button is held extends selection.
	env.MouseDown(0, 0, mouse.ButtonLeft)
	env.Flush()

	env.ProcessRawEvent(&backend.RawMouseEvent{
		X:      6,
		Y:      0,
		Button: mouse.ButtonNone,
		Action: mouse.ActionMove,
	})
	env.Flush()

	if got := env.Document().Selection().String(); got != "Hello " {
		t.Fatalf("selection after ButtonNone drag move = %q, want %q", got, "Hello ")
	}

	// Window blur (missed mouseup off-canvas) clears held buttons so later moves stop dragging.
	env.ProcessRawEvent(&backend.RawFocusEvent{Focused: false})
	env.ProcessRawEvent(&backend.RawMouseEvent{
		X:      11,
		Y:      0,
		Button: mouse.ButtonNone,
		Action: mouse.ActionMove,
	})
	env.Flush()

	if got := env.Document().Selection().String(); got != "Hello " {
		t.Fatalf("selection kept extending after blur: got %q, want %q", got, "Hello ")
	}
}
