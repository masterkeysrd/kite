package ui

//go:generate -command props go run ../../internal/tools/genprops -hint "go generate ./gfx/ui"
//go:generate props -base elements.go -vdom ../../internal/gfx/vdom

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gfx/vdom"
	domhost "github.com/masterkeysrd/kite/internal/vdom"
	"github.com/masterkeysrd/kite/kitex"
)

// ElementProps defines the properties shared by GFX tags.
type ElementProps struct {
	// Key identifies this element among its siblings during reconciliation.
	Key string
	// ID identifies the element in the document.
	ID string
	// Class sets the element's class attribute.
	Class string
	// Role sets the element's accessibility role.
	Role string
	// AccessibleLabel names the element for assistive technology.
	AccessibleLabel string
	// Aria declares typed ARIA attributes. Name the element with
	// AccessibleLabel and set the role with Role.
	Aria dom.AriaProps
	// Style supplies the element's author-defined style.
	Style style.Style
	// Hidden hides the element from view.
	Hidden bool
	// Inert makes the element and its subtree ignore pointer, focus,
	// selection and accessibility interaction.
	Inert bool
	// Popover makes the element a popover of the given mode. A popover is
	// hidden until ShowPopover or TogglePopover shows it in the top layer.
	Popover dom.PopoverMode
	// Disabled sets the disabled state on elements that support it.
	Disabled bool
	// Ref receives the underlying host element.
	Ref kitex.RefSetter
	// OnClick handles click events.
	OnClick func(*event.MouseEvent)
	// OnKeyDown handles key presses.
	OnKeyDown func(*event.KeyEvent)
	// OnMouseDown handles mouse button presses.
	OnMouseDown func(*event.MouseEvent)
	// OnMouseUp handles mouse button releases.
	OnMouseUp func(*event.MouseEvent)
	// OnWheel handles wheel input.
	OnWheel func(*event.WheelEvent)
	// OnFocus runs when the element gains focus.
	OnFocus func(*event.FocusEvent)
	// OnBlur runs when the element loses focus.
	OnBlur func(*event.FocusEvent)
	// OnBeforeInput handles cancelable beforeinput events.
	OnBeforeInput func(*event.InputEvent)
	// OnInput handles input events.
	OnInput func(*event.InputEvent)
	// OnScroll handles scroll events.
	OnScroll func(*event.ScrollEvent)
	// OnBeforeToggle handles beforetoggle events before a popover opens or
	// closes. Preventing the default of an opening event keeps it closed.
	OnBeforeToggle func(*event.ToggleEvent)
	// OnToggle handles toggle events after a popover opened or closed.
	OnToggle func(*event.ToggleEvent)
	// OnInvalid handles invalid events when a control fails constraint
	// validation. Preventing the default keeps ReportValidity from focusing it.
	OnInvalid func(event.Event)
	// Draggable makes the element a drag source.
	Draggable bool
	// OnPointerDown handles pointer presses.
	OnPointerDown func(*event.PointerEvent)
	// OnPointerMove handles pointer movement.
	OnPointerMove func(*event.PointerEvent)
	// OnPointerUp handles pointer releases.
	OnPointerUp func(*event.PointerEvent)
	// OnPointerCancel handles canceled pointer interactions.
	OnPointerCancel func(*event.PointerEvent)
	// OnPointerEnter handles the pointer entering the element (does not bubble).
	OnPointerEnter func(*event.PointerEvent)
	// OnPointerLeave handles the pointer leaving the element (does not bubble).
	OnPointerLeave func(*event.PointerEvent)
	// OnPointerOver handles bubbling pointer-over events.
	OnPointerOver func(*event.PointerEvent)
	// OnPointerOut handles bubbling pointer-out events.
	OnPointerOut func(*event.PointerEvent)
	// OnGotPointerCapture runs when the element captures the pointer.
	OnGotPointerCapture func(*event.PointerEvent)
	// OnLostPointerCapture runs when the element loses pointer capture.
	OnLostPointerCapture func(*event.PointerEvent)
	// OnDragStart handles the start of a drag on this source.
	OnDragStart func(*event.DragEvent)
	// OnDrag handles repeated drag events on the source.
	OnDrag func(*event.DragEvent)
	// OnDragEnter handles a drag entering the element.
	OnDragEnter func(*event.DragEvent)
	// OnDragOver handles a drag over the element; preventing it allows a drop.
	OnDragOver func(*event.DragEvent)
	// OnDragLeave handles a drag leaving the element.
	OnDragLeave func(*event.DragEvent)
	// OnDrop handles a drop on the element.
	OnDrop func(*event.DragEvent)
	// OnDragEnd handles the end of a drag on the source.
	OnDragEnd func(*event.DragEvent)
}

func (p ElementProps) withStyle(s style.Style) ElementProps { p.Style = s; return p }

// BoxProps configures a [Box] element.
type BoxProps ElementProps

// HostRef returns the ref setter for the [Box] host element.
func (p BoxProps) HostRef() kitex.RefSetter         { return p.Ref }
func (p BoxProps) withStyle(s style.Style) BoxProps { p.Style = s; return p }

// TextProps configures a [Text] element.
type TextProps ElementProps

// HostRef returns the ref setter for the [Text] host element.
func (p TextProps) HostRef() kitex.RefSetter          { return p.Ref }
func (p TextProps) withStyle(s style.Style) TextProps { p.Style = s; return p }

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
func (p SpanProps) HostRef() kitex.RefSetter          { return p.Ref }
func (p SpanProps) withStyle(s style.Style) SpanProps { p.Style = s; return p }

// HostRef returns the ref setter for the [Br] host element.
func (p BrProps) HostRef() kitex.RefSetter        { return p.Ref }
func (p BrProps) withStyle(s style.Style) BrProps { p.Style = s; return p }

// HostRef returns the ref setter for the [UL] host element.
func (p ULProps) HostRef() kitex.RefSetter        { return p.Ref }
func (p ULProps) withStyle(s style.Style) ULProps { p.Style = s; return p }

// HostRef returns the ref setter for the [OL] host element.
func (p OLProps) HostRef() kitex.RefSetter        { return p.Ref }
func (p OLProps) withStyle(s style.Style) OLProps { p.Style = s; return p }

// HostRef returns the ref setter for the [LI] host element.
func (p LIProps) HostRef() kitex.RefSetter        { return p.Ref }
func (p LIProps) withStyle(s style.Style) LIProps { p.Style = s; return p }

// HostRef returns the ref setter for the [Table] host element.
func (p TableProps) HostRef() kitex.RefSetter           { return p.Ref }
func (p TableProps) withStyle(s style.Style) TableProps { p.Style = s; return p }

// HostRef returns the ref setter for the table group host element.
func (p TableGroupProps) HostRef() kitex.RefSetter                { return p.Ref }
func (p TableGroupProps) withStyle(s style.Style) TableGroupProps { p.Style = s; return p }

// HostRef returns the ref setter for the [TR] host element.
func (p TableRowProps) HostRef() kitex.RefSetter              { return p.Ref }
func (p TableRowProps) withStyle(s style.Style) TableRowProps { p.Style = s; return p }

// CreateRoot renders into container without replacing it. The window owns a
// root on its body until Destroy. Callers unmount roots on their own elements.
// Without a document loop, callers also unmount body roots. A nil container
// yields an inert root.
func CreateRoot(container dom.Element) *kitex.Root {
	root := domhost.CreateRoot(container, domhost.Config{})
	if popup := runtime.OverlayHost(container); popup != nil {
		popup.OnStop(root.Unmount)
	}
	return root
}

// ClearAllSubscriptions removes event listeners installed by GFX props on n and its descendants.
func ClearAllSubscriptions(n dom.Node) {
	domhost.ClearAllSubscriptions(n)
}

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

func registerContainer[P StylableProps[P], V any](
	tag string,
	create func(dom.Document, *V) dom.Node,
	apply func(dom.Node, *V, *V),
	props func(*P) *V,
) ContainerTag[P] {
	return kitex.NewHostContainer(
		tag,
		func(host kitex.Host, p *P) kitex.HostNode {
			return create(domhost.DocumentOf(host), props(p))
		},
		func(node kitex.HostNode, old, next *P) {
			apply(node.(dom.Node), props(old), props(next))
		},
	)
}

// Box creates a general-purpose container for child nodes.
var Box = registerContainer("box", vdom.NewBox, vdom.ApplyBox,
	func(p *BoxProps) *vdom.BoxProps {
		return (*vdom.BoxProps)(p)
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

// Image displays the source supplied in [ImageProps].
var Image = registerContainer("image", vdom.NewImage, vdom.ApplyImage,
	func(p *ImageProps) *vdom.ImageProps {
		return (*vdom.ImageProps)(p)
	},
)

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

// Dialog is an HTML dialog. It is closed until Open is true, and a modal
// dialog centers its children, traps focus and makes the rest inert.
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
