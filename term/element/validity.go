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
	_ dom.Validatable    = (*InputElement)(nil)
	_ dom.Validatable    = (*TextAreaElement)(nil)
	_ dom.Validatable    = (*SelectElement)(nil)
	_ dom.Validatable    = (*CheckboxElement)(nil)
	_ dom.Validatable    = (*RadioElement)(nil)
	_ dom.UserInteracted = (*InputElement)(nil)
)

func (inp *InputElement) validityControl() validity.Control {
	return validity.Control{
		Kind:  validity.KindText,
		Value: inp.Controller.Buffer().Value(),
	}
}

func (txa *TextAreaElement) validityControl() validity.Control {
	return validity.Control{
		Kind:  validity.KindText,
		Value: txa.Controller.Buffer().Value(),
	}
}

func (s *SelectElement) validityControl() validity.Control {
	return validity.Control{Kind: validity.KindSelect, Value: s.value}
}

func (c *CheckboxElement) validityControl() validity.Control {
	return validity.Control{Kind: validity.KindCheckbox, Checked: c.checked}
}

func (r *RadioElement) validityControl() validity.Control {
	rg := r.findGroup()

	return validity.Control{
		Kind:    validity.KindRadio,
		Checked: rg != nil && rg.Value() != "",
	}
}
