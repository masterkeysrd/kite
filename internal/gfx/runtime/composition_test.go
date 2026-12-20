package runtime

import (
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
	inputs       int
}

func TestComposition(t *testing.T) {
	for _, tc := range []compositionCase{
		{"input", element.TextInput("abc"), "日本", "a日本c", 1},
		{"area", element.TextArea("abc"), "日本", "a日本c", 1},
		{"cancel input", element.TextInput("abc"), "", "abc", 0},
		{"cancel area", element.TextArea("abc"), "", "abc", 0},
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
	if field.Value() != "abc" || inputs != 0 || composingInputs != 2 {
		t.Errorf("preedit value %v, inputs %d, composing %d", field.Value(), inputs, composingInputs)
	}
	e.HandleBackendInput(&backend.RawCompositionEvent{
		Phase: backend.CompositionEnd, Commit: tc.commit,
	})
	if field.Value() != tc.want || inputs != tc.inputs || pastes != 0 {
		t.Errorf("value %v, inputs %d, pastes %d", field.Value(), inputs, pastes)
	}
	if a, b := field.SelectionRange(); tc.commit == "" && (a != 1 || b != 2) {
		t.Errorf("cancel restored selection %d:%d", a, b)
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
