package element

import (
	"image/color"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/term/style"
)

// ButtonElement implements a clickable button component.
type ButtonElement struct {
	elementBase[ButtonElement]
	presses    []func()
	active     bool
	btnType    string
	disabled   bool
	releaseSub event.Subscription
}

var _ Element = (*ButtonElement)(nil)

// NewButton creates a new ButtonElement owned by doc.
func NewButton(doc dom.Document, children ...any) *ButtonElement {
	b := &ButtonElement{
		btnType: "submit", // default button type
	}
	// Buttons use Flex by default to center their content.
	b.initBase(newStorage(doc, "button", b), b, elementStyles{Default: &defaultButtonStyle})
	processChildren(b, children)
	b.wireEvents()
	return b
}

// Button creates a new ButtonElement with the given children.
func Button(children ...any) *ButtonElement {
	return NewButton(orphanDocument, children...)
}

var defaultButtonStyle = style.S().
	Display(style.DisplayInlineBlock).
	AlignItems(style.AlignCenter).
	JustifyContent(style.JustifyCenter).
	WhiteSpace(style.WhiteSpacePre).
	TextAlign(style.TextAlignCenter).
	UserSelect(style.UserSelectNone).
	PaddingHorizontal(1).
	Border(style.SingleBorder()).
	Background(style.TerminalDefault).
	Foreground(style.TerminalDefault)

// DefaultStyle returns the element's default style, including dynamic state.
func (b *ButtonElement) DefaultStyle() style.Style {
	s := defaultButtonStyle
	if b.active {
		s = s.Reverse(true)
	}
	if b.disabled {
		s = s.Foreground(color.RGBA{R: 100, G: 100, B: 100, A: 255})
	}
	return s
}

func (b *ButtonElement) wireEvents() {
	internaldom.SetDefaultAction(b, b.handleDefaultAction)
	internaldom.SetActivation(b, b.activate)
	b.OnEvent(event.EventMouseDown, b.handleMouseDown)
	b.OnEvent(event.EventMouseUp, b.handleMouseUp)
}

func (b *ButtonElement) IntrinsicStyle() style.Style {
	return style.S()
}

// Type sets the button type (e.g. "button", "submit") and returns the ButtonElement.
func (b *ButtonElement) Type(btnType string) *ButtonElement {
	b.btnType = btnType
	return b
}

// ButtonType returns the type of the button.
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

// SetData replaces the button's children with a single text node containing data.
func (b *ButtonElement) SetData(data string) {
	for c := b.FirstChild(); c != nil; c = b.FirstChild() {
		b.RemoveChild(c)
	}
	b.AppendChild(NewText(b.OwnerDocument(), data))
}

// SetActive sets the button's active (pressed) state.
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

func (b *ButtonElement) IsDisabled() bool { return b.disabled }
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
func (b *ButtonElement) Disabled(v bool) *ButtonElement {
	b.SetDisabled(v)
	return b
}
