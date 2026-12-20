package runtime

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/composition"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

type compositionField interface {
	element.TextControl
	SetSelectionRange(int, int)
	Value() any
}

type compositionCase struct {
	name         string
	field        compositionField
	commit, want string
}

// compositionStep is one composition or input event with the field value the
// listener read while it ran.
type compositionStep struct {
	typ        event.EventType
	data       string
	value      string
	composing  bool
	cancelable bool
}

// recordComposition lists every composition, beforeinput and input event on
// field in dispatch order.
func recordComposition(field compositionField) *[]compositionStep {
	var steps []compositionStep
	for _, typ := range []event.EventType{
		event.EventCompositionStart,
		event.EventCompositionUpdate,
		event.EventCompositionEnd,
		event.EventBeforeInput,
		event.EventInput,
	} {
		field.AddEventListener(typ, func(ev event.Event) {
			value, _ := field.Value().(string)
			step := compositionStep{typ: ev.Type(), value: value, cancelable: ev.Cancelable()}
			switch v := ev.(type) {
			case *event.CompositionEvent:
				step.data = v.Data
			case *event.InputEvent:
				step.data, step.composing = v.Data, v.IsComposing
			}
			steps = append(steps, step)
		})
	}

	return &steps
}

func TestComposition(t *testing.T) {
	for _, tc := range []compositionCase{
		{"input", element.TextInput("abc"), "日本", "a日本c"},
		{"area", element.TextArea("abc"), "日本", "a日本c"},
		{"cancel input", element.TextInput("abc"), "", "abc"},
		{"cancel area", element.TextArea("abc"), "", "abc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkCompositionCase(t, tc)
		})
	}
}

func checkCompositionCase(t *testing.T, tc compositionCase) {
	e := New(Options{Width: 360, Height: 180, ScaleFactor: 1})
	rec := new(gputest.Recorder)
	e.Bind(rec)
	t.Cleanup(e.Close)
	field := tc.field
	e.Mount(element.Box(field, element.TextInput("next")))
	field.Focus()
	field.SetSelectionRange(1, 2)

	var inputs, composingInputs, pastes, shortcuts, keys int
	steps := recordComposition(field)
	field.AddEventListener(event.EventInput, func(ev event.Event) {
		if in, ok := ev.(*event.InputEvent); ok && in.IsComposing {
			composingInputs++

			return
		}
		inputs++
	})
	field.AddEventListener(event.EventPaste, func(event.Event) { pastes++ })
	field.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		if k, ok := ev.(*event.KeyEvent); ok && k.IsComposing {
			keys++
		}
	})

	e.SetAppMenu(menu.New(menu.Item{
		ID: "save", Label: "Save", Shortcut: "ctrl+s", OnClick: func() { shortcuts++ },
	}))
	e.HandleBackendInput(&backend.RawCompositionEvent{Phase: backend.CompositionStart})
	e.StepFrame()

	before, active := e.IMECaretRect()
	e.HandleBackendInput(&backend.RawCompositionEvent{
		Phase: backend.CompositionUpdate, Preedit: "nihon", Cursor: 2,
		Clauses: []composition.Clause{{Start: 2, End: 5, Kind: composition.ClauseTarget}},
	})
	e.StepFrame()

	after, stillActive := e.IMECaretRect()
	moved := after.Origin.X > before.Origin.X
	if !active || !stillActive || !moved || field.CaretOffset() != 3 {
		t.Errorf("IME cursor: %+v -> %+v, offset %d", before, after, field.CaretOffset())
	}

	checkPreeditUnderlines(t, rec)

	for _, k := range []key.Key{
		{Code: key.KeyTab}, {Code: 's', Mod: key.ModCtrl}, {Code: 'v', Mod: key.ModCtrl},
		{Code: 'x', Text: "x"},
	} {
		e.HandleBackendInput(&backend.RawKeyEvent{Key: k, IsComposing: true})
	}
	if keys != 4 || shortcuts != 0 || e.FocusedTarget() != field {
		t.Fatalf("keys %d shortcuts %d focused %T", keys, shortcuts, e.FocusedTarget())
	}
	if field.Value() != "abc" || inputs != 0 || composingInputs != 1 {
		t.Errorf("preedit value %v, inputs %d, composing %d", field.Value(), inputs, composingInputs)
	}
	e.HandleBackendInput(&backend.RawCompositionEvent{
		Phase: backend.CompositionEnd, Commit: tc.commit,
	})
	if field.Value() != tc.want || inputs != 0 || composingInputs != 2 || pastes != 0 {
		t.Errorf("value %v, inputs %d, composing %d, pastes %d",
			field.Value(), inputs, composingInputs, pastes)
	}
	if a, b := field.SelectionRange(); tc.commit == "" && (a != 1 || b != 2) {
		t.Errorf("cancel restored selection %d:%d", a, b)
	}

	checkCompositionSteps(t, *steps, tc)
}

// checkCompositionSteps asserts the W3C order of a session that selected "b"
// and composed "nihon": the commit reports a non-cancelable InsertCompositionText
// edit before compositionend, which already sees the final value.
func checkCompositionSteps(t *testing.T, steps []compositionStep, tc compositionCase) {
	t.Helper()

	const (
		start  = event.EventCompositionStart
		update = event.EventCompositionUpdate
		end    = event.EventCompositionEnd
		before = event.EventBeforeInput
		input  = event.EventInput
	)

	want := []compositionStep{
		{typ: start, data: "b", value: "abc", cancelable: true},
		{typ: update, data: "nihon", value: "abc"},
		{typ: before, data: "nihon", value: "abc", composing: true},
		{typ: input, data: "nihon", value: "abc", composing: true},
		{typ: before, data: tc.commit, value: "abc", composing: true},
		{typ: input, data: tc.commit, value: tc.want, composing: true},
		{typ: end, data: tc.commit, value: tc.want},
	}
	if len(steps) != len(want) {
		t.Fatalf("events = %+v, want %d in W3C order", steps, len(want))
	}
	for i := range want {
		if steps[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, steps[i], want[i])
		}
	}
}

func TestCompositionStartPreventDefault(t *testing.T) {
	e := New(Options{Width: 360, Height: 180, ScaleFactor: 1})
	e.Bind(new(gputest.Recorder))
	t.Cleanup(e.Close)
	field := element.TextInput("abc")
	e.Mount(field)
	field.Focus()
	field.SetSelectionRange(1, 2)
	steps := recordComposition(field)
	field.AddEventListener(event.EventCompositionStart, func(ev event.Event) {
		ev.PreventDefault()
	})
	var composingKeys, keys int
	field.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		keys++
		if k, ok := ev.(*event.KeyEvent); ok && k.IsComposing {
			composingKeys++
		}
	})

	e.HandleBackendInput(&backend.RawCompositionEvent{Phase: backend.CompositionStart})
	e.HandleBackendInput(&backend.RawCompositionEvent{
		Phase: backend.CompositionUpdate, Preedit: "nihon", Cursor: 2,
	})
	e.HandleBackendInput(&backend.RawKeyEvent{Key: key.Key{Code: key.KeyLeft}})
	e.HandleBackendInput(&backend.RawCompositionEvent{
		Phase: backend.CompositionEnd, Commit: "日本",
	})

	if len(*steps) != 1 || (*steps)[0].typ != event.EventCompositionStart {
		t.Errorf("events = %+v, want only the prevented compositionstart", *steps)
	}
	if field.Value() != "abc" || field.PreeditText() != "" {
		t.Errorf("value %v preedit %q, want the prevented session to leave abc",
			field.Value(), field.PreeditText())
	}
	if keys != 1 || composingKeys != 0 {
		t.Errorf(
			"keys %d composing %d, want IsComposing cleared by the cancel",
			keys,
			composingKeys,
		)
	}

	e.HandleBackendInput(&backend.RawCompositionEvent{Phase: backend.CompositionStart})
	if len(*steps) != 2 {
		t.Errorf("events = %+v, want a new session to start again", *steps)
	}
}

func TestCompositionElementBlur(t *testing.T) {
	e := New(Options{Width: 360, Height: 180, ScaleFactor: 1})
	e.Bind(new(gputest.Recorder))
	t.Cleanup(e.Close)
	field, other := element.TextInput("abc"), element.TextInput("next")
	e.Mount(element.Box(field, other))
	field.Focus()
	field.SetSelectionRange(1, 2)
	steps := recordComposition(field)

	e.HandleBackendInput(&backend.RawCompositionEvent{Phase: backend.CompositionStart})
	e.HandleBackendInput(&backend.RawCompositionEvent{
		Phase: backend.CompositionUpdate, Preedit: "nihon", Cursor: 2,
	})
	other.Focus()

	var types []event.EventType
	for _, step := range *steps {
		types = append(types, step.typ)
	}
	want := []event.EventType{
		event.EventCompositionStart, event.EventCompositionUpdate,
		event.EventBeforeInput, event.EventInput,
		event.EventBeforeInput, event.EventInput,
		event.EventCompositionEnd,
	}
	if !slices.Equal(types, want) {
		t.Fatalf("events = %v, want a paired compositionend", types)
	}
	if end := (*steps)[6]; end.data != "" || end.value != "abc" || end.cancelable {
		t.Errorf("compositionend = %+v, want empty data after the preedit was restored", end)
	}
	if field.PreeditText() != "" || field.Value() != "abc" {
		t.Errorf("value %v preedit %q", field.Value(), field.PreeditText())
	}

	var composing bool
	other.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		composing = ev.(*event.KeyEvent).IsComposing
	})
	e.HandleBackendInput(&backend.RawKeyEvent{Key: key.Key{Code: 'x', Text: "x"}})
	if composing {
		t.Error("IsComposing stuck on the next focused element")
	}

	e.HandleBackendInput(&backend.RawCompositionEvent{Phase: backend.CompositionEnd})
	if len(*steps) != len(want) {
		t.Errorf("late platform end produced %+v", (*steps)[len(want):])
	}
}

func checkPreeditUnderlines(t *testing.T, rec *gputest.Recorder) {
	t.Helper()

	frame, _ := rec.LastFrame()
	var thin, thick float32
	for _, q := range frame.Rects {
		switch q.Bounds.Size.Height {
		case style.PreeditUnderline:
			thin += q.Bounds.Size.Width
		case style.PreeditTargetUnderline:
			thick += q.Bounds.Size.Width
		}
	}

	if thick <= 0 || thin <= thick {
		t.Errorf("underline widths: full %g, target %g", thin, thick)
	}
}

func TestCompositionWindowBlur(t *testing.T) {
	e := New(Options{Width: 360, Height: 180, ScaleFactor: 1})
	e.Bind(new(gputest.Recorder))
	t.Cleanup(e.Close)
	field := element.TextInput("abc")
	e.Mount(field)
	field.Focus()
	field.SetSelectionRange(1, 2)
	e.HandleBackendInput(&backend.RawCompositionEvent{
		Phase: backend.CompositionUpdate, Preedit: "nihon", Cursor: 2,
	})
	e.HandleBackendInput(&backend.RawFocusEvent{})
	e.HandleBackendInput(&backend.RawFocusEvent{Focused: true})
	e.SendKey(key.Key{Text: "日本"})
	if got := field.Value(); got != "a日本c" {
		t.Errorf("after refocus: %v", got)
	}
}

func TestCompositionHiddenCursor(t *testing.T) {
	for _, tc := range []struct {
		name       string
		hidden     bool
		wantOffset int
	}{
		{"visible follows IME cursor", false, 3},
		{"hidden sits after preedit", true, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := New(Options{Width: 360, Height: 180, ScaleFactor: 1})
			e.Bind(new(gputest.Recorder))
			t.Cleanup(e.Close)
			field := element.TextInput("abc")
			e.Mount(field)
			field.Focus()
			field.SetSelectionRange(1, 2)
			e.HandleBackendInput(&backend.RawCompositionEvent{
				Phase: backend.CompositionUpdate, Preedit: "nihon", Cursor: 2,
				CursorHidden: tc.hidden,
			})
			e.StepFrame()
			if field.PreeditCaretHidden() != tc.hidden || field.CaretOffset() != tc.wantOffset {
				t.Errorf("hidden %t offset %d, want %t %d",
					field.PreeditCaretHidden(), field.CaretOffset(), tc.hidden, tc.wantOffset)
			}
			if _, active := e.IMECaretRect(); !active {
				t.Error("candidate window lost its anchor")
			}
		})
	}
}

func BenchmarkPreeditPaint(b *testing.B) {
	e := New(Options{Width: 360, Height: 180, ScaleFactor: 1})
	e.Bind(new(gputest.Recorder))
	b.Cleanup(e.Close)
	field := element.TextArea("line")
	e.Mount(field)
	field.Focus()
	e.HandleBackendInput(&backend.RawCompositionEvent{
		Phase: backend.CompositionUpdate, Preedit: "nihon", Cursor: 2,
		Clauses: []composition.Clause{{Start: 2, End: 5, Kind: composition.ClauseTarget}},
	})
	e.StepFrame()
	for b.Loop() {
		e.Repaint()
		e.StepFrame()
	}
}
