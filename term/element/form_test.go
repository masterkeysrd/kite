package element_test

import (
	"maps"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
)

func dispatchFormEvent(e event.Event, path []event.EventTarget) bool {
	stopped := false
	path[0].AddEventListener(e.Type(), func(ev event.Event) {
		stopped = ev.PropagationStopped()
	}, event.Capture())
	internaldom.Dispatch(nil, e, path)

	return stopped
}

func TestFormReset(t *testing.T) {
	unnamed := element.Input("initial")
	btn := element.Button("Reset").Type("reset")

	f := element.Form(
		element.Input("A").WithName("a"),
		element.TextArea("B").WithName("b"),
		element.Checkbox(true).WithName("c"),
		element.RadioGroup(
			element.Radio("one").WithName("r"),
			element.Radio("two").WithName("r"),
		).DefaultValue("one"),
		element.Select().DefaultValue("one").WithName("s"),
		unnamed, btn,
	)
	defaults := f.Values()

	changed := map[string]any{
		"a": "X",
		"b": "Y",
		"c": false,
		"r": "two",
		"s": "two",
	}

	f.SetValues(changed)
	unnamed.SetValue("edited")
	if !maps.Equal(f.Values(), changed) {
		t.Fatalf("after SetValues: %v", f.Values())
	}
	veto := f.AddEventListener(event.EventReset, func(e event.Event) { e.PreventDefault() })
	f.Reset()
	if !maps.Equal(f.Values(), changed) {
		t.Fatal("canceled reset modified controls")
	}
	veto.Cancel()
	click := func() { btn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)) }
	btn.Disabled(true)
	click()
	if !maps.Equal(f.Values(), changed) {
		t.Fatal("disabled reset fired")
	}
	btn.Disabled(false)
	click()
	if !maps.Equal(f.Values(), defaults) || unnamed.Value() != "initial" {
		t.Fatalf("after reset: %v, unnamed=%v", f.Values(), unnamed.Value())
	}
}

func TestForm_Submit_DataGathering(t *testing.T) {
	doc := term.NewDocument()
	form := element.NewForm(doc)

	username := element.NewInput(doc, "john_doe").WithName("username")
	agree := element.NewCheckbox(doc, true).WithName("agree")

	// Radio group
	rg := element.NewRadioGroup(doc)
	male := element.NewRadio(doc, "male").WithName("gender")
	female := element.NewRadio(doc, "female").WithName("gender")
	rg.AppendChild(male)
	rg.AppendChild(female)
	rg.SetValue("male")

	form.AppendChild(username)
	form.AppendChild(agree)
	form.AppendChild(rg)

	var submittedData map[string]any
	form.OnEvent(event.EventSubmit, func(e event.Event) {
		se, ok := e.(*event.SubmitEvent)
		if !ok {
			t.Error("expected SubmitEvent")
			return
		}
		submittedData = se.FormData
	})

	form.Submit()

	if submittedData == nil {
		t.Fatal("form submit event was not fired or collected no data")
	}

	if submittedData["username"] != "john_doe" {
		t.Errorf("expected username to be 'john_doe', got %v", submittedData["username"])
	}

	if submittedData["agree"] != true {
		t.Errorf("expected agree to be true, got %v", submittedData["agree"])
	}

	if submittedData["gender"] != "male" {
		t.Errorf("expected gender to be 'male', got %v", submittedData["gender"])
	}
}

func TestForm_ImplicitSubmit_EnterOnInput(t *testing.T) {
	doc := term.NewDocument()
	form := element.NewForm(doc)
	inp := element.NewInput(doc, "test").WithName("q")
	form.AppendChild(inp)

	submitted := false
	form.OnEvent(event.EventSubmit, func(e event.Event) {
		submitted = true
	})

	// Dispatch KeyDown Enter on the input element.
	// Capture -> Target -> Bubble sequence
	path := []event.EventTarget{form, inp}

	ke := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyEnter})
	stopped := dispatchFormEvent(ke, path)

	if !submitted {
		t.Error("Enter key on InputElement did not trigger form submission")
	}
	if !stopped {
		t.Error("expected enter key propagation to be stopped")
	}
}

func TestForm_ImplicitSubmit_ClickOnSubmitButton(t *testing.T) {
	doc := term.NewDocument()
	form := element.NewForm(doc)
	btn := element.NewButton(doc, "Submit").Type("submit")
	form.AppendChild(btn)

	submitted := false
	form.OnEvent(event.EventSubmit, func(e event.Event) {
		submitted = true
	})

	// Dispatch Click on the button element.
	path := []event.EventTarget{form, btn}

	ce := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
	stopped := dispatchFormEvent(ce, path)

	if !submitted {
		t.Error("Click on submit button did not trigger form submission")
	}
	if !stopped {
		t.Error("expected click propagation to be stopped")
	}
}

func TestForm_ImplicitSubmit_ClickOnNormalButton_NoSubmit(t *testing.T) {
	doc := term.NewDocument()
	form := element.NewForm(doc)
	btn := element.NewButton(doc, "Button").Type("button")
	form.AppendChild(btn)

	submitted := false
	form.OnEvent(event.EventSubmit, func(e event.Event) {
		submitted = true
	})

	// Dispatch Click on the button element.
	path := []event.EventTarget{form, btn}

	ce := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
	stopped := dispatchFormEvent(ce, path)

	if submitted {
		t.Error("Click on non-submit button triggered form submission")
	}
	if stopped {
		t.Error("expected propagation not to be stopped for non-submit button")
	}
}

func TestForm_ImplicitSubmit_ClickOnSubmitButtonTextChild(t *testing.T) {
	doc := term.NewDocument()
	form := element.NewForm(doc)
	btn := element.NewButton(doc, "Join")
	form.AppendChild(btn)

	submitted := false
	form.OnEvent(event.EventSubmit, func(e event.Event) {
		submitted = true
	})

	textChild := btn.FirstChild()
	if textChild == nil {
		t.Fatal("expected button to have a text child")
	}

	path := []event.EventTarget{form, btn, textChild}

	ce := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
	stopped := dispatchFormEvent(ce, path)

	if !submitted {
		t.Error("click targeting text child inside submit button did not trigger form submission")
	}
	if !stopped {
		t.Error("expected click propagation to be stopped")
	}
}
