package event_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func TestEventModifierState(t *testing.T) {
	mods := key.ModCtrl | key.ModSuper | key.ModNumLock
	keyboard := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyKp0, Mod: mods})
	wheel := event.NewWheelEvent(geom.Point{}, 0, 1, mods)
	if keyboard.Location() != event.LocationNumpad {
		t.Error("missing keypad location")
	}
	for name, want := range map[string]bool{
		"Control": true,
		"Meta":    true,
		"Super":   true,
		"NumLock": true,
		"Shift":   false,
		"control": false,
	} {
		if keyboard.GetModifierState(name) != want || wheel.GetModifierState(name) != want {
			t.Errorf("modifier %s: want %v", name, want)
		}
	}
}

func TestUIEventValues(t *testing.T) {
	mods := key.ModCtrl | key.ModAlt | key.ModShift | key.ModSuper
	ke := event.NewKeyEvent(event.EventKeyDown, key.Key{Mod: mods, IsRepeat: true})
	if !ke.Repeat || !ke.CtrlKey() || !ke.AltKey() || !ke.ShiftKey() || !ke.MetaKey() {
		t.Error("missing repeat or keyboard modifiers")
	}
	letter := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: 'a', Text: "A"})
	if letter.KeyValue() != "A" || letter.CodeValue() != "KeyA" {
		t.Error("key event lost logical or physical key value")
	}

	w := event.NewWheelEvent(geom.Point{X: 2, Y: 3}, 1, -1, mods)
	w.Local = geom.Point{X: 1, Y: 2}
	if !w.CtrlKey() || !w.AltKey() || !w.ShiftKey() || !w.MetaKey() {
		t.Error("missing wheel modifiers")
	}
	if w.ClientX() != 2 || w.ClientY() != 3 || w.ScreenX() != 2 || w.ScreenY() != 3 ||
		w.OffsetX() != 1 || w.OffsetY() != 2 || w.DeltaMode != event.DeltaPixel || w.DeltaZ != 0 {
		t.Error("incorrect wheel coordinates or units")
	}
}

func TestRelatedTargetIsVisible(t *testing.T) {
	doc := internaldom.NewDocument()
	host := doc.CreateElement("button")
	root := doc.CreateElement("private")
	child := doc.CreateTextNode("inside")
	root.AppendChild(child)
	internaldom.AttachUARoot(host, root)
	if event.NewFocusEvent(event.EventBlur, child).RelatedTarget != host {
		t.Error("focus constructor exposed a closed subtree node")
	}
	for _, target := range []event.EventTarget{nil, host, new(internaldom.Target)} {
		if event.NewFocusEvent(event.EventFocus, target).RelatedTarget != target {
			t.Errorf("focus constructor changed visible target %T", target)
		}
	}
}

func TestKeyEvent_MatchString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		pattern string
		code    rune
		mods    key.Mod
		want    bool
	}{
		{"ctrl+c", 'c', key.ModCtrl, true},
		{"ctrl+d", 'd', key.ModCtrl, true},
		{"tab", key.KeyTab, 0, true},
		{"ctrl+i", key.KeyTab, 0, false},
		{"ctrl+i", 'i', key.ModCtrl, true},
		{"ctrl+s", 's', key.ModCtrl, true},
		{"ctrl+s", 's', 0, false},
		{"ctrl+shift+p", 'p', key.ModCtrl | key.ModShift, true},
		{"ctrl+shift+p", 'p', key.ModCtrl, false},
		{"alt+enter", key.KeyEnter, key.ModAlt, true},
		{"alt+enter", key.KeyEnter, key.ModCtrl, false},
		{"escape", key.KeyEscape, 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.pattern, func(t *testing.T) {
			t.Parallel()
			ke := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: tc.code, Mod: tc.mods})
			if got := ke.MatchString(tc.pattern); got != tc.want {
				t.Errorf("KeyEvent(code=%q mods=%d).MatchString(%q) = %v, want %v",
					tc.code, tc.mods, tc.pattern, got, tc.want)
			}
		})
	}
}

func TestNewCloseRequestEvent(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		reason event.CloseReason
		name   string
	}{
		{event.CloseReasonUser, "user"},
		{event.CloseReasonQuit, "quit"},
		{event.CloseReason(9), "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ev := event.NewCloseRequestEvent(tc.reason)
			if ev.Type() != event.EventCloseRequest {
				t.Errorf("Type() = %q, want %q", ev.Type(), event.EventCloseRequest)
			}
			if ev.Reason != tc.reason || ev.Reason.String() != tc.name {
				t.Errorf("Reason = %v (%q), want %v (%q)", ev.Reason, ev.Reason, tc.reason, tc.name)
			}
			if ev.Bubbles() || ev.DefaultPrevented() {
				t.Errorf("Bubbles() = %v, DefaultPrevented() = %v, want false, false",
					ev.Bubbles(), ev.DefaultPrevented())
			}
			ev.PreventDefault()
			if !ev.DefaultPrevented() {
				t.Error("PreventDefault did not refuse the close request")
			}
		})
	}
}

func TestNewVisibilityEvent(t *testing.T) {
	t.Parallel()

	for _, visible := range []bool{true, false} {
		ev := event.NewVisibilityEvent(visible)
		if ev.Type() != event.EventVisibilityChange {
			t.Errorf("Type() = %q, want %q", ev.Type(), event.EventVisibilityChange)
		}
		if ev.Visible != visible {
			t.Errorf("Visible = %v, want %v", ev.Visible, visible)
		}
		if ev.Bubbles() {
			t.Errorf("Bubbles() = true, want false")
		}
	}
}

func TestNewClipboardEvent(t *testing.T) {
	t.Parallel()

	supplied, _ := datatransfer.NewStore(datatransfer.ModeReadOnly)

	for _, tc := range []struct {
		name       string
		typ        event.EventType
		init       event.ClipboardEventInit
		bubbles    bool
		cancelable bool
		composed   bool
		wantData   *datatransfer.DataTransfer
	}{
		{name: "zero init paste", typ: event.EventPaste},
		{name: "zero init copy", typ: event.EventCopy},
		{
			name:       "all flags cut",
			typ:        event.EventCut,
			init:       event.ClipboardEventInit{Bubbles: true, Cancelable: true, Composed: true},
			bubbles:    true,
			cancelable: true,
			composed:   true,
		},
		{
			name:     "supplied data",
			typ:      event.EventPaste,
			init:     event.ClipboardEventInit{ClipboardData: supplied},
			wantData: supplied,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ev := event.NewClipboardEvent(tc.typ, tc.init)
			if ev.Type() != tc.typ {
				t.Errorf("Type() = %q, want %q", ev.Type(), tc.typ)
			}
			if ev.Bubbles() != tc.bubbles || ev.Cancelable() != tc.cancelable ||
				ev.Composed() != tc.composed {
				t.Errorf(
					"flags = %v/%v/%v, want %v/%v/%v",
					ev.Bubbles(), ev.Cancelable(), ev.Composed(),
					tc.bubbles, tc.cancelable, tc.composed,
				)
			}
			if ev.IsTrusted() {
				t.Error("constructed event is trusted")
			}

			data := ev.ClipboardData()
			if data == nil {
				t.Fatal("ClipboardData() = nil")
			}
			if tc.wantData != nil {
				if data != tc.wantData {
					t.Error("ClipboardData() is not the supplied DataTransfer")
				}

				return
			}

			data.SetData("text/plain", "synthetic")
			if got := data.GetData("text/plain"); got != "synthetic" {
				t.Errorf("fresh data GetData = %q, want %q", got, "synthetic")
			}
		})
	}
}

func TestClipboardEventPreventDefault(t *testing.T) {
	t.Parallel()

	for _, cancelable := range []bool{false, true} {
		ev := event.NewClipboardEvent(
			event.EventCopy,
			event.ClipboardEventInit{Bubbles: true, Cancelable: cancelable},
		)
		target := new(internaldom.Target)
		target.AddEventListener(event.EventCopy, func(e event.Event) { e.PreventDefault() })
		target.DispatchEvent(ev)

		if ev.DefaultPrevented() != cancelable {
			t.Errorf("cancelable=%v: DefaultPrevented() = %v", cancelable, ev.DefaultPrevented())
		}
	}
}

func TestNewClipboardChangeEvent(t *testing.T) {
	t.Parallel()

	changeID := [16]byte{15: 0x2a}
	wide := [16]byte{0: 0x80, 15: 0x01}

	for _, tc := range []struct {
		name       string
		init       event.ClipboardChangeEventInit
		bubbles    bool
		cancelable bool
		composed   bool
		wantTypes  []string
		wantID     [16]byte
		wantNumber string
	}{
		{name: "zero init", wantTypes: []string{}, wantNumber: "0"},
		{
			name: "types and id",
			init: event.ClipboardChangeEventInit{
				Types:    []string{"text/plain", "image/png"},
				ChangeID: changeID,
			},
			wantTypes:  []string{"text/plain", "image/png"},
			wantID:     changeID,
			wantNumber: "42",
		},
		{
			name: "all flags and a full width id",
			init: event.ClipboardChangeEventInit{
				Bubbles:    true,
				Cancelable: true,
				Composed:   true,
				ChangeID:   wide,
			},
			bubbles:    true,
			cancelable: true,
			composed:   true,
			wantTypes:  []string{},
			wantID:     wide,
			wantNumber: "170141183460469231731687303715884105729",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ev := event.NewClipboardChangeEvent(tc.init)
			if ev.Type() != event.EventClipboardChange {
				t.Errorf("Type() = %q, want %q", ev.Type(), event.EventClipboardChange)
			}
			if ev.Bubbles() != tc.bubbles || ev.Cancelable() != tc.cancelable ||
				ev.Composed() != tc.composed {
				t.Errorf(
					"flags = %v/%v/%v, want %v/%v/%v",
					ev.Bubbles(), ev.Cancelable(), ev.Composed(),
					tc.bubbles, tc.cancelable, tc.composed,
				)
			}
			if ev.IsTrusted() {
				t.Error("constructed event is trusted")
			}
			if got := ev.Types(); !slices.Equal(got, tc.wantTypes) || got == nil {
				t.Errorf("Types() = %#v, want %#v", got, tc.wantTypes)
			}
			if got := ev.ChangeIDBytes(); got != tc.wantID {
				t.Errorf("ChangeIDBytes() = %x, want %x", got, tc.wantID)
			}
			if got := ev.ChangeID().String(); got != tc.wantNumber {
				t.Errorf("ChangeID() = %s, want %s", got, tc.wantNumber)
			}
		})
	}
}

func TestClipboardChangeEventDefensiveCopies(t *testing.T) {
	t.Parallel()

	types := []string{"text/plain"}
	ev := event.NewClipboardChangeEvent(event.ClipboardChangeEventInit{Types: types})

	types[0] = "mutated-input"

	got := ev.Types()
	got[0] = "mutated-output"

	if again := ev.Types(); again[0] != "text/plain" {
		t.Errorf("Types() = %v, want the original text/plain", again)
	}

	number := ev.ChangeID()
	number.SetInt64(7)

	if again := ev.ChangeID(); again.Sign() != 0 {
		t.Errorf("ChangeID() = %v after mutating a result, want 0", again)
	}
}

func TestInputEventConstructors(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		ev         *event.InputEvent
		typ        event.EventType
		inputType  event.InputType
		data       string
		value      string
		composing  bool
		bubbles    bool
		cancelable bool
		composed   bool
	}{
		{
			name:       "beforeinput insertText",
			ev:         event.NewBeforeInput(event.InputInsertText, "a", false),
			typ:        event.EventBeforeInput,
			inputType:  event.InputInsertText,
			data:       "a",
			bubbles:    true,
			cancelable: true,
			composed:   true,
		},
		{
			name:      "beforeinput composing is not cancelable",
			ev:        event.NewBeforeInput(event.InputInsertCompositionText, "に", true),
			typ:       event.EventBeforeInput,
			inputType: event.InputInsertCompositionText,
			data:      "に",
			composing: true,
			bubbles:   true,
			composed:  true,
		},
		{
			name:      "typed input",
			ev:        event.NewTypedInput(event.InputDeleteByCut, "", "rest", false),
			typ:       event.EventInput,
			inputType: event.InputDeleteByCut,
			value:     "rest",
			bubbles:   true,
			composed:  true,
		},
		{
			name:     "legacy input",
			ev:       event.NewInput("v"),
			typ:      event.EventInput,
			value:    "v",
			bubbles:  true,
			composed: true,
		},
		{
			name: "bare constructor",
			ev:   event.NewInputEvent(event.EventBeforeInput),
			typ:  event.EventBeforeInput,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ev := tc.ev
			if ev.Type() != tc.typ || ev.InputType != tc.inputType {
				t.Errorf("type %q inputType %q, want %q %q",
					ev.Type(), ev.InputType, tc.typ, tc.inputType)
			}
			if ev.Data != tc.data || ev.Value != tc.value || ev.IsComposing != tc.composing {
				t.Errorf("data %q value %q composing %v, want %q %q %v",
					ev.Data, ev.Value, ev.IsComposing, tc.data, tc.value, tc.composing)
			}
			if ev.Bubbles() != tc.bubbles || ev.Cancelable() != tc.cancelable ||
				ev.Composed() != tc.composed {
				t.Errorf("bubbles/cancelable/composed = %v/%v/%v, want %v/%v/%v",
					ev.Bubbles(), ev.Cancelable(), ev.Composed(),
					tc.bubbles, tc.cancelable, tc.composed)
			}
		})
	}
}

func TestInputEventTargetRanges(t *testing.T) {
	t.Parallel()

	doc := internaldom.NewDocument()
	node := doc.CreateTextNode("abc")
	first, err := dom.NewStaticRange(dom.StaticRangeInit{
		StartContainer: node,
		EndContainer:   node,
		EndOffset:      1,
	})
	if err != nil {
		t.Fatalf("NewStaticRange: %v", err)
	}
	second, err := dom.NewStaticRange(dom.StaticRangeInit{
		StartContainer: node,
		StartOffset:    1,
		EndContainer:   node,
		EndOffset:      2,
	})
	if err != nil {
		t.Fatalf("NewStaticRange: %v", err)
	}

	for _, tc := range []struct {
		name string
		typ  event.EventType
		want int
	}{
		{name: "beforeinput copies ranges", typ: event.EventBeforeInput, want: 2},
		{name: "input never exposes ranges", typ: event.EventInput, want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ranges := []dom.StaticRange{first, second}
			ev := event.NewInputEvent(tc.typ, event.InputEventInit{TargetRanges: ranges})
			ranges[0] = second

			got := ev.GetTargetRanges()
			if len(got) != tc.want {
				t.Fatalf("len(GetTargetRanges()) = %d, want %d", len(got), tc.want)
			}
			if tc.want == 0 {
				return
			}
			if got[0] != first {
				t.Error("GetTargetRanges aliases the init slice")
			}
			got[0] = second
			if ev.GetTargetRanges()[0] != first {
				t.Error("GetTargetRanges returned shared storage")
			}
		})
	}

	if got := event.NewBeforeInput(event.InputInsertText, "a", false).GetTargetRanges(); got == nil {
		t.Error("GetTargetRanges() = nil, want empty slice")
	}
}
