package gfx

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// Tags whose props are exactly [ElementProps].
type (
	// SpanProps configures a [Span] element.
	SpanProps ElementProps
	// BrProps configures a [Br] element.
	BrProps ElementProps
	// ULProps configures a [UL] element.
	ULProps ElementProps
	// OLProps configures an [OL] element.
	OLProps ElementProps
	// LIProps configures an [LI] element.
	LIProps ElementProps
	// TableProps configures a [Table] element.
	TableProps ElementProps
	// TableGroupProps configures [THead], [TBody] and [TFoot] elements.
	TableGroupProps ElementProps
	// TableRowProps configures a [TR] element.
	TableRowProps ElementProps
)

// HostRef returns the ref setter for the [Span] host element.
func (p SpanProps) HostRef() kitex.RefSetter { return p.Ref }

// HostRef returns the ref setter for the [Br] host element.
func (p BrProps) HostRef() kitex.RefSetter { return p.Ref }

// HostRef returns the ref setter for the [UL] host element.
func (p ULProps) HostRef() kitex.RefSetter { return p.Ref }

// HostRef returns the ref setter for the [OL] host element.
func (p OLProps) HostRef() kitex.RefSetter { return p.Ref }

// HostRef returns the ref setter for the [LI] host element.
func (p LIProps) HostRef() kitex.RefSetter { return p.Ref }

// HostRef returns the ref setter for the [Table] host element.
func (p TableProps) HostRef() kitex.RefSetter { return p.Ref }

// HostRef returns the ref setter for the table group host element.
func (p TableGroupProps) HostRef() kitex.RefSetter { return p.Ref }

// HostRef returns the ref setter for the [TR] host element.
func (p TableRowProps) HostRef() kitex.RefSetter { return p.Ref }

// TableCellProps configures [TD] and [TH] elements. The fields before ColSpan
// are the shared [ElementProps].
type TableCellProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	// ColSpan is the number of columns the cell covers. Zero means one.
	ColSpan int
	// RowSpan is the number of rows the cell covers. Zero means one.
	RowSpan int
}

// HostRef returns the ref setter for the cell host element.
func (p TableCellProps) HostRef() kitex.RefSetter { return p.Ref }

// LabelProps configures a [Label] element. The fields before For are the
// shared [ElementProps].
type LabelProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	// For is the ID of the control the label captions. When empty, the label
	// captions the first control it contains.
	For string
}

// HostRef returns the ref setter for the [Label] host element.
func (p LabelProps) HostRef() kitex.RefSetter { return p.Ref }

// CheckboxProps configures a [Checkbox] element. The fields before Checked are
// the shared [ElementProps].
type CheckboxProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	// Checked is the initial state. It replaces the state whenever the prop
	// changes, so update it only to overwrite what the user chose.
	Checked bool
	// Name identifies the control to a form.
	Name string
	// OnChange receives the new state after the user toggles the checkbox.
	OnChange func(bool)
}

// HostRef returns the ref setter for the [Checkbox] host element.
func (p CheckboxProps) HostRef() kitex.RefSetter { return p.Ref }

// RadioGroupProps configures a [RadioGroup] element. The fields before Value
// are the shared [ElementProps].
type RadioGroupProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	// Value is the value of the selected radio. It replaces the selection
	// whenever the prop changes.
	Value string
	// Name identifies the group to a form.
	Name string
	// OnChange receives the value of the radio the user selects.
	OnChange func(string)
}

// HostRef returns the ref setter for the [RadioGroup] host element.
func (p RadioGroupProps) HostRef() kitex.RefSetter { return p.Ref }

// RadioProps configures a [Radio] element. The fields before Value are the
// shared [ElementProps].
type RadioProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	// Value is the value the radio selects in its group.
	Value string
	// Name identifies the radio to a form.
	Name string
}

// HostRef returns the ref setter for the [Radio] host element.
func (p RadioProps) HostRef() kitex.RefSetter { return p.Ref }

// ProgressProps configures a [Progress] element. The fields before Value are
// the shared [ElementProps].
type ProgressProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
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

// HostRef returns the ref setter for the [Progress] host element.
func (p ProgressProps) HostRef() kitex.RefSetter { return p.Ref }

// DialogProps configures a [Dialog] element. The fields before ZIndex are the
// shared [ElementProps].
type DialogProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	// ZIndex is the dialog's stacking order among overlays. Zero means 1000.
	ZIndex int
	// OnCancel runs when the user presses Escape or clicks the dimmed area
	// around the content. The dialog stays open until you stop rendering it.
	OnCancel func()
}

// HostRef returns the ref setter for the [Dialog] host element.
func (p DialogProps) HostRef() kitex.RefSetter { return p.Ref }

// TextAreaProps configures a [TextArea] element. The fields before Value are
// the shared [ElementProps].
type TextAreaProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	// Value is the initial text. It replaces the text whenever the prop changes.
	Value string
	// Placeholder is a hint shown while the field is empty. It is never the value.
	Placeholder string
	// Name identifies the field to a form.
	Name string
	// OnChange receives the new text after every edit.
	OnChange func(string)
}

// HostRef returns the ref setter for the [TextArea] host element.
func (p TextAreaProps) HostRef() kitex.RefSetter { return p.Ref }

// SelectProps configures a [Select] element. The fields before Value are the
// shared [ElementProps].
type SelectProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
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

// HostRef returns the ref setter for the [Select] host element.
func (p SelectProps) HostRef() kitex.RefSetter { return p.Ref }

// SelectOptionProps configures a [SelectOption] element. The fields before
// Value are the shared [ElementProps].
type SelectOptionProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	// Value is what the option reports to its select.
	Value string
	// Label is the text shown for the option.
	Label string
}

// HostRef returns the ref setter for the [SelectOption] host element.
func (p SelectOptionProps) HostRef() kitex.RefSetter { return p.Ref }
