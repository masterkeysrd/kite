package term

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/term/vdom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/style"
)

// ElementProps holds common fields and typed event listeners present on all DOM element nodes.
type ElementProps struct {
	Key                      string
	ID                       string
	Class                    string
	Style                    style.Style
	Hidden                   bool
	Disabled                 bool
	CursorNavigable          bool
	Attributes               map[string]string
	OnKeyDown                func(*event.KeyEvent)
	OnKeyDownCapture         func(*event.KeyEvent)
	OnKeyUp                  func(*event.KeyEvent)
	OnKeyUpCapture           func(*event.KeyEvent)
	OnKeyPress               func(*event.KeyEvent)
	OnKeyPressCapture        func(*event.KeyEvent)
	OnMouseDown              func(*event.MouseEvent)
	OnMouseDownCapture       func(*event.MouseEvent)
	OnMouseUp                func(*event.MouseEvent)
	OnMouseUpCapture         func(*event.MouseEvent)
	OnMouseMove              func(*event.MouseEvent)
	OnMouseMoveCapture       func(*event.MouseEvent)
	OnClick                  func(*event.MouseEvent)
	OnClickCapture           func(*event.MouseEvent)
	OnDrag                   func(*event.MouseEvent)
	OnDragCapture            func(*event.MouseEvent)
	OnWheel                  func(*event.WheelEvent)
	OnWheelCapture           func(*event.WheelEvent)
	OnFocus                  func(*event.FocusEvent)
	OnFocusCapture           func(*event.FocusEvent)
	OnBlur                   func(*event.FocusEvent)
	OnBlurCapture            func(*event.FocusEvent)
	OnFocusIn                func(*event.FocusEvent)
	OnFocusInCapture         func(*event.FocusEvent)
	OnFocusOut               func(*event.FocusEvent)
	OnFocusOutCapture        func(*event.FocusEvent)
	OnChange                 func(*event.ChangeEvent)
	OnChangeCapture          func(*event.ChangeEvent)
	OnInput                  func(*event.InputEvent)
	OnInputCapture           func(*event.InputEvent)
	OnScroll                 func(*event.ScrollEvent)
	OnScrollCapture          func(*event.ScrollEvent)
	OnSelectionChange        func(*event.SelectionChangeEvent)
	OnSelectionChangeCapture func(*event.SelectionChangeEvent)
	OnPaste                  func(*event.ClipboardEvent)
	OnPasteCapture           func(*event.ClipboardEvent)
	OnCopy                   func(*event.ClipboardEvent)
	OnCopyCapture            func(*event.ClipboardEvent)
	OnCut                    func(*event.ClipboardEvent)
	OnCutCapture             func(*event.ClipboardEvent)
	OnMouseEnter             func(*event.MouseEvent)
	OnMouseLeave             func(*event.MouseEvent)
	OnMouseOver              func(*event.MouseEvent)
	OnMouseOverCapture       func(*event.MouseEvent)
	OnMouseOut               func(*event.MouseEvent)
	OnMouseOutCapture        func(*event.MouseEvent)
	Ref                      kitex.RefSetter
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
		return tag.Create(h.(interface{ Document() dom.Document }).Document(), A(p).fields())
	}, func(n kitex.HostNode, old, next *P) { tag.Apply(n.(dom.Node), A(old).fields(), A(next).fields()) })
}
func newLeafTag[P StylableProps[P], V any, A adapter[P, V]](tag vdom.Tag[V]) LeafTag[P] {
	factory := newContainerTag[P, V, A](tag)
	return func(props P) kitex.Node { return kitex.TrackHostSource(factory(props)) }
}

var Textarea = TextArea

type TextareaProps = TextAreaProps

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
func (p *OverlayProps) fields() *vdom.OverlayProps       { return (*vdom.OverlayProps)(p) }
func (p *DialogProps) fields() *vdom.DialogProps         { return (*vdom.DialogProps)(p) }
func (p *FormProps) fields() *vdom.FormProps             { return (*vdom.FormProps)(p) }
