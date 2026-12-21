//go:build ignore

package ui

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

// CanvasProps configures a retained terminal bitmap.
type CanvasProps struct {
	// Width sets the bitmap width in drawing units.
	Width int
	// Height sets the bitmap height in drawing units.
	Height int
	// Mode sets the drawing units per terminal cell.
	Mode element.CanvasMode
}

// LabelProps specifies attributes for Label elements.
type LabelProps struct {
	// For ID of the target control; when empty, targets the first labelable descendant.
	For string
}

// ButtonProps specifies attributes for Button elements.
type ButtonProps struct {
	// OnPress Runs on click, Space, or Enter when the button is enabled.
	OnPress func()
	// Active Marks the button as pressed.
	Active bool
	// Type Form action type: "submit" (default in a Form), "button", or "reset".
	Type string
}

// CheckboxProps specifies attributes for Checkbox elements.
type CheckboxProps struct {
	// Checked Initial checked state; updates the control when the prop changes.
	Checked bool
	// OnCheckedChange Runs with the new boolean state after a user toggle.
	OnCheckedChange func(bool)
	// UncheckedGlyph Custom glyph shown when unchecked (defaults to "[ ]").
	UncheckedGlyph string
	// CheckedGlyph Custom glyph shown when checked (defaults to "[X]").
	CheckedGlyph string
	// Name Field name used when collecting Form values.
	Name string
}

// RadioGroupProps specifies attributes for RadioGroup elements.
type RadioGroupProps struct {
	// Value Selected radio value; synchronizes descendant Radio elements.
	Value string
	// OnValueChange Runs with the selected radio value after a user change.
	OnValueChange func(string)
}

// RadioProps specifies attributes for Radio elements.
type RadioProps struct {
	// Value Option value reported to the enclosing RadioGroup.
	Value string
	// UncheckedGlyph Custom glyph shown when unselected (defaults to "( )").
	UncheckedGlyph string
	// CheckedGlyph Custom glyph shown when selected (defaults to "(•)").
	CheckedGlyph string
	// Name Field name used when collecting Form values.
	Name string
}

// SelectProps specifies attributes for Select elements.
type SelectProps struct {
	// Value Selected option value.
	Value string
	// OnValueChange Runs with the chosen option value after a user selection.
	OnValueChange func(string)
	// Name Field name used when collecting Form values.
	Name string
}

// OptionProps specifies attributes for Option elements.
type OptionProps struct {
	// Text Display label shown in the dropdown menu.
	Text string
	// Value Underlying value reported by Select when chosen.
	Value string
}

// InputProps specifies attributes for Input elements.
type InputProps struct {
	// OnValueChange Runs with the updated string after each user edit.
	OnValueChange func(string)
	// Value Initial text value; replaces the field content when the prop changes.
	Value string
	// Name Field name used when collecting Form values.
	Name string
	// Placeholder Hint shown while the field is empty; never submitted as a value.
	Placeholder string
	// PlaceholderStyle Style applied to the placeholder text.
	PlaceholderStyle style.Style
	// Mask Custom rune used to mask characters when Password is true.
	Mask rune
	// Password Masks rendered glyphs without changing the underlying value.
	Password bool
}

// TextAreaProps specifies attributes for TextArea elements.
type TextAreaProps struct {
	// OnValueChange Runs with the full text after each user edit.
	OnValueChange func(string)
	// Value Initial multi-line text; replaces content when the prop changes.
	Value string
	// Name Field name used when collecting Form values.
	Name string
	// Placeholder Hint shown while the field is empty.
	Placeholder string
	// PlaceholderStyle Style applied to the placeholder text.
	PlaceholderStyle style.Style
}

// TDProps specifies attributes for TD and TH table cells.
type TDProps struct {
	// ColSpan Number of columns the cell spans (0 means 1).
	ColSpan int
	// RowSpan Number of rows the cell spans (0 means 1).
	RowSpan int
}

// DialogProps specifies attributes for Dialog elements.
type DialogProps struct {
	// Open Shows the dialog while true and closes it while false. A dialog
	// is closed until Open is true. The prop is applied when it changes.
	Open bool
	// Modal Opens the dialog in the top layer with the rest of the document
	// inert. A non-modal dialog stays in the normal flow.
	Modal bool
	// ClosedBy Picks which user actions close the dialog.
	ClosedBy dom.DialogClosedBy
	// ReturnValue The dialog's return value, reported with close.
	ReturnValue string
	// ZIndex Stacking order of the modal dialog among overlays. Zero means 1000.
	ZIndex int
	// OnCancel Runs when the user asks to close the dialog, with Escape or a
	// click on the backdrop. Preventing the event keeps the dialog open.
	OnCancel func(event.Event)
	// OnClose Runs after the dialog closed. Set Open to false here.
	OnClose func(event.Event)
}

// FormProps specifies attributes for Form elements.
type FormProps struct {
	// OnSubmit Runs on form submission with the map of named control values.
	OnSubmit func(map[string]any)
}
