package dom

// ValidityState reports which HTML constraints a control currently violates.
// The zero value is valid.
type ValidityState struct {
	// ValueMissing is set when a required control has no value.
	ValueMissing bool
	// TypeMismatch is set when the value is not a valid email or URL.
	TypeMismatch bool
	// PatternMismatch is set when the value does not fully match "pattern".
	PatternMismatch bool
	// TooLong is set when the value exceeds "maxlength".
	TooLong bool
	// TooShort is set when a non-empty value is below "minlength".
	TooShort bool
	// RangeUnderflow is set when a number is below "min".
	RangeUnderflow bool
	// RangeOverflow is set when a number is above "max".
	RangeOverflow bool
	// StepMismatch is set when a number does not sit on a "step" increment.
	StepMismatch bool
	// BadInput is set when the value cannot be converted to the control type.
	BadInput bool
	// CustomError is set while SetCustomValidity holds a non-empty message.
	CustomError bool
}

// Valid reports whether no constraint is violated.
func (v ValidityState) Valid() bool {
	return v == ValidityState{}
}

// Validatable is a form control that takes part in HTML constraint validation
// on the document loop.
type Validatable interface {
	FormControl

	// Validity reports the violated constraints, ignoring WillValidate.
	Validity() ValidityState
	// ValidationMessage returns the custom message while CustomError is set,
	// otherwise a description of the first violated constraint. It is empty
	// when the control is valid or WillValidate is false.
	ValidationMessage() string
	// WillValidate reports whether the control is a candidate for validation.
	// Disabled, read-only and inert controls and those inside a disabled
	// ancestor are barred.
	WillValidate() bool
	// CheckValidity reports whether the control is valid. An invalid control
	// that will validate fires a non-bubbling cancelable "invalid" event.
	CheckValidity() bool
	// ReportValidity behaves like CheckValidity, marks the control as
	// user-interacted for :user-invalid and, when the event is not prevented,
	// focuses the control.
	ReportValidity() bool
	// SetCustomValidity sets the custom error message. An empty message clears
	// the custom error.
	SetCustomValidity(message string)
}

// UserInteracted is implemented by validatable controls that record user
// interaction. :user-invalid matches only after it reports true.
type UserInteracted interface {
	// UserInteracted reports whether the user, a failed ReportValidity or a
	// form submission has touched the control since the last reset.
	UserInteracted() bool
	// SetUserInteracted records or clears the interaction.
	SetUserInteracted(interacted bool)
}
