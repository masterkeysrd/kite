package chrome

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

// MenuTriggerOptions configure a [MenuTrigger]. The zero value uses the
// built-in look and opens below the element's start edge.
type MenuTriggerOptions struct {
	// Renderer draws the menu. Nil uses [DefaultMenuRenderer].
	Renderer MenuRenderer
	// Placement is where the menu opens relative to the element.
	Placement Placement
}

// MenuTrigger lets an element open a menu from its edge. The menu bar, menu
// button and context menus share the menu controller it opens.
type MenuTrigger struct {
	el   dom.Element
	opts MenuTriggerOptions

	menu menu.Menu
	subs []event.Subscription
}

// NewMenuTrigger makes el open m when it is clicked. The returned trigger can
// also open, close or detach the menu programmatically.
func NewMenuTrigger(el dom.Element, m menu.Menu, opts MenuTriggerOptions) *MenuTrigger {
	t := &MenuTrigger{el: el, menu: m, opts: opts}
	if el == nil {
		return t
	}
	t.subs = append(t.subs, el.AddEventListener(event.EventClick, func(ev event.Event) {
		me, ok := ev.(*event.MouseEvent)
		if ok && me.Button != event.ButtonLeft {
			return
		}
		t.Open()
	}))
	return t
}

// SetMenu replaces the menu the trigger opens.
func (t *MenuTrigger) SetMenu(m menu.Menu) { t.menu = m }

// Open shows the menu below the trigger element.
func (t *MenuTrigger) Open() { OpenMenu(t.el, t.menu, t.opts) }

// OpenMenu opens m anchored to el, as a [MenuTrigger] does. It does nothing
// when el is not laid out in a window yet.
func OpenMenu(el dom.Element, m menu.Menu, opts MenuTriggerOptions) {
	eng := engineOf(el)
	if eng == nil || el == nil {
		return
	}
	rect, ok := el.GetBoundingClientRect()
	if !ok {
		return
	}
	eng.ShowContextMenuWith(m, rect.Origin.X, rect.Origin.Y, shell.Options{
		Renderer:  opts.Renderer,
		Placement: opts.Placement,
		Anchor:    rect,
	})
}

// Close dismisses the menu if it is showing.
func (t *MenuTrigger) Close() {
	if eng := engineOf(t.el); eng != nil {
		eng.CloseContextMenu()
	}
}

// IsOpen reports whether a menu is showing in the trigger's window.
func (t *MenuTrigger) IsOpen() bool {
	eng := engineOf(t.el)
	if eng == nil {
		return false
	}
	_, _, open := engine.ContextMenu(eng)
	return open
}

// Detach removes the trigger's handlers.
func (t *MenuTrigger) Detach() {
	for _, s := range t.subs {
		s.Cancel()
	}
	t.subs = nil
}
