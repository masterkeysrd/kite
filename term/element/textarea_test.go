package element_test

// Unit tests for TSK-025: TextAreaElement on UA Shadow Subtree.

import (
	"github.com/masterkeysrd/kite/core/dom"

	"fmt"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	tuicore "github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

func TestTextAreaWrapCaret(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		offset      int
		x, y        int
	}{
		{"short", "abc", 3, 3, 0},
		{"full", "abcd", 4, 4, 0},
		{"overflow", "abcde", 5, 1, 1},
		{"wide fit", "ab界", 5, 4, 0},
		{"wide overflow", "abc界", 6, 2, 1},
		{"wide boundary", "abc界", 3, 0, 1},
		{"word wrap", "ab cd", 5, 2, 1},
		{"word boundary", "ab cd", 3, 0, 1},
		{"boundary", "abcde", 4, 0, 1},
		{"before newline", "abcd\ne", 4, 4, 0},
		{"after newline", "abcd\ne", 5, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 12, Height: 6})
			defer env.Close()
			area := element.TextArea(tc.value).Style(style.S().Width(style.Cells(5)))
			env.Mount(area)
			area.SetSelectionRange(tc.offset, tc.offset)
			env.Flush()
			got := env.Backend.CursorState()
			if !got.Visible || got.X != tc.x || got.Y != tc.y {
				t.Errorf("cursor %+v, want (%d,%d)", got, tc.x, tc.y)
			}
			pos := area.CaretPosition()
			if pos.X != float32(tc.x) || pos.Y != float32(tc.y) {
				t.Errorf("logical caret %+v, want (%d,%d)", pos, tc.x, tc.y)
			}
		})
	}
}

func TestTextAreaWrapNavigation(t *testing.T) {
	for _, tc := range []struct {
		value              string
		boundary, prev, dx int
	}{
		{"abcde", 4, 3, 1},
		{"ab界界", 5, 2, 2},
	} {
		value := tc.value
		env := termtest.New(t, termtest.Config{Width: 12, Height: 6})
		field := style.S().Width(style.Cells(5))
		area := element.TextArea(value).Style(field)
		env.Mount(area)
		env.Flush()
		if got := env.DumpText(); !strings.HasPrefix(got, value[:tc.boundary]) {
			t.Errorf("%q: first row should be full: %q", value, got)
		}
		env.Click(4, 0)
		env.Flush()
		for _, step := range []struct {
			key    string
			offset int
			x, y   int
		}{
			{"", tc.boundary, 4, 0},
			{"left", tc.prev, tc.prev, 0},
			{"right", tc.boundary, 4, 0},
			{"right", len(value), tc.dx, 1},
			{"left", tc.boundary, 4, 0},
			{"down", len(value), tc.dx, 1},
			{"up", tc.dx, tc.dx, 0},
		} {
			if step.key != "" {
				env.Press(step.key)
				env.Flush()
			}
			got := env.Backend.CursorState()
			off := area.Buffer().ByteOffset()
			if off != step.offset || !got.Visible || got.X != step.x || got.Y != step.y {
				t.Errorf("%q after %q: offset %d, cursor %+v, want %d at (%d,%d)",
					value, step.key, off, got, step.offset, step.x, step.y)
			}
		}
		env.Close()
	}
}

func TestTextAreaWrapAffinity(t *testing.T) {
	for _, value := range []string{"abcd", "ab c"} {
		env := termtest.New(t, termtest.Config{Width: 12, Height: 6})
		area := element.TextArea(value).Style(style.S().Width(style.Cells(5)))
		env.Mount(area)
		env.Flush()
		area.SetSelectionRange(3, 3)
		env.Press("x")
		env.Flush()
		typed := env.Backend.CursorState()
		if value == "abcd" && (!typed.Visible || typed.X != 4 || typed.Y != 0) {
			t.Errorf("typed into wrap: cursor %v, want (4,0)", typed)
		}
		x, offset := 4, 4
		if value == "ab c" {
			x, offset = 3, 3
		}
		for _, pt := range [][2]int{{x, 0}, {0, 1}, {x, 0}} {
			env.Click(pt[0], pt[1])
			env.Flush()
			pos := area.CaretPosition()
			got := env.Backend.CursorState()
			if area.Buffer().ByteOffset() != offset || !got.Visible || got.X != pt[0] ||
				got.Y != pt[1] || int(pos.X) != got.X || int(pos.Y) != got.Y {
				t.Errorf("%q click %v: caret %v hardware %v", area.Text(), pt, pos, got)
			}
		}
		env.Close()
	}
}

func TestTextAreaControlledSameValue(t *testing.T) {
	for _, span := range [][2]int{{2, 2}, {1, 3}} {
		h := uitest.Render(t, ui.TextArea(ui.TextAreaProps{
			ID:    "area",
			Value: "abc",
		}), termtest.Config{})
		area, ok := h.GetNodeByID("area").(*element.TextAreaElement)
		if !ok {
			t.Fatal("missing textarea")
		}
		h.Type("d")
		area.SetSelectionRange(span[0], span[1])
		buf := area.Buffer()
		version, offset := buf.Version(), buf.ByteOffset()
		h.Rerender(ui.TextArea(ui.TextAreaProps{ID: "area", Value: "abcd"}))
		start, end := area.SelectionRange()
		if area.Buffer() != buf || buf.Version() != version || buf.ByteOffset() != offset ||
			[2]int{start, end} != span {
			t.Errorf("echo changed buffer or selection %v to (%d,%d)", span, start, end)
		}
	}
}

func BenchmarkTextAreaWrapLayout(b *testing.B) {
	env := termtest.New(b, termtest.Config{Width: 20, Height: 5})
	defer env.Close()
	area := element.TextArea("").Style(style.S().Width(style.Cells(5)))
	env.Mount(area)
	env.Flush()
	first, second := "abcd", "efgh"
	b.ReportAllocs()
	for b.Loop() {
		area.SetValue(first)
		env.Flush()
		first, second = second, first
	}
}

func BenchmarkTextAreaWrapCaret(b *testing.B) {
	env := termtest.New(b, termtest.Config{Width: 20, Height: 5})
	defer env.Close()
	area := element.TextArea("abcd").Style(style.S().Width(style.Cells(5)))
	env.Mount(area)
	env.Flush()
	b.ReportAllocs()
	for b.Loop() {
		area.InvalidateCaret()
		area.CaretPosition()
	}
}

func TestTextArea_PublicChildren_HidesUANode(t *testing.T) {
	txa := element.TextArea("")

	count := 0
	for range txa.ChildNodes() {
		count++
	}
	if count != 0 {
		t.Errorf("ChildNodes count = %d, want 0", count)
	}
}

func TestTextArea_PlaceholderVisibility(t *testing.T) {
	txa := element.TextArea("").WithPlaceholder("Notes...")
	root := internaldom.UARoot(txa)
	if root == nil || root.FirstChild() == nil {
		t.Fatal("expected UA root with a child")
	}
	container := root.FirstChild()
	if first := container.FirstChild(); first == nil || first.NodeName() != "ua-placeholder" {
		t.Fatal("expected placeholder in empty textarea")
	}

	txa.SetValue("line 1")
	if first := container.FirstChild(); first != nil && first.NodeName() == "ua-placeholder" {
		t.Error("placeholder should be removed when textarea is not empty")
	}

	txa.SetValue("")
	placeholder, ok := container.FirstChild().(element.Element)
	if !ok || placeholder.NodeName() != "ua-placeholder" {
		t.Fatal("placeholder should reappear when textarea is cleared")
	}
	if got, _ := placeholder.DefaultStyle().DisplayOpt().Get(); got != style.DisplayInline {
		t.Errorf("placeholder display = %v, want inline", got)
	}
}

func TestTextArea_IntrinsicStyle_Properties(t *testing.T) {
	txa := element.TextArea("")
	is := txa.IntrinsicStyle()

	if !is.OverflowYOpt().IsSet() || is.OverflowYOpt().Value() != style.OverflowAuto {
		t.Errorf("IntrinsicStyle.OverflowY = %v, want OverflowAuto", is.OverflowYOpt())
	}
	if !is.OverflowWrapOpt().IsSet() || is.OverflowWrapOpt().Value() != style.OverflowWrapBreakWord {
		t.Errorf("IntrinsicStyle.OverflowWrap = %v, want OverflowWrapBreakWord", is.OverflowWrapOpt())
	}
	if !is.OverflowXOpt().IsSet() || is.OverflowXOpt().Value() != style.OverflowClip {
		t.Errorf("IntrinsicStyle.OverflowX = %v, want OverflowClip", is.OverflowXOpt())
	}
	if !is.WhiteSpaceOpt().IsSet() || is.WhiteSpaceOpt().Value() != style.WhiteSpacePreWrap {
		t.Errorf("IntrinsicStyle.WhiteSpace = %v, want WhiteSpacePreWrap", is.WhiteSpaceOpt())
	}
}

func TestTextArea_MultipleSpaces_CursorPosition(t *testing.T) {
	b := headless.New(80, 10)
	eng := term.New(b)
	defer eng.Stop()

	// 5 spaces
	txa := element.NewTextArea(eng.Document(), "     ")
	root := element.Box(txa)
	eng.Mount(root)
	eng.Frame()

	// Initial cursor is at the end of "     "
	cs := b.CursorState()
	if cs.X != 5 || cs.Y != 0 {
		t.Errorf("CursorState with 5 spaces = (%d, %d), want (5, 0)", cs.X, cs.Y)
	}

	// Press space 3 more times
	for range 3 {
		dispatchKeyDownTextArea(txa, key.Key{Code: ' ', Text: " "})
	}

	eng.Frame()

	cs = b.CursorState()
	// Should be at (8, 0)
	if cs.X != 8 || cs.Y != 0 {
		t.Errorf("CursorState after 3 more spaces = (%d, %d), want (8, 0)", cs.X, cs.Y)
	}
}

func TestTextArea_AuthorStyle_OverridesDisplay(t *testing.T) {
	b := headless.New(80, 10)
	eng := term.New(b)
	defer eng.Stop()

	txa := element.TextArea("")
	// Author attempts to set Display:Block — should win over default InlineBlock.
	txa.Style(style.S().Display(style.DisplayBlock))

	root := element.Box(txa)
	eng.Mount(root)
	eng.Frame()

	ro := eng.RenderObject(txa)
	if ro == nil {
		t.Fatal("no render object")
	}
	cs := tuicore.ComputedStyle(ro)
	if cs.Display != style.DisplayBlock {
		t.Errorf("Display = %v, want DisplayBlock", cs.Display)
	}
}

func TestTextArea_IntrinsicStyle_Wins(t *testing.T) {
	b := headless.New(80, 10)
	eng := term.New(b)
	defer eng.Stop()

	txa := element.TextArea("")
	txa.Style(style.S().OverflowY(style.OverflowVisible))

	root := element.Box(txa)
	eng.Mount(root)
	eng.Frame()

	ro := eng.RenderObject(txa)
	if ro == nil {
		t.Fatal("no render object")
	}
	cs := tuicore.ComputedStyle(ro)
	// overflow-y: auto must always be forced by the intrinsic style.
	if cs.OverflowY != style.OverflowAuto {
		t.Errorf("OverflowY = %v, want OverflowAuto (intrinsic must win)", cs.OverflowY)
	}
}

func TestTextArea_CursorState_Initial(t *testing.T) {
	b := headless.New(80, 10)
	eng := term.New(b)
	defer eng.Stop()

	txa := element.NewTextArea(eng.Document(), "hello")
	root := element.Box(txa)
	eng.Mount(root)
	eng.Frame()

	// Initial cursor is at the end of "hello" because text.NewBuffer puts it at end.
	cs := b.CursorState()
	if cs.X != 5 || cs.Y != 0 {
		t.Errorf("CursorState = (%d, %d), want (5, 0)", cs.X, cs.Y)
	}
}

func TestTextArea_CursorState_AfterEnter(t *testing.T) {
	b := headless.New(80, 10)
	eng := term.New(b)
	defer eng.Stop()

	txa := element.NewTextArea(eng.Document(), "hi")
	root := element.Box(txa)
	eng.Mount(root)
	eng.Frame()

	// Press Enter
	dispatchKeyDownTextArea(txa, key.Key{Code: key.KeyEnter})

	eng.Frame()

	cs := b.CursorState()
	// After "hi\n", cursor should be at (0, 1)
	if cs.X != 0 || cs.Y != 1 {
		t.Errorf("CursorState after enter = (%d, %d), want (0, 1)", cs.X, cs.Y)
	}
}

func dispatchKeyDownTextArea(txa *element.TextAreaElement, k key.Key) {
	ev := event.NewKeyEvent(event.EventKeyDown, k)
	path := []event.EventTarget{txa}
	internaldom.Dispatch(nil, ev, path)
}

func dispatchMouseDownTextArea(target event.EventTarget, x, y int) {
	ev := event.NewMouseEvent(event.EventMouseDown, geom.Point{X: float32(x), Y: float32(y)}, event.ButtonLeft, 0)
	ev.Local = geom.Point{X: float32(x), Y: float32(y)}
	path := []event.EventTarget{target}
	internaldom.Dispatch(nil, ev, path)
}

func TestTextArea_MouseDown_SetsCursor(t *testing.T) {
	b := headless.New(80, 10)
	eng := term.New(b)
	defer eng.Stop()

	txa := element.NewTextArea(eng.Document(), "line1\nline2")
	root := element.Box(txa)
	eng.Mount(root)
	eng.Frame()

	// Click on line 1, 'l' (offset 0)
	dispatchMouseDownTextArea(txa, 0, 0)
	if off := txa.Buffer().ByteOffset(); off != 0 {
		t.Errorf("Click at (0,0) expected offset 0, got %d", off)
	}

	// Click on line 1, 'i' (offset 1)
	dispatchMouseDownTextArea(txa, 1, 0)
	if off := txa.Buffer().ByteOffset(); off != 1 {
		t.Errorf("Click at (1,0) expected offset 1, got %d", off)
	}

	// Click on line 2, 'l' (offset 6)
	// 'line1\n' is 6 bytes.
	dispatchMouseDownTextArea(txa, 0, 1)
	if off := txa.Buffer().ByteOffset(); off != 6 {
		t.Errorf("Click at (0,1) expected offset 6, got %d", off)
	}

	// Click on a third (empty) line - should be clamped to end of buffer
	dispatchMouseDownTextArea(txa, 0, 2)
	if off := txa.Buffer().ByteOffset(); off != 11 {
		t.Errorf("Click at (0,2) expected offset 11, got %d", off)
	}
}

func TestTextArea_WheelScroll_DoesNotSnapBack(t *testing.T) {
	be := headless.New(80, 24)
	eng := term.New(be)
	defer eng.Stop()

	// Create a textarea with enough content to scroll.
	// Height 5, 10 lines of text.
	text := "line1\nline2\nline3\nline4\nline5\nline6\nline7\nline8\nline9\nline10"
	txa := element.NewTextArea(eng.Document(), text)
	// Put cursor at the start (line 0)
	txa.Buffer().SetOffset(0)
	root := element.Box(txa)
	eng.Mount(root)

	eng.Frame()

	// Precondition: scroll is at 0
	if _, y := txa.Scroll(); y != 0 {
		t.Fatalf("Initial scroll.Y should be 0, got %v", y)
	}

	// Focus the textarea
	txa.Focus()
	eng.Frame()

	// Simulate wheel scroll down (deltaY > 0)
	// Process wheel event directly on target
	ev := event.NewWheelEvent(geom.Point{X: 0, Y: 0}, 0, 2, 0)
	txa.OnWheel(ev)

	// Run another frame.
	eng.Frame()

	// Check if scroll is still at 2, or if it snapped back to 0.
	if _, y := txa.Scroll(); y != 2 {
		t.Errorf("After wheel scroll down, scroll.Y should be 2, got %v (likely snapped back by ScrollCursorIntoView)", y)
	}

	// Now type a character. This SHOULD trigger ScrollCursorIntoView and snap back to 0
	// (since cursor is at 0).
	dispatchKeyDownTextArea(txa, key.Key{Code: 'a', Text: "a"})
	eng.Frame()

	if _, y := txa.Scroll(); y != 0 {
		t.Errorf("After typing, scroll.Y should have snapped back to 0 to show cursor, got %v", y)
	}
}

// TestTextArea_WrapConsistency verifies that a word following a space
// correctly fills the available width before breaking, rather than
// wrapping the first character into a single-character line.
func TestTextArea_WrapConsistency(t *testing.T) {
	b := headless.New(80, 20)
	eng := term.New(b)
	defer eng.Stop()

	// 10 cells wide.
	// " • " is 3 cells.
	// "ABCDEFGHIJ" is 10 cells.
	// Total 13 cells.
	// Expected:
	// Line 0: " • " (width 3)
	// Line 1: "ABCDEFGHIJ" (width 10)
	// NOT:
	// Line 0: " • "
	// Line 1: "A"
	// Line 2: "BCDEFGHIJ"
	text := " • ABCDEFGHIJ"
	txa := element.NewTextArea(eng.Document(), text)
	txa.Style(style.S().Width(style.Cells(11)))
	root := element.Box(txa)
	eng.Mount(root)
	eng.Frame()

	ro := eng.RenderObject(txa)
	frag := ro.Fragment()
	// Navigate to uaTextAreaDiv
	uaDivFrag := frag.Children[0].Fragment

	if len(uaDivFrag.Children) != 2 {
		t.Fatalf("expected two text rows, got %d", len(uaDivFrag.Children))
	}
	for i, want := range []int{3, 10} {
		if got := uaDivFrag.Children[i].Fragment.Size.Width; int(got) != want {
			t.Errorf("row %d width = %d, want %d", i, got, want)
		}
	}
}

// TestTextArea_CursorVisibilityAtBoundary verifies that the hardware cursor
// remains visible when it sits exactly at the right boundary of the textarea.
func TestTextArea_CursorVisibilityAtBoundary(t *testing.T) {
	// We need a real app and backend to check the final hardware cursor state.
	be := headless.New(20, 10)
	eng := term.New(be)
	defer eng.Stop()

	// 10 cells wide.
	// "1234567890" is 10 cells.
	txa := element.NewTextArea(eng.Document(), "1234567890")
	txa.Style(style.S().Width(style.Cells(11)))
	eng.Mount(txa)
	txa.Focus()
	eng.Frame()

	cs := be.CursorState()
	if !cs.Visible {
		t.Fatal("expected the trailing caret to remain visible")
	}

	if cs.X != 10 || cs.Y != 0 {
		t.Errorf("expected cursor at (10,0), got (%d,%d)", cs.X, cs.Y)
	}
}

func TestTextAreaZeroPadding(t *testing.T) {
	for _, value := range []string{"abcd", "ab界"} {
		env := termtest.New(t, termtest.Config{Width: 12, Height: 5})
		area := element.TextArea(value).Style(style.S().Width(style.Cells(4)).Padding(0))
		env.Mount(area)
		env.Flush()
		pos := area.CaretPosition()
		if pos.X != 4 || pos.Y != 0 || env.Backend.CursorState().Visible {
			t.Errorf("%q: expected clipped cursor at (4,0), got %v", value, pos)
		}
		env.Close()
	}
}

func setupBenchTextArea(lines int) (*term.App, *element.TextAreaElement) {
	be := headless.New(80, 24)
	eng := term.New(be)

	var sb strings.Builder
	for i := range lines {
		fmt.Fprintf(&sb, "This is line number %d\n", i)
	}

	txa := element.NewTextArea(eng.Document(), sb.String())
	eng.Document().AppendChild(txa)
	eng.Frame() // initial layout

	return eng, txa
}

func BenchmarkTextArea_CursorMove(b *testing.B) {
	sizes := []int{50, 500}
	for _, size := range sizes {
		b.Run(fmt.Sprintf("Lines-%d", size), func(b *testing.B) {
			_, txa := setupBenchTextArea(size)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				// Move right and sync.
				// Before optimization, this triggered rebuildUASubtree.
				// Now it should only mark DirtyPaint.
				txa.Buffer().MoveRight()
				txa.SyncBuffer()
			}
		})
	}
}

func TestTextArea_NoHorizontalScrollIfFits(t *testing.T) {
	b := headless.New(40, 10)
	eng := term.New(b)
	txa := element.NewTextArea(eng.Document(), "Short text")
	doc := eng.Document()

	// Make textarea wider than the text: width 20 cells, text is 10 chars.
	txa.Style(style.S().
		Width(style.Cells(20)).
		Height(style.Cells(5)).
		Padding(0, 1))

	eng.Mount(txa)
	eng.Frame()

	// Get computed max scroll.
	v := dom.LayoutOf(doc)
	maxSX, maxSY := v.MaxScroll(txa)

	if maxSX != 0 {
		t.Errorf("expected max horizontal scroll to be 0 since text fits, got %v", maxSX)
	}
	if maxSY != 0 {
		t.Errorf("expected max vertical scroll to be 0 since text fits, got %v", maxSY)
	}
}

func TestTextArea_NoHorizontalScrollIfFits_WithVerticalScrollbar(t *testing.T) {
	b := headless.New(40, 10)
	eng := term.New(b)
	// Text with 7 lines (height is 5 cells) - so it will have a vertical scrollbar.
	// The longest line is "LongestLine" (11 characters).
	txa := element.NewTextArea(eng.Document(), "line1\nline2\nline3\nLongestLine\nline5\nline6\nline7")
	doc := eng.Document()

	// Make textarea wider than the longest line: width 20 cells, text is 11 chars.
	// Height 5 cells.
	txa.Style(style.S().
		Width(style.Cells(20)).
		Height(style.Cells(5)).
		Padding(0, 1))

	eng.Mount(txa)
	eng.Frame()

	// Get computed max scroll.
	v := dom.LayoutOf(doc)
	maxSX, maxSY := v.MaxScroll(txa)

	if maxSX != 0 {
		t.Errorf("expected max horizontal scroll to be 0 since text fits horizontally, got %v", maxSX)
	}
	if maxSY <= 0 {
		t.Errorf("expected max vertical scroll to be > 0 since text height exceeds viewport, got %v", maxSY)
	}
}

func TestTextArea_NoHorizontalScrollIfWrapped(t *testing.T) {
	b := headless.New(80, 24)
	eng := term.New(b)
	// A line of 60 characters, which exceeds the textarea content width of 48.
	// Since wrapping is enabled, it should soft-wrap and maxSX should be 0.
	text := "This line is extremely long and will definitely wrap to the next line"

	txa := element.NewTextArea(eng.Document(), text)
	doc := eng.Document()

	txa.Style(style.S().
		Width(style.Cells(50)).
		Height(style.Cells(10)).
		Padding(0, 1))

	eng.Mount(txa)
	eng.Frame()

	v := dom.LayoutOf(doc)
	maxSX, _ := v.MaxScroll(txa)

	if maxSX != 0 {
		t.Errorf("expected max horizontal scroll to be 0 for wrapped line, got %v", maxSX)
	}
}

func BenchmarkTextArea_Insert(b *testing.B) {
	sizes := []int{50, 500}
	for _, size := range sizes {
		b.Run(fmt.Sprintf("Lines-%d", size), func(b *testing.B) {
			_, txa := setupBenchTextArea(size)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				// Insert character and sync.
				// This triggers incremental rebuildUASubtree.
				txa.Buffer().Insert("a")
				txa.SyncBuffer()
			}
		})
	}
}

func BenchmarkTextArea_Frame(b *testing.B) {
	sizes := []int{50, 500}
	for _, size := range sizes {
		b.Run(fmt.Sprintf("Lines-%d", size), func(b *testing.B) {
			eng, txa := setupBenchTextArea(size)
			// Ensure txa is focused for cursor math
			eng.Frame()

			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				// Force a frame update.
				// This tests ScrollCursorIntoView and updateHardwareCursor caching.
				txa.Focus() // Focus sets needsScrollIntoView, which is the main trigger for the logic we want to test.
				eng.Frame()
			}
		})
	}
}

func TestTextArea_ProgrammaticFocusBlur(t *testing.T) {
	b := headless.New(80, 5)
	eng := term.New(b)
	defer eng.Stop()

	txa := element.NewTextArea(eng.Document(), "")
	root := element.Box(txa)
	eng.Mount(root)
	eng.Frame()

	// Initial state: automatically focused by SetInitialFocus during Frame()
	if !eng.Document().IsElementFocused(txa) {
		t.Error("expected textarea to be focused initially due to SetInitialFocus")
	}

	// Programmatic Blur
	txa.Blur()
	if eng.Document().IsElementFocused(txa) {
		t.Error("expected textarea to be unfocused after txa.Blur()")
	}

	// Programmatic Focus
	txa.Focus()
	if !eng.Document().IsElementFocused(txa) {
		t.Error("expected textarea to be focused after txa.Focus()")
	}
}

func TestTextArea_EnterFiresInsertLineBreak(t *testing.T) {
	txa := element.NewTextArea(term.NewDocument(), "ab")
	var seen []*event.InputEvent
	for _, typ := range []event.EventType{event.EventBeforeInput, event.EventInput} {
		txa.AddEventListener(typ, func(e event.Event) { seen = append(seen, e.(*event.InputEvent)) })
	}

	internaldom.Dispatch(nil, event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyEnter}),
		[]event.EventTarget{txa})

	if len(seen) != 2 || seen[0].Type() != event.EventBeforeInput || seen[1].Type() != event.EventInput {
		t.Fatalf("events = %v", seen)
	}
	for _, ev := range seen {
		if ev.InputType != event.InputInsertLineBreak || ev.Data != "" ||
			len(ev.GetTargetRanges()) != 0 {
			t.Errorf("%s = %+v", ev.Type(), ev)
		}
	}
	if got := txa.Value(); got != "ab\n" {
		t.Errorf("value = %v, want a trailing newline", got)
	}
}
