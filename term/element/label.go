package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// LabelElement represents an HTML <label> caption associated with a form control,
// either implicitly by wrapping it or explicitly via For(id).
type LabelElement struct {
	elementBase[LabelElement]
	forID      string
	activating bool
}

var _ Element = (*LabelElement)(nil)
var _ dom.Label = (*LabelElement)(nil)

// LabeledControl exposes the associated control to the logical DOM.
func (l *LabelElement) LabeledControl() dom.Element { return l.Control() }

// NewLabel creates a new LabelElement owned by doc.
func NewLabel(doc dom.Document, children ...any) *LabelElement {
	l := &LabelElement{}
	l.initBase(newStorage(doc, "label", l), l, elementStyles{Default: &displayInlineStyle})
	processChildren(l, children)
	l.OnEvent(event.EventMouseDown, l.handleMouseDown)
	internaldom.SetActivation(l, l.handleClick)
	return l
}

// Label creates a new LabelElement with the given children.
func Label(children ...any) *LabelElement { return NewLabel(orphanDocument, children...) }

// For associates the label with the control whose ID equals id and returns l.
func (l *LabelElement) For(id string) *LabelElement {
	l.SetFor(id)
	return l
}

// SetFor updates the target control ID for explicit label association.
func (l *LabelElement) SetFor(id string) {
	l.assertMutable()
	l.forID = id
}

// ForID returns the explicit target control ID, or "" for implicit association.
func (l *LabelElement) ForID() string { return l.forID }

func labelable(n dom.Node) Element {
	if n != nil {
		el, _ := n.(Element)
		switch el.(type) {
		case *ButtonElement, *CheckboxElement, *InputElement, *RadioElement, *SelectElement, *TextAreaElement:
			return el
		}
	}
	return nil
}

func firstLabelable(n dom.Node) Element {
	for child := range n.ChildNodes() {
		if el := labelable(child); el != nil {
			return el
		}
		if el := firstLabelable(child); el != nil {
			return el
		}
	}
	return nil
}

// Control returns the labelable form control associated with l, or nil.
func (l *LabelElement) Control() Element {
	if l.forID == "" {
		return firstLabelable(l)
	}
	if doc := l.OwnerDocument(); doc != nil {
		return labelable(doc.GetElementByID(l.forID))
	}
	return nil
}

func (l *LabelElement) controlForEvent(e event.Event) Element {
	n, _ := e.Target().(dom.Node)
	for ; n != nil && n != l; n = n.Parent() {
		if labelable(n) != nil {
			return nil
		}
		if _, nested := n.(*LabelElement); nested {
			return nil
		}
	}
	return l.Control()
}

func (l *LabelElement) handleMouseDown(e event.Event) {
	me, ok := e.(*event.MouseEvent)
	if !ok || me.Button != event.ButtonLeft || l.controlForEvent(e) == nil {
		return
	}
	e.PreventDefault()
	if doc := l.OwnerDocument(); doc != nil {
		doc.Selection().RemoveAllRanges()
	}
}

func (l *LabelElement) handleClick(e event.Event) {
	me, ok := e.(*event.MouseEvent)
	if !ok || l.activating || (me.Button != event.ButtonLeft && me.Button != event.ButtonNone) {
		return
	}
	ctrl := l.controlForEvent(e)
	if ctrl == nil {
		return
	}
	if dis, ok := ctrl.(dom.Disableable); ok && dis.IsDisabled() {
		return
	}
	if radio, ok := ctrl.(*RadioElement); ok {
		if group := radio.findGroup(); group != nil && group.IsDisabled() {
			return
		}
	}
	l.activating = true
	defer func() { l.activating = false }()
	ctrl.Focus()
	switch ctrl.(type) {
	case *CheckboxElement, *RadioElement, *ButtonElement, *SelectElement:
		click := event.NewMouseEvent(event.EventClick, me.Screen, event.ButtonLeft, me.Mods)
		ctrl.(eventFirer).fire(click)
	}
}
