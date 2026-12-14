//go:build ignore

package term

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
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

// OverlayProps specifies attributes for Overlay elements.
type OverlayProps struct {
	// Anchor Reference element used to position the overlay.
	Anchor dom.Element
	// ZIndex Stacking order among overlays; higher values paint on top.
	ZIndex int
	// Placement Preferred side relative to Anchor.
	Placement geom.Placement
	// Flip Flips to the opposite side when the preferred placement overflows the viewport.
	Flip bool
}

// DialogProps specifies attributes for Dialog elements.
type DialogProps struct {
	// ZIndex Stacking order in the document overlay list.
	ZIndex int
}

// FormProps specifies attributes for Form elements.
type FormProps struct {
	// OnSubmit Runs on form submission with the map of named control values.
	OnSubmit func(map[string]any)
}
