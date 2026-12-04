package kitex_test

import (
	"testing"

	"github.com/masterkeysrd/kite/backend"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitextest"
	"github.com/masterkeysrd/kite/core/key"
)

func TestTextArea_OnKeyDownCapture_InterceptsEnter(t *testing.T) {
	t.Run("PreventDefault suppresses newline while keeping bubble", func(t *testing.T) {
		var order []string
		submitted := false

		h := kitextest.Render(t, kitex.Box(kitex.BoxProps{
			OnKeyDown: func(ev *event.KeyEvent) {
				order = append(order, "parent-bubble")
				if ev.Code == key.KeyEnter && ev.DefaultPrevented() {
					submitted = true
				}
			},
		}, kitex.TextArea(kitex.TextAreaProps{
			ID:    "composer",
			Value: "hello",
			OnKeyDownCapture: func(ev *event.KeyEvent) {
				order = append(order, "capture")
				if ev.Code == key.KeyEnter {
					ev.PreventDefault()
				}
			},
			OnKeyDown: func(ev *event.KeyEvent) {
				order = append(order, "target-bubble")
			},
		})))

		h.KeyPress("enter")

		txa := h.GetNodeByID("composer").(*element.TextAreaElement)
		if got := txa.Text(); got != "hello" {
			t.Fatalf("TextArea.Text() = %q, want %q (newline should be suppressed)", got, "hello")
		}
		if !submitted {
			t.Fatalf("expected parent bubble OnKeyDown to observe Enter")
		}
		wantOrder := []string{"capture", "target-bubble", "parent-bubble"}
		if len(order) != len(wantOrder) {
			t.Fatalf("order = %v, want %v", order, wantOrder)
		}
		for i := range wantOrder {
			if order[i] != wantOrder[i] {
				t.Fatalf("order[%d] = %q, want %q", i, order[i], wantOrder[i])
			}
		}
	})

	t.Run("StopPropagation suppresses TextArea default and bubble listeners", func(t *testing.T) {
		bubbleCalled := false

		h := kitextest.Render(t, kitex.TextArea(kitex.TextAreaProps{
			ID:    "composer",
			Value: "hello",
			OnKeyDownCapture: func(ev *event.KeyEvent) {
				if ev.Code == key.KeyEnter {
					ev.StopPropagation()
				}
			},
			OnKeyDown: func(ev *event.KeyEvent) {
				bubbleCalled = true
			},
		}))

		h.KeyPress("enter")

		txa := h.GetNodeByID("composer").(*element.TextAreaElement)
		if got := txa.Text(); got != "hello" {
			t.Fatalf("TextArea.Text() = %q, want %q", got, "hello")
		}
		if bubbleCalled {
			t.Fatalf("expected bubble OnKeyDown not to fire after StopPropagation")
		}
	})
}

func TestTextControl_OnPasteCapture_InterceptsPaste(t *testing.T) {
	t.Run("TextArea OnPasteCapture PreventDefault blocks text insertion", func(t *testing.T) {
		var captured string
		var order []string

		h := kitextest.Render(t, kitex.TextArea(kitex.TextAreaProps{
			ID:    "txa",
			Value: "prefix:",
			OnPasteCapture: func(ev *event.ClipboardEvent) {
				order = append(order, "capture")
				captured = ev.Text()
				ev.PreventDefault()
			},
			OnPaste: func(ev *event.ClipboardEvent) {
				order = append(order, "bubble")
			},
		}))

		h.Env.Engine.ProcessRawEvent(&backend.RawBracketedPaste{Text: "secret"})
		h.Flush()

		txa := h.GetNodeByID("txa").(*element.TextAreaElement)
		if got := txa.Text(); got != "prefix:" {
			t.Fatalf("TextArea.Text() = %q, want %q (paste should be prevented)", got, "prefix:")
		}
		if captured != "secret" {
			t.Fatalf("captured paste text = %q, want %q", captured, "secret")
		}
		if len(order) != 2 || order[0] != "capture" || order[1] != "bubble" {
			t.Fatalf("order = %v, want [capture bubble]", order)
		}
	})

	t.Run("Input OnPasteCapture PreventDefault blocks text insertion", func(t *testing.T) {
		var captured string

		h := kitextest.Render(t, kitex.Input(kitex.InputProps{
			ID:    "inp",
			Value: "init",
			OnPasteCapture: func(ev *event.ClipboardEvent) {
				captured = ev.Text()
				ev.PreventDefault()
			},
		}))

		h.Env.Engine.ProcessRawEvent(&backend.RawBracketedPaste{Text: "more"})
		h.Flush()

		inp := h.GetNodeByID("inp").(*element.InputElement)
		if got := inp.Text(); got != "init" {
			t.Fatalf("Input.Text() = %q, want %q", got, "init")
		}
		if captured != "more" {
			t.Fatalf("captured paste text = %q, want %q", captured, "more")
		}
	})

	t.Run("TextArea OnPasteCapture without PreventDefault allows insertion", func(t *testing.T) {
		var seen bool

		h := kitextest.Render(t, kitex.TextArea(kitex.TextAreaProps{
			ID:    "txa",
			Value: "",
			OnPasteCapture: func(ev *event.ClipboardEvent) {
				seen = true
			},
		}))

		h.Env.Engine.ProcessRawEvent(&backend.RawBracketedPaste{Text: "hello"})
		h.Flush()

		txa := h.GetNodeByID("txa").(*element.TextAreaElement)
		if !seen {
			t.Fatalf("expected OnPasteCapture to fire")
		}
		if got := txa.Text(); got != "hello" {
			t.Fatalf("TextArea.Text() = %q, want %q", got, "hello")
		}
	})
}

func TestKitex_CaptureAndBubbleCoexistence_UpdateAndDetach(t *testing.T) {
	var log []string

	capture1 := func(ev *event.KeyEvent) {
		log = append(log, "capture-1")
		if ev.Code == key.KeyEnter {
			ev.PreventDefault()
		}
	}
	capture2 := func(ev *event.KeyEvent) {
		log = append(log, "capture-2")
		if ev.Code == key.KeyEnter {
			ev.PreventDefault()
		}
	}
	bubble1 := func(ev *event.KeyEvent) {
		log = append(log, "bubble-1")
	}

	h := kitextest.Render(t, kitex.TextArea(kitex.TextAreaProps{
		ID:               "txa",
		Value:            "a",
		OnKeyDownCapture: capture1,
		OnKeyDown:        bubble1,
	}))

	// 1. Both capture-1 and bubble-1 coexist and fire in order.
	h.KeyPress("enter")
	if len(log) != 2 || log[0] != "capture-1" || log[1] != "bubble-1" {
		t.Fatalf("step 1 log = %v, want [capture-1 bubble-1]", log)
	}

	// 2. Updating OnKeyDownCapture replaces capture-1 with capture-2 while keeping bubble-1.
	log = nil
	h.Rerender(kitex.TextArea(kitex.TextAreaProps{
		ID:               "txa",
		Value:            "a",
		OnKeyDownCapture: capture2,
		OnKeyDown:        bubble1,
	}))
	h.KeyPress("enter")
	if len(log) != 2 || log[0] != "capture-2" || log[1] != "bubble-1" {
		t.Fatalf("step 2 log = %v, want [capture-2 bubble-1]", log)
	}

	// 3. Clearing OnKeyDownCapture (nil) detaches capture without removing bubble-1,
	// and TextArea now inserts newline on Enter.
	log = nil
	h.Rerender(kitex.TextArea(kitex.TextAreaProps{
		ID:        "txa",
		Value:     "a",
		OnKeyDown: bubble1,
	}))
	h.KeyPress("enter")
	if len(log) != 1 || log[0] != "bubble-1" {
		t.Fatalf("step 3 log = %v, want [bubble-1]", log)
	}
	txa := h.GetNodeByID("txa").(*element.TextAreaElement)
	if got := txa.Text(); got != "a\n" {
		t.Fatalf("step 3 TextArea.Text() = %q, want %q", got, "a\\n")
	}

	// 4. Clearing OnKeyDown (nil) detaches bubble-1 as well.
	log = nil
	h.Rerender(kitex.TextArea(kitex.TextAreaProps{
		ID:    "txa",
		Value: "a\n",
	}))
	h.KeyPress("x")
	if len(log) != 0 {
		t.Fatalf("step 4 expected no callbacks after clearing both, got %v", log)
	}
}

func TestTextArea_And_Input_OnSelectionChange(t *testing.T) {
	t.Run("TextArea OnSelectionChange", func(t *testing.T) {
		var ranges [][2]int
		onSel := func(ev *event.SelectionChangeEvent) {
			ranges = append(ranges, [2]int{ev.Start, ev.End})
		}

		h := kitextest.Render(t, kitex.TextArea(kitex.TextAreaProps{
			ID:                "txa",
			Value:             "hi",
			OnSelectionChange: onSel,
		}))

		if len(ranges) != 0 {
			t.Fatalf("expected 0 selectionchange events on mount, got %v", ranges)
		}

		// Re-render with identical props should not spuriously emit.
		h.Rerender(kitex.TextArea(kitex.TextAreaProps{
			ID:                "txa",
			Value:             "hi",
			OnSelectionChange: onSel,
		}))
		if len(ranges) != 0 {
			t.Fatalf("expected 0 selectionchange events on no-op rerender, got %v", ranges)
		}

		h.Type("!")
		h.KeyPress("left", key.ModShift)
		want := [][2]int{{3, 3}, {3, 2}}
		if len(ranges) != len(want) {
			t.Fatalf("ranges = %v, want %v", ranges, want)
		}
		for i := range want {
			if ranges[i] != want[i] {
				t.Fatalf("ranges[%d] = %v, want %v", i, ranges[i], want[i])
			}
		}

		// SetSelectionRange works and deduplicates.
		ranges = nil
		txa := h.GetNodeByID("txa").(*element.TextAreaElement)
		txa.SetSelectionRange(0, 2)
		txa.SetSelectionRange(0, 2)
		if len(ranges) != 1 || ranges[0] != [2]int{0, 2} {
			t.Fatalf("after SetSelectionRange(0, 2): ranges = %v, want [[0 2]]", ranges)
		}
	})

	t.Run("Input OnSelectionChange", func(t *testing.T) {
		var ranges [][2]int

		h := kitextest.Render(t, kitex.Input(kitex.InputProps{
			ID:    "inp",
			Value: "",
			OnSelectionChange: func(ev *event.SelectionChangeEvent) {
				ranges = append(ranges, [2]int{ev.Start, ev.End})
			},
		}))

		if len(ranges) != 0 {
			t.Fatalf("expected 0 selectionchange events on mount, got %v", ranges)
		}

		h.Type("ab")
		h.KeyPress("left")
		h.KeyPress("left") // already at 0: no-op
		want := [][2]int{{1, 1}, {2, 2}, {1, 1}, {0, 0}}
		if len(ranges) != len(want) {
			t.Fatalf("ranges = %v, want %v", ranges, want)
		}
		for i := range want {
			if ranges[i] != want[i] {
				t.Fatalf("ranges[%d] = %v, want %v", i, ranges[i], want[i])
			}
		}
	})
}
