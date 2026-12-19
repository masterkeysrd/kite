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
	b.initBase(doc.CreateElement("button", b), b, elementStyles{Default: &defaultButtonStyle})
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
	b.OnEvent(event.EventMouseDown, b.handleMouseDown)
	b.OnEvent(event.EventMouseUp, b.handleMouseUp)
	b.OnEvent(event.EventKeyDown, b.handleKeyDown)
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
	b.Focus()

	if doc := b.OwnerDocument(); doc != nil {
		doc.Selection().RemoveAllRanges()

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

	e.PreventDefault()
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

func (b *ButtonElement) handleKeyDown(e event.Event) {
	if b.IsDisabled() {
		return
	}
	ke, ok := e.(*event.KeyEvent)
	if !ok {
		return
	}

	// Space or Enter activates the button.
	if ke.MatchString(" ") || ke.MatchString("enter") {
		// Fire EventClick.
		click := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonNone, ke.Mod)
		b.DispatchEvent(click)
		e.StopPropagation()
	}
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
	if d := internaldom.AsDirtyElement(b.Element); d != nil {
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
	if d := internaldom.AsDirtyElement(b.Element); d != nil {
		d.MarkStyleDirty()
	}
}
func (b *ButtonElement) Disabled(v bool) *ButtonElement {
	b.SetDisabled(v)
	return b
}
