package element

import (
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
)

// FormElement implements the HTML <form> container element.
type FormElement struct {
	elementBase[FormElement]
	resetting bool
}

var _ Element = (*FormElement)(nil)

// NewForm creates a new FormElement owned by doc.
func NewForm(doc dom.Document, children ...any) *FormElement {
	f := &FormElement{}
	el := doc.CreateElement("form", f)
	f.initBase(el, f, elementStyles{Default: &displayBlockStyle})
	processChildren(f, children)
	f.wireEvents()
	return f
}

// Form creates a new FormElement using the orphan document.
func Form(children ...any) *FormElement { return NewForm(orphanDocument, children...) }

func walkControls(n dom.Node, visit func(dom.FormControl)) {
	for child := range n.ChildNodes() {
		if c, ok := child.EventTarget().(dom.FormControl); ok {
			visit(c)
		}
		walkControls(child, visit)
	}
}

// Values collects the current values of all named form controls in f's subtree.
func (f *FormElement) Values() map[string]any {
	values := make(map[string]any)
	walkControls(f, func(c dom.FormControl) {
		if r, ok := c.(*RadioElement); ok && !r.Checked() {
			return
		}
		if name := c.Name(); name != "" {
			values[name] = c.Value()
		}
	})
	return values
}

// Submit collects all FormControl values in f's subtree and dispatches EventSubmit.
func (f *FormElement) Submit() { f.DispatchEvent(event.NewSubmitEvent(f.Values())) }

// SetValues updates named descendant form controls from values.
// Exact name matches take precedence, falling back to case-insensitive matches.
func (f *FormElement) SetValues(values map[string]any) {
	f.assertMutable()
	walkControls(f, func(c dom.FormControl) {
		name := c.Name()
		if name == "" {
			return
		}
		v, ok := values[name]
		if !ok {
			for k, candidate := range values {
				if strings.EqualFold(k, name) {
					v = candidate
					ok = true
					break
				}
			}
		}
		if !ok {
			return
		}
		setControlValue(c, v)
	})
}

func setControlValue(c dom.FormControl, v any) {
	switch c := c.(type) {
	case *InputElement:
		c.SetValue(fmt.Sprint(v))
	case *TextAreaElement:
		c.SetValue(fmt.Sprint(v))
	case *CheckboxElement:
		if b, ok := v.(bool); ok && b != c.checked {
			c.checked = b
			c.uaText.SetData(c.currentGlyph())
		}
	case *SelectElement:
		c.value = fmt.Sprint(v)
		c.syncValue()
	case *RadioElement:
		if g := c.findGroup(); g != nil && g.value != fmt.Sprint(v) {
			g.value = fmt.Sprint(v)
			g.syncRadios()
		}
	}
}

// FormResetEvent is dispatched before a FormElement resets its controls.
// Calling PreventDefault cancels the reset.
type FormResetEvent struct {
	*event.BaseEvent
	after []func()
}

var _ event.Event = (*FormResetEvent)(nil)

// AfterReset registers fn to run after the form controls have been reset.
func (e *FormResetEvent) AfterReset(fn func()) { e.after = append(e.after, fn) }

// Reset dispatches a cancelable EventReset and restores all descendant form
// controls to their initial values unless a listener called PreventDefault.
func (f *FormElement) Reset() {
	f.assertMutable()
	if f.resetting {
		return
	}
	f.resetting = true
	defer func() { f.resetting = false }()
	e := &FormResetEvent{BaseEvent: event.New(event.EventReset, event.Init{Bubbles: true})}
	f.DispatchEvent(e)
	if e.DefaultPrevented() {
		return
	}
	walkControls(f, func(c dom.FormControl) {
		switch c := c.(type) {
		case *InputElement:
			c.SetValue(c.initialValue)
		case *TextAreaElement:
			c.SetValue(c.initialValue)
		case *CheckboxElement:
			setControlValue(c, c.initialChecked)
		case *SelectElement:
			setControlValue(c, c.initialValue)
		case *RadioElement:
			if g := c.findGroup(); g != nil {
				setControlValue(c, g.initialValue)
			}
		}
	})
	for _, fn := range e.after {
		fn()
	}
}

func (f *FormElement) wireEvents() {
	f.AddEventListener(event.EventKeyDown, func(e event.Event) {
		if ke, ok := e.(*event.KeyEvent); ok && ke.MatchString("enter") {
			if _, ok := e.Target().(*InputElement); ok {
				f.Submit()
				e.StopPropagation()
			}
		}
	}, event.Capture())
	f.AddEventListener(event.EventClick, func(e event.Event) {
		n, _ := e.Target().(dom.Node)
		for ; n != nil && n != f; n = n.Parent() {
			if btn, ok := n.EventTarget().(*ButtonElement); ok {
				if btn.IsDisabled() {
					return
				}
				switch btn.ButtonType() {
				case "submit":
					f.Submit()
				case "reset":
					f.Reset()
				default:
					return
				}
				e.StopPropagation()
				return
			}
		}
	}, event.Capture())
}

var _ dom.FormElement = (*FormElement)(nil)
