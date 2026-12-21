package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/validity"
)

// validityState is the embedded HTML constraint-validation state. Its exported
// methods are promoted onto each control and implement dom.Validatable.
type validityState = validity.State

// Compile-time guards for controls that take part in constraint validation.
var (
	_ dom.Validatable    = (*TextInputElement)(nil)
	_ dom.Validatable    = (*TextAreaElement)(nil)
	_ dom.Validatable    = (*SelectElement)(nil)
	_ dom.Validatable    = (*CheckboxElement)(nil)
	_ dom.Validatable    = (*RadioElement)(nil)
	_ dom.UserInteracted = (*TextInputElement)(nil)
)

func (el *TextInputElement) validityControl() validity.Control {
	return validity.Control{
		Kind:  validity.KindText,
		Value: el.editor.CommittedValue(),
	}
}

func (el *TextAreaElement) validityControl() validity.Control {
	return validity.Control{
		Kind:  validity.KindText,
		Value: el.editor.CommittedValue(),
	}
}

func (s *SelectElement) validityControl() validity.Control {
	return validity.Control{Kind: validity.KindSelect, Value: s.value}
}

func (c *CheckboxElement) validityControl() validity.Control {
	return validity.Control{Kind: validity.KindCheckbox, Checked: c.checked}
}

func (r *RadioElement) validityControl() validity.Control {
	g := r.findGroup()

	return validity.Control{
		Kind:    validity.KindRadio,
		Checked: g != nil && g.value != "",
	}
}
