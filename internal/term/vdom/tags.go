package vdom

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/style"
)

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
type Tag[P any] struct {
	Name   string
	Create func(dom.Document, *P) dom.Node
	Apply  func(dom.Node, *P, *P)
}

func newTag[P any](name string, create func(dom.Document, *P) dom.Node, apply func(dom.Node, *P, *P)) Tag[P] {
	return Tag[P]{name, create, apply}
}
