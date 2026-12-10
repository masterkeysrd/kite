package chrome

import (
	"image"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
)

// MenuButtonOptions configure a [MenuButton]. The zero value is a hamburger
// button in the built-in look.
type MenuButtonOptions struct {
	// Icon is the image the button shows. Nil shows the renderer's default
	// glyph when Label is empty.
	Icon image.Image
	// Label is text shown in the button.
	Label string
	// Placement is where the menu opens relative to the button. The zero
	// value opens below the button's start edge.
	Placement Placement
	// Renderer draws the button. Nil uses [DefaultMenuButtonRenderer].
	Renderer MenuButtonRenderer
	// Menu draws the dropdown. Nil uses [DefaultMenuRenderer].
	Menu MenuRenderer
}

// MenuButton is a compact button that opens a menu, for any menu. It never
// touches the OS menu bar: use [NewAppMenu] to show the window's registered
// application menu. Presses stop propagating, so a button inside a titlebar
// never starts a window drag.
type MenuButton struct {
	win  Window
	opts MenuButtonOptions

	menu menu.Menu
	el   dom.Element
	trig *MenuTrigger
	open bool
}

// NewMenuButton builds a button that opens m, in win's document. Mount
// [MenuButton.Element] where the button should appear.
func NewMenuButton(win Window, m menu.Menu, opts MenuButtonOptions) *MenuButton {
	b := &MenuButton{win: win, opts: opts, menu: m}
	b.el = b.renderer().CreateButton(b.props())
	b.bind()
	return b
}

// Element returns the button's element.
func (b *MenuButton) Element() dom.Element { return b.el }

// SetMenu replaces the menu the button opens.
func (b *MenuButton) SetMenu(m menu.Menu) {
	b.menu = m
	b.trig.SetMenu(m)
}

// SetOptions replaces the button's icon, label, placement and renderers and
// redraws it.
func (b *MenuButton) SetOptions(opts MenuButtonOptions) {
	if b.opts == opts {
		return
	}
	b.opts = opts
	b.trig.opts = b.triggerOptions()
	b.el.RemoveAttribute("kite-content")
	b.update()
}

// IsOpen reports whether the button's menu is showing.
func (b *MenuButton) IsOpen() bool { return b.trig.IsOpen() }

// Open shows the button's menu.
func (b *MenuButton) Open() { b.trig.Open() }

// Close dismisses the button's menu.
func (b *MenuButton) Close() { b.trig.Close() }

// Detach removes the button's handlers.
func (b *MenuButton) Detach() { b.trig.Detach() }

func (b *MenuButton) renderer() MenuButtonRenderer {
	if b.opts.Renderer != nil {
		return b.opts.Renderer
	}
	return &DefaultMenuButtonRenderer{}
}

func (b *MenuButton) props() MenuButtonProps {
	return MenuButtonProps{
		Icon:  b.opts.Icon,
		Label: b.opts.Label,
		Open:  b.open,
		Env:   envOf(b.win.Document()),
	}
}

func (b *MenuButton) update() { b.renderer().UpdateButton(b.el, b.props()) }

func (b *MenuButton) triggerOptions() MenuTriggerOptions {
	placement := b.opts.Placement
	if placement == PlaceAuto {
		placement = PlaceBelowStart
	}
	return MenuTriggerOptions{
		Renderer:  b.opts.Menu,
		Placement: placement,
		OnOpen: func() {
			b.open = true
			b.update()
		},
		OnClose: func() {
			b.open = false
			b.update()
		},
	}
}

func (b *MenuButton) bind() {
	b.el.SetAttribute("role", "menuitem")
	b.el.SetAttribute("aria-haspopup", "menu")
	b.trig = NewMenuTrigger(b.el, b.menu, b.triggerOptions())
	b.el.AddEventListener(event.EventMouseDown, func(ev event.Event) {
		ev.StopPropagation()
	})
}
