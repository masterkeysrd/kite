package term_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

func TestTextArea_OnKeyDownCapture_InterceptsEnter(t *testing.T) {
	t.Run("PreventDefault suppresses newline while keeping bubble", func(t *testing.T) {
		var order []string
		submitted := false

		h := uitest.Render(t, ui.Box(ui.BoxProps{
			OnKeyDown: func(ev *event.KeyEvent) {
				order = append(order, "parent-bubble")
				if ev.Code == key.KeyEnter && ev.DefaultPrevented() {
					submitted = true
				}
			},
		}, ui.TextArea(ui.TextAreaProps{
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
		})), termtest.Config{})

		h.Press("enter")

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

	t.Run("StopImmediatePropagation suppresses TextArea default and bubble listeners", func(t *testing.T) {
		bubbleCalled := false

		h := uitest.Render(t, ui.TextArea(ui.TextAreaProps{
			ID:    "composer",
			Value: "hello",
			OnKeyDownCapture: func(ev *event.KeyEvent) {
				if ev.Code == key.KeyEnter {
					ev.StopImmediatePropagation()
				}
			},
			OnKeyDown: func(ev *event.KeyEvent) {
				bubbleCalled = true
			},
		}), termtest.Config{})

		h.Press("enter")

		txa := h.GetNodeByID("composer").(*element.TextAreaElement)
		if got := txa.Text(); got != "hello" {
			t.Fatalf("TextArea.Text() = %q, want %q", got, "hello")
		}
		if bubbleCalled {
			t.Fatalf("expected bubble OnKeyDown not to fire after StopImmediatePropagation")
		}
	})
}

func TestTextControl_OnPasteCapture_InterceptsPaste(t *testing.T) {
	t.Run("TextArea OnPasteCapture PreventDefault blocks text insertion", func(t *testing.T) {
		var captured string
		var order []string

		h := uitest.Render(t, ui.TextArea(ui.TextAreaProps{
			ID:    "txa",
			Value: "prefix:",
			OnPasteCapture: func(ev *event.ClipboardEvent) {
				order = append(order, "capture")
				captured = ev.ClipboardData().GetData("text/plain")
				ev.PreventDefault()
			},
			OnPaste: func(ev *event.ClipboardEvent) {
				order = append(order, "bubble")
			},
		}), termtest.Config{})

		h.Env.ProcessRawEvent(&backend.RawPasteEvent{Text: "secret"})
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

		h := uitest.Render(t, ui.Input(ui.InputProps{
			ID:    "inp",
			Value: "init",
			OnPasteCapture: func(ev *event.ClipboardEvent) {
				captured = ev.ClipboardData().GetData("text/plain")
				ev.PreventDefault()
			},
		}), termtest.Config{})

		h.Env.ProcessRawEvent(&backend.RawPasteEvent{Text: "more"})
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

		h := uitest.Render(t, ui.TextArea(ui.TextAreaProps{
			ID:    "txa",
			Value: "",
			OnPasteCapture: func(ev *event.ClipboardEvent) {
				seen = true
			},
		}), termtest.Config{})

		h.Env.ProcessRawEvent(&backend.RawPasteEvent{Text: "hello"})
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

	h := uitest.Render(t, ui.TextArea(ui.TextAreaProps{
		ID:               "txa",
		Value:            "a",
		OnKeyDownCapture: capture1,
		OnKeyDown:        bubble1,
	}), termtest.Config{})

	// 1. Both capture-1 and bubble-1 coexist and fire in order.
	h.Press("enter")
	if len(log) != 2 || log[0] != "capture-1" || log[1] != "bubble-1" {
		t.Fatalf("step 1 log = %v, want [capture-1 bubble-1]", log)
	}

	// 2. Updating OnKeyDownCapture replaces capture-1 with capture-2 while keeping bubble-1.
	log = nil
	h.Rerender(ui.TextArea(ui.TextAreaProps{
		ID:               "txa",
		Value:            "a",
		OnKeyDownCapture: capture2,
		OnKeyDown:        bubble1,
	}))
	h.Press("enter")
	if len(log) != 2 || log[0] != "capture-2" || log[1] != "bubble-1" {
		t.Fatalf("step 2 log = %v, want [capture-2 bubble-1]", log)
	}

	// 3. Clearing OnKeyDownCapture (nil) detaches capture without removing bubble-1,
	// and TextArea now inserts newline on Enter.
	log = nil
	h.Rerender(ui.TextArea(ui.TextAreaProps{
		ID:        "txa",
		Value:     "a",
		OnKeyDown: bubble1,
	}))
	h.Press("enter")
	if len(log) != 1 || log[0] != "bubble-1" {
		t.Fatalf("step 3 log = %v, want [bubble-1]", log)
	}
	txa := h.GetNodeByID("txa").(*element.TextAreaElement)
	if got := txa.Text(); got != "a\n" {
		t.Fatalf("step 3 TextArea.Text() = %q, want %q", got, "a\\n")
	}

	// 4. Clearing OnKeyDown (nil) detaches bubble-1 as well.
	log = nil
	h.Rerender(ui.TextArea(ui.TextAreaProps{
		ID:    "txa",
		Value: "a\n",
	}))
	h.Press("x")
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

		h := uitest.Render(t, ui.TextArea(ui.TextAreaProps{
			ID:                "txa",
			Value:             "hi",
			OnSelectionChange: onSel,
		}), termtest.Config{})

		if len(ranges) != 0 {
			t.Fatalf("expected 0 selectionchange events on mount, got %v", ranges)
		}

		// Re-render with identical props should not spuriously emit.
		h.Rerender(ui.TextArea(ui.TextAreaProps{
			ID:                "txa",
			Value:             "hi",
			OnSelectionChange: onSel,
		}))
		if len(ranges) != 0 {
			t.Fatalf("expected 0 selectionchange events on no-op rerender, got %v", ranges)
		}

		h.Type("!")
		h.Press("left", key.ModShift)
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

		h := uitest.Render(t, ui.Input(ui.InputProps{
			ID:    "inp",
			Value: "",
			OnSelectionChange: func(ev *event.SelectionChangeEvent) {
				ranges = append(ranges, [2]int{ev.Start, ev.End})
			},
		}), termtest.Config{})

		if len(ranges) != 0 {
			t.Fatalf("expected 0 selectionchange events on mount, got %v", ranges)
		}

		h.Type("ab")
		h.Press("left")
		h.Press("left") // already at 0: no-op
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

// newClipboardEvent returns an untrusted bubbling clipboard event carrying text.
func newClipboardEvent(typ event.EventType, text string) *event.ClipboardEvent {
	ev := event.NewClipboardEvent(typ, event.ClipboardEventInit{Bubbles: true})
	ev.ClipboardData().SetData("text/plain", text)

	return ev
}

func clipboardText(e *event.ClipboardEvent) string {
	return e.ClipboardData().GetData("text/plain")
}

func TestElementProps_NewEventListeners(t *testing.T) {
	doc := term.NewDocument()
	container := element.NewBox(doc)

	var (
		pastedText string
		copiedText string
		cutText    string
		focusIn    int
		focusOut   int
	)

	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(ui.Box(ui.BoxProps{
		OnPaste:    func(e *event.ClipboardEvent) { pastedText = clipboardText(e) },
		OnCopy:     func(e *event.ClipboardEvent) { copiedText = clipboardText(e) },
		OnCut:      func(e *event.ClipboardEvent) { cutText = clipboardText(e) },
		OnFocusIn:  func(e *event.FocusEvent) { focusIn++ },
		OnFocusOut: func(e *event.FocusEvent) { focusOut++ },
	}))

	box := container.FirstChild().(element.Element)

	pasteEv := newClipboardEvent(event.EventPaste, "pasted")
	internaldom.Dispatch(
		nil,
		pasteEv,
		[]event.EventTarget{box},
	)

	copyEv := newClipboardEvent(event.EventCopy, "copied")
	internaldom.Dispatch(
		nil,
		copyEv,
		[]event.EventTarget{box},
	)

	cutEv := newClipboardEvent(event.EventCut, "cut")
	internaldom.Dispatch(
		nil,
		cutEv,
		[]event.EventTarget{box},
	)

	internaldom.Dispatch(
		nil,
		event.NewFocusEvent(event.EventFocusIn, nil),
		[]event.EventTarget{box},
	)
	internaldom.Dispatch(
		nil,
		event.NewFocusEvent(event.EventFocusOut, nil),
		[]event.EventTarget{box},
	)

	if pastedText != "pasted" || copiedText != "copied" || cutText != "cut" {
		t.Errorf("clipboard events mismatch: paste=%q copy=%q cut=%q", pastedText, copiedText, cutText)
	}
	if focusIn != 1 || focusOut != 1 {
		t.Errorf("focusin/focusout counts mismatch: in=%d out=%d", focusIn, focusOut)
	}

	// Clearing listeners unsubscribes cleanly.
	root.Render(ui.Box(ui.BoxProps{}))
	internaldom.Dispatch(
		nil,
		event.NewFocusEvent(event.EventFocusIn, nil),
		[]event.EventTarget{box},
	)
	if focusIn != 1 {
		t.Errorf("expected OnFocusIn to be unsubscribed after clearing, got %d", focusIn)
	}
}

func TestTagStyle(t *testing.T) {
	doc := term.NewDocument()
	s := style.S().Padding(1, 2).Bold(true)

	t.Run("ContainerTag.Style", func(t *testing.T) {
		cases := []struct {
			name    string
			node    kitex.Node
			tagName string
			hasKids bool
		}{
			{"Box.Style", ui.Box.Style(s, kitex.Text("hello")), "box", true},
			{"Span.Style", ui.Span.Style(s, kitex.Text("world")), "span", true},
			{"Button.Style", ui.Button.Style(s, kitex.Text("ok")), "button", true},
			{"TD.Style", ui.TD.Style(s, kitex.Text("cell")), "td", true},
			{"Form.Style", ui.Form.Style(s, kitex.Text("field")), "form", true},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if tc.node.TagName() != tc.tagName {
					t.Fatalf("TagName() = %q, want %q", tc.node.TagName(), tc.tagName)
				}
				if tc.hasKids && len(tc.node.Children()) != 1 {
					t.Fatalf("len(Children()) = %d, want 1", len(tc.node.Children()))
				}
				reals := mountedChildren(t, tc.node, doc)
				if len(reals) != 1 {
					t.Fatalf("len(Instantiate) = %d, want 1", len(reals))
				}
				el, ok := reals[0].(element.Element)
				if !ok {
					t.Fatalf("expected element.Element, got %T", reals[0])
				}
				if !el.RawStyle().Equal(s) {
					t.Errorf("RawStyle() = %+v, want %+v", el.RawStyle(), s)
				}
			})
		}
	})

	t.Run("LeafTag.Style", func(t *testing.T) {
		cases := []struct {
			name    string
			node    kitex.Node
			tagName string
		}{
			{"Input.Style", ui.Input.Style(s), "input"},
			{"Br.Style", ui.Br.Style(s), "br"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if tc.node.TagName() != tc.tagName {
					t.Fatalf("TagName() = %q, want %q", tc.node.TagName(), tc.tagName)
				}
				if len(tc.node.Children()) != 0 {
					t.Fatalf("len(Children()) = %d, want 0", len(tc.node.Children()))
				}
				reals := mountedChildren(t, tc.node, doc)
				if len(reals) != 1 {
					t.Fatalf("len(Instantiate) = %d, want 1", len(reals))
				}
				el, ok := reals[0].(element.Element)
				if !ok {
					t.Fatalf("expected element.Element, got %T", reals[0])
				}
				if !el.RawStyle().Equal(s) {
					t.Errorf("RawStyle() = %+v, want %+v", el.RawStyle(), s)
				}
			})
		}
	})
}
