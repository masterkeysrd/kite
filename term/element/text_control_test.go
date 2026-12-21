package element_test

// Tests for TSK-029: Unified Text Control Base (textControlBase).
//
// These tests verify:
//   - ScrollCursorIntoView correctly updates Y-scroll for multi-line controls.
//   - ScrollCursorIntoView ignores Y-scroll for single-line controls.
//   - Clicking inside a heavily scrolled textarea maps the click to the correct
//     buffer byte offset using the generic hit-testing logic.

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/text"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

// ---------------------------------------------------------------------------
// ScrollCursorIntoView: multiline (TextArea)
// ---------------------------------------------------------------------------

// TestTextControlBase_ScrollCursorIntoView_UpdatesYScroll verifies that when
// the cursor is below the visible viewport of a textarea, ScrollCursorIntoView
// updates the Y-scroll so the cursor becomes visible.
//
// Setup:
//  1. Create a textarea with 10 lines of text and a 3-row viewport.
//  2. Run a frame to produce the layout fragment.
//  3. Trigger needsScrollIntoView by calling SyncBuffer (cursor is at end).
//  4. Run another frame to invoke the engine's auto-scroll phase.
func TestTextControlBase_ScrollCursorIntoView_UpdatesYScroll(t *testing.T) {
	b := headless.New(80, 24)
	eng := term.New(b)
	defer eng.Stop()

	// 10 lines of text in a 3-row-visible textarea.
	// The text.Buffer places the cursor at the end by default, i.e. line 9.
	text := "line0\nline1\nline2\nline3\nline4\nline5\nline6\nline7\nline8\nline9"
	txa := element.NewTextArea(eng.Document(), text)
	txa.Style(style.S().Width(style.Cells(20)).Height(style.Cells(3)))
	root := element.Box(txa)
	eng.Mount(root)

	// First frame: render tree is built; auto-focus selects txa.
	eng.Frame()

	// Trigger the needsScrollIntoView flag so the next frame's auto-scroll
	// phase has work to do. SyncBuffer mirrors the flag-setting contract used
	// by keyboard input handlers.
	txa.ScrollTo(0, 0)
	txa.SyncBuffer()

	// Verify it is NOT immediate.
	_, scrollYBefore := txa.Scroll()
	if scrollYBefore != 0 {
		t.Errorf("scroll.Y = %v immediately after SyncBuffer, want 0 (must be deferred)", scrollYBefore)
	}

	eng.Frame()

	_, scrollY := txa.Scroll()
	if scrollY <= 0 {
		t.Errorf("scroll.Y = %v after cursor at line 9 with 3-row viewport, want > 0", scrollY)
	}
}

// TestTextControlBase_ScrollCursorIntoView_ScrollsUpWhenCursorAboveView verifies
// that if the cursor moves above the current scroll offset, Y-scroll is reduced
// to bring the cursor back into view.
func TestTextControlBase_ScrollCursorIntoView_ScrollsUpWhenCursorAboveView(t *testing.T) {
	b := headless.New(80, 24)
	eng := term.New(b)
	defer eng.Stop()

	text := "line0\nline1\nline2\nline3\nline4\nline5\nline6\nline7\nline8\nline9"
	txa := element.NewTextArea(eng.Document(), text)
	txa.Style(style.S().Width(style.Cells(20)).Height(style.Cells(3)))
	root := element.Box(txa)
	eng.Mount(root)
	eng.Frame()

	// Trigger scroll to the end (cursor is already at line 9).
	txa.SyncBuffer()
	eng.Frame()

	// Pre-condition: after scrolling to end, scroll.Y should be > 0.
	_, scrollY := txa.Scroll()
	if scrollY <= 0 {
		t.Fatalf("pre-condition: scroll.Y = %v, want > 0 (cursor at line 9)", scrollY)
	}

	// Move cursor to line 0 and trigger scroll-into-view.
	txa.Buffer().SetOffset(0)
	txa.SyncBuffer()
	eng.Frame()

	_, scrollY = txa.Scroll()
	if scrollY != 0 {
		t.Errorf("scroll.Y = %v after cursor at line 0, want 0", scrollY)
	}
}

// ---------------------------------------------------------------------------
// ScrollCursorIntoView: single-line (Input) — Y-scroll must remain 0
// ---------------------------------------------------------------------------

// TestTextControlBase_ScrollCursorIntoView_InputIgnoresYScroll verifies that
// for a single-line Input, ScrollCursorIntoView never sets a non-zero Y-scroll
// even when text overflows horizontally.
func TestTextControlBase_ScrollCursorIntoView_InputIgnoresYScroll(t *testing.T) {
	b := headless.New(80, 5)
	eng := term.New(b)
	defer eng.Stop()

	inp := element.NewInput(eng.Document(), "")
	inp.Style(style.S().Width(style.Cells(5)))
	root := element.Box(inp)
	eng.Mount(root)
	eng.Frame()

	// Type more characters than the visible width to trigger X-scrolling.
	for _, ch := range "123456789012345" {
		ev := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: ch, Text: string(ch)})
		internaldom.Dispatch(nil, ev, []event.EventTarget{inp})
	}
	eng.Frame()

	_, scrollY := inp.Scroll()
	if scrollY != 0 {
		t.Errorf("Input scroll.Y = %v, want 0 (single-line must never Y-scroll)", scrollY)
	}

	// X should have scrolled to keep the cursor in view.
	scrollX, _ := inp.Scroll()
	if scrollX <= 0 {
		t.Errorf("Input scroll.X = %v, want > 0 (text overflow must X-scroll)", scrollX)
	}
}

// ---------------------------------------------------------------------------
// Integration: click-to-offset in a heavily scrolled textarea
// ---------------------------------------------------------------------------

// TestTextControlBase_MouseDown_HitTest_AfterScroll verifies that clicking
// inside a scrolled textarea correctly maps the screen coordinate to the
// expected buffer byte offset using the generic textControlBase hit-testing.
//
// Scenario:
//   - Textarea with 5 lines, visible height = 2 rows (3 lines hidden).
//   - Scroll down so that line 3 is at the top of the visible viewport.
//   - Click at local (0, 0) — which with scrollY=3 maps to buffer row 3,
//     column 0, i.e. the start of "line3" at byte offset 18.
func TestTextControlBase_MouseDown_HitTest_AfterScroll(t *testing.T) {
	b := headless.New(80, 24)
	eng := term.New(b)
	defer eng.Stop()

	// "line0\nline1\nline2\nline3\nline4"
	// line0 → offset 0–4  (5 chars + \n = 6)
	// line1 → offset 6–10 (5 chars + \n = 6)
	// line2 → offset 12–16
	// line3 → offset 18–22
	// line4 → offset 24–28
	text := "line0\nline1\nline2\nline3\nline4"
	txa := element.NewTextArea(eng.Document(), text)
	txa.Style(style.S().Width(style.Cells(20)).Height(style.Cells(2)))
	root := element.Box(txa)
	eng.Mount(root)
	eng.Frame()

	// Scroll to row 3 programmatically.
	txa.ScrollTo(0, 3)
	eng.Frame()

	// Click at local (0, 0) — which, after applying scrollY=3, maps to
	// buffer row 3, column 0, i.e. the start of "line3" at byte offset 18.
	ev := event.NewMouseEvent(event.EventMouseDown, geom.Point{X: 0, Y: 0}, mouse.ButtonLeft, 0)
	ev.Local = geom.Point{X: 0, Y: 0}
	internaldom.Dispatch(nil, ev, []event.EventTarget{txa})

	// "line0\n" = 6, "line1\n" = 6, "line2\n" = 6 → line3 starts at offset 18.
	wantOffset := 18
	if got := txa.Buffer().ByteOffset(); got != wantOffset {
		t.Errorf("ByteOffset after scrolled click = %d, want %d", got, wantOffset)
	}
}

// TestTextArea_Panic_DocumentMismatch verifies that adopting a TextArea into a
// new document does not cause a panic during selection updates due to
// mismatched owner documents on UA nodes.
func TestTextArea_Panic_DocumentMismatch(t *testing.T) {
	doc1 := term.NewDocument()
	txa := element.NewTextArea(doc1, "Hello")

	// Move to doc2.
	doc2 := term.NewDocument()
	doc2.AppendChild(txa)

	// Mutate buffer to trigger rebuild of UA subtree in doc2.
	txa.Buffer().Insert(" World")
	txa.SyncBuffer()

	// Trigger selection update. If it uses nodes from doc1, it will panic.
	txa.SetSelectionRange(0, 5)

	// If we reached here without panic, the fix is verified.
}

// TestTextArea_Panic_InvalidBROffset verifies that mapping a selection to a
// <br> element does not use an invalid offset (1), which would exceed the
// child count (0) of the void <br> element and cause a panic.
func TestTextArea_Panic_InvalidBROffset(t *testing.T) {
	doc := term.NewDocument()
	txa := element.NewTextArea(doc, "Line One\nLine Two")
	root := element.Box(txa)
	doc.AppendChild(root)

	// Layout is needed for resolveOffset to work (it iterates ChildNodes,
	// but textControlBase.resolveOffset uses the uaDiv's children which are
	// created during rebuildUASubtree).

	// Offset 8 is the '\n' character.
	// We want to ensure that setting selection at or after this '\n' works.

	// Test setting selection exactly at the \n.
	txa.SetSelectionRange(8, 9)

	// Test setting selection starting exactly at the \n.
	txa.SetSelectionRange(8, 10)

	// If no panic, we are good.
}

func TestTextArea_Repro_StepByStep(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	content := "ABC\nDEF\nGHI"
	txa := element.TextArea(content)
	env.Mount(txa)
	env.Flush()

	// 1. Move to start of Line 2 ('D', offset 4).
	txa.SetSelectionRange(4, 4)
	env.Flush()

	sel := env.Document().Selection()

	// 2. Shift + Right. Should be "D".
	env.Press("right", key.ModShift)
	env.Flush()
	if got := sel.String(); got != "D" {
		t.Errorf("Step 1 (Shift+Right): expected 'D', got %q", got)
	}

	// 3. Shift + Right again. Should be "DE".
	env.Press("right", key.ModShift)
	env.Flush()
	if got := sel.String(); got != "DE" {
		t.Errorf("Step 2 (Shift+Right): expected 'DE', got %q", got)
	}

	// 4. Shift + Left. Should be back to "D".
	env.Press("left", key.ModShift)
	env.Flush()
	if got := sel.String(); got != "D" {
		t.Errorf("Step 3 (Shift+Left): expected 'D', got %q", got)
	}

	// 5. Shift + Left. Should be empty (collapsed at 4).
	env.Press("left", key.ModShift)
	env.Flush()
	if got := sel.String(); got != "" {
		t.Errorf("Step 4 (Shift+Left): expected '', got %q", got)
	}

	// 6. Shift + Left. Should be "\n" (backward selection from 4 to 3).
	env.Press("left", key.ModShift)
	env.Flush()
	if got := sel.String(); got != "\n" {
		t.Errorf("Step 5 (Shift+Left): expected '\\n', got %q", got)
	}
}

func TestInput_KeyboardSelection(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	inp := element.Input("Hello World").WithID("inp")
	env.Mount(inp)
	env.Flush()

	// Focus the input
	env.Click(0, 0)
	env.Press("end")
	env.Flush()

	// Initial caret at end (offset 11)
	// Shift + Left 5 times (selects "World")
	for range 5 {
		env.Press("left", key.ModShift)
	}
	env.Flush()

	doc := env.Document()
	sel := doc.Selection()

	if sel.RangeCount() != 1 {
		t.Fatalf("expected 1 range, got %d", sel.RangeCount())
	}

	if sel.String() != "World" {
		t.Errorf("expected selection 'World', got %q", sel.String())
	}

	// Type "Kite" to replace selection
	env.SendKey(key.Key{Code: 'K', Text: "K"})
	env.Flush()
	env.Press("i")
	env.Flush()
	env.Press("t")
	env.Flush()
	env.Press("e")
	env.Flush()

	if inp.Value() != "Hello Kite" {
		t.Errorf("expected value 'Hello Kite', got %q", inp.Value())
	}

	if sel.RangeCount() != 1 {
		t.Fatalf("expected one caret after typing, got %d ranges", sel.RangeCount())
	}

	if !sel.GetRangeAt(0).IsCollapsed() {
		t.Error("typing should collapse the selection after the inserted text")
	}
}

func TestInput_MouseSelection(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	inp := element.Input("Hello World").WithID("inp")
	env.Mount(inp)
	env.Flush()

	// MouseDown on 'e' (offset 1)
	// Local coordinates for "Hello World":
	// H: 0, e: 1, l: 2, l: 3, o: 4,  : 5, W: 6, o: 7, r: 8, l: 9, d: 10
	env.MouseDown(1, 0, mouse.ButtonLeft)
	env.Flush()

	// Drag to 'o' (offset 7, after 'W')
	env.MouseMove(7, 0)
	env.Flush()

	// Depending on hit-testing, this might be "ello W" or "ello Wo"
	// Current implementation seems to give offset 8 for cell 7?
	// Let's see what we get.

	env.MouseUp(7, 0, mouse.ButtonLeft)
	env.Flush()

	// Backspace to delete selection
	env.Press("backspace")
	env.Flush()

	if inp.Value() != "Horld" && inp.Value() != "Hoorld" {
		t.Errorf("expected value 'Horld' or 'Hoorld', got %q", inp.Value())
	}
}

func TestTextArea_Selection(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	txa := element.TextArea("Line One\nLine Two")
	env.Mount(txa)
	env.Flush()

	// Focus
	env.Click(0, 0)
	env.Flush()

	// Caret at end (offset 17)
	// Select All (Ctrl+A)
	env.Press("a", key.ModCtrl)
	env.Flush()

	sel := env.Document().Selection()
	if sel.String() != "Line One\nLine Two" {
		t.Errorf("expected full selection, got %q", sel.String())
	}

	// Shift+Left to deselect one char
	env.Press("left", key.ModShift)
	env.Flush()

	if sel.String() != "Line One\nLine Tw" {
		t.Errorf("expected partial selection, got %q", sel.String())
	}
}

func TestTextArea_SelectAllBugReproduction(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	// Text with multiple lines.
	content := "Line One\nLine Two\nLine Three"
	txa := element.TextArea(content)
	env.Mount(txa)
	env.Flush()

	// 1. Move to start of line 2 ('L' of "Line Two", offset 9)
	txa.Buffer().SetOffset(9)
	txa.SyncBuffer()
	env.Flush()

	// 2. Press Shift + Right. Should select only 'L'.
	env.Press("right", key.ModShift)
	env.Flush()

	sel := env.Document().Selection()
	if sel.String() != "L" {
		t.Errorf("expected selection 'L', got %q", sel.String())
	}

	// 3. Move back to offset 9 and try Shift + Left.
	txa.SetSelectionRange(9, 9)
	env.Flush()

	env.Press("left", key.ModShift)
	env.Flush()

	// Should select the newline character before 'L'.
	if sel.String() != "\n" {
		t.Errorf("expected selection '\\n', got %q", sel.String())
	}
}

func BenchmarkTextArea_UpdateSelectionRange(b *testing.B) {
	doc := term.NewDocument()
	// Large textarea content to make mapping expensive.
	var lines []string
	for range 50 {
		lines = append(lines, "This is line number "+strings.Repeat("x", 20))
	}
	content := strings.Join(lines, "\n")
	txa := element.NewTextArea(doc, content)
	doc.AppendChild(txa)

	// Ensure UA subtree is built.
	txa.SyncBuffer()

	for b.Loop() {
		// Set selection at the end.
		txa.SetSelectionRange(len(content)-10, len(content))
	}
}

func BenchmarkBuffer_DeleteRange(b *testing.B) {
	content := strings.Repeat("hello world ", 1000)

	for b.Loop() {
		buf := text.NewBuffer(content)
		buf.DeleteRange(100, 200)
	}
}

func TestTextControlBase_ScrollCursorIntoView_PartiallyOffscreen(t *testing.T) {
	b := headless.New(80, 24)
	eng := term.New(b)
	defer eng.Stop()

	// Textarea with 5 lines of text, height = 5 cells (content height = 3).
	// Positioned at Y = 22, so the textarea extends to Y = 27 (off-screen).
	// Viewport size is 24, so the last visible content row of the textarea on screen is Y = 23 (which corresponds to content line 0).
	text := "line0\nline1\nline2\nline3\nline4"
	txa := element.NewTextArea(eng.Document(), text)
	txa.Style(style.S().
		Width(style.Cells(20)).
		Height(style.Cells(5)),
	)
	root := element.Box(txa)
	root.Style(style.S().MarginTop(22))
	eng.Mount(root)

	// First frame: layout resolved.
	eng.Frame()

	// Trigger needsScrollIntoView. The cursor is at the end (line 4).
	txa.SyncBuffer()
	eng.Frame()

	// The scroll offset should have updated to scroll the cursor into the visible region of the screen (up to Y = 23).
	_, scrollY := txa.Scroll()
	if scrollY <= 0 {
		t.Errorf("expected scrollY > 0 when cursor is at line 4 of a partially off-screen textarea, got %v", scrollY)
	}
}

func TestTextControl_SelectionChange_Input(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	inp := element.Input("").WithID("inp")
	var events [][2]int
	inp.OnSelectionChange(func(e *event.SelectionChangeEvent) {
		events = append(events, [2]int{e.Start, e.End})
	})

	env.Mount(inp)
	env.Flush()

	if len(events) != 0 {
		t.Fatalf("expected 0 selectionchange events on initial mount, got %v", events)
	}

	// Typing "ab" -> (1,1), (2,2)
	env.Type("ab")
	env.Flush()
	want := [][2]int{{1, 1}, {2, 2}}
	if len(events) != len(want) {
		t.Fatalf("after typing 'ab': events = %v, want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("events[%d] = %v, want %v", i, events[i], want[i])
		}
	}

	// Right arrow at end is a no-op -> must not fire duplicate event.
	events = nil
	env.Press("right")
	env.Flush()
	if len(events) != 0 {
		t.Fatalf("expected 0 events on no-op right at end, got %v", events)
	}

	// Left arrow -> (1,1), then Shift+Left -> (1,0)
	env.Press("left")
	env.Press("left", key.ModShift)
	env.Flush()
	want = [][2]int{{1, 1}, {1, 0}}
	if len(events) != len(want) {
		t.Fatalf("after left + shift+left: events = %v, want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("events[%d] = %v, want %v", i, events[i], want[i])
		}
	}

	// SetSelectionRange and deduplication on identical call.
	events = nil
	inp.SetSelectionRange(0, 2)
	inp.SetSelectionRange(0, 2)
	env.Flush()
	if len(events) != 1 || events[0] != [2]int{0, 2} {
		t.Fatalf("after duplicate SetSelectionRange(0, 2): events = %v, want [[0 2]]", events)
	}

	// Mouse click at column 1 -> (1,1)
	events = nil
	env.Click(1, 0)
	env.Flush()
	if len(events) != 1 || events[0] != [2]int{1, 1} {
		t.Fatalf("after click at x=1: events = %v, want [[1 1]]", events)
	}

	// SetValue resets cursor to end of new value and notifies.
	events = nil
	inp.SetValue("xyz")
	if len(events) != 1 || events[0] != [2]int{3, 3} {
		t.Fatalf("after SetValue('xyz'): events = %v, want [[3 3]]", events)
	}
}

func TestTextControl_SelectionChange_TextArea(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	txa := element.TextArea("").WithID("txa")
	var events [][2]int
	txa.OnSelectionChange(func(e *event.SelectionChangeEvent) {
		events = append(events, [2]int{e.Start, e.End})
	})

	env.Mount(txa)
	env.Flush()

	if len(events) != 0 {
		t.Fatalf("expected 0 selectionchange events on initial mount, got %v", events)
	}

	// Type "hi", Enter, "y" -> (1,1), (2,2), (3,3), (4,4)
	env.Type("hi")
	env.Press("enter")
	env.Type("y")
	env.Flush()

	want := [][2]int{{1, 1}, {2, 2}, {3, 3}, {4, 4}}
	if len(events) != len(want) {
		t.Fatalf("after typing multiline: events = %v, want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("events[%d] = %v, want %v", i, events[i], want[i])
		}
	}

	// Up arrow moves to line 0 col 1 (offset 1).
	events = nil
	env.Press("up")
	env.Flush()
	if len(events) != 1 || events[0] != [2]int{1, 1} {
		t.Fatalf("after up arrow: events = %v, want [[1 1]]", events)
	}

	// Up arrow again on first line is a no-op -> must not fire.
	events = nil
	env.Press("up")
	env.Flush()
	if len(events) != 0 {
		t.Fatalf("expected 0 events on no-op up at top line, got %v", events)
	}

	// Shift+Right -> (1,2)
	env.Press("right", key.ModShift)
	env.Flush()
	if len(events) != 1 || events[0] != [2]int{1, 2} {
		t.Fatalf("after shift+right: events = %v, want [[1 2]]", events)
	}

	// SetSelectionRange(0, 4) and duplicate call.
	events = nil
	txa.SetSelectionRange(0, 4)
	txa.SetSelectionRange(0, 4)
	if len(events) != 1 || events[0] != [2]int{0, 4} {
		t.Fatalf("after SetSelectionRange(0, 4): events = %v, want [[0 4]]", events)
	}

	// Mouse click at (0, 1) -> start of line 2 (offset 3).
	events = nil
	env.Click(0, 1)
	env.Flush()
	if len(events) != 1 || events[0] != [2]int{3, 3} {
		t.Fatalf("after click at (0, 1): events = %v, want [[3 3]]", events)
	}
}

func TestTextControl_KeyDownCapture_PreventDefault(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	txa := element.TextArea("hello")
	var order []string
	txa.AddEventListener(event.EventKeyDown, func(e event.Event) {
		ke := e.(*event.KeyEvent)
		order = append(order, "capture")
		if ke.Code == key.KeyEnter {
			ke.PreventDefault()
		}
	}, event.Capture())

	parent := element.Box(txa)
	parent.AddEventListener(event.EventKeyDown, func(e event.Event) {
		order = append(order, "parent-bubble")
	})

	env.Mount(parent)
	env.Flush()

	env.Press("enter")
	env.Flush()

	if txa.Text() != "hello" {
		t.Fatalf("TextArea value = %q, want %q (PreventDefault in capture should suppress newline)", txa.Text(), "hello")
	}
	if len(order) != 2 || order[0] != "capture" || order[1] != "parent-bubble" {
		t.Fatalf("dispatch order = %v, want [capture parent-bubble]", order)
	}
}

func TestTextControl_UnpressedMouseMoveStopsDragging(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	inp := element.Input("hello world")
	env.Mount(element.Box(inp))
	env.Flush()

	rect, ok := inp.GetBoundingClientRect()
	if !ok {
		t.Fatal("expected bounding rect for input")
	}

	origin := geom.PointAs[int](rect.Origin)
	env.MouseDown(origin.X+1, origin.Y, mouse.ButtonLeft)
	env.Flush()

	// A ButtonNone ActionMove while primary button is held still extends selection.
	env.App.ProcessRawEvent(&backend.RawMouseEvent{
		X:      origin.X + 4,
		Y:      origin.Y,
		Button: mouse.ButtonNone,
		Action: mouse.ActionMove,
	})
	env.Flush()

	start, end := inp.SelectionRange()
	if start == end {
		t.Fatalf("expected drag selection on ButtonNone move while held, got (%d, %d)", start, end)
	}

	// Window blur (missed off-canvas mouseup) clears held buttons and stops drag.
	env.App.ProcessRawEvent(&backend.RawFocusEvent{Focused: false})
	env.App.ProcessRawEvent(&backend.RawMouseEvent{
		X:      origin.X + 8,
		Y:      origin.Y,
		Button: mouse.ButtonNone,
		Action: mouse.ActionMove,
	})
	env.Flush()

	afterStart, afterEnd := inp.SelectionRange()
	if afterStart != start || afterEnd != end {
		t.Fatalf(
			"selection kept extending after blur: got (%d, %d), want (%d, %d)",
			afterStart, afterEnd, start, end,
		)
	}
}
