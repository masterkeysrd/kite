//go:build windows

package win32

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/tray"
	"golang.org/x/sys/windows"
)

var (
	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procRegisterWindowMessage  = user32.NewProc("RegisterWindowMessageW")
	procMonitorFromRect        = user32.NewProc("MonitorFromRect")
	procGetDpiForWindow        = user32.NewProc("GetDpiForWindow")
	procGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
	procShellNotifyIconW       = shell32.NewProc("Shell_NotifyIconW")
	procShellNotifyIconGetRect = shell32.NewProc("Shell_NotifyIconGetRect")
	procGetDpiForMonitor       = shcore.NewProc("GetDpiForMonitor")
)

const (
	nimAdd        uint32 = 0x00000000
	nimModify     uint32 = 0x00000001
	nimDelete     uint32 = 0x00000002
	nimSetVersion uint32 = 0x00000004

	nifMessage uint32 = 0x00000001
	nifIcon    uint32 = 0x00000002
	nifTip     uint32 = 0x00000004
	nifShowTip uint32 = 0x00000080

	notifyIconVersion4 uint32 = 4

	ninSelect    uint32 = 0x0400
	ninKeySelect uint32 = 0x0401

	wmNull        uint32 = 0x0000
	wmContextMenu uint32 = 0x007B
	wmNCCreate    uint32 = 0x0081
	wmLButtonUp   uint32 = 0x0202
	wmRButtonUp   uint32 = 0x0205
	wmMButtonUp   uint32 = 0x0208
	wmApp         uint32 = 0x8000

	wmTrayCallback uint32 = wmApp + 10
	wmTraySync     uint32 = wmApp + 11
	wmTrayClose    uint32 = wmApp + 12

	monitorDefaultToNearest uintptr = 2
	mdtEffectiveDPI         uintptr = 0
)

type trayPoint struct {
	x, y int32
}

type trayRect struct {
	left, top, right, bottom int32
}

type trayMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      trayPoint
}

type trayWndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type trayCreateStructW struct {
	lpCreateParams uintptr
	_              uintptr // hInstance
	_              uintptr // hMenu
	_              uintptr // hwndParent
	_              int32   // cy
	_              int32   // cx
	_              int32   // y
	_              int32   // x
	_              int32   // style
	_              *uint16 // lpszName
	_              *uint16 // lpszClass
	_              uint32  // dwExStyle
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         windows.GUID
	hBalloonIcon     uintptr
}

type notifyIconIdentifier struct {
	cbSize   uint32
	hWnd     uintptr
	uID      uint32
	guidItem windows.GUID
}

const (
	_ = uint((976*iconIs64Bit + 956*(1-iconIs64Bit)) - unsafe.Sizeof(notifyIconDataW{}))
	_ = uint(unsafe.Sizeof(notifyIconDataW{}) - (976*iconIs64Bit + 956*(1-iconIs64Bit)))
	_ = uint((40*iconIs64Bit + 28*(1-iconIs64Bit)) - unsafe.Sizeof(notifyIconIdentifier{}))
	_ = uint(unsafe.Sizeof(notifyIconIdentifier{}) - (40*iconIs64Bit + 28*(1-iconIs64Bit)))
)

const trayWindowClassName = "KiteWin32TrayWindow"

var (
	trayClassOnce    sync.Once
	trayClassErr     error
	trayHInstance    uintptr
	trayClassNameUTF *uint16
	trayWndProcCB    uintptr
	wmTaskbarCreated uint32

	trayMu       sync.RWMutex
	trayMap      = map[uintptr]*Tray{}
	pendingTrays = map[uintptr]*Tray{}
	nextTrayPend atomic.Uintptr
	nextTrayID   atomic.Uint32
)

func registerTrayWindowClass() error {
	trayClassOnce.Do(func() {
		AllowDarkModeForApp()
		trayHInstance, _, _ = procGetModuleHandleW.Call(0)
		var err error
		trayClassNameUTF, err = windows.UTF16PtrFromString(trayWindowClassName)
		if err != nil {
			trayClassErr = fmt.Errorf("win32: encode tray class name: %w", err)
			return
		}
		if msgName, err := windows.UTF16PtrFromString("TaskbarCreated"); err == nil {
			id, _, _ := procRegisterWindowMessage.Call(uintptr(unsafe.Pointer(msgName)))
			wmTaskbarCreated = uint32(id)
		}
		trayWndProcCB = syscall.NewCallback(trayWndProc)
		wc := trayWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(trayWndClassExW{})),
			lpfnWndProc:   trayWndProcCB,
			hInstance:     trayHInstance,
			lpszClassName: trayClassNameUTF,
		}
		atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			trayClassErr = fmt.Errorf("win32: RegisterClassExW tray: %w", regErr)
		}
	})
	return trayClassErr
}

// Tray implements core/tray.Tray backed by Win32 Shell_NotifyIconW and an
// invisible top-level message window.
type Tray struct {
	id       uint32
	hwnd     uintptr
	threadID uint32
	ownsLoop bool
	done     chan struct{}
	closed   atomic.Bool

	// Thread-confined fields (only accessed on threadID).
	hicon      uintptr
	curTooltip string
	version4   bool
	added      bool

	mu        sync.Mutex
	icon      tray.Icon
	iconDirty bool
	tooltip   string
	tipDirty  bool
	menu      menu.Menu
	onClick   func(tray.ClickEvent)
}

var _ tray.Tray = (*Tray)(nil)

// NewTray creates a standalone system tray icon on a dedicated OS-locked
// Win32 message-pump thread.
func NewTray() (*Tray, error) {
	if err := registerTrayWindowClass(); err != nil {
		return nil, err
	}
	t := &Tray{
		id:       nextTrayID.Add(1),
		ownsLoop: true,
		done:     make(chan struct{}),
	}
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(t.done)

		if err := t.initOnThread(); err != nil {
			ready <- err
			return
		}
		ready <- nil
		t.runMessageLoop()
	}()
	if err := <-ready; err != nil {
		<-t.done
		return nil, err
	}
	return t, nil
}

// NewTrayOnCurrentThread creates a system tray icon attached to the caller's
// active Win32 thread message loop (such as gfx's App loop).
func NewTrayOnCurrentThread() (*Tray, error) {
	if err := registerTrayWindowClass(); err != nil {
		return nil, err
	}
	t := &Tray{
		id:       nextTrayID.Add(1),
		ownsLoop: false,
	}
	if err := t.initOnThread(); err != nil {
		return nil, err
	}
	return t, nil
}

func (t *Tray) initOnThread() error {
	t.threadID = windows.GetCurrentThreadId()
	pendingID := nextTrayPend.Add(1)

	trayMu.Lock()
	pendingTrays[pendingID] = t
	trayMu.Unlock()

	hwnd, _, createErr := procCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(trayClassNameUTF)),
		0,
		0,
		0, 0, 0, 0,
		0,
		0,
		trayHInstance,
		pendingID,
	)

	trayMu.Lock()
	delete(pendingTrays, pendingID)
	if hwnd != 0 {
		t.hwnd = hwnd
		trayMap[hwnd] = t
	}
	trayMu.Unlock()

	if hwnd == 0 {
		return fmt.Errorf("win32: CreateWindowExW tray: %w", createErr)
	}

	if err := t.addNotifyIcon(); err != nil {
		t.destroyWindow()
		return err
	}
	return nil
}

func (t *Tray) addNotifyIcon() error {
	nid := t.baseNID()
	nid.uFlags = nifMessage | nifShowTip
	if t.hicon != 0 {
		nid.uFlags |= nifIcon
		nid.hIcon = t.hicon
	}
	if t.curTooltip != "" {
		nid.uFlags |= nifTip
		copyTrayTooltip(&nid.szTip, t.curTooltip)
	}
	ok, _, err := procShellNotifyIconW.Call(uintptr(nimAdd), uintptr(unsafe.Pointer(&nid)))
	if ok == 0 {
		return fmt.Errorf("win32: Shell_NotifyIconW NIM_ADD: %w", err)
	}
	t.added = true

	verNID := t.baseNID()
	verNID.uVersion = notifyIconVersion4
	vok, _, _ := procShellNotifyIconW.Call(uintptr(nimSetVersion), uintptr(unsafe.Pointer(&verNID)))
	t.version4 = vok != 0
	if t.version4 && t.curTooltip != "" {
		tipNID := t.baseNID()
		tipNID.uFlags = nifTip | nifShowTip
		copyTrayTooltip(&tipNID.szTip, t.curTooltip)
		_, _, _ = procShellNotifyIconW.Call(uintptr(nimModify), uintptr(unsafe.Pointer(&tipNID)))
	}
	return nil
}

func (t *Tray) baseNID() notifyIconDataW {
	return notifyIconDataW{
		cbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
		hWnd:             t.hwnd,
		uID:              t.id,
		uCallbackMessage: wmTrayCallback,
	}
}

func (t *Tray) runMessageLoop() {
	var m trayMsg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (t *Tray) SetIcon(ic tray.Icon) {
	t.mu.Lock()
	t.icon = ic
	t.iconDirty = true
	t.mu.Unlock()
	t.requestSync()
}

// SetTitle is a no-op on Windows because the taskbar notification area does
// not display inline title text next to tray icons.
func (t *Tray) SetTitle(string) {}

func (t *Tray) SetTooltip(tip string) {
	t.mu.Lock()
	t.tooltip = tip
	t.tipDirty = true
	t.mu.Unlock()
	t.requestSync()
}

func (t *Tray) SetMenu(m menu.Menu) {
	t.mu.Lock()
	t.menu = m.Clone()
	t.mu.Unlock()
}

func (t *Tray) OnClick(fn func(tray.ClickEvent)) {
	t.mu.Lock()
	t.onClick = fn
	t.mu.Unlock()
}

func (t *Tray) Closed() bool {
	return t.closed.Load()
}

func (t *Tray) Close() error {
	if t.closed.Swap(true) {
		return nil
	}
	if windows.GetCurrentThreadId() == t.threadID {
		t.closeOnThread()
		return nil
	}
	if t.hwnd != 0 {
		_, _, _ = procPostMessageW.Call(t.hwnd, uintptr(wmTrayClose), 0, 0)
	}
	if t.ownsLoop && t.done != nil {
		<-t.done
	}
	return nil
}

func (t *Tray) requestSync() {
	if t.closed.Load() || t.hwnd == 0 {
		return
	}
	if windows.GetCurrentThreadId() == t.threadID {
		t.syncOnThread()
		return
	}
	_, _, _ = procPostMessageW.Call(t.hwnd, uintptr(wmTraySync), 0, 0)
}

func (t *Tray) syncOnThread() {
	if t.closed.Load() || t.hwnd == 0 {
		return
	}
	t.mu.Lock()
	iconDirty := t.iconDirty
	ic := t.icon
	tipDirty := t.tipDirty
	tip := t.tooltip
	t.iconDirty = false
	t.tipDirty = false
	t.mu.Unlock()

	if !iconDirty && !tipDirty {
		return
	}

	nid := t.baseNID()
	var newHIcon uintptr
	if iconDirty {
		if ic.Image != nil {
			newHIcon = CreateTrayIcon(ic.Image, systemSmallIconSize())
		}
		nid.uFlags |= nifIcon
		nid.hIcon = newHIcon
	}
	if tipDirty {
		nid.uFlags |= nifTip | nifShowTip
		copyTrayTooltip(&nid.szTip, tip)
		t.curTooltip = tip
	} else if t.curTooltip != "" {
		// Preserve standard tooltip visibility across icon-only NIM_MODIFY calls
		// under NOTIFYICON_VERSION_4.
		nid.uFlags |= nifShowTip
	}

	_, _, _ = procShellNotifyIconW.Call(uintptr(nimModify), uintptr(unsafe.Pointer(&nid)))
	if iconDirty {
		if t.hicon != 0 {
			DestroyIcon(t.hicon)
		}
		t.hicon = newHIcon
	}
}

func (t *Tray) closeOnThread() {
	if t.added && t.hwnd != 0 {
		nid := t.baseNID()
		_, _, _ = procShellNotifyIconW.Call(uintptr(nimDelete), uintptr(unsafe.Pointer(&nid)))
		t.added = false
	}
	if t.hicon != 0 {
		DestroyIcon(t.hicon)
		t.hicon = 0
	}
	t.destroyWindow()
	if t.ownsLoop {
		_, _, _ = procPostQuitMessage.Call(0)
	}
}

func (t *Tray) destroyWindow() {
	hwnd := t.hwnd
	if hwnd == 0 {
		return
	}
	t.hwnd = 0
	trayMu.Lock()
	delete(trayMap, hwnd)
	trayMu.Unlock()
	_, _, _ = procDestroyWindow.Call(hwnd)
}

// AnchorRect returns the tray icon's current logical screen bounds when available.
func (t *Tray) AnchorRect() (geom.Rect, bool) {
	if t.closed.Load() {
		return geom.Rect{}, false
	}
	return t.anchorRect()
}

func (t *Tray) anchorRect() (geom.Rect, bool) {
	if t.hwnd == 0 {
		return geom.Rect{}, false
	}
	nii := notifyIconIdentifier{
		cbSize: uint32(unsafe.Sizeof(notifyIconIdentifier{})),
		hWnd:   t.hwnd,
		uID:    t.id,
	}
	var rc trayRect
	hr, _, _ := procShellNotifyIconGetRect.Call(uintptr(unsafe.Pointer(&nii)), uintptr(unsafe.Pointer(&rc)))
	if !HRESULT(hr).Succeeded() || rc.right <= rc.left || rc.bottom <= rc.top {
		return geom.Rect{}, false
	}
	scale := trayMonitorScale(&rc, t.hwnd)
	return geom.Rect{
		Origin: geom.Point{
			X: float32(rc.left) / scale,
			Y: float32(rc.top) / scale,
		},
		Size: geom.Size{
			Width:  float32(rc.right-rc.left) / scale,
			Height: float32(rc.bottom-rc.top) / scale,
		},
	}, true
}

func trayMonitorScale(rc *trayRect, hwnd uintptr) float32 {
	if procMonitorFromRect.Find() == nil && procGetDpiForMonitor.Find() == nil {
		mon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(rc)), monitorDefaultToNearest)
		if mon != 0 {
			var dpiX, dpiY uint32
			hr, _, _ := procGetDpiForMonitor.Call(
				mon,
				mdtEffectiveDPI,
				uintptr(unsafe.Pointer(&dpiX)),
				uintptr(unsafe.Pointer(&dpiY)),
			)
			if HRESULT(hr).Succeeded() && dpiX != 0 {
				return float32(dpiX) / 96.0
			}
		}
	}
	if procGetDpiForWindow.Find() == nil && hwnd != 0 {
		if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi != 0 {
			return float32(dpi) / 96.0
		}
	}
	return 1.0
}

func (t *Tray) handleCallback(lParam uintptr) {
	ev := uint32(lParam & 0xFFFF)
	if t.version4 {
		switch ev {
		case ninSelect, ninKeySelect:
			t.triggerClick(mouse.ButtonLeft)
		case wmContextMenu:
			t.handleRightClick()
		case wmMButtonUp:
			t.triggerClick(mouse.ButtonMiddle)
		}
		return
	}

	switch ev {
	case wmLButtonUp:
		t.triggerClick(mouse.ButtonLeft)
	case wmRButtonUp:
		t.handleRightClick()
	case wmMButtonUp:
		t.triggerClick(mouse.ButtonMiddle)
	}
}

func (t *Tray) triggerClick(btn mouse.Button) {
	t.mu.Lock()
	cb := t.onClick
	hasMenu := !t.menu.IsEmpty()
	t.mu.Unlock()

	if cb != nil {
		anchor, hasAnchor := t.anchorRect()
		cb(tray.ClickEvent{
			Button:    btn,
			Anchor:    anchor,
			HasAnchor: hasAnchor,
		})
		return
	}
	if btn == mouse.ButtonLeft && hasMenu {
		t.showContextMenu()
	}
}

func (t *Tray) handleRightClick() {
	t.mu.Lock()
	hasMenu := !t.menu.IsEmpty()
	cb := t.onClick
	t.mu.Unlock()

	if hasMenu {
		t.showContextMenu()
		return
	}
	if cb != nil {
		anchor, hasAnchor := t.anchorRect()
		cb(tray.ClickEvent{
			Button:    mouse.ButtonRight,
			Anchor:    anchor,
			HasAnchor: hasAnchor,
		})
	}
}

func (t *Tray) showContextMenu() {
	if t.hwnd == 0 || t.closed.Load() {
		return
	}
	t.mu.Lock()
	m := t.menu.Clone()
	t.mu.Unlock()
	if m.IsEmpty() {
		return
	}

	hmenu, actions, bitmaps := BuildHMENU(m, false)
	if hmenu == 0 {
		return
	}

	var pt trayPoint
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(t.hwnd)
	cmd := TrackPopupMenu(hmenu, t.hwnd, pt.x, pt.y, 0)
	_, _, _ = procPostMessageW.Call(t.hwnd, uintptr(wmNull), 0, 0)
	DestroyHMENU(hmenu, bitmaps)

	if cmd != 0 {
		if fn := actions[cmd]; fn != nil {
			fn()
		}
	}
}

func copyTrayTooltip(dst *[128]uint16, tip string) {
	clear(dst[:])
	units, err := windows.UTF16FromString(tip)
	if err != nil {
		return
	}
	limit := min(len(units), len(dst)-1)
	if limit > 0 {
		copy(dst[:limit], units[:limit])
	}
	dst[limit] = 0
}

func lookupTray(hwnd uintptr) *Tray {
	trayMu.RLock()
	t := trayMap[hwnd]
	trayMu.RUnlock()
	return t
}

func trayWndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	if uint32(message) == wmNCCreate {
		if cs := nativePtr[trayCreateStructW](lParam); cs != nil && cs.lpCreateParams != 0 {
			trayMu.Lock()
			if t, ok := pendingTrays[cs.lpCreateParams]; ok {
				t.hwnd = hwnd
				trayMap[hwnd] = t
			}
			trayMu.Unlock()
		}
		r, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
		return r
	}

	t := lookupTray(hwnd)
	if t == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
		return r
	}

	msgID := uint32(message)
	switch msgID {
	case wmTrayCallback:
		t.handleCallback(lParam)
		return 0
	case wmTraySync:
		t.syncOnThread()
		return 0
	case wmTrayClose:
		t.closeOnThread()
		return 0
	default:
		if wmTaskbarCreated != 0 && msgID == wmTaskbarCreated && !t.closed.Load() {
			_ = t.addNotifyIcon()
			return 0
		}
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}
