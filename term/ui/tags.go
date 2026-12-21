package ui

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/term/vdom"
	domhost "github.com/masterkeysrd/kite/internal/vdom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/style"
)

// ElementProps holds common fields and typed event listeners present on all DOM element nodes.
type ElementProps struct {
	// Key identifies this element among its siblings during reconciliation.
	Key string
	// ID identifies the element in the document for lookup and label association.
	ID string
	// Class sets the element's class attribute.
	Class string
	// Aria declares typed ARIA attributes. Set the role and aria-label
	// through Attributes.
	Aria dom.AriaProps
	// Style supplies the element's author-defined style.
	Style style.Style
	// Hidden hides the element from layout and paint.
	Hidden bool
	// Inert makes the element and its subtree ignore pointer, focus,
	// selection and accessibility interaction.
	Inert bool
	// Popover makes the element a popover of the given mode. A popover is
	// hidden until ShowPopover or TogglePopover shows it in the top layer.
	Popover dom.PopoverMode
	// Disabled disables the element and removes it from focus order.
	Disabled bool
	// CursorNavigable enables spatial cursor navigation for this element.
	CursorNavigable bool
	// Attributes sets arbitrary string attributes on the element.
	Attributes map[string]string
	// OnKeyDown handles key press events during bubble phase.
	OnKeyDown func(*event.KeyEvent)
	// OnKeyDownCapture handles key press events during capture phase.
	OnKeyDownCapture func(*event.KeyEvent)
	// OnKeyUp handles key release events during bubble phase.
	OnKeyUp func(*event.KeyEvent)
	// OnKeyUpCapture handles key release events during capture phase.
	OnKeyUpCapture func(*event.KeyEvent)
	// OnMouseDown handles mouse button press events during bubble phase.
	OnMouseDown func(*event.MouseEvent)
	// OnMouseDownCapture handles mouse button press events during capture phase.
	OnMouseDownCapture func(*event.MouseEvent)
	// OnMouseUp handles mouse button release events during bubble phase.
	OnMouseUp func(*event.MouseEvent)
	// OnMouseUpCapture handles mouse button release events during capture phase.
	OnMouseUpCapture func(*event.MouseEvent)
	// OnMouseMove handles pointer movement events during bubble phase.
	OnMouseMove func(*event.MouseEvent)
	// OnMouseMoveCapture handles pointer movement events during capture phase.
	OnMouseMoveCapture func(*event.MouseEvent)
	// OnClick handles click events during bubble phase.
	OnClick func(*event.MouseEvent)
	// OnClickCapture handles click events during capture phase.
	OnClickCapture func(*event.MouseEvent)
	// OnDrag handles pointer drag events during bubble phase.
	OnDrag func(*event.DragEvent)
	// OnDragCapture handles pointer drag events during capture phase.
	OnDragCapture func(*event.DragEvent)
	// OnWheel handles mouse wheel events during bubble phase.
	OnWheel func(*event.WheelEvent)
	// OnWheelCapture handles mouse wheel events during capture phase.
	OnWheelCapture func(*event.WheelEvent)
	// OnFocus handles focus events (does not bubble).
	OnFocus func(*event.FocusEvent)
	// OnFocusCapture handles focus events during capture phase.
	OnFocusCapture func(*event.FocusEvent)
	// OnBlur handles blur events (does not bubble).
	OnBlur func(*event.FocusEvent)
	// OnBlurCapture handles blur events during capture phase.
	OnBlurCapture func(*event.FocusEvent)
	// OnFocusIn handles bubbling focus-in events.
	OnFocusIn func(*event.FocusEvent)
	// OnFocusInCapture handles focus-in events during capture phase.
	OnFocusInCapture func(*event.FocusEvent)
	// OnFocusOut handles bubbling focus-out events.
	OnFocusOut func(*event.FocusEvent)
	// OnFocusOutCapture handles focus-out events during capture phase.
	OnFocusOutCapture func(*event.FocusEvent)
	// OnChange handles change events during bubble phase.
	OnChange func(*event.ChangeEvent)
	// OnChangeCapture handles change events during capture phase.
	OnChangeCapture func(*event.ChangeEvent)
	// OnBeforeInput handles cancelable beforeinput events during bubble phase.
	OnBeforeInput func(*event.InputEvent)
	// OnBeforeInputCapture handles beforeinput events during capture phase.
	OnBeforeInputCapture func(*event.InputEvent)
	// OnInput handles input events during bubble phase.
	OnInput func(*event.InputEvent)
	// OnInputCapture handles input events during capture phase.
	OnInputCapture func(*event.InputEvent)
	// OnScroll handles scroll events during bubble phase.
	OnScroll func(*event.ScrollEvent)
	// OnScrollCapture handles scroll events during capture phase.
	OnScrollCapture func(*event.ScrollEvent)
	// OnBeforeToggle handles beforetoggle events before a popover opens or
	// closes. Preventing the default of an opening event keeps it closed.
	OnBeforeToggle func(*event.ToggleEvent)
	// OnToggle handles toggle events after a popover opened or closed.
	OnToggle func(*event.ToggleEvent)
	// OnInvalid handles invalid events when a control fails constraint
	// validation. Preventing the default keeps ReportValidity from focusing it.
	OnInvalid func(event.Event)
	// OnSelectionChange handles text selection change events during bubble phase.
	OnSelectionChange func(*event.SelectionChangeEvent)
	// OnSelectionChangeCapture handles text selection change events during capture phase.
	OnSelectionChangeCapture func(*event.SelectionChangeEvent)
	// OnPaste handles paste events during bubble phase.
	OnPaste func(*event.ClipboardEvent)
	// OnPasteCapture handles paste events during capture phase.
	OnPasteCapture func(*event.ClipboardEvent)
	// OnCopy handles copy events during bubble phase.
	OnCopy func(*event.ClipboardEvent)
	// OnCopyCapture handles copy events during capture phase.
	OnCopyCapture func(*event.ClipboardEvent)
	// OnCut handles cut events during bubble phase.
	OnCut func(*event.ClipboardEvent)
	// OnCutCapture handles cut events during capture phase.
	OnCutCapture func(*event.ClipboardEvent)
	// OnMouseEnter handles pointer enter events (does not bubble).
	OnMouseEnter func(*event.MouseEvent)
	// OnMouseLeave handles pointer leave events (does not bubble).
	OnMouseLeave func(*event.MouseEvent)
	// OnMouseOver handles bubbling pointer-over events.
	OnMouseOver func(*event.MouseEvent)
	// OnMouseOverCapture handles pointer-over events during capture phase.
	OnMouseOverCapture func(*event.MouseEvent)
	// OnMouseOut handles bubbling pointer-out events.
	OnMouseOut func(*event.MouseEvent)
	// OnMouseOutCapture handles pointer-out events during capture phase.
	OnMouseOutCapture func(*event.MouseEvent)
	// Draggable makes the element a drag source.
	Draggable bool
	// OnPointerDown handles pointer press events during bubble phase.
	OnPointerDown func(*event.PointerEvent)
	// OnPointerDownCapture handles pointer press events during capture phase.
	OnPointerDownCapture func(*event.PointerEvent)
	// OnPointerMove handles pointer movement events during bubble phase.
	OnPointerMove func(*event.PointerEvent)
	// OnPointerMoveCapture handles pointer movement events during capture phase.
	OnPointerMoveCapture func(*event.PointerEvent)
	// OnPointerUp handles pointer release events during bubble phase.
	OnPointerUp func(*event.PointerEvent)
	// OnPointerUpCapture handles pointer release events during capture phase.
	OnPointerUpCapture func(*event.PointerEvent)
	// OnPointerCancel handles canceled pointer events during bubble phase.
	OnPointerCancel func(*event.PointerEvent)
	// OnPointerCancelCapture handles canceled pointer events during capture phase.
	OnPointerCancelCapture func(*event.PointerEvent)
	// OnPointerEnter handles pointer enter events (does not bubble).
	OnPointerEnter func(*event.PointerEvent)
	// OnPointerLeave handles pointer leave events (does not bubble).
	OnPointerLeave func(*event.PointerEvent)
	// OnPointerOver handles bubbling pointer-over events.
	OnPointerOver func(*event.PointerEvent)
	// OnPointerOverCapture handles pointer-over events during capture phase.
	OnPointerOverCapture func(*event.PointerEvent)
	// OnPointerOut handles bubbling pointer-out events.
	OnPointerOut func(*event.PointerEvent)
	// OnPointerOutCapture handles pointer-out events during capture phase.
	OnPointerOutCapture func(*event.PointerEvent)
	// OnGotPointerCapture handles pointer capture gain events during bubble phase.
	OnGotPointerCapture func(*event.PointerEvent)
	// OnGotPointerCaptureCapture handles pointer capture gain events during capture phase.
	OnGotPointerCaptureCapture func(*event.PointerEvent)
	// OnLostPointerCapture handles pointer capture loss events during bubble phase.
	OnLostPointerCapture func(*event.PointerEvent)
	// OnLostPointerCaptureCapture handles pointer capture loss events during capture phase.
	OnLostPointerCaptureCapture func(*event.PointerEvent)
	// OnDragStart handles drag start events during bubble phase.
	OnDragStart func(*event.DragEvent)
	// OnDragStartCapture handles drag start events during capture phase.
	OnDragStartCapture func(*event.DragEvent)
	// OnDragEnter handles drag enter events during bubble phase.
	OnDragEnter func(*event.DragEvent)
	// OnDragEnterCapture handles drag enter events during capture phase.
	OnDragEnterCapture func(*event.DragEvent)
	// OnDragOver handles drag over events during bubble phase.
	OnDragOver func(*event.DragEvent)
	// OnDragOverCapture handles drag over events during capture phase.
	OnDragOverCapture func(*event.DragEvent)
	// OnDragLeave handles drag leave events during bubble phase.
	OnDragLeave func(*event.DragEvent)
	// OnDragLeaveCapture handles drag leave events during capture phase.
	OnDragLeaveCapture func(*event.DragEvent)
	// OnDrop handles drop events during bubble phase.
	OnDrop func(*event.DragEvent)
	// OnDropCapture handles drop events during capture phase.
	OnDropCapture func(*event.DragEvent)
	// OnDragEnd handles drag end events during bubble phase.
	OnDragEnd func(*event.DragEvent)
	// OnDragEndCapture handles drag end events during capture phase.
	OnDragEndCapture func(*event.DragEvent)
	// Ref receives the underlying host element.
	Ref kitex.RefSetter
}

func (p ElementProps) HostRef() kitex.RefSetter {
	return p.Ref
}

// StylableProps is satisfied by ElementProps and all generated element *Props structs.
type StylableProps[P any] interface {
	withStyle(style.Style) P
}

func (p ElementProps) withStyle(s style.Style) ElementProps {
	p.Style = s
	return p
}

// ContainerTag is a built-in VDOM element constructor that accepts props and variadic children.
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

// LeafTag is a built-in leaf VDOM element constructor that accepts props and no children.
// Call Tag(props) for full props, or Tag.Style(s) when only setting Style.
type LeafTag[P StylableProps[P]] func(props P) kitex.Node

// Style constructs the leaf element with only Style set on its zero-value props.
func (t LeafTag[P]) Style(s style.Style) kitex.Node {
	if t == nil {
		return kitex.Empty()
	}
	var zero P
	return kitex.TrackHostSource(t(zero.withStyle(s)))
}

type adapter[P, V any] interface {
	*P
	fields() *V
}

func newContainerTag[P StylableProps[P], V any, A adapter[P, V]](tag vdom.Tag[V]) ContainerTag[P] {
	return kitex.NewHostContainer(tag.Name, func(h kitex.Host, p *P) kitex.HostNode {
		return tag.Create(domhost.DocumentOf(h), A(p).fields())
	}, func(n kitex.HostNode, old, next *P) {
		tag.Apply(n.(dom.Node), A(old).fields(), A(next).fields())
	})
}

func newLeafTag[P StylableProps[P], V any, A adapter[P, V]](tag vdom.Tag[V]) LeafTag[P] {
	factory := newContainerTag[P, V, A](tag)
	return func(props P) kitex.Node { return kitex.TrackHostSource(factory(props)) }
}

// Textarea is another spelling of [TextArea].
var Textarea = TextArea

// TextareaProps configures [Textarea].
type TextareaProps = TextAreaProps

func (p *CanvasProps) fields() *vdom.CanvasProps         { return (*vdom.CanvasProps)(p) }
func (p *ElementProps) fields() *vdom.ElementProps       { return (*vdom.ElementProps)(p) }
func (p *LabelProps) fields() *vdom.LabelProps           { return (*vdom.LabelProps)(p) }
func (p *ButtonProps) fields() *vdom.ButtonProps         { return (*vdom.ButtonProps)(p) }
func (p *CheckboxProps) fields() *vdom.CheckboxProps     { return (*vdom.CheckboxProps)(p) }
func (p *RadioGroupProps) fields() *vdom.RadioGroupProps { return (*vdom.RadioGroupProps)(p) }
func (p *RadioProps) fields() *vdom.RadioProps           { return (*vdom.RadioProps)(p) }
func (p *SelectProps) fields() *vdom.SelectProps         { return (*vdom.SelectProps)(p) }
func (p *OptionProps) fields() *vdom.OptionProps         { return (*vdom.OptionProps)(p) }
func (p *InputProps) fields() *vdom.InputProps           { return (*vdom.InputProps)(p) }
func (p *TextAreaProps) fields() *vdom.TextAreaProps     { return (*vdom.TextAreaProps)(p) }
func (p *TDProps) fields() *vdom.TDProps                 { return (*vdom.TDProps)(p) }
func (p *DialogProps) fields() *vdom.DialogProps         { return (*vdom.DialogProps)(p) }
func (p *FormProps) fields() *vdom.FormProps             { return (*vdom.FormProps)(p) }
