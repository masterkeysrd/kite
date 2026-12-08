//go:build windows

package win32

import (
	"runtime"
	"unsafe"

	"github.com/masterkeysrd/kite/core/menu"
	"golang.org/x/sys/windows"
)

var (
	procCreateMenu       = user32.NewProc("CreateMenu")
	procCreatePopupMenu  = user32.NewProc("CreatePopupMenu")
	procDestroyMenu      = user32.NewProc("DestroyMenu")
	procInsertMenuItemW  = user32.NewProc("InsertMenuItemW")
	procTrackPopupMenuEx = user32.NewProc("TrackPopupMenuEx")
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
)

const (
	smCxSmIcon = 49

	miimState   uint32 = 0x00000001
	miimID      uint32 = 0x00000002
	miimSubMenu uint32 = 0x00000004
	miimString  uint32 = 0x00000040
	miimBitmap  uint32 = 0x00000080
	miimFType   uint32 = 0x00000100

	mftString    uint32 = 0x00000000
	mftSeparator uint32 = 0x00000800

	mfsEnabled  uint32 = 0x00000000
	mfsDisabled uint32 = 0x00000003
	mfsChecked  uint32 = 0x00000008

	tpmRightButton uint32 = 0x0002
	tpmNoNotify    uint32 = 0x0080
	tpmReturnCmd   uint32 = 0x0100
)

type menuItemInfoW struct {
	cbSize        uint32
	fMask         uint32
	fType         uint32
	fState        uint32
	wID           uint32
	hSubMenu      uintptr
	hbmpChecked   uintptr
	hbmpUnchecked uintptr
	dwItemData    uintptr
	dwTypeData    *uint16
	cch           uint32
	hbmpItem      uintptr
}

const (
	_ = uint((80*iconIs64Bit + 48*(1-iconIs64Bit)) - unsafe.Sizeof(menuItemInfoW{}))
	_ = uint(unsafe.Sizeof(menuItemInfoW{}) - (80*iconIs64Bit + 48*(1-iconIs64Bit)))
)

// BuildHMENU constructs a native Win32 HMENU (a menu bar when isBar is true,
// or a popup menu otherwise), returning the menu handle, a command ID -> callback
// map starting at ID 1000, and any created HBITMAP handles for later cleanup.
func BuildHMENU(m menu.Menu, isBar bool) (hmenu uintptr, actions map[uint16]func(), bitmaps []uintptr) {
	if isBar {
		hmenu, _, _ = procCreateMenu.Call()
	} else {
		hmenu, _, _ = procCreatePopupMenu.Call()
	}
	actions = make(map[uint16]func())
	if hmenu == 0 {
		return 0, actions, nil
	}

	iconSize := systemSmallIconSize()
	nextID := uint16(1000)
	populateHMENU(hmenu, m, isBar, &nextID, iconSize, actions, &bitmaps)
	return hmenu, actions, bitmaps
}

func populateHMENU(
	hmenu uintptr,
	m menu.Menu,
	isBar bool,
	nextID *uint16,
	iconSize int,
	actions map[uint16]func(),
	bitmaps *[]uintptr,
) {
	var pos uint32
	for _, it := range m.Items {
		switch it.Kind {
		case menu.KindSeparator:
			mii := menuItemInfoW{
				cbSize: uint32(unsafe.Sizeof(menuItemInfoW{})),
				fMask:  miimFType,
				fType:  mftSeparator,
			}
			if r, _, _ := procInsertMenuItemW.Call(hmenu, uintptr(pos), 1, uintptr(unsafe.Pointer(&mii))); r != 0 {
				pos++
			}

		case menu.KindSubmenu:
			subMenu, _, _ := procCreatePopupMenu.Call()
			if subMenu == 0 {
				continue
			}
			populateHMENU(subMenu, it.Submenu, false, nextID, iconSize, actions, bitmaps)

			label := it.Label
			if !isBar && it.Shortcut != "" {
				label = FormatWin32MenuLabel(it.Label, it.Shortcut)
			}
			labelPtr, err := windows.UTF16PtrFromString(label)
			if err != nil {
				_, _, _ = procDestroyMenu.Call(subMenu)
				continue
			}

			mii := menuItemInfoW{
				cbSize:     uint32(unsafe.Sizeof(menuItemInfoW{})),
				fMask:      miimFType | miimState | miimSubMenu | miimString,
				fType:      mftString,
				fState:     menuItemState(it.Disabled, it.Checked),
				hSubMenu:   subMenu,
				dwTypeData: labelPtr,
			}
			if it.Icon.Image != nil {
				if hbmp := CreateMenuBitmap(it.Icon.Image, iconSize); hbmp != 0 {
					mii.fMask |= miimBitmap
					mii.hbmpItem = hbmp
					*bitmaps = append(*bitmaps, hbmp)
				}
			}

			r, _, _ := procInsertMenuItemW.Call(hmenu, uintptr(pos), 1, uintptr(unsafe.Pointer(&mii)))
			runtime.KeepAlive(labelPtr)
			if r != 0 {
				pos++
			} else {
				_, _, _ = procDestroyMenu.Call(subMenu)
			}

		default:
			if *nextID == 0 {
				continue
			}
			id := *nextID
			*nextID++

			label := FormatWin32MenuLabel(it.Label, it.Shortcut)
			labelPtr, err := windows.UTF16PtrFromString(label)
			if err != nil {
				continue
			}

			if it.OnClick != nil {
				actions[id] = it.OnClick
			}

			mii := menuItemInfoW{
				cbSize:     uint32(unsafe.Sizeof(menuItemInfoW{})),
				fMask:      miimFType | miimState | miimID | miimString,
				fType:      mftString,
				fState:     menuItemState(it.Disabled, it.Checked),
				wID:        uint32(id),
				dwTypeData: labelPtr,
			}
			if it.Icon.Image != nil {
				if hbmp := CreateMenuBitmap(it.Icon.Image, iconSize); hbmp != 0 {
					mii.fMask |= miimBitmap
					mii.hbmpItem = hbmp
					*bitmaps = append(*bitmaps, hbmp)
				}
			}

			r, _, _ := procInsertMenuItemW.Call(hmenu, uintptr(pos), 1, uintptr(unsafe.Pointer(&mii)))
			runtime.KeepAlive(labelPtr)
			if r != 0 {
				pos++
			} else {
				delete(actions, id)
			}
		}
	}
}

func menuItemState(disabled, checked bool) uint32 {
	state := mfsEnabled
	if disabled {
		state |= mfsDisabled
	}
	if checked {
		state |= mfsChecked
	}
	return state
}

func systemSmallIconSize() int {
	if n, _, _ := procGetSystemMetrics.Call(smCxSmIcon); n >= 16 {
		return int(n)
	}
	return 16
}

// DestroyHMENU destroys hmenu (and all nested submenus) and deletes any
// associated HBITMAP handles created by BuildHMENU.
func DestroyHMENU(hmenu uintptr, bitmaps []uintptr) {
	if hmenu != 0 {
		_, _, _ = procDestroyMenu.Call(hmenu)
	}
	for _, bmp := range bitmaps {
		DeleteObject(bmp)
	}
}

// TrackPopupMenu displays hmenu as a modal popup menu at screen coordinates
// (x, y) owned by hwnd and returns the chosen command ID (or 0 if cancelled).
func TrackPopupMenu(hmenu, hwnd uintptr, x, y int32, flags uint32) uint16 {
	if hmenu == 0 || hwnd == 0 {
		return 0
	}
	cmd, _, _ := procTrackPopupMenuEx.Call(
		hmenu,
		uintptr(tpmReturnCmd|tpmRightButton|tpmNoNotify|flags),
		uintptr(x),
		uintptr(y),
		hwnd,
		0,
	)
	return uint16(cmd)
}
