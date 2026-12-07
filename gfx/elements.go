package gfx

//go:generate go run ../internal/tools/genprops -vdom ../internal/gfx/vdom

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/vdom"
	"github.com/masterkeysrd/kite/kitex"
)

// StylableProps is satisfied by ElementProps and all GFX tag *Props structs.
type StylableProps[P any] interface {
	withStyle(style.Style) P
}

// ContainerTag is a built-in GFX VDOM element constructor that accepts props and variadic children.
// Call Tag(props, children...) for full props, or Tag.Style(s, children...) when only setting Style.
type ContainerTag[P StylableProps[P]] func(props P, children ...kitex.Node) kitex.Node

// Style constructs the element with only Style set on its zero-value props.
func (t ContainerTag[P]) Style(s style.Style, children ...kitex.Node) kitex.Node {
	if t == nil {
		return kitex.Empty()
	}
	var zero P
	return kitex.TrackHostSource(t(zero.withStyle(s), children...))
}

type documentHost interface {
	Document() dom.Document
}

func registerContainer[P StylableProps[P], V any](
	tag string,
	create func(dom.Document, *V) dom.Node,
	apply func(dom.Node, *V, *V),
	props func(*P) *V,
) ContainerTag[P] {
	return kitex.NewHostContainer(
		tag,
		func(host kitex.Host, p *P) kitex.HostNode {
			return create(host.(documentHost).Document(), props(p))
		},
		func(node kitex.HostNode, old, next *P) {
			apply(node.(dom.Node), props(old), props(next))
		},
	)
}

// View creates a general-purpose container for child nodes.
var View = registerContainer("view", vdom.NewView, vdom.ApplyView,
	func(p *ViewProps) *vdom.ViewProps {
		return (*vdom.ViewProps)(p)
	},
)

// Text creates an inline container for styled text.
var Text = registerContainer("text", vdom.NewText, vdom.ApplyText,
	func(p *TextProps) *vdom.TextProps {
		return (*vdom.TextProps)(p)
	},
)

// Button creates a control that can be activated by mouse or keyboard.
var Button = registerContainer("button", vdom.NewButton, vdom.ApplyButton,
	func(p *ButtonProps) *vdom.ButtonProps {
		return (*vdom.ButtonProps)(p)
	},
)

// TextInput creates an editable text field configured by [TextInputProps].
var TextInput = registerContainer("textinput", vdom.NewTextInput, vdom.ApplyTextInput,
	func(p *TextInputProps) *vdom.TextInputProps {
		return (*vdom.TextInputProps)(p)
	},
)

// Overlay creates a container that can be positioned relative to an anchor element.
var Overlay = registerContainer("overlay", vdom.NewOverlay, vdom.ApplyOverlay,
	func(p *OverlayProps) *vdom.OverlayProps {
		return (*vdom.OverlayProps)(p)
	},
)

// Image displays the source supplied in [ImageProps].
var Image = registerContainer("image", vdom.NewImage, vdom.ApplyImage,
	func(p *ImageProps) *vdom.ImageProps {
		return (*vdom.ImageProps)(p)
	},
)

// Div is an alternative name for [View].
var Div = View

// Span creates an inline container, like an HTML span.
var Span = registerContainer("span", vdom.NewSpan, vdom.ApplySpan,
	func(p *SpanProps) *vdom.SpanProps { return (*vdom.SpanProps)(p) },
)

// Br forces a line break inside inline content.
var Br = registerContainer("br", vdom.NewBr, vdom.ApplyBr,
	func(p *BrProps) *vdom.BrProps { return (*vdom.BrProps)(p) },
)

// Label captions a control, and activates it when clicked.
var Label = registerContainer("label", vdom.NewLabel, vdom.ApplyLabel,
	func(p *LabelProps) *vdom.LabelProps { return (*vdom.LabelProps)(p) },
)

// Checkbox creates a control with an on and an off state.
var Checkbox = registerContainer("checkbox", vdom.NewCheckbox, vdom.ApplyCheckbox,
	func(p *CheckboxProps) *vdom.CheckboxProps { return (*vdom.CheckboxProps)(p) },
)

// RadioGroup owns a set of [Radio] elements and keeps one of them selected.
var RadioGroup = registerContainer("radiogroup", vdom.NewRadioGroup, vdom.ApplyRadioGroup,
	func(p *RadioGroupProps) *vdom.RadioGroupProps { return (*vdom.RadioGroupProps)(p) },
)

// Radio is one choice in a [RadioGroup].
var Radio = registerContainer("radio", vdom.NewRadio, vdom.ApplyRadio,
	func(p *RadioProps) *vdom.RadioProps { return (*vdom.RadioProps)(p) },
)

// Progress shows how far a task has come.
var Progress = registerContainer("progress", vdom.NewProgress, vdom.ApplyProgress,
	func(p *ProgressProps) *vdom.ProgressProps { return (*vdom.ProgressProps)(p) },
)

// Dialog is a modal layer that centers its child and traps focus.
var Dialog = registerContainer("dialog", vdom.NewDialog, vdom.ApplyDialog,
	func(p *DialogProps) *vdom.DialogProps { return (*vdom.DialogProps)(p) },
)

// TextArea creates an editable multi-line text field configured by [TextAreaProps].
var TextArea = registerContainer("textarea", vdom.NewTextArea, vdom.ApplyTextArea,
	func(p *TextAreaProps) *vdom.TextAreaProps { return (*vdom.TextAreaProps)(p) },
)

// UL creates a bulleted list.
var UL = registerContainer("ul", vdom.NewUL, vdom.ApplyUL,
	func(p *ULProps) *vdom.ULProps { return (*vdom.ULProps)(p) },
)

// OL creates a numbered list.
var OL = registerContainer("ol", vdom.NewOL, vdom.ApplyOL,
	func(p *OLProps) *vdom.OLProps { return (*vdom.OLProps)(p) },
)

// LI creates a list item.
var LI = registerContainer("li", vdom.NewLI, vdom.ApplyLI,
	func(p *LIProps) *vdom.LIProps { return (*vdom.LIProps)(p) },
)

// Table lays its rows and cells out as a grid.
var Table = registerContainer("table", vdom.NewTable, vdom.ApplyTable,
	func(p *TableProps) *vdom.TableProps { return (*vdom.TableProps)(p) },
)

// THead groups the header rows of a [Table].
var THead = registerContainer("thead", vdom.NewTHead, vdom.ApplyTableGroup,
	func(p *TableGroupProps) *vdom.TableGroupProps { return (*vdom.TableGroupProps)(p) },
)

// TBody groups the body rows of a [Table].
var TBody = registerContainer("tbody", vdom.NewTBody, vdom.ApplyTableGroup,
	func(p *TableGroupProps) *vdom.TableGroupProps { return (*vdom.TableGroupProps)(p) },
)

// TFoot groups the footer rows of a [Table].
var TFoot = registerContainer("tfoot", vdom.NewTFoot, vdom.ApplyTableGroup,
	func(p *TableGroupProps) *vdom.TableGroupProps { return (*vdom.TableGroupProps)(p) },
)

// TR is one row of a [Table].
var TR = registerContainer("tr", vdom.NewTR, vdom.ApplyTR,
	func(p *TableRowProps) *vdom.TableRowProps { return (*vdom.TableRowProps)(p) },
)

// TD is a data cell of a [Table] row.
var TD = registerContainer("td", vdom.NewTD, vdom.ApplyTableCell,
	func(p *TableCellProps) *vdom.TableCellProps { return (*vdom.TableCellProps)(p) },
)

// TH is a header cell of a [Table] row.
var TH = registerContainer("th", vdom.NewTH, vdom.ApplyTableCell,
	func(p *TableCellProps) *vdom.TableCellProps { return (*vdom.TableCellProps)(p) },
)

// Select lets the user pick one [Option] from a menu.
var Select = registerContainer("select", vdom.NewSelect, vdom.ApplySelect,
	func(p *SelectProps) *vdom.SelectProps { return (*vdom.SelectProps)(p) },
)

// SelectOption is one choice in a [Select]. It has no children; its label comes
// from [SelectOptionProps].
var SelectOption = registerContainer("option", vdom.NewOption, vdom.ApplyOption,
	func(p *SelectOptionProps) *vdom.OptionProps { return (*vdom.OptionProps)(p) },
)
