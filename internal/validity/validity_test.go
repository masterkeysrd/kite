package validity

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

// fakeElement implements only what the evaluator reads; any other method
// panics through the nil embedded interface.
type fakeElement struct {
	dom.Element
	attrs    map[string]string
	disabled bool
	inert    bool
	parent   *fakeElement
}

func (f *fakeElement) Attribute(name string) (string, bool) {
	v, ok := f.attrs[name]

	return v, ok
}

func (f *fakeElement) HasAttribute(name string) bool {
	_, ok := f.attrs[name]

	return ok
}

func (f *fakeElement) IsDisabled() bool { return f.disabled }

func (f *fakeElement) Inert() bool { return f.inert }

func (f *fakeElement) ParentElement() dom.Element {
	if f.parent == nil {
		return nil
	}

	return f.parent
}

func attrs(pairs ...string) map[string]string {
	m := make(map[string]string, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		m[pairs[i]] = pairs[i+1]
	}

	return m
}

func TestEvaluate(t *testing.T) {
	tests := []struct {
		name   string
		attrs  map[string]string
		ctrl   Control
		custom string
		want   dom.ValidityState
	}{
		{
			name: "valid without constraints",
			ctrl: Control{Value: "anything"},
		},
		{
			name:  "required text missing",
			attrs: attrs("required", ""),
			want:  dom.ValidityState{ValueMissing: true},
		},
		{
			name:  "required text present",
			attrs: attrs("required", ""),
			ctrl:  Control{Value: "x"},
		},
		{
			name:  "required select missing",
			attrs: attrs("required", ""),
			ctrl:  Control{Kind: KindSelect},
			want:  dom.ValidityState{ValueMissing: true},
		},
		{
			name:  "required checkbox unchecked",
			attrs: attrs("required", ""),
			ctrl:  Control{Kind: KindCheckbox},
			want:  dom.ValidityState{ValueMissing: true},
		},
		{
			name:  "required checkbox checked",
			attrs: attrs("required", ""),
			ctrl:  Control{Kind: KindCheckbox, Checked: true},
		},
		{
			name:  "required radio group empty",
			attrs: attrs("required", ""),
			ctrl:  Control{Kind: KindRadio},
			want:  dom.ValidityState{ValueMissing: true},
		},
		{
			name:  "required radio group chosen",
			attrs: attrs("required", ""),
			ctrl:  Control{Kind: KindRadio, Checked: true},
		},
		{
			name:  "minlength too short",
			attrs: attrs("minlength", "3"),
			ctrl:  Control{Value: "ab"},
			want:  dom.ValidityState{TooShort: true},
		},
		{
			name:  "minlength ignores empty value",
			attrs: attrs("minlength", "3"),
		},
		{
			name:  "minlength counts runes",
			attrs: attrs("minlength", "3"),
			ctrl:  Control{Value: "héé"},
		},
		{
			name:  "maxlength too long",
			attrs: attrs("maxlength", "2"),
			ctrl:  Control{Value: "abc"},
			want:  dom.ValidityState{TooLong: true},
		},
		{
			name:  "maxlength counts runes",
			attrs: attrs("maxlength", "2"),
			ctrl:  Control{Value: "éé"},
		},
		{
			name:  "pattern mismatch",
			attrs: attrs("pattern", "[a-z]+"),
			ctrl:  Control{Value: "abc1"},
			want:  dom.ValidityState{PatternMismatch: true},
		},
		{
			name:  "pattern is anchored",
			attrs: attrs("pattern", "[a-z]+"),
			ctrl:  Control{Value: "abc"},
		},
		{
			name:  "pattern alternation is anchored as a whole",
			attrs: attrs("pattern", "a|b"),
			ctrl:  Control{Value: "ab"},
			want:  dom.ValidityState{PatternMismatch: true},
		},
		{
			name:  "invalid pattern ignored",
			attrs: attrs("pattern", "("),
			ctrl:  Control{Value: "abc"},
		},
		{
			name:  "pattern ignores empty value",
			attrs: attrs("pattern", "[a-z]+"),
		},
		{
			name:  "email mismatch",
			attrs: attrs("type", "email"),
			ctrl:  Control{Value: "not-an-email"},
			want:  dom.ValidityState{TypeMismatch: true},
		},
		{
			name:  "email valid",
			attrs: attrs("type", "email"),
			ctrl:  Control{Value: "ada@example.com"},
		},
		{
			name:  "url without scheme",
			attrs: attrs("type", "url"),
			ctrl:  Control{Value: "example.com"},
			want:  dom.ValidityState{TypeMismatch: true},
		},
		{
			name:  "url absolute",
			attrs: attrs("type", "url"),
			ctrl:  Control{Value: "https://example.com/a"},
		},
		{
			name:  "number bad input",
			attrs: attrs("type", "number"),
			ctrl:  Control{Value: "12abc"},
			want:  dom.ValidityState{BadInput: true},
		},
		{
			name:  "number valid",
			attrs: attrs("type", "number"),
			ctrl:  Control{Value: "3.5"},
		},
		{
			name:  "number underflow",
			attrs: attrs("type", "number", "min", "5"),
			ctrl:  Control{Value: "4"},
			want:  dom.ValidityState{RangeUnderflow: true},
		},
		{
			name:  "number overflow",
			attrs: attrs("type", "number", "max", "5"),
			ctrl:  Control{Value: "6"},
			want:  dom.ValidityState{RangeOverflow: true},
		},
		{
			name:  "number on the range edges",
			attrs: attrs("type", "number", "min", "1", "max", "5"),
			ctrl:  Control{Value: "5"},
		},
		{
			name:  "step mismatch",
			attrs: attrs("type", "number", "step", "2"),
			ctrl:  Control{Value: "3"},
			want:  dom.ValidityState{StepMismatch: true},
		},
		{
			name:  "step measured from min",
			attrs: attrs("type", "number", "min", "1", "step", "2"),
			ctrl:  Control{Value: "3"},
		},
		{
			name:  "step tolerates float error",
			attrs: attrs("type", "number", "step", "0.1"),
			ctrl:  Control{Value: "0.3"},
		},
		{
			name:  "step any",
			attrs: attrs("type", "number", "step", "any"),
			ctrl:  Control{Value: "3.14159"},
		},
		{
			name:   "custom error",
			custom: "taken",
			want:   dom.ValidityState{CustomError: true},
		},
		{
			name:  "text constraints skip checkbox",
			attrs: attrs("minlength", "9", "type", "email"),
			ctrl:  Control{Kind: KindCheckbox, Value: "x"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			el := &fakeElement{attrs: tt.attrs}

			got := Evaluate(el, tt.ctrl, tt.custom)

			if got != tt.want {
				t.Errorf("Evaluate() = %+v, want %+v", got, tt.want)
			}
			if got.Valid() != (tt.want == dom.ValidityState{}) {
				t.Errorf("Valid() = %v for %+v", got.Valid(), got)
			}
		})
	}
}

func TestMessage(t *testing.T) {
	tests := []struct {
		name     string
		attrs    map[string]string
		ctrl     Control
		custom   string
		contains string
	}{
		{name: "valid is empty", ctrl: Control{Value: "x"}},
		{
			name:     "custom wins",
			attrs:    attrs("required", ""),
			custom:   "Name is taken",
			contains: "Name is taken",
		},
		{
			name:     "missing text",
			attrs:    attrs("required", ""),
			contains: "fill out",
		},
		{
			name:     "missing checkbox",
			attrs:    attrs("required", ""),
			ctrl:     Control{Kind: KindCheckbox},
			contains: "check this box",
		},
		{
			name:     "missing radio",
			attrs:    attrs("required", ""),
			ctrl:     Control{Kind: KindRadio},
			contains: "select one",
		},
		{
			name:     "missing select",
			attrs:    attrs("required", ""),
			ctrl:     Control{Kind: KindSelect},
			contains: "select an item",
		},
		{
			name:     "email",
			attrs:    attrs("type", "email"),
			ctrl:     Control{Value: "x"},
			contains: "email address",
		},
		{
			name:     "url",
			attrs:    attrs("type", "url"),
			ctrl:     Control{Value: "x"},
			contains: "URL",
		},
		{
			name:     "pattern",
			attrs:    attrs("pattern", "[0-9]+"),
			ctrl:     Control{Value: "x"},
			contains: "requested format",
		},
		{
			name:     "too short",
			attrs:    attrs("minlength", "4"),
			ctrl:     Control{Value: "ab"},
			contains: "4 characters or more (you are currently using 2",
		},
		{
			name:     "too long",
			attrs:    attrs("maxlength", "1"),
			ctrl:     Control{Value: "ab"},
			contains: "1 characters or fewer (you are currently using 2",
		},
		{
			name:     "bad input",
			attrs:    attrs("type", "number"),
			ctrl:     Control{Value: "x"},
			contains: "enter a number",
		},
		{
			name:     "underflow",
			attrs:    attrs("type", "number", "min", "5"),
			ctrl:     Control{Value: "1"},
			contains: "greater than or equal to 5",
		},
		{
			name:     "overflow",
			attrs:    attrs("type", "number", "max", "5"),
			ctrl:     Control{Value: "9"},
			contains: "less than or equal to 5",
		},
		{
			name:     "step",
			attrs:    attrs("type", "number", "step", "2"),
			ctrl:     Control{Value: "3"},
			contains: "valid value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			el := &fakeElement{attrs: tt.attrs}

			got := Message(el, tt.ctrl, tt.custom)

			if tt.contains == "" && got != "" {
				t.Errorf("Message() = %q, want empty", got)
			}
			if !strings.Contains(got, tt.contains) {
				t.Errorf("Message() = %q, want it to contain %q", got, tt.contains)
			}
		})
	}
}

func TestWillValidate(t *testing.T) {
	tests := []struct {
		name string
		el   *fakeElement
		want bool
	}{
		{name: "plain", el: &fakeElement{}, want: true},
		{name: "disabled", el: &fakeElement{disabled: true}},
		{name: "readonly", el: &fakeElement{attrs: attrs("readonly", "")}},
		{name: "inert", el: &fakeElement{inert: true}},
		{
			name: "inert ancestor",
			el:   &fakeElement{parent: &fakeElement{inert: true}},
		},
		{
			name: "disabled ancestor",
			el:   &fakeElement{parent: &fakeElement{disabled: true}},
		},
		{
			name: "enabled ancestors",
			el:   &fakeElement{parent: &fakeElement{parent: &fakeElement{}}},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WillValidate(tt.el); got != tt.want {
				t.Errorf("WillValidate() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidityStateValid(t *testing.T) {
	if !(dom.ValidityState{}).Valid() {
		t.Error("zero ValidityState must be valid")
	}
	if (dom.ValidityState{CustomError: true}).Valid() {
		t.Error("a custom error must make the state invalid")
	}
}
