package chrome

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

// ContextMenuOptions configure how a context menu opens and looks. The zero
// value uses the built-in look.
type ContextMenuOptions struct {
	// Renderer draws the menu. Nil uses [DefaultMenuRenderer]. Providing a
	// renderer resolves an automatic presentation to Kite-handled menus.
	Renderer MenuRenderer
	// Placement is where menus opened from the keyboard appear relative to
	// the element. The zero value opens below the element's start edge.
	// Menus opened by a pointer always appear at the pointer.
	Placement Placement
}

func (o ContextMenuOptions) shell() shell.Options {
	return shell.Options{Renderer: o.Renderer, Placement: o.Placement}
}

func engineOf(el dom.Element) *engine.Engine {
	if el == nil {
		return nil
	}
	doc := el.OwnerDocument()
	if doc == nil {
		return nil
	}
	eng, _ := dom.HostAs[*engine.Engine](doc)
	return eng
}

// AttachContextMenu opens m as a context menu when the user right-clicks el,
// presses the Menu key or presses Shift+F10 while el or one of its
// descendants has focus. Pointer menus open at the pointer; keyboard menus
// open below el. el becomes focusable if it is not already, so the keyboard
// triggers can reach it. The returned function removes the handlers.
func AttachContextMenu(el dom.Element, m menu.Menu, opts ContextMenuOptions) (detach func()) {
	if el == nil {
		return func() {}
	}
	if !el.IsFocusable() {
		el.SetTabIndex(0)
	}
	so := opts.shell()
	mouse := el.AddEventListener(event.EventMouseDown, func(ev event.Event) {
		me, ok := ev.(*event.MouseEvent)
		if !ok || me.Button != event.ButtonRight {
			return
		}
		eng := engineOf(el)
		if eng == nil {
			return
		}
		me.PreventDefault()
		me.StopPropagation()
		eng.ShowContextMenuWith(m, me.Screen.X, me.Screen.Y, so)
	})
	keys := el.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		ke, ok := ev.(*event.KeyEvent)
		if !ok || ke.Code != key.KeyMenu && !ke.MatchString("shift+f10") {
			return
		}
		eng := engineOf(el)
		rect, hasRect := el.GetBoundingClientRect()
		if eng == nil || !hasRect {
			return
		}
		ke.PreventDefault()
		ke.StopPropagation()
		ko := so
		ko.Anchor = rect
		if ko.Placement == PlaceAuto {
			ko.Placement = PlaceBelowStart
		}
		eng.ShowContextMenuWith(m, rect.Origin.X, rect.Origin.Y, ko)
	})
	return func() {
		mouse.Cancel()
		keys.Cancel()
	}
}
