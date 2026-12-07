package gfx

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/style"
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
	// Style supplies the element's author-defined style.
	Style style.Style
	// Hidden hides the element from view.
	Hidden bool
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
	// OnInput handles input events.
	OnInput func(*event.InputEvent)
	// OnScroll handles scroll events.
	OnScroll func(*event.ScrollEvent)
}

func (p ElementProps) withStyle(s style.Style) ElementProps { p.Style = s; return p }

// ViewProps configures a [View] element.
type ViewProps ElementProps

// HostRef returns the ref setter for the [View] host element.
func (p ViewProps) HostRef() kitex.RefSetter          { return p.Ref }
func (p ViewProps) withStyle(s style.Style) ViewProps { p.Style = s; return p }

// TextProps configures a [Text] element.
type TextProps ElementProps

// HostRef returns the ref setter for the [Text] host element.
func (p TextProps) HostRef() kitex.RefSetter          { return p.Ref }
func (p TextProps) withStyle(s style.Style) TextProps { p.Style = s; return p }
