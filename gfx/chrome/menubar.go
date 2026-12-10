package chrome

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
)

// MenuBarOptions configure a [MenuBar]. The zero value uses the built-in
// look.
type MenuBarOptions struct {
	// Renderer draws the strip and its entries. Nil uses
	// [DefaultMenuBarRenderer].
	Renderer MenuBarRenderer
	// Menu draws the dropdowns that open from entries. Nil uses
	// [DefaultMenuRenderer].
	Menu MenuRenderer
	// Placement is where dropdowns open relative to their entry. The zero
	// value opens below the entry's start edge.
	Placement Placement
}

// MenuBar is a horizontal strip of top-level menus for any menu. It never
// touches the OS menu bar: use [NewAppMenu] to show the window's registered
// application menu.
//
// Keyboard behaviour follows the platform's Traits: where
// [platform.Traits.MenuBarAltKeys] is set, Alt or F10 focuses the bar and
// Alt plus the access key of an entry (the letter after "&" in its label)
// opens it. While a menu is open, left and right move between top-level menus
// and hovering another entry switches to it. Escape returns focus to where it
// was.
type MenuBar struct {
	win  Window
	opts MenuBarOptions

	items    []menu.Item
	root     dom.Element
	entries  []dom.Element
	triggers []*MenuTrigger

	openIdx   int
	focusIdx  int
	altHeld   bool
	altUsed   bool
	prevFocus dom.Element
	subs      []event.Subscription
}

type barCtl struct{ b *MenuBar }

var _ MenuBarController = barCtl{}

// NewMenuBar builds a menu bar for the top-level items of m in win's
// document. Mount [MenuBar.Element] where the bar should appear.
func NewMenuBar(win Window, m menu.Menu, opts MenuBarOptions) *MenuBar {
	b := &MenuBar{win: win, opts: opts, items: m.Items, openIdx: -1, focusIdx: -1}
	b.root = b.renderer().CreateBar(b.barProps())
	b.listen()
	return b
}

// Element returns the bar's root element.
func (b *MenuBar) Element() dom.Element { return b.root }

// SetMenu replaces the menu the bar shows.
func (b *MenuBar) SetMenu(m menu.Menu) {
	b.items = m.Items
	b.reset()
	b.renderer().UpdateBar(b.root, b.barProps())
}

// OpenIndex returns the index of the entry whose menu is showing, or -1.
func (b *MenuBar) OpenIndex() int { return b.openIdx }

// IsOpen reports whether one of the bar's menus is showing.
func (b *MenuBar) IsOpen() bool { return b.openIdx >= 0 }

// Detach removes the bar's document handlers. The element stays usable but no
// longer reacts to Alt, F10 or access keys.
func (b *MenuBar) Detach() {
	for _, s := range b.subs {
		s.Cancel()
	}
	b.subs = nil
	b.reset()
}

func (b *MenuBar) reset() {
	for _, t := range b.triggers {
		if t != nil {
			t.Detach()
		}
	}
	b.triggers = nil
	b.entries = nil
	b.openIdx, b.focusIdx = -1, -1
}

func (b *MenuBar) doc() dom.Document { return b.win.Document() }

func (b *MenuBar) env() MenuEnv { return envOf(b.doc()) }

func (b *MenuBar) renderer() MenuBarRenderer {
	if b.opts.Renderer != nil {
		return b.opts.Renderer
	}
	return &DefaultMenuBarRenderer{}
}

func (b *MenuBar) barProps() MenuBarProps {
	return MenuBarProps{Items: b.items, Env: b.env(), Controller: barCtl{b}}
}

func (b *MenuBar) placement() Placement {
	if b.opts.Placement == PlaceAuto {
		return PlaceBelowStart
	}
	return b.opts.Placement
}

func (b *MenuBar) accessKeysOn() bool { return b.env().Traits.MenuBarAltKeys }

func (b *MenuBar) itemProps(i int) MenuBarItemProps {
	it := b.items[i]
	label, key, at := ParseAccessKey(it.Label)
	var st MenuBarItemState
	if b.openIdx == i {
		st |= MenuBarItemOpen
	}
	if b.focusIdx == i {
		st |= MenuBarItemFocused
	}
	if it.Disabled {
		st |= MenuBarItemDisabled
	}
	env := b.env()
	show := env.Traits.MenuBarAltKeys && key != 0 && (b.altHeld || b.focusIdx >= 0)
	return MenuBarItemProps{
		Item:           it,
		Index:          i,
		Label:          label,
		AccessKey:      key,
		AccessKeyIndex: at,
		ShowAccessKey:  show,
		State:          st,
		Env:            env,
		Controller:     barCtl{b},
	}
}

func (c barCtl) ItemProps(i int) MenuBarItemProps { return c.b.itemProps(i) }

func (c barCtl) CreateBarItem(i int) dom.Element {
	el := c.b.renderer().CreateBarItem(c.b.itemProps(i))
	if el != nil {
		c.b.BindBarItem(el, i)
	}
	return el
}

func (c barCtl) BindBarItem(el dom.Element, i int) { c.b.BindBarItem(el, i) }

func (b *MenuBar) refresh(i int) {
	if i < 0 || i >= len(b.entries) || b.entries[i] == nil {
		return
	}
	b.renderer().UpdateBarItem(b.entries[i], b.itemProps(i))
}

func (b *MenuBar) refreshAll() {
	for i := range b.entries {
		b.refresh(i)
	}
}
