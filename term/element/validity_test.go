package element_test

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internalterm "github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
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
	return internalterm.ResolvePseudoState(n, internalterm.StyleSpecOptions{})
}

// requiredControls builds one required, empty control per validatable type
// with a function that makes it valid.
func requiredControls() map[string]struct {
	control dom.Validatable
	fill    func()
} {
	input := element.Input("")
	area := element.TextArea("")
	choice := element.Select(element.Option("One", "one"))
	box := element.Checkbox(false)
	radio := element.Radio("one")
	group := element.RadioGroup(radio)

	for _, el := range []dom.Element{input, area, choice, box, radio} {
		el.SetAttribute("required", "")
	}

	return map[string]struct {
		control dom.Validatable
		fill    func()
	}{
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

func TestWillValidateBarred(t *testing.T) {
	disabled := element.Input("").Disabled(true)
	readonly := element.Input("")
	readonly.SetAttribute("readonly", "")
	radio := element.Radio("a")
	group := element.RadioGroup(radio).Disabled(true)
	_ = group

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
	input := element.Input("fine")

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

func TestInvalidEventPreventDefaultSkipsFocus(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	first := element.Input("")
	second := element.Input("")
	second.SetAttribute("required", "")
	env.Mount(element.Box(first, second))
	env.Flush()

	if second.ReportValidity() {
		t.Fatal("ReportValidity() = true for an empty required input")
	}
	if !env.HasFocus(second) {
		t.Error("ReportValidity did not focus the invalid control")
	}

	first.Focus()
	second.AddEventListener(event.EventInvalid, func(e event.Event) { e.PreventDefault() })
	second.ReportValidity()

	if env.HasFocus(second) {
		t.Error("prevented invalid event still moved focus")
	}
}

func TestFormValidityAndSubmitGating(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	name := element.Input("").WithName("name")
	name.SetAttribute("required", "")
	email := element.Input("nope").WithName("email")
	email.SetAttribute("type", "email")
	fine := element.Input("ok").WithName("fine")
	form := element.Form(name, email, fine)
	env.Mount(form)
	env.Flush()

	var submitted int
	form.AddEventListener(event.EventSubmit, func(event.Event) { submitted++ })
	nameEvents := countInvalid(name)
	emailEvents := countInvalid(email)
	fineEvents := countInvalid(fine)

	fine.Focus()
	if form.CheckValidity() {
		t.Fatal("CheckValidity() = true with invalid controls")
	}
	if len(*nameEvents) != 1 || len(*emailEvents) != 1 || len(*fineEvents) != 0 {
		t.Fatalf("invalid events name=%d email=%d fine=%d, want 1 1 0",
			len(*nameEvents), len(*emailEvents), len(*fineEvents))
	}
	if !env.HasFocus(fine) {
		t.Error("CheckValidity must not move focus")
	}

	form.Submit()
	if submitted != 0 {
		t.Fatalf("invalid form submitted %d times", submitted)
	}
	if !env.HasFocus(name) {
		t.Error("blocked submit did not focus the first invalid control")
	}
	if pseudoOf(name)&style.PseudoUserInvalid == 0 || pseudoOf(email)&style.PseudoUserInvalid == 0 {
		t.Error("submit must mark invalid controls as user-interacted")
	}

	form.SetAttribute("novalidate", "")
	form.Submit()
	if submitted != 1 {
		t.Fatalf("novalidate form submitted %d times, want 1", submitted)
	}

	form.RemoveAttribute("novalidate")
	name.SetValue("Ada")
	email.SetValue("ada@example.com")
	form.Submit()
	if submitted != 2 || !form.ReportValidity() || !form.CheckValidity() {
		t.Errorf("valid form: submitted=%d", submitted)
	}
}

func TestFormResetClearsUserInteraction(t *testing.T) {
	name := element.Input("").WithName("name")
	name.SetAttribute("required", "")
	form := element.Form(name)

	form.ReportValidity()
	if !name.UserInteracted() {
		t.Fatal("ReportValidity did not mark the control as interacted")
	}

	form.Reset()

	if name.UserInteracted() {
		t.Error("Reset kept the user-interacted flag")
	}
	if pseudoOf(name)&style.PseudoUserInvalid != 0 {
		t.Error("Reset kept :user-invalid")
	}
}

func TestValidityPseudoStates(t *testing.T) {
	input := element.Input("")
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
	input := element.Input("")

	input.DispatchEvent(event.NewInput("x"))
	if !input.UserInteracted() {
		t.Error("input event did not mark the control as interacted")
	}

	blurred := element.Input("")
	blurred.DispatchEvent(event.New(event.EventBlur, event.Init{}))
	if !blurred.UserInteracted() {
		t.Error("blur did not mark the control as interacted")
	}
}

func TestValidityStylesRestyle(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 6})
	defer env.Close()

	valid := style.Hex("#00aa00")
	invalid := style.Hex("#aa0000")
	userInvalid := style.Hex("#aa00aa")
	input := element.Input("").Style(style.S().
		Valid(style.S().Background(valid)).
		Invalid(style.S().Background(invalid)).
		UserInvalid(style.S().Background(userInvalid)))
	input.SetAttribute("required", "")
	env.Mount(element.Box(input))
	env.Flush()

	background := func() color.Color {
		return internalterm.ComputedStyle(env.RenderObject(input)).Background
	}
	steps := []struct {
		name string
		act  func()
		want color.Color
	}{
		{name: "invalid", act: func() {}, want: invalid},
		{name: "user-invalid", act: func() { input.SetUserInteracted(true) }, want: userInvalid},
		{name: "valid", act: func() { input.SetValue("x") }, want: valid},
		{name: "custom error", act: func() { input.SetCustomValidity("no") }, want: userInvalid},
		{name: "cleared", act: func() { input.SetCustomValidity("") }, want: valid},
	}

	for _, step := range steps {
		step.act()
		env.Flush()

		if got := background(); got != step.want {
			t.Fatalf("%s: background = %v, want %v", step.name, got, step.want)
		}
	}
}
