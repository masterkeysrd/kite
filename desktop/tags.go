package desktop

import (
	"image"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/desktop/element"
	"github.com/masterkeysrd/kite/desktop/style"
	"github.com/masterkeysrd/kite/kitex"
)

// ElementProps defines the properties shared by desktop tags.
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

// ViewProps configures a [View] element.
type ViewProps ElementProps

// HostRef returns the ref setter for the [View] host element.
func (p ViewProps) HostRef() kitex.RefSetter { return p.Ref }

// TextProps configures a [Text] element.
type TextProps ElementProps

// HostRef returns the ref setter for the [Text] host element.
func (p TextProps) HostRef() kitex.RefSetter { return p.Ref }

// ButtonProps configures a [Button] element.
type ButtonProps struct {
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
	// OnPress handles clicks without an event argument, independently of OnClick.
	OnPress func()
}

// HostRef returns the ref setter for the [Button] host element.
func (p ButtonProps) HostRef() kitex.RefSetter { return p.Ref }

// ScrollViewProps configures a [ScrollView] element.
type ScrollViewProps ElementProps

// HostRef returns the ref setter for the [ScrollView] host element.
func (p ScrollViewProps) HostRef() kitex.RefSetter { return p.Ref }

// TextInputProps configures a [TextInput] element.
type TextInputProps struct {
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

// HostRef returns the ref setter for the [TextInput] host element.
func (p TextInputProps) HostRef() kitex.RefSetter { return p.Ref }

// OverlayProps configures a [Overlay] element.
type OverlayProps struct {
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
	// Config sets the overlay anchor, placement, flipping, and stacking order.
	Config element.OverlayConfig
}

// HostRef returns the ref setter for the [Overlay] host element.
func (p OverlayProps) HostRef() kitex.RefSetter { return p.Ref }

// ImageProps configures a [Image] element.
type ImageProps struct {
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
	// Source is the image to display.
	Source image.Image
}

// HostRef returns the ref setter for the [Image] host element.
func (p ImageProps) HostRef() kitex.RefSetter { return p.Ref }
