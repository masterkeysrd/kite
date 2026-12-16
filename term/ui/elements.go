package ui

//go:generate -command props go run ../../internal/tools/genprops -hint "go generate ./term/ui"
//go:generate props -vdom ../../internal/term/vdom

import (
	"github.com/masterkeysrd/kite/internal/term/vdom"
)

// BoxProps configures [Box].
type BoxProps = ElementProps

// SpanProps configures [Span].
type SpanProps = ElementProps

// BrProps configures [Br].
type BrProps = ElementProps

// ULProps configures [UL].
type ULProps = ElementProps

// OLProps configures [OL].
type OLProps = ElementProps

// LIProps configures [LI].
type LIProps = ElementProps

// TableProps configures [Table].
type TableProps = ElementProps

// THeadProps configures [THead].
type THeadProps = ElementProps

// TBodyProps configures [TBody].
type TBodyProps = ElementProps

// TFootProps configures [TFoot].
type TFootProps = ElementProps

// TRProps configures [TR].
type TRProps = ElementProps

// THProps configures [TH].
type THProps = TDProps

// Box creates a generic container for block, flex, or grid layout.
var Box = newContainerTag[BoxProps](vdom.Box)

// Canvas displays a retained bitmap.
var Canvas = newLeafTag[CanvasProps](vdom.Canvas)

// Span creates an inline container for styled text runs.
var Span = newContainerTag[SpanProps](vdom.Span)

// Label captions a control and focuses or activates it when clicked.
var Label = newContainerTag[LabelProps](vdom.Label)

// Button creates a focusable control activated by click, Space, or Enter.
var Button = newContainerTag[ButtonProps](vdom.Button)

// Checkbox creates a toggle control with checked and unchecked states.
var Checkbox = newLeafTag[CheckboxProps](vdom.Checkbox)

// RadioGroup owns a set of [Radio] options and keeps one selected.
var RadioGroup = newContainerTag[RadioGroupProps](vdom.RadioGroup)

// Radio represents one selectable choice inside a [RadioGroup].
var Radio = newLeafTag[RadioProps](vdom.Radio)

// Select lets the user choose one [Option] from a dropdown overlay.
var Select = newContainerTag[SelectProps](vdom.Select)

// Option defines one selectable choice inside a [Select].
var Option = newLeafTag[OptionProps](vdom.Option)

// Input creates a single-line editable text field.
var Input = newLeafTag[InputProps](vdom.Input)

// TextArea creates a multi-line editable text field.
var TextArea = newLeafTag[TextAreaProps](vdom.TextArea)

// Table lays out rows, columns, and spanned cells.
var Table = newContainerTag[TableProps](vdom.Table)

// UL creates a bulleted list container for [LI] items.
var UL = newContainerTag[ULProps](vdom.UL)

// OL creates a numbered list container for [LI] items.
var OL = newContainerTag[OLProps](vdom.OL)

// LI creates a list item inside [UL] or [OL].
var LI = newContainerTag[LIProps](vdom.LI)

// THead groups header rows inside a [Table].
var THead = newContainerTag[THeadProps](vdom.THead)

// TBody groups body rows inside a [Table].
var TBody = newContainerTag[TBodyProps](vdom.TBody)

// TFoot groups footer rows inside a [Table].
var TFoot = newContainerTag[TFootProps](vdom.TFoot)

// TR creates a row inside a [Table] section.
var TR = newContainerTag[TRProps](vdom.TR)

// TD creates a data cell inside a [TR].
var TD = newContainerTag[TDProps](vdom.TD)

// TH creates a header cell inside a [TR].
var TH = newContainerTag[THProps](vdom.TH)

// Br forces a line break inside inline content.
var Br = newLeafTag[BrProps](vdom.Br)

// Overlay renders a floating layer positioned against an anchor element.
var Overlay = newContainerTag[OverlayProps](vdom.Overlay)

// Dialog renders a full-viewport modal layer that traps keyboard focus.
var Dialog = newContainerTag[DialogProps](vdom.Dialog)

// Form groups named controls to collect values, submit, and reset.
var Form = newContainerTag[FormProps](vdom.Form)
