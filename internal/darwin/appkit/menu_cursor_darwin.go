//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func NewMenu(title string) Menu {
	allocated := foundation.Send0(clsNSMenu, selAlloc)
	return Menu{foundation.Send1(allocated, selInitWithTitle, uintptr(foundation.NewString(title).ID()))}
}

type MenuAction objc.SEL

var (
	ActionClose    = MenuAction(selPerformClose)
	ActionMinimize = MenuAction(selPerformMiniaturize)
)

type Menu struct{ id objc.ID }

func (m Menu) Release() {
	foundation.Release(m.id)
}

func (m Menu) AddItem(title string, action MenuAction, shortcut string) MenuItem {
	id := foundation.Send3(m.id, selAddItemWithTitleActionKeyEquivalent, uintptr(foundation.NewString(title).ID()), uintptr(action), uintptr(foundation.NewString(shortcut).ID()))
	return MenuItem{id}
}

type MenuItem struct{ id objc.ID }

func (m MenuItem) SetSubmenu(menu Menu) {
	foundation.Send1(m.id, selSetSubmenu, uintptr(menu.id))
}

func (m MenuItem) SetTarget(window Window) {
	foundation.Send1(m.id, selSetTarget, uintptr(window.id))
}

type Cursor struct{ id objc.ID }

func (c Cursor) Set() {
	foundation.Send0(c.id, selSet)
}

func ArrowCursor() Cursor {
	return cursorArrow
}

func PointingHandCursor() Cursor {
	return cursorPointingHand
}

func IBeamCursor() Cursor {
	return cursorIBeam
}

func OperationNotAllowedCursor() Cursor {
	return cursorOperationNotAllowed
}

func OpenHandCursor() Cursor {
	return cursorOpenHand
}

func ResizeLeftRightCursor() Cursor {
	return cursorResizeLeftRight
}

func ResizeUpDownCursor() Cursor {
	return cursorResizeUpDown
}
