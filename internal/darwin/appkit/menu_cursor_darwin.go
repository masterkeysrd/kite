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
