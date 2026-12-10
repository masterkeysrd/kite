package chrome

import (
	"image"
	"strings"
	"unicode"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/menu"
)

// MenuBarRenderer draws a menu bar: the strip and its top-level entries. The
// dropdowns that open from entries are drawn by the [MenuRenderer] of the
// widget. Embed [DefaultMenuBarRenderer] and override only the methods that
// should differ: its CreateBar builds entries through
// [MenuBarProps.Controller], so overriding only CreateBarItem restyles the
// entries of the default bar.
type MenuBarRenderer interface {
	// CreateBar builds the whole strip.
	CreateBar(p MenuBarProps) dom.Element
	// UpdateBar refreshes the strip after its props changed.
	UpdateBar(el dom.Element, p MenuBarProps)
	// CreateBarItem builds one top-level entry.
	CreateBarItem(p MenuBarItemProps) dom.Element
	// UpdateBarItem restyles an entry after its state changed.
	UpdateBarItem(el dom.Element, p MenuBarItemProps)
}

// MenuBarProps describes a menu bar to a [MenuBarRenderer].
type MenuBarProps struct {
	// Items are the top-level entries.
	Items []menu.Item
	// Env is the environment of the window showing the bar.
	Env MenuEnv
	// Controller builds and binds entries.
	Controller MenuBarController
}

// MenuBarItemState is a bitmask of the states a bar entry can be in.
type MenuBarItemState uint8

// The states a [MenuBarItemState] can carry.
const (
	// MenuBarItemOpen marks the entry whose menu is showing.
	MenuBarItemOpen MenuBarItemState = 1 << iota
	// MenuBarItemFocused marks the entry that has keyboard focus.
	MenuBarItemFocused
	// MenuBarItemDisabled marks an entry that cannot be opened.
	MenuBarItemDisabled
)

// Has reports whether every state in f is set.
func (s MenuBarItemState) Has(f MenuBarItemState) bool { return s&f == f }

// MenuBarItemProps describes one entry to a [MenuBarRenderer].
type MenuBarItemProps struct {
	// Item is the menu item behind the entry.
	Item menu.Item
	// Index is the position of the entry in the bar.
	Index int
	// Label is the entry's label without its access key marker.
	Label string
	// AccessKey is the lower-case letter that opens the entry with Alt, or
	// zero when the label has none.
	AccessKey rune
	// AccessKeyIndex is the position in Label, in runes, of the access key
	// letter, or -1.
	AccessKeyIndex int
	// ShowAccessKey asks the entry to underline its access key. It is set
	// while Alt is held, or while the bar has keyboard focus, and never where
	// the platform has no access keys.
	ShowAccessKey bool
	// State is the entry's current state.
	State MenuBarItemState
	// Env is the environment of the window showing the bar.
	Env MenuEnv
	// Controller drives the bar.
	Controller MenuBarController
}

// MenuBarController is the handle a renderer gets for one bar. It builds and
// binds entries through the renderer the app passed, so overrides take effect
// even when a default method does the building.
type MenuBarController interface {
	// ItemProps returns the props of entry i.
	ItemProps(i int) MenuBarItemProps
	// CreateBarItem builds entry i through the outer renderer and binds it.
	CreateBarItem(i int) dom.Element
	// BindBarItem wires the dropdown, hover, keyboard and accessibility role
	// of entry el to item i. Renderers that build entries themselves call it
	// for every entry.
	BindBarItem(el dom.Element, i int)
}

// MenuButtonRenderer draws a compact menu button.
type MenuButtonRenderer interface {
	// CreateButton builds the button.
	CreateButton(p MenuButtonProps) dom.Element
	// UpdateButton restyles the button after its state changed.
	UpdateButton(el dom.Element, p MenuButtonProps)
}

// MenuButtonProps describes a menu button to a [MenuButtonRenderer].
type MenuButtonProps struct {
	// Icon is the image the button shows. Nil means the renderer's default
	// glyph, a hamburger in the built-in look.
	Icon image.Image
	// Label is text shown in the button, after the icon.
	Label string
	// Open reports that the button's menu is showing.
	Open bool
	// Env is the environment of the window showing the button.
	Env MenuEnv
}

// ParseAccessKey splits a label such as "&File" into the text to display, the
// lower-case access key letter and its rune position in the text. "&&" stands
// for a literal ampersand. Labels without a marker return key 0 and index -1.
func ParseAccessKey(label string) (text string, key rune, index int) {
	if !strings.Contains(label, "&") {
		return label, 0, -1
	}
	var out []rune
	index = -1
	runes := []rune(label)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r != '&' || i == len(runes)-1 {
			out = append(out, r)
			continue
		}
		i++
		if runes[i] == '&' {
			out = append(out, '&')
			continue
		}
		if key == 0 {
			key = unicode.ToLower(runes[i])
			index = len(out)
		}
		out = append(out, runes[i])
	}
	return string(out), key, index
}
