package chrome

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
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

func engineOf(el dom.Element) *runtime.Window {
	if el == nil {
		return nil
	}
	doc := el.OwnerDocument()
	if doc == nil {
		return nil
	}
	eng, _ := runtime.FromDocument(doc)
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
	sub := el.AddEventListener(event.EventContextMenu, func(ev event.Event) {
		me, ok := ev.(*event.MouseEvent)
		eng := engineOf(el)
		if !ok || eng == nil || ev.DefaultPrevented() {
			return
		}
		position, options := me.Screen, so
		if target, ok := me.Target().(dom.Element); ok && me.Button == event.ButtonNone {
			if rect, found := target.GetBoundingClientRect(); found {
				options.Anchor = rect
				position = rect.Origin
				if options.Placement == PlaceAuto {
					options.Placement = PlaceBelowStart
				}
			}
		}
		me.SetContextMenuDefault(func() {
			if el.IsConnected() {
				eng.ShowContextMenuWith(m, position.X, position.Y, options)
			}
		})
	})

	return sub.Cancel
}
