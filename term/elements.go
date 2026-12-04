package term

//go:generate go run ../internal/term/genprops

import (
	"github.com/masterkeysrd/kite/internal/term/vdom"
)

// --- VDOM Factories -----------------------------------------------------------

type BoxProps = ElementProps
type SpanProps = ElementProps
type BrProps = ElementProps
type ULProps = ElementProps
type OLProps = ElementProps
type LIProps = ElementProps
type TableProps = ElementProps
type THeadProps = ElementProps
type TBodyProps = ElementProps
type TFootProps = ElementProps
type TRProps = ElementProps

type THProps = TDProps

// Box creates a VDOM representation of a BoxElement container.
var Box = newContainerTag[BoxProps](vdom.Box)

// Div creates a VDOM representation of a BoxElement container (web div alias).
var Div = newContainerTag[BoxProps](vdom.Div)

// Span creates a VDOM representation of a SpanElement container.
var Span = newContainerTag[SpanProps](vdom.Span)

var Label = newContainerTag[LabelProps](vdom.Label)

// Button creates a VDOM representation of a ButtonElement.
var Button = newContainerTag[ButtonProps](vdom.Button)

// Checkbox creates a VDOM representation of a CheckboxElement.
var Checkbox = newLeafTag[CheckboxProps](vdom.Checkbox)

// RadioGroup creates a VDOM representation of a RadioGroupElement.
var RadioGroup = newContainerTag[RadioGroupProps](vdom.RadioGroup)

// Radio creates a VDOM representation of a RadioElement.
var Radio = newLeafTag[RadioProps](vdom.Radio)

// Select creates a VDOM representation of a SelectElement.
var Select = newContainerTag[SelectProps](vdom.Select)

// Option creates a VDOM representation of an OptionElement metadata node.
var Option = newLeafTag[OptionProps](vdom.Option)

// Input creates a VDOM representation of an InputElement.
var Input = newLeafTag[InputProps](vdom.Input)

// TextArea creates a VDOM representation of a TextAreaElement.
var TextArea = newLeafTag[TextAreaProps](vdom.TextArea)

// Table creates a VDOM representation of a TableElement.
var Table = newContainerTag[TableProps](vdom.Table)

// UL creates a VDOM representation of an UnorderedListElement (ul).
var UL = newContainerTag[ULProps](vdom.UL)

// OL creates a VDOM representation of an OrderedListElement (ol).
var OL = newContainerTag[OLProps](vdom.OL)

// LI creates a VDOM representation of a ListItemElement (li).
var LI = newContainerTag[LIProps](vdom.LI)

// THead creates a VDOM representation of a TableHeaderElement (thead).
var THead = newContainerTag[THeadProps](vdom.THead)

// TBody creates a VDOM representation of a TableBodyElement (tbody).
var TBody = newContainerTag[TBodyProps](vdom.TBody)

// TFoot creates a VDOM representation of a TableFooterElement (tfoot).
var TFoot = newContainerTag[TFootProps](vdom.TFoot)

// TR creates a VDOM representation of a TableRowElement (tr).
var TR = newContainerTag[TRProps](vdom.TR)

// TD creates a VDOM representation of a TableCellElement (td).
var TD = newContainerTag[TDProps](vdom.TD)

var TH = newContainerTag[THProps](vdom.TH)

// Br creates a VDOM representation of a BrElement.
var Br = newLeafTag[BrProps](vdom.Br)

// Overlay creates a VDOM representation of an OverlayElement.
var Overlay = newContainerTag[OverlayProps](vdom.Overlay)

// Dialog creates a VDOM representation of a DialogElement.
var Dialog = newContainerTag[DialogProps](vdom.Dialog)

// Form creates a VDOM representation of a FormElement.
var Form = newContainerTag[FormProps](vdom.Form)
