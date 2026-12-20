package text

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
)

type testOwner struct{ internaldom.ElementStorage }

func (h *testOwner) DispatchEvent(ev event.Event) bool {
	internaldom.Dispatch(nil, ev, []event.EventTarget{h})

	return !ev.DefaultPrevented()
}

func newTestEditor(value string) (*Controller, *testOwner, *internaldom.Document) {
	doc := internaldom.NewDocument()
	owner := &testOwner{}
	owner.ElementStorage = internaldom.NewElement(doc, "editor", owner)
	content := doc.CreateElement("content")

	editor := &Controller{}
	editor.Init(owner, content, NewBuffer(value), false, editor.UpdateSelectionRange)
	editor.WireTextControlEvents()

	return editor, owner, doc
}

func TestTypingReplacesShiftArrowSelection(t *testing.T) {
	editor, owner, _ := newTestEditor("a🌲")
	left := key.Key{Code: key.KeyLeft, Mod: key.ModShift}
	owner.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, left))
	if got := editor.SelectedText(); got != "🌲" {
		t.Fatalf("selected %q, want tree emoji", got)
	}
	owner.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: 'b', Text: "b"}))
	if got := editor.Buffer().Value(); got != "ab" {
		t.Errorf("buffer = %q, want ab", got)
	}
}

func TestClipboardEventsUseTheLocalSelection(t *testing.T) {
	editor, owner, _ := newTestEditor("blue sky")
	editor.SetSelectionRange(0, 4)
	copied := event.NewClipboardEvent(event.EventCopy, event.ClipboardCopy)
	owner.DispatchEvent(copied)
	if copied.Text() != "blue" || editor.Buffer().Value() != "blue sky" {
		t.Fatal("copy must preserve the selected text and buffer")
	}
	cut := event.NewClipboardEvent(event.EventCut, event.ClipboardCut)
	owner.DispatchEvent(cut)
	if cut.Text() != "blue" || editor.Buffer().Value() != " sky" {
		t.Fatal("cut must transfer and remove the selected text")
	}
	pasted := event.NewClipboardEvent(event.EventPaste, event.ClipboardPaste)
	pasted.SetText("night")
	HandleDefaultAction(editor, pasted)
	if got := editor.Buffer().Value(); got != "night sky" {
		t.Errorf("after paste: got %q, want night sky", got)
	}
}

type singleLineLayout struct {
	CaretLayout
	padding float32
}

func (v singleLineLayout) ViewportSize() geom.Size {
	return geom.Size{Width: 4 + v.padding, Height: 1}
}

func (v singleLineLayout) GetScrolledAbsoluteBounds(dom.Node) (geom.Rect, geom.Rect, bool) {
	box := geom.Rect{Size: v.ViewportSize()}
	return box, box, true
}

func TestCaretLineAffinity(t *testing.T) {
	for _, tc := range []struct {
		value string
		end   bool
	}{
		{"ab", true},
		{"界b", true},
		{"a\nb", false},
	} {
		editor, owner, _ := newTestEditor(tc.value)
		editor.isMultiline = true
		owner.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyLeft}))
		offset := len(tc.value) - 1
		if PrefersLineEnd(editor, offset) != tc.end || PrefersLineEnd(editor, 0) {
			t.Errorf("wrong affinity after moving left in %q", tc.value)
		}
		editor.SetSelectionRange(offset, offset)
		if PrefersLineEnd(editor, offset) {
			t.Errorf("explicit selection in %q should use next row", tc.value)
		}
	}
}

func TestCaretScrollIntoPadding(t *testing.T) {
	for _, padding := range []float32{1, 2, 3} {
		editor, owner, doc := newTestEditor("abcdef")
		services := domtest.NewStandaloneHost(doc, nil, nil)
		services.Geometry = singleLineLayout{padding: padding}
		internaldom.BindHost(doc, services)
		editor.RequestCaretScroll()
		editor.ScrollCursorIntoView()
		if x, y := owner.Scroll(); x != 3-padding || y != 0 {
			t.Errorf("padding %g: scroll (%g,%g), want (%g,0)", padding, x, y, 3-padding)
		}
	}
}

func (singleLineLayout) ContentRect(dom.Node) (geom.Rect, bool) {
	return geom.Rect{Size: geom.Size{Width: 4, Height: 1}}, true
}
func (v singleLineLayout) BoundingClientRect(n dom.Node) (geom.Rect, bool) {
	return v.ContentRect(n)
}
func (singleLineLayout) GetCaretPosition(_ dom.Node, offset int) (geom.Point, bool) {
	return geom.Point{X: float32(offset)}, true
}
func (singleLineLayout) MaxScroll(dom.Node) (float32, float32) { return 10, 0 }

func TestCaretScrollKeepsTheInsertionPointVisible(t *testing.T) {
	editor, owner, doc := newTestEditor("abcdef")
	services := domtest.NewStandaloneHost(doc, nil, nil)
	services.Geometry = singleLineLayout{}
	internaldom.BindHost(doc, services)
	editor.RequestCaretScroll()
	editor.ScrollCursorIntoView()
	if x, y := owner.Scroll(); x != 3 || y != 0 {
		t.Errorf("scroll = (%v,%v), want (3,0)", x, y)
	}
}

// inputRecord captures an input-family event and the buffer value seen when it fired.
type inputRecord struct {
	typ        event.EventType
	inputType  event.InputType
	data       string
	composing  bool
	cancelable bool
	bubbles    bool
	composed   bool
	trusted    bool
	eventValue string
	bufferNow  string
	ranges     int
}

// recordInputs listens for beforeinput and input on owner. When cancel is true
// every beforeinput is prevented.
func recordInputs(editor *Controller, owner *testOwner, cancel bool) *[]inputRecord {
	var log []inputRecord
	record := func(ev event.Event) {
		in := ev.(*event.InputEvent)
		log = append(log, inputRecord{
			typ:        in.Type(),
			inputType:  in.InputType,
			data:       in.Data,
			composing:  in.IsComposing,
			cancelable: in.Cancelable(),
			bubbles:    in.Bubbles(),
			composed:   in.Composed(),
			trusted:    in.IsTrusted(),
			eventValue: in.Value,
			bufferNow:  editor.Buffer().Value(),
			ranges:     len(in.GetTargetRanges()),
		})
		if cancel && in.Type() == event.EventBeforeInput {
			in.PreventDefault()
		}
	}
	owner.AddEventListener(event.EventBeforeInput, record)
	owner.AddEventListener(event.EventInput, record)

	return &log
}

type inputEditCase struct {
	name      string
	value     string
	multiline bool
	selection [2]int
	act       func(*Controller, *testOwner)
	inputType event.InputType
	data      string
	want      string
}

func keyDown(owner *testOwner, k key.Key) {
	owner.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, k))
}

func inputEditCases() []inputEditCase {
	return []inputEditCase{
		{
			name:      "insertText",
			value:     "ab",
			selection: [2]int{2, 2},
			act:       func(_ *Controller, o *testOwner) { keyDown(o, key.Key{Code: 'c', Text: "c"}) },
			inputType: event.InputInsertText,
			data:      "c",
			want:      "abc",
		},
		{
			name:      "insertLineBreak",
			value:     "ab",
			multiline: true,
			selection: [2]int{2, 2},
			act:       func(_ *Controller, o *testOwner) { keyDown(o, key.Key{Code: key.KeyEnter}) },
			inputType: event.InputInsertLineBreak,
			want:      "ab\n",
		},
		{
			name:      "deleteContentBackward",
			value:     "ab",
			selection: [2]int{2, 2},
			act:       func(_ *Controller, o *testOwner) { keyDown(o, key.Key{Code: key.KeyBackspace}) },
			inputType: event.InputDeleteContentBackward,
			want:      "a",
		},
		{
			name:      "deleteContentBackward selection",
			value:     "abc",
			selection: [2]int{1, 3},
			act:       func(_ *Controller, o *testOwner) { keyDown(o, key.Key{Code: key.KeyBackspace}) },
			inputType: event.InputDeleteContentBackward,
			want:      "a",
		},
		{
			name:      "deleteContentForward",
			value:     "ab",
			selection: [2]int{0, 0},
			act:       func(_ *Controller, o *testOwner) { keyDown(o, key.Key{Code: key.KeyDelete}) },
			inputType: event.InputDeleteContentForward,
			want:      "b",
		},
		{
			name:      "deleteWordBackward",
			value:     "foo bar",
			selection: [2]int{7, 7},
			act:       func(_ *Controller, o *testOwner) { keyDown(o, key.Key{Code: 'w', Mod: key.ModCtrl}) },
			inputType: event.InputDeleteWordBackward,
			want:      "foo ",
		},
		{
			name:      "deleteWordForward",
			value:     "foo bar",
			selection: [2]int{0, 0},
			act:       func(_ *Controller, o *testOwner) { keyDown(o, key.Key{Code: 'k', Mod: key.ModCtrl}) },
			inputType: event.InputDeleteWordForward,
			want:      " bar",
		},
		{
			name:      "insertFromPaste",
			value:     "blue sky",
			selection: [2]int{0, 4},
			act: func(c *Controller, _ *testOwner) {
				paste := event.NewClipboardEvent(event.EventPaste, event.ClipboardPaste)
				paste.SetText("night")
				HandleDefaultAction(c, paste)
			},
			inputType: event.InputInsertFromPaste,
			data:      "night",
			want:      "night sky",
		},
		{
			name:      "deleteByCut",
			value:     "blue sky",
			selection: [2]int{0, 4},
			act: func(_ *Controller, o *testOwner) {
				o.DispatchEvent(event.NewClipboardEvent(event.EventCut, event.ClipboardCut))
			},
			inputType: event.InputDeleteByCut,
			want:      " sky",
		},
	}
}

func newInputEditor(tc inputEditCase) (*Controller, *testOwner) {
	editor, owner, _ := newTestEditor(tc.value)
	editor.isMultiline = tc.multiline
	editor.SetSelectionRange(tc.selection[0], tc.selection[1])

	return editor, owner
}

func TestEditsFireBeforeInputThenInput(t *testing.T) {
	for _, tc := range inputEditCases() {
		t.Run(tc.name, func(t *testing.T) {
			editor, owner := newInputEditor(tc)
			log := recordInputs(editor, owner, false)
			var changes []string
			editor.SetChangeHandler(func(v string) { changes = append(changes, v) })

			tc.act(editor, owner)

			if len(*log) != 2 {
				t.Fatalf("got %d input events, want beforeinput then input: %+v", len(*log), *log)
			}
			before, after := (*log)[0], (*log)[1]
			wantBefore := inputRecord{
				typ:        event.EventBeforeInput,
				inputType:  tc.inputType,
				data:       tc.data,
				cancelable: true,
				bubbles:    true,
				composed:   true,
				trusted:    true,
				eventValue: tc.value,
				bufferNow:  tc.value,
			}
			if before != wantBefore {
				t.Errorf("beforeinput = %+v, want %+v", before, wantBefore)
			}
			wantAfter := inputRecord{
				typ:        event.EventInput,
				inputType:  tc.inputType,
				data:       tc.data,
				bubbles:    true,
				composed:   true,
				trusted:    true,
				eventValue: tc.want,
				bufferNow:  tc.want,
			}
			if after != wantAfter {
				t.Errorf("input = %+v, want %+v", after, wantAfter)
			}
			if got := editor.Buffer().Value(); got != tc.want {
				t.Errorf("value = %q, want %q", got, tc.want)
			}
			if len(changes) != 1 || changes[0] != tc.want {
				t.Errorf("change handler calls = %q, want [%q]", changes, tc.want)
			}
		})
	}
}

func TestCanceledBeforeInputAbortsTheEdit(t *testing.T) {
	for _, tc := range inputEditCases() {
		t.Run(tc.name, func(t *testing.T) {
			editor, owner := newInputEditor(tc)
			log := recordInputs(editor, owner, true)
			changed := false
			editor.SetChangeHandler(func(string) { changed = true })
			startOffset := editor.Buffer().ByteOffset()

			tc.act(editor, owner)

			if len(*log) != 1 || (*log)[0].typ != event.EventBeforeInput {
				t.Fatalf("events = %+v, want only the canceled beforeinput", *log)
			}
			if got := editor.Buffer().Value(); got != tc.value {
				t.Errorf("value = %q, want unchanged %q", got, tc.value)
			}
			start, end := editor.SelectionRange()
			if start != tc.selection[0] || end != tc.selection[1] {
				t.Errorf("selection = %d,%d, want %v", start, end, tc.selection)
			}
			if editor.Buffer().ByteOffset() != startOffset {
				t.Errorf("caret moved to %d, want %d", editor.Buffer().ByteOffset(), startOffset)
			}
			if changed {
				t.Error("change handler ran for a canceled edit")
			}
		})
	}
}

func TestDeletionAtBoundaryFiresNothing(t *testing.T) {
	for _, tc := range []struct {
		name string
		at   int
		code rune
	}{
		{name: "backspace at start", at: 0, code: key.KeyBackspace},
		{name: "delete at end", at: 2, code: key.KeyDelete},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor, owner, _ := newTestEditor("ab")
			editor.SetSelectionRange(tc.at, tc.at)
			log := recordInputs(editor, owner, false)

			keyDown(owner, key.Key{Code: tc.code})

			if len(*log) != 0 {
				t.Errorf("events = %+v, want none", *log)
			}
		})
	}
}

func TestCompositionBeforeInputCannotBeCanceled(t *testing.T) {
	editor, owner, _ := newTestEditor("abc")
	editor.SetSelectionRange(1, 2)
	log := recordInputs(editor, owner, true)

	update := event.NewCompositionEvent(event.EventCompositionUpdate, "にほん")
	update.Cursor = len("にほん")
	HandleDefaultAction(editor, update)

	if len(*log) != 2 {
		t.Fatalf("events = %+v, want beforeinput then input", *log)
	}
	before, after := (*log)[0], (*log)[1]
	if before.typ != event.EventBeforeInput || before.cancelable || !before.composing ||
		before.inputType != event.InputInsertCompositionText || before.data != "にほん" ||
		!before.trusted || before.bufferNow != "abc" {
		t.Errorf("beforeinput = %+v", before)
	}
	if after.typ != event.EventInput || after.cancelable || !after.composing ||
		after.inputType != event.InputInsertCompositionText || after.data != "にほん" ||
		after.eventValue != "abc" {
		t.Errorf("input = %+v", after)
	}
	if got := editor.PreeditText(); got != "にほん" {
		t.Errorf("preedit = %q, want the composed text despite PreventDefault", got)
	}

	editor.SetChangeHandler(func(string) { t.Error("change handler ran during composition") })
	HandleDefaultAction(editor, event.NewCompositionEvent(event.EventCompositionUpdate, "に"))
}

func TestCompositionCommitIsACancelableInsertCompositionText(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cancel bool
		want   string
	}{
		{name: "committed", want: "a日本c"},
		{name: "canceled", cancel: true, want: "abc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor, owner, _ := newTestEditor("abc")
			editor.SetSelectionRange(1, 2)
			HandleDefaultAction(editor, event.NewCompositionEvent(event.EventCompositionUpdate, "nihon"))
			log := recordInputs(editor, owner, tc.cancel)

			HandleDefaultAction(editor, event.NewCompositionEvent(event.EventCompositionEnd, "日本"))

			if len(*log) == 0 || (*log)[0].typ != event.EventBeforeInput ||
				(*log)[0].inputType != event.InputInsertCompositionText ||
				(*log)[0].data != "日本" || !(*log)[0].cancelable || (*log)[0].composing {
				t.Fatalf("events = %+v", *log)
			}
			if got := editor.Buffer().Value(); got != tc.want {
				t.Errorf("value = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSetValueNeverFiresInputEvents(t *testing.T) {
	editor, owner, _ := newTestEditor("abc")
	log := recordInputs(editor, owner, false)

	editor.ResetBuffer("changed")

	if len(*log) != 0 {
		t.Errorf("events = %+v, want none", *log)
	}
}
