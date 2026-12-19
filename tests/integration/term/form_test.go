package term_test

import (
	"maps"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/form"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/ui"
)

func TestForm_VDOM_Instantiation_AndUpdate(t *testing.T) {
	doc := term.NewDocument()
	container := element.NewBox(doc)

	submitCount1 := 0
	submitCount2 := 0

	props1 := ui.FormProps{
		ID: "form-vdom-test",
		OnSubmit: func(data map[string]any) {
			submitCount1++
		},
	}

	formNode1 := ui.Form(props1)
	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(formNode1)

	realForm := container.FirstChild().(*element.FormElement)

	if realForm.ID() != "form-vdom-test" {
		t.Errorf("expected form ID to be 'form-vdom-test', got %q", realForm.ID())
	}

	// Dispatch submit event and verify OnSubmit callback is fired.
	realForm.DispatchEvent(event.NewSubmitEvent(map[string]any{"username": "test"}))
	if submitCount1 != 1 {
		t.Errorf("expected submitCount1 to be 1, got %d", submitCount1)
	}

	// Update props with new OnSubmit handler and ID.
	props2 := ui.FormProps{
		ID: "form-vdom-test-updated",
		OnSubmit: func(data map[string]any) {
			submitCount2++
		},
	}

	formNode2 := ui.Form(props2)
	root.Render(formNode2)

	if realForm.ID() != "form-vdom-test-updated" {
		t.Errorf("expected form ID to be 'form-vdom-test-updated', got %q", realForm.ID())
	}

	// Dispatch submit event and verify the updated OnSubmit callback is fired.
	realForm.DispatchEvent(event.NewSubmitEvent(map[string]any{"username": "test"}))
	if submitCount1 != 1 {
		t.Errorf("expected submitCount1 to remain 1, got %d", submitCount1)
	}
	if submitCount2 != 1 {
		t.Errorf("expected submitCount2 to be 1, got %d", submitCount2)
	}
}

func TestFormRefChangeBlurAndReset(t *testing.T) {
	type profile struct {
		Name string `form:"name"`
		Age  int    `form:"age"`
	}
	validate := func(v profile) map[string]string {
		errs := map[string]string{}
		if v.Name == "" {
			errs["name"] = "required"
		}
		if v.Age < 18 {
			errs["age"] = "too young"
		}

		return errs
	}

	doc := term.NewDocument()
	input := element.NewInput(doc, "").WithName("name")
	age := element.NewInput(doc, "").WithName("age")
	node := element.NewForm(doc, input, age)
	doc.Body().AppendChild(node)

	var api form.API[profile]
	app := kitex.FC("FormEvents", func(kitex.NoProps) kitex.Node {
		api = form.Use(form.Options[profile]{Mode: form.ValidateOnBlur, Validate: validate})
		api.Ref.Current = node

		return kitex.Empty()
	})
	h := kitextest.Render(t, app())
	input.SetValue("Ada")
	age.SetValue("12")
	input.DispatchEvent(event.NewChange("Ada"))
	h.Flush()
	state := api.State()
	want := profile{Name: "Ada", Age: 12}
	if state.Values != want || !state.IsDirty || len(state.Errors) != 0 || state.Touched["name"] {
		t.Fatalf("after change: %+v", state)
	}

	input.DispatchEvent(event.NewFocusEvent(event.EventFocusOut, nil))
	h.Flush()
	state = api.State()
	if !state.Touched["name"] || state.Errors["name"] != "" {
		t.Fatalf("after blur: %+v", state)
	}
	if state.Values != want || !state.IsDirty {
		t.Fatalf("blur changed the edited values: %+v", state)
	}

	node.Reset()
	h.Flush()
	state = api.State()
	if got := node.Values(); !maps.Equal(got, map[string]any{"name": "", "age": ""}) {
		t.Fatalf("controls after reset: %v", got)
	}
	if state.Values != (profile{}) || state.IsDirty {
		t.Fatalf("values after reset: %+v", state)
	}
	if len(state.Touched) != 0 || len(state.Errors) != 0 {
		t.Fatalf("validation after reset: %+v", state)
	}
}

func TestResetSynchronizesOptionalFormRef(t *testing.T) {
	doc := term.NewDocument()
	input := element.NewInput(doc, "before").WithName("name")
	node := element.NewForm(doc, input)
	doc.Body().AppendChild(node)

	var api form.API[TestData]
	app := kitex.FC("FormRef", func(kitex.NoProps) kitex.Node {
		api = form.Use(form.Options[TestData]{})
		api.Ref.Current = node

		return kitex.Empty()
	})
	h := kitextest.Render(t, app())
	api.Reset(TestData{Name: "after"})
	h.Flush()
	if got := node.Values()["name"]; got != "after" {
		t.Fatalf("form name after reset = %v, want after", got)
	}
}
