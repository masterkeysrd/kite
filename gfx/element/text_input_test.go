package element

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func TestTextControlsFireBeforeInputThenInput(t *testing.T) {
	for _, tc := range []struct {
		name   string
		field  event.EventTarget
		cancel bool
		want   string
	}{
		{name: "input", field: TextInput("ab"), want: "abx"},
		{name: "input canceled", field: TextInput("ab"), cancel: true, want: "ab"},
		{name: "textarea", field: TextArea("ab"), want: "abx"},
		{name: "textarea canceled", field: TextArea("ab"), cancel: true, want: "ab"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var seen []*event.InputEvent
			tc.field.AddEventListener(event.EventBeforeInput, func(e event.Event) {
				seen = append(seen, e.(*event.InputEvent))
				if tc.cancel {
					e.PreventDefault()
				}
			})
			tc.field.AddEventListener(event.EventInput, func(e event.Event) {
				seen = append(seen, e.(*event.InputEvent))
			})

			typed := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: 'x', Text: "x"})
			internaldom.Dispatch(nil, typed, []event.EventTarget{tc.field})

			valuer := tc.field.(interface{ Value() any })
			if got := valuer.Value(); got != tc.want {
				t.Errorf("value = %v, want %q", got, tc.want)
			}
			wantEvents := 2
			if tc.cancel {
				wantEvents = 1
			}
			if len(seen) != wantEvents {
				t.Fatalf("got %d input events, want %d", len(seen), wantEvents)
			}
			before := seen[0]
			if before.Type() != event.EventBeforeInput || before.InputType != event.InputInsertText ||
				before.Data != "x" || before.Value != "ab" || !before.Cancelable() ||
				!before.IsTrusted() || len(before.GetTargetRanges()) != 0 {
				t.Errorf("beforeinput = %+v", before)
			}
			if tc.cancel {
				return
			}
			after := seen[1]
			if after.Type() != event.EventInput || after.Data != "x" || after.Value != "abx" ||
				after.Cancelable() || len(after.GetTargetRanges()) != 0 {
				t.Errorf("input = %+v", after)
			}
		})
	}
}
