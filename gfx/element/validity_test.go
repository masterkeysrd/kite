package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	internalgfx "github.com/masterkeysrd/kite/internal/gfx"
)

// countInvalid records the "invalid" events fired on target.
func countInvalid(target dom.EventTarget) *[]event.Event {
	var seen []event.Event
	target.AddEventListener(event.EventInvalid, func(e event.Event) {
		seen = append(seen, e)
	})

	return &seen
}

func pseudoOf(n dom.Node) style.PseudoState {
	return internalgfx.ResolvePseudoState(n, nil)
}

type requiredControl struct {
	control dom.Validatable
	fill    func()
}

// requiredControls builds one required, empty control per validatable type
// with a function that makes it valid.
func requiredControls() map[string]requiredControl {
	input := element.TextInput("")
	area := element.TextArea("")
	choice := element.Select(element.Option("one", "One"))
	box := element.Checkbox(false)
	radio := element.Radio("one")
	group := element.RadioGroup(radio)

	for _, el := range []dom.Element{input, area, choice, box, radio} {
		el.SetAttribute("required", "")
	}

	return map[string]requiredControl{
		"input":    {control: input, fill: func() { input.SetValue("x") }},
		"textarea": {control: area, fill: func() { area.SetValue("x") }},
		"select":   {control: choice, fill: func() { choice.SetValue("one") }},
		"checkbox": {control: box, fill: func() { box.SetChecked(true) }},
		"radio":    {control: radio, fill: func() { group.SetValue("one") }},
	}
}

// checkInvalidPhase asserts an empty required control reports ValueMissing and
// fires exactly one non-bubbling, cancelable invalid event.
func checkInvalidPhase(t *testing.T, control dom.Validatable, seen *[]event.Event) {
	t.Helper()

	if !control.WillValidate() {
		t.Fatal("WillValidate() = false, want true")
	}
	if !control.Validity().ValueMissing {
		t.Fatalf("Validity() = %+v, want ValueMissing", control.Validity())
	}
	if control.ValidationMessage() == "" {
		t.Error("ValidationMessage() is empty for an invalid control")
	}
	if control.CheckValidity() {
		t.Fatal("CheckValidity() = true for an invalid control")
	}
	if len(*seen) != 1 {
		t.Fatalf("invalid events = %d, want 1", len(*seen))
	}
	if e := (*seen)[0]; e.Bubbles() || !e.Cancelable() {
		t.Errorf("invalid event bubbles=%v cancelable=%v", e.Bubbles(), e.Cancelable())
	}
}

// checkValidPhase asserts a filled control is valid and fires no further event.
func checkValidPhase(t *testing.T, control dom.Validatable, seen *[]event.Event) {
	t.Helper()

	if !control.Validity().Valid() || !control.CheckValidity() {
		t.Fatalf("still invalid after fill: %+v", control.Validity())
	}
	if control.ValidationMessage() != "" || len(*seen) != 1 {
		t.Errorf("valid control: message=%q events=%d", control.ValidationMessage(), len(*seen))
	}
}

func TestControlsCheckValidity(t *testing.T) {
	for name, tc := range requiredControls() {
		t.Run(name, func(t *testing.T) {
			seen := countInvalid(tc.control)

			checkInvalidPhase(t, tc.control, seen)

			tc.fill()

			checkValidPhase(t, tc.control, seen)
		})
	}
}

func TestConstraintAttributes(t *testing.T) {
	tests := []struct {
		name  string
		attrs map[string]string
		value string
		want  dom.ValidityState
	}{
		{
			name:  "email",
			attrs: map[string]string{"type": "email"},
			value: "nope",
			want:  dom.ValidityState{TypeMismatch: true},
		},
		{
			name:  "pattern",
			attrs: map[string]string{"pattern": "[0-9]+"},
			value: "a1",
			want:  dom.ValidityState{PatternMismatch: true},
		},
		{
			name:  "minlength",
			attrs: map[string]string{"minlength": "3"},
			value: "ab",
			want:  dom.ValidityState{TooShort: true},
		},
		{
			name:  "number range",
			attrs: map[string]string{"type": "number", "max": "3"},
			value: "9",
			want:  dom.ValidityState{RangeOverflow: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := element.TextInput(tt.value)
			for name, value := range tt.attrs {
				input.SetAttribute(name, value)
			}

			if got := input.Validity(); got != tt.want {
				t.Errorf("Validity() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestWillValidateBarred(t *testing.T) {
	disabled := element.TextInput("").Disabled(true)
	readonly := element.TextInput("")
	readonly.SetAttribute("readonly", "")
	radio := element.Radio("a")
	element.RadioGroup(radio).Disabled(true)

	for name, control := range map[string]dom.Validatable{
		"disabled":       disabled,
		"readonly":       readonly,
		"disabled group": radio,
	} {
		t.Run(name, func(t *testing.T) {
			control.(dom.Element).SetAttribute("required", "")
			seen := countInvalid(control)

			if control.WillValidate() {
				t.Fatal("WillValidate() = true, want false")
			}
			if !control.CheckValidity() || len(*seen) != 0 {
				t.Errorf("CheckValidity must pass silently, events=%d", len(*seen))
			}
			if control.ValidationMessage() != "" {
				t.Errorf("ValidationMessage() = %q, want empty", control.ValidationMessage())
			}
			if pseudoOf(control)&(style.PseudoValid|style.PseudoInvalid) != 0 {
				t.Errorf("pseudo = %v, want no validity state", pseudoOf(control))
			}
		})
	}
}

func TestSetCustomValidity(t *testing.T) {
	input := element.TextInput("fine")

	input.SetCustomValidity("Name is taken")

	if !input.Validity().CustomError || input.ValidationMessage() != "Name is taken" {
		t.Fatalf("validity=%+v message=%q", input.Validity(), input.ValidationMessage())
	}
	if input.CheckValidity() {
		t.Error("CheckValidity() = true with a custom error")
	}

	input.SetCustomValidity("")

	if !input.Validity().Valid() || !input.CheckValidity() {
		t.Errorf("custom error not cleared: %+v", input.Validity())
	}
}

func TestReportValidityFocusAndPrevention(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	t.Cleanup(env.Close)

	first := element.TextInput("")
	second := element.TextInput("")
	second.SetAttribute("required", "")
	env.Window.Body().AppendChild(element.Box(first, second))
	env.Flush()
	doc := env.Window.Body().OwnerDocument()

	if second.ReportValidity() {
		t.Fatal("ReportValidity() = true for an empty required input")
	}
	if !doc.IsElementFocused(second) {
		t.Error("ReportValidity did not focus the invalid control")
	}
	if !second.UserInteracted() {
		t.Error("ReportValidity did not mark the control as interacted")
	}

	first.Focus()
	second.AddEventListener(event.EventInvalid, func(e event.Event) { e.PreventDefault() })
	second.ReportValidity()

	if doc.IsElementFocused(second) {
		t.Error("prevented invalid event still moved focus")
	}
}

func TestValidityPseudoStates(t *testing.T) {
	input := element.TextInput("")
	input.SetAttribute("required", "")

	if got := pseudoOf(input); got&style.PseudoInvalid == 0 || got&style.PseudoValid != 0 {
		t.Fatalf("empty required input pseudo = %v, want :invalid only", got)
	}
	if pseudoOf(input)&style.PseudoUserInvalid != 0 {
		t.Fatal("untouched control must not match :user-invalid")
	}

	input.ReportValidity()
	if pseudoOf(input)&style.PseudoUserInvalid == 0 {
		t.Error("ReportValidity did not enable :user-invalid")
	}

	input.SetValue("x")
	got := pseudoOf(input)
	if got&style.PseudoValid == 0 || got&(style.PseudoInvalid|style.PseudoUserInvalid) != 0 {
		t.Errorf("filled input pseudo = %v, want :valid only", got)
	}
}

func TestUserEditMarksInteracted(t *testing.T) {
	input := element.TextInput("")
	input.DispatchEvent(event.NewInput("x"))
	if !input.UserInteracted() {
		t.Error("input event did not mark the control as interacted")
	}

	blurred := element.TextInput("")
	blurred.DispatchEvent(event.New(event.EventBlur, event.Init{}))
	if !blurred.UserInteracted() {
		t.Error("blur did not mark the control as interacted")
	}

	box := element.Checkbox(false)
	box.SetChecked(true)
	if box.UserInteracted() {
		t.Error("programmatic SetChecked must not mark the control as interacted")
	}
}

func TestValidityStylesRestyle(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	t.Cleanup(env.Close)

	valid := style.Hex("#00aa00")
	invalid := style.Hex("#aa0000")
	userInvalid := style.Hex("#aa00aa")
	input := element.TextInput("").Style(style.S().
		Valid(new(style.S().Background(valid))).
		Invalid(new(style.S().Background(invalid))).
		UserInvalid(new(style.S().Background(userInvalid))))
	input.SetAttribute("required", "")
	env.Window.Body().AppendChild(element.Box(input))
	env.Flush()

	steps := []struct {
		name string
		act  func()
		want string
	}{
		{name: "invalid", act: func() {}, want: "invalid"},
		{name: "user-invalid", act: func() { input.SetUserInteracted(true) }, want: "user"},
		{name: "valid", act: func() { input.SetValue("x") }, want: "valid"},
		{name: "custom error", act: func() { input.SetCustomValidity("no") }, want: "user"},
		{name: "cleared", act: func() { input.SetCustomValidity("") }, want: "valid"},
	}
	colors := map[string]style.Color{"invalid": invalid, "user": userInvalid, "valid": valid}

	for _, step := range steps {
		step.act()
		env.Flush()

		want := colors[step.want]
		got := env.PaintOf(input).Background
		if got.R != float32(want.R)/255 ||
			got.G != float32(want.G)/255 ||
			got.B != float32(want.B)/255 {
			t.Fatalf("%s: background = %v, want %v", step.name, got, want)
		}
	}
}
