package term_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
)

func TestForm_VDOM_Instantiation_AndUpdate(t *testing.T) {
	doc := dom.NewDocument()
	container := element.NewBox(doc)

	submitCount1 := 0
	submitCount2 := 0

	props1 := term.FormProps{
		ID: "form-vdom-test",
		OnSubmit: func(data map[string]any) {
			submitCount1++
		},
	}

	formNode1 := term.Form(props1)
	root := term.CreateRootIn(container)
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
	props2 := term.FormProps{
		ID: "form-vdom-test-updated",
		OnSubmit: func(data map[string]any) {
			submitCount2++
		},
	}

	formNode2 := term.Form(props2)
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
