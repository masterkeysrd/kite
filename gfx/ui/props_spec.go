//go:build ignore

package ui

import (
	"image"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/style"
)

// ButtonProps configures a [Button] element.
type ButtonProps struct {
	// OnPress handles clicks without an event argument, independently of OnClick.
	OnPress func()
}

// TextInputProps configures a [TextInput] element.
type TextInputProps struct {
	// Value sets the initial text and replaces it when the prop changes.
	Value string
	// Placeholder is shown when the input is empty.
	Placeholder string
	// Name identifies the input as a form control.
	Name string
	// Password masks the displayed text without changing the underlying value.
	Password bool
	// OnChange receives the updated text after an edit.
	OnChange func(string)
}

// ImageProps configures a [Image] element.
type ImageProps struct {
	// Source is the image to display.
	Source image.Image
}

// TableCellProps configures [TD] and [TH] elements. The fields before ColSpan
// are the shared [ElementProps].
type TableCellProps struct {
	// ColSpan is the number of columns the cell covers. Zero means one.
	ColSpan int
	// RowSpan is the number of rows the cell covers. Zero means one.
	RowSpan int
}

// LabelProps configures a [Label] element. The fields before For are the
// shared [ElementProps].
type LabelProps struct {
	// For is the ID of the control the label captions. When empty, the label
	// captions the first control it contains.
	For string
}

// CheckboxProps configures a [Checkbox] element. The fields before Checked are
// the shared [ElementProps].
type CheckboxProps struct {
	// Checked is the initial state. It replaces the state whenever the prop
	// changes, so update it only to overwrite what the user chose.
	Checked bool
	// Name identifies the control to a form.
	Name string
	// OnChange receives the new state after the user toggles the checkbox.
	OnChange func(bool)
}

// RadioGroupProps configures a [RadioGroup] element. The fields before Value
// are the shared [ElementProps].
type RadioGroupProps struct {
	// Value is the value of the selected radio. It replaces the selection
	// whenever the prop changes.
	Value string
	// Name identifies the group to a form.
	Name string
	// OnChange receives the value of the radio the user selects.
	OnChange func(string)
}

// RadioProps configures a [Radio] element. The fields before Value are the
// shared [ElementProps].
type RadioProps struct {
	// Value is the value the radio selects in its group.
	Value string
	// Name identifies the radio to a form.
	Name string
}

// ProgressProps configures a [Progress] element. The fields before Value are
// the shared [ElementProps].
type ProgressProps struct {
	// Value is how much of the task is done, from 0 to Max.
	Value float32
	// Max is the value that counts as complete. Zero means 1.
	Max float32
	// Indeterminate shows a moving segment instead of a value, for tasks whose
	// length is unknown.
	Indeterminate bool
	// FillStyle styles the filled part of the bar.
	FillStyle style.Style
}

// DialogProps configures a [Dialog] element. The fields before ZIndex are the
// shared [ElementProps].
type DialogProps struct {
	// Open shows the dialog while true and closes it while false. A dialog
	// is closed until Open is true. The prop is applied when it changes.
	Open bool
	// Modal opens the dialog in the top layer with the rest of the document
	// inert. A non-modal dialog stays in the normal flow.
	Modal bool
	// ClosedBy picks which user actions close the dialog.
	ClosedBy dom.DialogClosedBy
	// ReturnValue is the dialog's return value, reported with close.
	ReturnValue string
	// ZIndex is the modal dialog's stacking order among overlays. Zero means
	// 1000.
	ZIndex int
	// OnCancel runs when the user asks to close the dialog, with Escape or a
	// click on the backdrop. Preventing the event keeps the dialog open.
	OnCancel func(event.Event)
	// OnClose runs after the dialog closed. Set Open to false here.
	OnClose func(event.Event)
}

// TextAreaProps configures a [TextArea] element. The fields before Value are
// the shared [ElementProps].
type TextAreaProps struct {
	// Value is the initial text. It replaces the text whenever the prop changes.
	Value string
	// Placeholder is a hint shown while the field is empty. It is never the value.
	Placeholder string
	// Name identifies the field to a form.
	Name string
	// OnChange receives the new text after every edit.
	OnChange func(string)
}

// SelectProps configures a [Select] element. The fields before Value are the
// shared [ElementProps].
type SelectProps struct {
	// Value is the value of the selected option. It replaces the selection
	// whenever the prop changes.
	Value string
	// Placeholder is shown while no option is selected. Empty means "Select…".
	Placeholder string
	// Name identifies the control to a form.
	Name string
	// OnChange receives the value of the option the user chooses.
	OnChange func(string)
}

// SelectOptionProps configures a [SelectOption] element. The fields before
// Value are the shared [ElementProps].
//
//genprops:vdom OptionProps
type SelectOptionProps struct {
	// Value is what the option reports to its select.
	Value string
	// Label is the text shown for the option.
	Label string
}
