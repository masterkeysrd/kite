package chrome

import (
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

// MenuTriggerOptions configure a [MenuTrigger]. The zero value uses the
// built-in look and opens below the element's start edge.
type MenuTriggerOptions struct {
	// Renderer draws the menu. Nil uses [DefaultMenuRenderer].
	Renderer MenuRenderer
	// Placement is where the menu opens relative to the element.
	Placement Placement
	// OnOpen runs after the menu opened.
	OnOpen func()
	// OnClose runs once when the menu closes, whatever closed it.
	OnClose func()
	// OnSibling runs when left or right is pressed on the menu with nothing
	// to enter, with -1 for previous and +1 for next. Menu bars use it to
	// move between top-level menus.
	OnSibling func(delta int)
}

// MenuTrigger lets an element open a menu from its edge. The menu bar, menu
// button and context menus share the menu controller it opens.
type MenuTrigger struct {
	el   dom.Element
	opts MenuTriggerOptions

	menu       menu.Menu
	subs       []event.Subscription
	pressOpen  bool
	pressAt    time.Time
	pressTaken bool
}

// pressWindow is how long after a press the click that completes it is
// treated as already handled.
const pressWindow = 500 * time.Millisecond

// NewMenuTrigger makes el open m when it is pressed, and close it when it is
// pressed again. Opening on the press, not the release, lets Wayland popups
// take the implicit pointer grab. Keyboard activation (Enter, Space) opens it
// too. The returned trigger can also open, close or detach the menu
// programmatically.
func NewMenuTrigger(el dom.Element, m menu.Menu, opts MenuTriggerOptions) *MenuTrigger {
	t := &MenuTrigger{el: el, menu: m, opts: opts}
	if el == nil {
		return t
	}
	if doc := el.OwnerDocument(); doc != nil {
		t.subs = append(t.subs, doc.AddEventListener(event.EventMouseDown, func(ev event.Event) {
			me, ok := ev.(*event.MouseEvent)
			if !ok || me.Button != event.ButtonLeft {
				return
			}
			target, _ := ev.Target().(dom.Node)
			t.pressOpen = t.IsOpen() && target != nil &&
				(dom.Node(el) == target || el.Contains(target))
		}, event.Capture()))
	}
	t.subs = append(t.subs, el.AddEventListener(event.EventMouseDown, func(ev event.Event) {
		me, ok := ev.(*event.MouseEvent)
		if !ok || me.Button != event.ButtonLeft {
			return
		}
		t.pressAt, t.pressTaken = time.Now(), true
		if t.pressOpen {
			t.pressOpen = false
			t.Close()
			return
		}
		t.Open()
	}))
	t.subs = append(t.subs, el.AddEventListener(event.EventClick, func(ev event.Event) {
		me, ok := ev.(*event.MouseEvent)
		if ok && me.Button != event.ButtonLeft {
			return
		}
		if t.pressTaken && time.Since(t.pressAt) < pressWindow {
			t.pressTaken = false
			return
		}
		t.pressTaken = false
		t.Open()
	}))
	return t
}

// SetMenu replaces the menu the trigger opens.
func (t *MenuTrigger) SetMenu(m menu.Menu) { t.menu = m }

// Open shows the menu below the trigger element.
func (t *MenuTrigger) Open() { OpenMenu(t.el, t.menu, t.opts) }

// OpenMenu opens m anchored to el, as a [MenuTrigger] does, and records el as
// the owner of the menu so [MenuTrigger.IsOpen] can tell. It does nothing when
// el is not laid out in a window yet.
func OpenMenu(el dom.Element, m menu.Menu, opts MenuTriggerOptions) {
	eng := engineOf(el)
	if eng == nil || el == nil {
		return
	}
	rect, ok := el.GetBoundingClientRect()
	if !ok {
		return
	}
	if opts.OnOpen != nil {
		opts.OnOpen()
	}
	eng.ShowContextMenuWith(m, rect.Origin.X, rect.Origin.Y, shell.Options{
		Renderer:  opts.Renderer,
		Placement: opts.Placement,
		Anchor:    rect,
		Owner:     el,
		OnClose:   opts.OnClose,
		OnSibling: opts.OnSibling,
	})
}

// Close dismisses the menu if this trigger's menu is showing.
func (t *MenuTrigger) Close() {
	if !t.IsOpen() {
		return
	}
	if eng := engineOf(t.el); eng != nil {
		eng.CloseContextMenu()
		closeOSPopups(eng)
	}
}

// IsOpen reports whether this trigger's menu is showing, as an OS popup or as
// an overlay in the window.
func (t *MenuTrigger) IsOpen() bool {
	eng := engineOf(t.el)
	if eng == nil {
		return false
	}
	owner, open := runtime.MenuOwner(eng)
	return open && owner == any(t.el)
}

// Detach removes the trigger's handlers.
func (t *MenuTrigger) Detach() {
	for _, s := range t.subs {
		s.Cancel()
	}
	t.subs = nil
}

// closeOSPopups dismisses a menu showing in OS popup windows, which
// [runtime.Window.CloseContextMenu] does not reach.
func closeOSPopups(eng *runtime.Window) {
	runtime.CloseManagedMenu(eng)
}
