package menu

import (
	"image"
	"runtime"

	"github.com/masterkeysrd/kite/core/key"
)

// Icon describes a menu or tray icon backed by a decoded image.
// When Template is true, platforms that support monochrome template masks
// (such as macOS) adapt the icon's tint to the surrounding appearance.
type Icon struct {
	Image    image.Image
	Template bool
}

// IsZero reports whether the icon has no image.
func (ic Icon) IsZero() bool {
	return ic.Image == nil
}

// Role identifies a standard semantic menu action that native platforms may
// map to system-managed behaviors or standard menu placements.
type Role string

const (
	RoleNone      Role = ""
	RoleAbout     Role = "about"
	RoleQuit      Role = "quit"
	RoleClose     Role = "close"
	RoleMinimize  Role = "minimize"
	RoleZoom      Role = "zoom"
	RoleCut       Role = "cut"
	RoleCopy      Role = "copy"
	RolePaste     Role = "paste"
	RoleSelectAll Role = "select_all"
	RoleUndo      Role = "undo"
	RoleRedo      Role = "redo"
)

// Kind discriminates between actionable items, nested submenus, and separators.
type Kind uint8

const (
	KindAction Kind = iota
	KindSubmenu
	KindSeparator
)

// Item represents a single entry in a [Menu].
type Item struct {
	Kind      Kind
	ID        string
	Label     string
	Icon      Icon
	Shortcut  string
	Role      Role
	Disabled  bool
	Checkable bool
	Checked   bool
	Submenu   Menu
	OnClick   func()
}

// IsCheckable reports whether the item displays a check/toggle state (true when
// Checkable or Checked is set).
func (it Item) IsCheckable() bool {
	return it.Checkable || it.Checked
}

// Menu is a declarative tree of menu items.
type Menu struct {
	Title string
	Items []Item
}

// ImageIcon returns a non-template [Icon] backed by img.
func ImageIcon(img image.Image) Icon {
	return Icon{Image: img}
}

// TemplateIcon returns a monochrome template [Icon] backed by img.
func TemplateIcon(img image.Image) Icon {
	return Icon{Image: img, Template: true}
}

// New constructs an untitled [Menu] containing the given items.
func New(items ...Item) Menu {
	return Menu{Items: cloneItems(items)}
}

// Named constructs a titled [Menu] containing the given items.
func Named(title string, items ...Item) Menu {
	return Menu{Title: title, Items: cloneItems(items)}
}

// Submenu constructs a [KindSubmenu] item wrapping a child menu of items.
func Submenu(label string, items ...Item) Item {
	return Item{
		Kind:    KindSubmenu,
		Label:   label,
		Submenu: New(items...),
	}
}

// Separator constructs a [KindSeparator] item.
func Separator() Item {
	return Item{Kind: KindSeparator}
}

// RoleItem constructs a [KindAction] item pre-populated with sensible defaults
// (ID, Label, and portable Shortcut) for the given [Role]. To attach an OnClick
// handler or override fields, declare an [Item] literal with Role set directly.
func RoleItem(role Role) Item {
	return normalizeItem(Item{
		Kind: KindAction,
		Role: role,
	})
}

func normalizeItem(it Item) Item {
	if it.Kind == KindAction && len(it.Submenu.Items) > 0 {
		it.Kind = KindSubmenu
	}
	if it.Kind == KindAction && it.Role != RoleNone {
		id, label, shortcut := roleDefaults(it.Role)
		if it.ID == "" {
			it.ID = id
		}
		if it.Label == "" {
			it.Label = label
		}
		if it.Shortcut == "" {
			it.Shortcut = shortcut
		}
	}
	if it.Kind == KindSubmenu || len(it.Submenu.Items) > 0 {
		it.Submenu = it.Submenu.Clone()
	}
	return it
}

func roleDefaults(role Role) (id, label, shortcut string) {
	switch role {
	case RoleAbout:
		return "about", "About", ""
	case RoleQuit:
		return "quit", "Quit", "primary+q"
	case RoleClose:
		return "close", "Close", "primary+w"
	case RoleMinimize:
		return "minimize", "Minimize", "primary+m"
	case RoleZoom:
		return "zoom", "Zoom", ""
	case RoleCut:
		return "cut", "Cut", "primary+x"
	case RoleCopy:
		return "copy", "Copy", "primary+c"
	case RolePaste:
		return "paste", "Paste", "primary+v"
	case RoleSelectAll:
		return "select_all", "Select All", "primary+a"
	case RoleUndo:
		return "undo", "Undo", "primary+z"
	case RoleRedo:
		return "redo", "Redo", "primary+shift+z"
	default:
		if role != RoleNone {
			return string(role), "", ""
		}
		return "", "", ""
	}
}

// IsEmpty reports whether the menu has no items.
func (m Menu) IsEmpty() bool {
	return len(m.Items) == 0
}

// EqualStructure reports whether m and other have identical titles, hierarchy,
// item metadata, icons, and enabled/checked states, ignoring OnClick callbacks.
func (m Menu) EqualStructure(other Menu) bool {
	if m.Title != other.Title || len(m.Items) != len(other.Items) {
		return false
	}
	for i := range m.Items {
		a := m.Items[i]
		b := other.Items[i]
		if a.Kind != b.Kind ||
			a.ID != b.ID ||
			a.Label != b.Label ||
			a.Shortcut != b.Shortcut ||
			a.Role != b.Role ||
			a.Disabled != b.Disabled ||
			a.Checkable != b.Checkable ||
			a.Checked != b.Checked ||
			!iconsEqual(a.Icon, b.Icon) {
			return false
		}
		if !a.Submenu.EqualStructure(b.Submenu) {
			return false
		}
	}
	return true
}

func iconsEqual(a, b Icon) bool {
	if a.Template != b.Template {
		return false
	}
	if a.Image == nil || b.Image == nil {
		return a.Image == b.Image
	}
	return a.Image == b.Image
}

// Clone returns a deep copy of the menu, recursively cloning and normalizing
// all item slices and submenus.
func (m Menu) Clone() Menu {
	return Menu{
		Title: m.Title,
		Items: cloneItems(m.Items),
	}
}

func cloneItems(items []Item) []Item {
	if len(items) == 0 {
		return nil
	}
	out := make([]Item, len(items))
	for i, it := range items {
		out[i] = normalizeItem(it)
	}
	return out
}

// FindByID searches the menu tree depth-first for an item with the given non-empty ID.
func (m Menu) FindByID(id string) (Item, bool) {
	if id == "" {
		return Item{}, false
	}
	for _, it := range m.Items {
		if it.ID == id {
			return it, true
		}
		if it.Kind == KindSubmenu || len(it.Submenu.Items) > 0 {
			if found, ok := it.Submenu.FindByID(id); ok {
				return found, true
			}
		}
	}
	return Item{}, false
}

// Trigger finds the item with the given ID and invokes its OnClick handler if
// it is an enabled [KindAction]. It returns false if no matching item exists,
// if it (or an enclosing submenu) is disabled, or if it is not an action.
func (m Menu) Trigger(id string) bool {
	if id == "" {
		return false
	}
	for _, it := range m.Items {
		if it.ID == id {
			if it.Disabled || it.Kind != KindAction {
				return false
			}
			if it.OnClick != nil {
				it.OnClick()
			}
			return true
		}
		if !it.Disabled && (it.Kind == KindSubmenu || len(it.Submenu.Items) > 0) {
			if it.Submenu.Trigger(id) {
				return true
			}
		}
	}
	return false
}

// FindByShortcut searches the menu tree depth-first for the first enabled
// [KindAction] whose shortcut matches k on targetOS (defaulting to runtime.GOOS
// when targetOS is empty). Disabled items and disabled submenus are skipped.
func (m Menu) FindByShortcut(k key.Key, targetOS string) (Item, bool) {
	if targetOS == "" {
		targetOS = runtime.GOOS
	}
	for _, it := range m.Items {
		if it.Disabled {
			continue
		}
		if it.Kind == KindAction && it.Shortcut != "" && MatchShortcut(it.Shortcut, k, targetOS) {
			return it, true
		}
		if it.Kind == KindSubmenu || len(it.Submenu.Items) > 0 {
			if found, ok := it.Submenu.FindByShortcut(k, targetOS); ok {
				return found, true
			}
		}
	}
	return Item{}, false
}
