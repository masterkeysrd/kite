package text

import (
	"slices"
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

func TestEditableClipboardUsesTheLocalSelection(t *testing.T) {
	editor, owner, _ := newTestEditor("blue sky")
	editor.SetSelectionRange(0, 4)
	hooks := internaldom.EditableClipboardOf(owner)
	if hooks == nil {
		t.Fatal("controller did not register editable clipboard hooks")
	}

	if !hooks.CanEdit() || !hooks.CanCopy() || hooks.SelectedText() != "blue" {
		t.Fatalf(
			"hooks = edit %v copy %v text %q",
			hooks.CanEdit(), hooks.CanCopy(), hooks.SelectedText(),
		)
	}
	if editor.Buffer().Value() != "blue sky" {
		t.Fatal("reading the selection must preserve the buffer")
	}

	if got := hooks.CutSelection(); got != "blue" || editor.Buffer().Value() != " sky" {
		t.Fatalf("cut = %q, buffer %q; want blue removed", got, editor.Buffer().Value())
	}

	hooks.PasteText("night")
	if got := editor.Buffer().Value(); got != "night sky" {
		t.Errorf("after paste: got %q, want night sky", got)
	}
}

func TestClipboardEventsNeverEditTheControl(t *testing.T) {
	for _, typ := range []event.EventType{event.EventCopy, event.EventCut, event.EventPaste} {
		t.Run(string(typ), func(t *testing.T) {
			editor, owner, _ := newTestEditor("blue sky")
			editor.SetSelectionRange(0, 4)

			ev := event.NewClipboardEvent(typ, event.ClipboardEventInit{Cancelable: true})
			ev.ClipboardData().SetData("text/plain", "kept")
			owner.DispatchEvent(ev)
			HandleDefaultAction(editor, ev)

			if ev.DefaultPrevented() {
				t.Error("the control must never prevent a clipboard event")
			}
			if got := ev.ClipboardData().GetData("text/plain"); got != "kept" {
				t.Errorf("clipboardData = %q, want it untouched", got)
			}
			if got := editor.Buffer().Value(); got != "blue sky" {
				t.Errorf("buffer = %q, want it untouched", got)
			}
		})
	}
}

func TestEditableClipboardMaskedAndCanceled(t *testing.T) {
	t.Run("masked", func(t *testing.T) {
		editor, owner, _ := newTestEditor("secret")
		editor.isMaskedFn = func() bool { return true }
		editor.SetSelectionRange(0, 6)
		hooks := internaldom.EditableClipboardOf(owner)

		if hooks.CanCopy() || hooks.SelectedText() != "" || hooks.CutSelection() != "" {
			t.Error("a masked control must not reveal or cut its text")
		}
		if got := editor.Buffer().Value(); got != "secret" {
			t.Errorf("buffer = %q, want it untouched", got)
		}

		hooks.PasteText("123")
		if got := editor.Buffer().Value(); got != "123" {
			t.Errorf("paste into masked control = %q, want 123", got)
		}
	})

	t.Run("canceled beforeinput", func(t *testing.T) {
		editor, owner, _ := newTestEditor("blue sky")
		editor.SetSelectionRange(0, 4)
		owner.AddEventListener(event.EventBeforeInput, func(e event.Event) { e.PreventDefault() })
		hooks := internaldom.EditableClipboardOf(owner)

		if got := hooks.CutSelection(); got != "" {
			t.Errorf("CutSelection() = %q, want empty when canceled", got)
		}

		hooks.PasteText("night")
		if got := editor.Buffer().Value(); got != "blue sky" {
			t.Errorf("buffer = %q, want it untouched", got)
		}
	})
}

func TestEditableClipboardPasteLineBreaks(t *testing.T) {
	for _, tc := range []struct {
		name      string
		multiline bool
		paste     string
		want      string
	}{
		{name: "single line drops breaks", paste: "a\r\nb\nc\rd", want: "abcd"},
		{
			name:      "multi line keeps lines",
			multiline: true,
			paste:     "a\r\nb\rc\nd",
			want:      "a\nb\nc\nd",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor, owner, _ := newTestEditor("")
			editor.isMultiline = tc.multiline

			internaldom.EditableClipboardOf(owner).PasteText(tc.paste)

			if got := editor.Buffer().Value(); got != tc.want {
				t.Errorf("value = %q, want %q", got, tc.want)
			}
		})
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
		layout := singleLineLayout{padding: padding}
		services := domtest.NewStandaloneHost(doc, nil, nil)
		services.LayoutSource = layout
		services.TextGeometry = layout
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
	layout := singleLineLayout{}
	services := domtest.NewStandaloneHost(doc, nil, nil)
	services.LayoutSource = layout
	services.TextGeometry = layout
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
			act: func(_ *Controller, o *testOwner) {
				internaldom.EditableClipboardOf(o).PasteText("night")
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
				internaldom.EditableClipboardOf(o).CutSelection()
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

	update := newCompositionEvent(event.EventCompositionUpdate, "にほん")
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
	HandleDefaultAction(editor, newCompositionEvent(event.EventCompositionUpdate, "に"))
}

// sessionRecord captures one event of an input method session and the
// committed value the control reported when it fired.
type sessionRecord struct {
	typ        event.EventType
	inputType  event.InputType
	data       string
	value      string
	composing  bool
	cancelable bool
}

// recordSession listens for every composition and input-family event on owner.
func recordSession(editor *Controller, owner *testOwner) *[]sessionRecord {
	var log []sessionRecord
	for _, typ := range []event.EventType{
		event.EventCompositionStart,
		event.EventCompositionUpdate,
		event.EventCompositionEnd,
		event.EventBeforeInput,
		event.EventInput,
	} {
		owner.AddEventListener(typ, func(ev event.Event) {
			rec := sessionRecord{
				typ:        ev.Type(),
				value:      editor.CommittedValue(),
				cancelable: ev.Cancelable(),
			}
			switch v := ev.(type) {
			case *event.CompositionEvent:
				rec.data = v.Data
			case *event.InputEvent:
				rec.data, rec.inputType, rec.composing = v.Data, v.InputType, v.IsComposing
			}
			log = append(log, rec)
		})
	}

	return &log
}

// sendComposition dispatches an input method event the way a host does: the
// target finishes the session before compositionend, and default actions run
// after dispatch.
func sendComposition(
	editor *Controller,
	owner *testOwner,
	typ event.EventType,
	data string,
) *event.CompositionEvent {
	ev := newCompositionEvent(typ, data)
	if typ == event.EventCompositionUpdate {
		ev.Cursor = len(data)
	}
	if typ == event.EventCompositionEnd {
		internaldom.FinishComposition(owner, data)
	}

	owner.DispatchEvent(ev)
	HandleDefaultAction(editor, ev)

	return ev
}

func sessionTypes(log []sessionRecord) []event.EventType {
	types := make([]event.EventType, len(log))
	for i, rec := range log {
		types[i] = rec.typ
	}

	return types
}

func TestCompositionEventOrder(t *testing.T) {
	const (
		start  = event.EventCompositionStart
		update = event.EventCompositionUpdate
		end    = event.EventCompositionEnd
		before = event.EventBeforeInput
		input  = event.EventInput
	)

	for _, tc := range []struct {
		name      string
		commit    string
		wantValue string
		wantOrder []event.EventType
	}{
		{
			name:      "commit",
			commit:    "日本",
			wantValue: "a日本c",
			wantOrder: []event.EventType{start, update, before, input, before, input, end},
		},
		{
			name:      "cancel restores the selection",
			wantValue: "abc",
			wantOrder: []event.EventType{start, update, before, input, before, input, end},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor, owner, _ := newTestEditor("abc")
			editor.SetSelectionRange(1, 2)
			log := recordSession(editor, owner)
			changes := 0
			editor.SetChangeHandler(func(string) { changes++ })

			sendComposition(editor, owner, start, "")
			sendComposition(editor, owner, update, "nihon")
			sendComposition(editor, owner, end, tc.commit)

			if got := sessionTypes(*log); !slices.Equal(got, tc.wantOrder) {
				t.Fatalf("order = %v, want %v", got, tc.wantOrder)
			}
			checkSessionLog(t, *log, tc.commit, tc.wantValue)
			if got := editor.Buffer().Value(); got != tc.wantValue {
				t.Errorf("value = %q, want %q", got, tc.wantValue)
			}
			if a, b := editor.SelectionRange(); tc.commit == "" && (a != 1 || b != 2) {
				t.Errorf("selection = %d:%d, want 1:2", a, b)
			}
			wantChanges := 0
			if tc.commit != "" {
				wantChanges = 1
			}
			if changes != wantChanges {
				t.Errorf("change handler ran %d times, want %d", changes, wantChanges)
			}
		})
	}
}

// checkSessionLog verifies the payload and flags of the seven events of a
// session that selected "b" and composed "nihon" before ending.
func checkSessionLog(t *testing.T, log []sessionRecord, commit, wantValue string) {
	t.Helper()

	if log[0].data != "" || log[0].value != "abc" {
		t.Errorf("compositionstart = %+v", log[0])
	}
	if !log[0].cancelable || log[1].cancelable || log[6].cancelable {
		t.Errorf("cancelable: start %v update %v end %v",
			log[0].cancelable, log[1].cancelable, log[6].cancelable)
	}
	if log[1].data != "nihon" {
		t.Errorf("compositionupdate data = %q", log[1].data)
	}
	for i, wantData := range map[int]string{2: "nihon", 3: "nihon", 4: commit, 5: commit} {
		rec := log[i]
		if rec.inputType != event.InputInsertCompositionText || !rec.composing ||
			rec.cancelable || rec.data != wantData {
			t.Errorf("event %d = %+v, want composing %q", i, rec, wantData)
		}
	}
	if log[4].value != "abc" || log[5].value != wantValue {
		t.Errorf("commit values: beforeinput %q input %q", log[4].value, log[5].value)
	}
	if log[6].data != commit || log[6].value != wantValue {
		t.Errorf("compositionend = %+v, want data %q value %q", log[6], commit, wantValue)
	}
}

func TestCompositionStartCarriesSelectedText(t *testing.T) {
	editor, owner, _ := newTestEditor("abc")
	editor.SetSelectionRange(1, 3)

	start := newCompositionEvent(event.EventCompositionStart, editor.SelectedText())
	owner.DispatchEvent(start)
	HandleDefaultAction(editor, start)

	if start.Data != "bc" {
		t.Errorf("start data = %q, want bc", start.Data)
	}
	if got := editor.Buffer().Value(); got != "abc" || editor.PreeditText() != "" {
		t.Errorf("start edited the buffer: value %q preedit %q", got, editor.PreeditText())
	}
}

func TestCompositionStartDoesNotEdit(t *testing.T) {
	editor, owner, _ := newTestEditor("abc")
	editor.SetSelectionRange(1, 2)
	log := recordInputs(editor, owner, false)

	sendComposition(editor, owner, event.EventCompositionStart, "b")

	if len(*log) != 0 {
		t.Errorf("events = %+v, want no beforeinput or input", *log)
	}
	if a, b := editor.SelectionRange(); a != 1 || b != 2 || editor.Buffer().Value() != "abc" {
		t.Errorf("selection %d:%d value %q", a, b, editor.Buffer().Value())
	}
}

func TestCompositionStartPreventDefaultCancelsSession(t *testing.T) {
	editor, owner, _ := newTestEditor("abc")
	editor.SetSelectionRange(1, 2)
	log := recordSession(editor, owner)
	owner.AddEventListener(event.EventCompositionStart, func(ev event.Event) {
		ev.PreventDefault()
	})

	start := sendComposition(editor, owner, event.EventCompositionStart, "b")
	sendComposition(editor, owner, event.EventCompositionEnd, "日本")

	if !start.DefaultPrevented() {
		t.Fatal("compositionstart must be cancelable")
	}
	if got := sessionTypes(*log); !slices.Equal(got, []event.EventType{
		event.EventCompositionStart, event.EventCompositionEnd,
	}) {
		t.Errorf("events = %v, want only the canceled start and the end", got)
	}
	if got := editor.Buffer().Value(); got != "abc" {
		t.Errorf("value = %q, want the prevented session to leave abc", got)
	}
}

func TestCompositionAbort(t *testing.T) {
	for _, tc := range []struct {
		name      string
		interrupt func(*Controller, *testOwner)
		wantTail  []event.EventType
		wantValue string
	}{
		{
			name: "blur",
			interrupt: func(_ *Controller, o *testOwner) {
				o.DispatchEvent(event.New(event.EventBlur, event.Init{}))
			},
			wantValue: "abc",
		},
		{
			name: "paste",
			interrupt: func(_ *Controller, o *testOwner) {
				internaldom.EditableClipboardOf(o).PasteText("X")
			},
			wantTail:  []event.EventType{event.EventBeforeInput, event.EventInput},
			wantValue: "aXc",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor, owner, _ := newTestEditor("abc")
			editor.SetSelectionRange(1, 2)
			log := recordSession(editor, owner)

			sendComposition(editor, owner, event.EventCompositionStart, "b")
			sendComposition(editor, owner, event.EventCompositionUpdate, "nihon")
			tc.interrupt(editor, owner)

			want := []event.EventType{
				event.EventCompositionStart, event.EventCompositionUpdate,
				event.EventBeforeInput, event.EventInput,
				event.EventBeforeInput, event.EventInput,
				event.EventCompositionEnd,
			}
			want = append(want, tc.wantTail...)
			if got := sessionTypes(*log); !slices.Equal(got, want) {
				t.Fatalf("events = %v, want %v", got, want)
			}

			end := (*log)[6]
			if end.data != "" || end.value != "abc" || end.cancelable {
				t.Errorf("compositionend = %+v, want empty data and the restored abc", end)
			}
			if got := editor.Buffer().Value(); got != tc.wantValue {
				t.Errorf("value = %q, want %q", got, tc.wantValue)
			}
			if got := editor.PreeditText(); got != "" {
				t.Errorf("preedit = %q after the session ended", got)
			}
		})
	}
}

func TestCompositionAbortWithoutPreeditOnlyEnds(t *testing.T) {
	editor, owner, _ := newTestEditor("abc")
	log := recordSession(editor, owner)

	sendComposition(editor, owner, event.EventCompositionStart, "")
	owner.DispatchEvent(event.New(event.EventBlur, event.Init{}))

	want := []event.EventType{event.EventCompositionStart, event.EventCompositionEnd}
	if got := sessionTypes(*log); !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

func TestFinishCompositionWithoutSessionIsIgnored(t *testing.T) {
	editor, owner, _ := newTestEditor("abc")
	log := recordSession(editor, owner)

	internaldom.FinishComposition(owner, "日本")

	if got := editor.Buffer().Value(); got != "abc" || len(*log) != 0 {
		t.Errorf("value %q events %v, want no effect", got, *log)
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
