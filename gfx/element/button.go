package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// ButtonElement is a focusable control that supports mouse and keyboard activation.
type ButtonElement struct {
	elementBase[ButtonElement]
	presses    []func()
	active     bool
	btnType    string
	disabled   bool
	releaseSub event.Subscription
}

var _ Element = (*ButtonElement)(nil)

// NewButton creates a button in doc with the given children and a default type of "submit".
func NewButton(doc dom.Document, children ...any) *ButtonElement {
	b := &ButtonElement{
		btnType: "submit",
	}
	b.initBase(newStorage(doc, "button", b), b, elementStyles{Default: &defaultButtonStyle})
	processChildren(b, children)
	b.wireEvents()
	return b
}

// Button creates a detached button with the given children.
func Button(children ...any) *ButtonElement {
	return NewButton(orphanDocument, children...)
}

var (
	controlBorder = uaControlBorder4

	defaultButtonStyle = style.S().
				Display(style.DisplayInlineBlock).
				TextAlign(style.TextAlignCenter).
				UserSelect(style.UserSelectNone).
				Padding(6, 8).
				Border(controlBorder).
				Media(uaDarkQuery, style.S().Border(uaDarkControlBorder4))

	_ dom.Focusable   = (*ButtonElement)(nil)
	_ dom.Disableable = (*ButtonElement)(nil)
)

// IsFocusable reports whether the button is enabled and can receive focus.
func (b *ButtonElement) IsFocusable() bool {
	return !b.disabled
}

func (b *ButtonElement) wireEvents() {
	internaldom.SetDefaultAction(b, b.handleDefaultAction)
	internaldom.SetActivation(b, b.activate)
	b.OnEvent(event.EventMouseDown, b.handleMouseDown)
	b.OnEvent(event.EventMouseUp, b.handleMouseUp)
}

// IntrinsicStyle returns an empty style so authors can override the button's defaults.
func (b *ButtonElement) IntrinsicStyle() style.Style {
	return style.S()
}

// Type sets the button type and returns the button. An empty type means "submit".
func (b *ButtonElement) Type(btnType string) *ButtonElement {
	b.btnType = btnType
	return b
}

// ButtonType returns the configured type, or "submit" if none is set.
func (b *ButtonElement) ButtonType() string {
	if b.btnType == "" {
		return "submit"
	}
	return b.btnType
}

func (b *ButtonElement) handleMouseDown(e event.Event) {
	if b.IsDisabled() {
		return
	}
	me, ok := e.(*event.MouseEvent)
	if !ok || me.Button != event.ButtonLeft {
		return
	}

	b.SetActive(true)

	if doc := b.OwnerDocument(); doc != nil {
		if b.releaseSub != nil {
			b.releaseSub.Cancel()
		}
		// Capture releases outside the button so it does not stay pressed.
		b.releaseSub = doc.AddEventListener(event.EventMouseUp, func(ev event.Event) {
			if up, ok := ev.(*event.MouseEvent); ok && up.Button == event.ButtonLeft {
				b.clearReleaseSub()
				b.SetActive(false)
			}
		}, event.Capture())
	}
}

func (b *ButtonElement) clearReleaseSub() {
	if b.releaseSub != nil {
		b.releaseSub.Cancel()
		b.releaseSub = nil
	}
}

func (b *ButtonElement) handleMouseUp(e event.Event) {
	if b.IsDisabled() || !b.active {
		return
	}
	me, ok := e.(*event.MouseEvent)
	if !ok || me.Button != event.ButtonLeft {
		return
	}

	b.clearReleaseSub()
	b.SetActive(false)
}

func (b *ButtonElement) OnPress(fn func()) *ButtonElement {
	if fn != nil {
		b.assertMutable()
		b.presses = append(b.presses, fn)
	}

	return b
}

func (b *ButtonElement) activate(e dom.Event) {
	if b.disabled {
		return
	}
	me, mouse := e.(*event.MouseEvent)
	if mouse && me.Button != event.ButtonLeft && me.Button != event.ButtonNone {
		return
	}

	for _, fn := range b.presses {
		fn()
	}
}

func (b *ButtonElement) handleDefaultAction(e dom.Event) {
	if ke := activationKey(e); ke != nil && !b.IsDisabled() && ke.MatchString(" ", "enter") {
		b.fire(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonNone, ke.Mod))
	}
}

func activationKey(e dom.Event) *event.KeyEvent {
	ke, ok := e.(*event.KeyEvent)
	if !ok || ke.IsComposing || !e.IsTrusted() || e.DefaultPrevented() {
		return nil
	}
	if e.Type() != event.EventKeyDown {
		return nil
	}

	return ke
}

// SetData replaces all button children with a single text label.
func (b *ButtonElement) SetData(data string) {
	for c := b.FirstChild(); c != nil; c = b.FirstChild() {
		b.RemoveChild(c)
	}
	b.AppendChild(NewTextNode(b.OwnerDocument(), data))
}

// SetActive sets whether the button appears pressed, without dispatching a click.
func (b *ButtonElement) SetActive(active bool) {
	b.assertMutable()
	if b.active == active {
		return
	}
	b.active = active
	if d := internaldom.AsDirtyElement(b); d != nil {
		d.MarkStyleDirty()
	}
	if d := internaldom.AsDirty(b); d != nil {
		d.MarkNeedsSync()
	}
}

// IsDisabled reports whether the button is disabled.
func (b *ButtonElement) IsDisabled() bool {
	return b.disabled
}

// SetDisabled sets whether the button can receive focus and handle activation input.
func (b *ButtonElement) SetDisabled(v bool) {
	b.assertMutable()
	if b.disabled == v {
		return
	}
	b.disabled = v
	if d := internaldom.AsDirtyElement(b); d != nil {
		d.MarkStyleDirty()
	}
}

// Disabled sets the disabled state and returns the button.
func (b *ButtonElement) Disabled(v bool) *ButtonElement {
	b.SetDisabled(v)
	return b
}
