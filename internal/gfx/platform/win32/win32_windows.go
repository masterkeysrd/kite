//go:build windows

package win32

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
	syswin32 "github.com/masterkeysrd/kite/internal/win32"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	shcore   = windows.NewLazySystemDLL("shcore.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	imm32    = windows.NewLazySystemDLL("imm32.dll")

	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procUpdateWindow                  = user32.NewProc("UpdateWindow")
	procSetWindowTextW                = user32.NewProc("SetWindowTextW")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procGetClientRect                 = user32.NewProc("GetClientRect")
	procAdjustWindowRectEx            = user32.NewProc("AdjustWindowRectEx")
	procAdjustWindowRectExForDpi      = user32.NewProc("AdjustWindowRectExForDpi")
	procGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procSetCursor                     = user32.NewProc("SetCursor")
	procGetKeyState                   = user32.NewProc("GetKeyState")
	procPeekMessageW                  = user32.NewProc("PeekMessageW")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procBeginPaint                    = user32.NewProc("BeginPaint")
	procEndPaint                      = user32.NewProc("EndPaint")
	procSetCapture                    = user32.NewProc("SetCapture")
	procReleaseCapture                = user32.NewProc("ReleaseCapture")
	procTrackMouseEvent               = user32.NewProc("TrackMouseEvent")
	procScreenToClient                = user32.NewProc("ScreenToClient")
	procClientToScreen                = user32.NewProc("ClientToScreen")
	procMonitorFromWindow             = user32.NewProc("MonitorFromWindow")
	procMonitorFromRect               = user32.NewProc("MonitorFromRect")
	procGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	procSetMenu                       = user32.NewProc("SetMenu")
	procDrawMenuBar                   = user32.NewProc("DrawMenuBar")
	procGetSystemMenu                 = user32.NewProc("GetSystemMenu")
	procSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop              = user32.NewProc("BringWindowToTop")
	procIsIconic                      = user32.NewProc("IsIconic")
	procFindWindowW                   = user32.NewProc("FindWindowW")
	procIsWindowVisible               = user32.NewProc("IsWindowVisible")
	procGetWindowRect                 = user32.NewProc("GetWindowRect")
	procCalculatePopupWindowPosition  = user32.NewProc("CalculatePopupWindowPosition")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")

	procSetProcessDpiAwareness = shcore.NewProc("SetProcessDpiAwareness")
	procGetDpiForMonitor       = shcore.NewProc("GetDpiForMonitor")

	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
	procDwmFlush              = dwmapi.NewProc("DwmFlush")

	procImmGetContext           = imm32.NewProc("ImmGetContext")
	procImmGetCompositionString = imm32.NewProc("ImmGetCompositionStringW")
	procImmReleaseContext       = imm32.NewProc("ImmReleaseContext")
	procImmSetCompositionWindow = imm32.NewProc("ImmSetCompositionWindow")
	procImmSetCandidateWindow   = imm32.NewProc("ImmSetCandidateWindow")
)

const (
	csVRedraw = 0x0001
	csHRedraw = 0x0002
	csOwnDC   = 0x0020

	cwUseDefault uintptr = 0x80000000

	swHide           = 0
	swShow           = 5
	swShowNoActivate = 4
	swRestore        = 9

	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020

	hwndTopMost = ^uintptr(0) // (HWND)-1
	hwndMessage = ^uintptr(2) // (HWND)-3

	monitorDefaultToPrimary = 0x00000001
	monitorDefaultToNearest = 0x00000002
	mdtEffectiveDPI         = 0

	panelAnchorGap   float32 = 12
	panelOverflowGap float32 = 4
	panelEdgeMargin  float32 = 12

	dwmwaExtendedFrameBounds = 9

	tpmLeftAlign = 0x0000
	tpmTopAlign  = 0x0000
	tpmWorkArea  = 0x10000

	htClient = 1
	tmeLeave = 0x00000002
	pmRemove = 0x0001

	sizeMinimized = 1

	gcsResultStr = 0x0800

	cfsPoint   uint32 = 0x0002
	cfsExclude uint32 = 0x0080

	dwmwaUseImmersiveDarkModeBefore20H1 = 19
	dwmwaUseImmersiveDarkMode           = 20
	dwmwaWindowCornerPreference         = 33

	dwmwcpRound = 2

	dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4
	processPerMonitorDPIAware            = 2
	hresultAccessDenied                  = 0x80070005

	wmNull                        = 0x0000
	wmSize                        = 0x0005
	wmActivate                    = 0x0006
	wmSetFocus                    = 0x0007
	wmKillFocus                   = 0x0008
	wmPaint                       = 0x000F
	wmClose                       = 0x0010
	wmQuit                        = 0x0012
	wmEraseBkgnd                  = 0x0014
	wmSettingChange               = 0x001A
	wmSetCursor                   = 0x0020
	wmMouseActivate               = 0x0021
	wmGetMinMaxInfo               = 0x0024
	wmNCCreate                    = 0x0081
	wmNCCalcSize                  = 0x0083
	wmNCHitTest                   = 0x0084
	wmNCPaint                     = 0x0085
	wmNCActivate                  = 0x0086
	wmKeyDown                     = 0x0100
	wmKeyUp                       = 0x0101
	wmChar                        = 0x0102
	wmSysKeyDown                  = 0x0104
	wmSysKeyUp                    = 0x0105
	wmIMEStartComposition         = 0x010D
	wmIMEEndComposition           = 0x010E
	wmIMEComposition              = 0x010F
	wmCommand                     = 0x0111
	wmSysCommand                  = 0x0112
	wmMouseMove                   = 0x0200
	wmLButtonDown                 = 0x0201
	wmLButtonUp                   = 0x0202
	wmRButtonDown                 = 0x0204
	wmRButtonUp                   = 0x0205
	wmMButtonDown                 = 0x0207
	wmMButtonUp                   = 0x0208
	wmMouseWheel                  = 0x020A
	wmMouseHWheel                 = 0x020E
	wmCaptureChanged              = 0x0215
	wmEnterSizeMove               = 0x0231
	wmExitSizeMove                = 0x0232
	wmMouseLeave                  = 0x02A3
	wmDPIChanged                  = 0x02E0
	wmDwmColorizationColorChanged = 0x0320
	wmApp                         = 0x8000
	wmKiteWake                    = wmApp + 1
	wmAppQuit                     = wmApp + 2
	wmWindowClose                 = wmApp + 3

	mouseBitLeft   uint8 = 1 << 0
	mouseBitMiddle uint8 = 1 << 1
	mouseBitRight  uint8 = 1 << 2

	// maNoActivate is the WM_MOUSEActivate return value that delivers the
	// mouse input without activating the target window.
	maNoActivate = 3
)

// Win32 ABI structures matching LLP64 on windows/amd64 and windows/arm64.
type rect struct {
	left, top, right, bottom int32
}

type point struct {
	x, y int32
}

type winSize struct {
	cx, cy int32
}

type wndClassExW struct {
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

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type createStructW struct {
	lpCreateParams uintptr
	hInstance      uintptr
	hMenu          uintptr
	hwndParent     uintptr
	cy             int32
	cx             int32
	y              int32
	x              int32
	style          int32
	lpszName       *uint16
	lpszClass      *uint16
	dwExStyle      uint32
}

type minMaxInfo struct {
	ptReserved     point
	ptMaxSize      point
	ptMaxPosition  point
	ptMinTrackSize point
	ptMaxTrackSize point
}

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type trackMouseEvent struct {
	cbSize      uint32
	dwFlags     uint32
	hwndTrack   uintptr
	dwHoverTime uint32
}

type monitorInfo struct {
	cbSize    uint32
	rcMonitor rect
	rcWork    rect
	dwFlags   uint32
}

type compositionForm struct {
	dwStyle      uint32
	ptCurrentPos point
	rcArea       rect
}

type candidateForm struct {
	dwIndex      uint32
	dwStyle      uint32
	ptCurrentPos point
	rcArea       rect
}

// Compile-time Win32 ABI struct size assertions for 64-bit Windows (amd64 & arm64).
const (
	is64Bit = ^uintptr(0) >> 63

	_ = uint(16 - unsafe.Sizeof(rect{}))
	_ = uint(unsafe.Sizeof(rect{}) - 16)
	_ = uint(8 - unsafe.Sizeof(point{}))
	_ = uint(unsafe.Sizeof(point{}) - 8)
	_ = uint(8 - unsafe.Sizeof(winSize{}))
	_ = uint(unsafe.Sizeof(winSize{}) - 8)
	_ = uint(40 - unsafe.Sizeof(minMaxInfo{}))
	_ = uint(unsafe.Sizeof(minMaxInfo{}) - 40)
	_ = uint(40 - unsafe.Sizeof(monitorInfo{}))
	_ = uint(unsafe.Sizeof(monitorInfo{}) - 40)
	_ = uint(28 - unsafe.Sizeof(compositionForm{}))
	_ = uint(unsafe.Sizeof(compositionForm{}) - 28)
	_ = uint(32 - unsafe.Sizeof(candidateForm{}))
	_ = uint(unsafe.Sizeof(candidateForm{}) - 32)

	_ = uint((80*is64Bit + unsafe.Sizeof(wndClassExW{})*(1-is64Bit)) - unsafe.Sizeof(wndClassExW{}))
	_ = uint(unsafe.Sizeof(wndClassExW{}) - (80*is64Bit + unsafe.Sizeof(wndClassExW{})*(1-is64Bit)))
	_ = uint((48*is64Bit + unsafe.Sizeof(msg{})*(1-is64Bit)) - unsafe.Sizeof(msg{}))
	_ = uint(unsafe.Sizeof(msg{}) - (48*is64Bit + unsafe.Sizeof(msg{})*(1-is64Bit)))
	_ = uint((80*is64Bit + unsafe.Sizeof(createStructW{})*(1-is64Bit)) - unsafe.Sizeof(createStructW{}))
	_ = uint(unsafe.Sizeof(createStructW{}) - (80*is64Bit + unsafe.Sizeof(createStructW{})*(1-is64Bit)))
	_ = uint((72*is64Bit + unsafe.Sizeof(paintStruct{})*(1-is64Bit)) - unsafe.Sizeof(paintStruct{}))
	_ = uint(unsafe.Sizeof(paintStruct{}) - (72*is64Bit + unsafe.Sizeof(paintStruct{})*(1-is64Bit)))
	_ = uint((24*is64Bit + unsafe.Sizeof(trackMouseEvent{})*(1-is64Bit)) - unsafe.Sizeof(trackMouseEvent{}))
	_ = uint(unsafe.Sizeof(trackMouseEvent{}) - (24*is64Bit + unsafe.Sizeof(trackMouseEvent{})*(1-is64Bit)))
)

const windowClassName = "KiteGfxWindow"

var (
	dpiInitOnce   sync.Once
	classInitOnce sync.Once
	classInitErr  error
	hInstance     uintptr
	classNameUTF  *uint16
	wndProcCB     uintptr

	windowMu       sync.RWMutex
	windowMap      = map[uintptr]*Window{}
	pendingWindows = map[uintptr]*Window{}
	appMap         = map[uintptr]*App{}
	nextPendingID  atomic.Uintptr
)

// Window implements contract.Window backed by a native Win32 HWND.
type Window struct {
	hwnd       uintptr
	style      uint32
	exStyle    uint32
	minWidth   float32
	minHeight  float32
	role       contract.WindowRole
	hidden     bool
	hideOnBlur bool
	// nonActivating marks a floating popup that must never take OS activation
	// (menu popups); tray panels keep it false so they activate normally.
	nonActivating bool

	sizeMu   sync.RWMutex
	logicalW float32
	logicalH float32
	scale    float32
	dpi      uint32

	themeMu        sync.RWMutex
	curTheme       theme.Theme
	backdropActive atomic.Bool

	scheme      atomic.Uint32
	wakePending atomic.Bool
	running     atomic.Bool
	closed      atomic.Bool
	destroyed   atomic.Bool
	visible     atomic.Bool
	pinned      atomic.Bool

	handler          contract.Handler
	app              *App
	hasMenu          bool
	hmenu            uintptr
	menuActions      map[uint16]func()
	menuBitmaps      []uintptr
	inPopupMenu      bool
	hcursor          uintptr
	cursorShape      style.CursorShape
	cursorSet        bool
	needFrame        bool
	inSizeMove       bool
	trackingMouse    bool
	pressedButtons   uint8
	inIMEComposition bool
	surrogate        surrogateState
	imeRect          geom.Rect
	imeActive        bool
	imeRectSet       bool
	anchored         bool
	lastAnchor       geom.Rect
	hasLastAnchor    bool
}

var (
	_ contract.Window                   = (*Window)(nil)
	_ contract.IMETarget                = (*Window)(nil)
	_ contract.MenuBarTarget            = (*Window)(nil)
	_ contract.ContextMenuTarget        = (*Window)(nil)
	_ contract.WindowMenuTarget         = (*Window)(nil)
	_ contract.PanelTarget              = (*Window)(nil)
	_ contract.ScreenCoordsTarget       = (*Window)(nil)
	_ contract.ThemeTarget              = (*Window)(nil)
	_ contract.BackdropTarget           = (*Window)(nil)
	_ contract.TransparentSurfaceTarget = (*Window)(nil)
)

func enableDPIAwareness() {
	dpiInitOnce.Do(func() {
		if procSetProcessDpiAwarenessContext.Find() == nil {
			r, _, _ := procSetProcessDpiAwarenessContext.Call(dpiAwarenessContextPerMonitorAwareV2)
			if r != 0 {
				return
			}
		}
		if procSetProcessDpiAwareness.Find() == nil {
			hr, _, _ := procSetProcessDpiAwareness.Call(processPerMonitorDPIAware)
			if hr == 0 || uint32(hr) == hresultAccessDenied {
				return
			}
		}
		if procSetProcessDPIAware.Find() == nil {
			_, _, _ = procSetProcessDPIAware.Call()
		}
	})
}

func registerWindowClass() error {
	classInitOnce.Do(func() {
		hInstance, _, _ = procGetModuleHandleW.Call(0)
		var err error
		classNameUTF, err = windows.UTF16PtrFromString(windowClassName)
		if err != nil {
			classInitErr = fmt.Errorf("win32: encode class name: %w", err)
			return
		}
		wndProcCB = syscall.NewCallback(wndProc)
		wc := wndClassExW{
			style:         csHRedraw | csVRedraw | csOwnDC,
			lpfnWndProc:   wndProcCB,
			hInstance:     hInstance,
			hCursor:       loadStandardCursor(idcArrow),
			lpszClassName: classNameUTF,
		}
		wc.cbSize = uint32(unsafe.Sizeof(wc))
		atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			classInitErr = fmt.Errorf("win32: RegisterClassExW: %w", regErr)
		}
	})
	return classInitErr
}

// OpenWindow creates a native Win32 window with Per-Monitor DPI v2 sizing and theme styling.
func OpenWindow(opts contract.WindowOptions) (contract.Window, error) {
	return openWindow(opts)
}

func openWindow(opts contract.WindowOptions) (*Window, error) {
	enableDPIAwareness()
	if err := registerWindowClass(); err != nil {
		return nil, err
	}

	defaults := contract.DefaultWindowOptions()
	if opts == (contract.WindowOptions{}) {
		opts = defaults
	}
	if opts.Title == "" {
		opts.Title = defaults.Title
	}
	if opts.Width <= 0 {
		opts.Width = defaults.Width
	}
	if opts.Height <= 0 {
		opts.Height = defaults.Height
	}

	titleUTF, err := windows.UTF16PtrFromString(opts.Title)
	if err != nil {
		return nil, fmt.Errorf("win32: encode title: %w", err)
	}

	winStyle, winExStyle := windowStylesForOptions(opts)
	w := &Window{
		style:         winStyle,
		exStyle:       winExStyle,
		minWidth:      opts.MinWidth,
		minHeight:     opts.MinHeight,
		role:          opts.Role,
		hidden:        opts.Hidden,
		hideOnBlur:    opts.HideOnBlur,
		nonActivating: opts.NonActivating,
		logicalW:      opts.Width,
		logicalH:      opts.Height,
		scale:         1.0,
		dpi:           96,
		hcursor:       loadStandardCursor(idcArrow),
	}

	pendingID := nextPendingID.Add(1)
	windowMu.Lock()
	pendingWindows[pendingID] = w
	windowMu.Unlock()

	hwnd, _, createErr := procCreateWindowExW.Call(
		uintptr(winExStyle),
		uintptr(unsafe.Pointer(classNameUTF)),
		uintptr(unsafe.Pointer(titleUTF)),
		uintptr(winStyle),
		cwUseDefault,
		cwUseDefault,
		uintptr(max(int32(1), logicalToPhysical(opts.Width, 1.0))),
		uintptr(max(int32(1), logicalToPhysical(opts.Height, 1.0))),
		0,
		0,
		hInstance,
		pendingID,
	)

	windowMu.Lock()
	delete(pendingWindows, pendingID)
	if hwnd != 0 {
		w.hwnd = hwnd
		windowMap[hwnd] = w
	}
	windowMu.Unlock()

	if hwnd == 0 {
		return nil, fmt.Errorf("win32: CreateWindowExW: %w", createErr)
	}

	if opts.MenuBar != nil {
		w.SetMenuBar(*opts.MenuBar)
	}

	dpi := getWindowDPI(hwnd)
	scale := dpiToScale(dpi)
	physW := max(int32(1), logicalToPhysical(opts.Width, scale))
	physH := max(int32(1), logicalToPhysical(opts.Height, scale))

	rc := rect{right: physW, bottom: physH}
	w.adjustOuterRect(&rc, dpi)
	outerW := rc.right - rc.left
	outerH := rc.bottom - rc.top

	posX, posY := centeredWindowPos(hwnd, outerW, outerH)
	_, _, _ = procSetWindowPos.Call(
		hwnd,
		0,
		uintptr(posX),
		uintptr(posY),
		uintptr(outerW),
		uintptr(outerH),
		swpNoZOrder|swpNoActivate,
	)

	var clientRC rect
	if r, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&clientRC))); r != 0 {
		cw := clientRC.right - clientRC.left
		ch := clientRC.bottom - clientRC.top
		if cw > 0 && ch > 0 {
			w.setSize(physicalToLogical(cw, scale), physicalToLogical(ch, scale), scale, dpi)
		} else {
			w.setSize(opts.Width, opts.Height, scale, dpi)
		}
	} else {
		w.setSize(opts.Width, opts.Height, scale, dpi)
	}

	initialTheme := readSystemTheme().Normalized()
	w.themeMu.Lock()
	w.curTheme = initialTheme
	w.themeMu.Unlock()
	w.scheme.Store(uint32(initialTheme.Scheme))
	applyDarkTitleBar(hwnd, initialTheme.Scheme == event.ColorSchemeDark)
	if opts.ColorSchemePreference != theme.PreferenceSystem {
		w.SetColorSchemePreference(opts.ColorSchemePreference)
	}
	if opts.Backdrop != theme.BackdropNone {
		w.backdropActive.Store(syswin32.ApplyWindowBackdrop(hwnd, opts.Backdrop))
	}
	if opts.Role == contract.WindowRolePanel || !opts.Frameless {
		applyRoundedCorners(hwnd)
	}

	return w, nil
}

func (w *Window) SurfaceHandle() uintptr {
	return w.hwnd
}

func (w *Window) Size() (width, height, scaleFactor float32) {
	w.sizeMu.RLock()
	width, height, scaleFactor = w.logicalW, w.logicalH, w.scale
	w.sizeMu.RUnlock()
	return width, height, scaleFactor
}

func (w *Window) setSize(width, height, scale float32, dpi uint32) {
	w.sizeMu.Lock()
	w.logicalW = width
	w.logicalH = height
	w.scale = scale
	if dpi != 0 {
		w.dpi = dpi
	}
	w.sizeMu.Unlock()
}

func (w *Window) currentScale() float32 {
	w.sizeMu.RLock()
	s := w.scale
	w.sizeMu.RUnlock()
	if s <= 0 {
		return 1.0
	}
	return s
}

func (w *Window) currentDPI() uint32 {
	w.sizeMu.RLock()
	d := w.dpi
	w.sizeMu.RUnlock()
	if d == 0 {
		return 96
	}
	return d
}

func (w *Window) SetTitle(title string) {
	if w.hwnd == 0 || w.destroyed.Load() {
		return
	}
	ptr, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	_, _, _ = procSetWindowTextW.Call(w.hwnd, uintptr(unsafe.Pointer(ptr)))
}

func (w *Window) SetCursor(shape style.CursorShape) {
	if w.cursorSet && w.cursorShape == shape {
		return
	}
	h := loadStandardCursor(cursorResourceID(shape))
	w.cursorShape = shape
	w.cursorSet = true
	w.hcursor = h
	if w.trackingMouse && h != 0 {
		_, _, _ = procSetCursor.Call(h)
	}
}

func (w *Window) ColorScheme() event.ColorScheme {
	return event.ColorScheme(w.scheme.Load())
}

func (w *Window) Theme() theme.Theme {
	w.themeMu.RLock()
	t := w.curTheme
	w.themeMu.RUnlock()
	return t
}

func (w *Window) SetColorSchemePreference(pref theme.Preference) {
	w.themeMu.Lock()
	prev := w.curTheme
	next := prev.WithPreference(pref)
	w.curTheme = next
	w.scheme.Store(uint32(next.Scheme))
	w.themeMu.Unlock()

	if w.hwnd == 0 || w.destroyed.Load() {
		return
	}
	if next.Scheme != prev.Scheme {
		dark := next.Scheme == event.ColorSchemeDark
		applyDarkTitleBar(w.hwnd, dark)
		syswin32.FlushDarkMenuThemes()
		if w.hasMenu {
			_, _, _ = procDrawMenuBar.Call(w.hwnd)
			syswin32.DrawDarkMenuBarBottomLine(w.hwnd, dark)
		}
		w.needFrame = true
	}
}

func (w *Window) BackdropActive() bool {
	return w.backdropActive.Load()
}

func (w *Window) SetBackdrop(b theme.Backdrop) bool {
	if w.hwnd == 0 || w.destroyed.Load() {
		w.backdropActive.Store(false)
		return false
	}
	active := syswin32.ApplyWindowBackdrop(w.hwnd, b)
	if w.role == contract.WindowRolePanel || (w.style&wsCaption) != 0 {
		applyRoundedCorners(w.hwnd)
	}
	prev := w.backdropActive.Swap(active)
	if active != prev {
		w.emit(&internalevent.RawBackdropActive{Active: active})
	}
	w.needFrame = true
	return active
}

func (w *Window) TransparentSurface() bool {
	return w.backdropActive.Load()
}

func (w *Window) SetIMECaretRect(rect geom.Rect, active bool) {
	if w.imeRectSet && w.imeActive == active && (!active || w.imeRect == rect) {
		return
	}
	w.imeRect = rect
	w.imeActive = active
	w.imeRectSet = true
	if w.hwnd != 0 && active {
		w.applyIMECaretPosition(w.hwnd)
	}
}

var _ contract.MenuStylePreference = (*Window)(nil)

// HasNativeMenuBar reports true on Windows, where Win32 HMENU is available
// whenever the caller opts into MenuStyleNative.
func (w *Window) HasNativeMenuBar() bool {
	return true
}

// PreferNativeMenus reports false on Windows so MenuStyleAuto uses Kite's
// modern GPU-rendered menus by default; callers can still select MenuStyleNative
// to attach Win32 HMENU/TrackPopupMenuEx menus explicitly.
func (w *Window) PreferNativeMenus() bool {
	return false
}

func (w *Window) SetMenuBar(m menu.Menu) {
	if w.hwnd == 0 || w.destroyed.Load() {
		return
	}
	oldMenu := w.hmenu
	oldBitmaps := w.menuBitmaps

	if m.IsEmpty() {
		w.hmenu = 0
		w.menuActions = nil
		w.menuBitmaps = nil
		w.hasMenu = false
		_, _, _ = procSetMenu.Call(w.hwnd, 0)
		_, _, _ = procDrawMenuBar.Call(w.hwnd)
		syswin32.DestroyHMENU(oldMenu, oldBitmaps)
		return
	}

	hmenu, actions, bitmaps := syswin32.BuildHMENU(m, true)
	if hmenu == 0 {
		return
	}
	w.hmenu = hmenu
	w.menuActions = actions
	w.menuBitmaps = bitmaps
	w.hasMenu = true
	_, _, _ = procSetMenu.Call(w.hwnd, hmenu)
	_, _, _ = procDrawMenuBar.Call(w.hwnd)
	if w.ColorScheme() == event.ColorSchemeDark {
		syswin32.DrawDarkMenuBarBottomLine(w.hwnd, true)
	}
	syswin32.DestroyHMENU(oldMenu, oldBitmaps)
}

func (w *Window) ShowContextMenu(m menu.Menu, x, y float32) bool {
	if w.hwnd == 0 || w.destroyed.Load() || m.IsEmpty() {
		return false
	}
	hmenu, actions, bitmaps := syswin32.BuildHMENU(m, false)
	if hmenu == 0 {
		return false
	}
	defer syswin32.DestroyHMENU(hmenu, bitmaps)

	scale := w.currentScale()
	pt := point{
		x: logicalToPhysical(x, scale),
		y: logicalToPhysical(y, scale),
	}
	_, _, _ = procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))

	w.inPopupMenu = true
	defer func() { w.inPopupMenu = false }()

	_, _, _ = procSetForegroundWindow.Call(w.hwnd)
	cmd := syswin32.TrackPopupMenu(hmenu, w.hwnd, pt.x, pt.y, 0)
	_, _, _ = procPostMessageW.Call(w.hwnd, wmNull, 0, 0)
	if cmd != 0 {
		if fn := actions[cmd]; fn != nil {
			fn()
		}
	}
	return true
}

func (w *Window) ShowWindowMenu(x, y float32) bool {
	if w.hwnd == 0 || w.destroyed.Load() {
		return false
	}
	sysMenu, _, _ := procGetSystemMenu.Call(w.hwnd, 0)
	if sysMenu == 0 {
		return false
	}

	scale := w.currentScale()
	pt := point{
		x: logicalToPhysical(x, scale),
		y: logicalToPhysical(y, scale),
	}
	_, _, _ = procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))

	w.inPopupMenu = true
	defer func() { w.inPopupMenu = false }()

	cmd := syswin32.TrackPopupMenu(sysMenu, w.hwnd, pt.x, pt.y, 0)
	if cmd != 0 {
		_, _, _ = procPostMessageW.Call(w.hwnd, wmSysCommand, uintptr(cmd), 0)
	}
	return true
}

func (w *Window) Show() {
	if w.hwnd == 0 || w.destroyed.Load() {
		return
	}
	wasVisible := w.visible.Swap(true)
	iconic, _, _ := procIsIconic.Call(w.hwnd)
	if iconic != 0 {
		_, _, _ = procShowWindow.Call(w.hwnd, swRestore)
	} else if w.nonActivating {
		// Floating menu popup: show without stealing activation from the
		// parent window (SetWindowPos already used swpNoActivate).
		_, _, _ = procShowWindow.Call(w.hwnd, swShowNoActivate)
	} else {
		_, _, _ = procShowWindow.Call(w.hwnd, swShow)
	}
	if w.nonActivating {
		// Bring the popup above sibling topmost windows without activating it.
		_, _, _ = procSetWindowPos.Call(w.hwnd, hwndTopMost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	} else {
		_, _, _ = procBringWindowToTop.Call(w.hwnd)
		_, _, _ = procSetForegroundWindow.Call(w.hwnd)
	}
	if !wasVisible {
		w.notifyVisibility(true)
	}
	w.needFrame = true
	w.Wake()
}

func (w *Window) Hide() {
	if w.hwnd == 0 || w.destroyed.Load() {
		return
	}
	wasVisible := w.visible.Swap(false)
	_, _, _ = procShowWindow.Call(w.hwnd, swHide)
	if wasVisible {
		w.notifyVisibility(false)
	}
}

func (w *Window) Visible() bool {
	return w.visible.Load()
}

func (w *Window) SetSize(width, height float32) {
	if w.hwnd == 0 || w.destroyed.Load() || width <= 0 || height <= 0 {
		return
	}
	if w.role == contract.WindowRolePanel && w.anchored {
		workArea, monScale, monDPI := monitorWorkAreaForAnchor(w.hwnd, w.lastAnchor, w.hasLastAnchor, w.currentScale())
		physW := max(int32(1), logicalToPhysical(width, monScale))
		physH := max(int32(1), logicalToPhysical(height, monScale))
		rc := rect{right: physW, bottom: physH}
		w.adjustOuterRect(&rc, monDPI)
		outerW := rc.right - rc.left
		outerH := rc.bottom - rc.top
		physX, physY := computePanelPhysicalOrigin(workArea, w.lastAnchor, w.hasLastAnchor, width, height, monScale, outerW, outerH)
		_, _, _ = procSetWindowPos.Call(
			w.hwnd,
			hwndTopMost,
			uintptr(physX),
			uintptr(physY),
			uintptr(outerW),
			uintptr(outerH),
			swpNoActivate,
		)
		w.setSize(width, height, monScale, monDPI)
		w.notifyResize()
		w.needFrame = true
		return
	}

	dpi := w.currentDPI()
	scale := dpiToScale(dpi)
	physW := max(int32(1), logicalToPhysical(width, scale))
	physH := max(int32(1), logicalToPhysical(height, scale))
	rc := rect{right: physW, bottom: physH}
	w.adjustOuterRect(&rc, dpi)
	outerW := rc.right - rc.left
	outerH := rc.bottom - rc.top
	_, _, _ = procSetWindowPos.Call(
		w.hwnd,
		0,
		0,
		0,
		uintptr(outerW),
		uintptr(outerH),
		swpNoMove|swpNoZOrder|swpNoActivate,
	)
	w.setSize(width, height, scale, dpi)
	w.notifyResize()
	w.needFrame = true
}

func visibleTrayOverflowRect(scale float32) (geom.Rect, rect, bool) {
	if scale <= 0 {
		scale = 1
	}
	for _, className := range []string{
		"TopLevelWindowForOverflowXamlIsland", // Windows 11 overflow flyout
		"NotifyIconOverflowWindow",            // Windows 10 / classic overflow flyout
	} {
		cls, err := windows.UTF16PtrFromString(className)
		if err != nil {
			continue
		}
		hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0)
		runtime.KeepAlive(cls)
		if hwnd == 0 {
			continue
		}
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			continue
		}
		var rc rect
		gotBounds := false
		if procDwmGetWindowAttribute.Find() == nil {
			hr, _, _ := procDwmGetWindowAttribute.Call(
				hwnd,
				dwmwaExtendedFrameBounds,
				uintptr(unsafe.Pointer(&rc)),
				unsafe.Sizeof(rc),
			)
			if hr == 0 && rc.right > rc.left && rc.bottom > rc.top {
				gotBounds = true
			}
		}
		if !gotBounds {
			ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			if ok == 0 || rc.right <= rc.left || rc.bottom <= rc.top {
				continue
			}
		}
		logical := geom.Rect{
			Origin: geom.Point{
				X: physicalToLogical(rc.left, scale),
				Y: physicalToLogical(rc.top, scale),
			},
			Size: geom.Size{
				Width:  physicalToLogical(rc.right-rc.left, scale),
				Height: physicalToLogical(rc.bottom-rc.top, scale),
			},
		}
		return logical, rc, true
	}
	return geom.Rect{}, rect{}, false
}

func computePanelPhysicalOrigin(workArea, anchor geom.Rect, hasAnchor bool, panelW, panelH, scale float32, outerW, outerH int32) (int32, int32) {
	excludeLogical, excludePhys, hasOverflow := visibleTrayOverflowRect(scale)
	inOverflow := hasAnchor && hasOverflow && anchorInsideRect(anchor, excludeLogical)
	var pos geom.Point
	if hasAnchor {
		gap := panelAnchorGap
		if inOverflow {
			gap = panelOverflowGap
		}
		pos = anchorRectWithExclusion(anchor, workArea, excludeLogical, inOverflow, panelW, panelH, gap, panelEdgeMargin)
	} else {
		pos = computeUnanchoredPanelPos(workArea, panelW, panelH, panelEdgeMargin)
	}
	physX := logicalToPhysical(pos.X, scale)
	physY := logicalToPhysical(pos.Y, scale)

	if hasAnchor && procCalculatePopupWindowPosition.Find() == nil {
		anchorPt := point{x: physX, y: physY}
		sz := winSize{cx: outerW, cy: outerH}
		var excludePtr uintptr
		var ex rect
		if inOverflow {
			ex = excludePhys
			excludePtr = uintptr(unsafe.Pointer(&ex))
		}
		var outRC rect
		ok, _, _ := procCalculatePopupWindowPosition.Call(
			uintptr(unsafe.Pointer(&anchorPt)),
			uintptr(unsafe.Pointer(&sz)),
			tpmLeftAlign|tpmTopAlign|tpmWorkArea,
			excludePtr,
			uintptr(unsafe.Pointer(&outRC)),
		)
		runtime.KeepAlive(anchorPt)
		runtime.KeepAlive(sz)
		runtime.KeepAlive(ex)
		if ok != 0 {
			physX = outRC.left
			physY = outRC.top
		}
	}
	return physX, physY
}

func (w *Window) ShowAnchored(anchor geom.Rect, hasAnchor bool) {
	if w.hwnd == 0 || w.destroyed.Load() {
		return
	}
	w.anchored = true
	w.lastAnchor = anchor
	w.hasLastAnchor = hasAnchor
	workArea, monScale, monDPI := monitorWorkAreaForAnchor(w.hwnd, anchor, hasAnchor, w.currentScale())
	panelW, panelH, _ := w.Size()

	physW := max(int32(1), logicalToPhysical(panelW, monScale))
	physH := max(int32(1), logicalToPhysical(panelH, monScale))
	rc := rect{right: physW, bottom: physH}
	w.adjustOuterRect(&rc, monDPI)
	outerW := rc.right - rc.left
	outerH := rc.bottom - rc.top
	physX, physY := computePanelPhysicalOrigin(workArea, anchor, hasAnchor, panelW, panelH, monScale, outerW, outerH)

	insertAfter := uintptr(0)
	flags := uintptr(swpNoActivate)
	if w.role == contract.WindowRolePanel {
		insertAfter = hwndTopMost
	} else {
		flags |= swpNoZOrder
	}
	_, _, _ = procSetWindowPos.Call(
		w.hwnd,
		insertAfter,
		uintptr(physX),
		uintptr(physY),
		uintptr(outerW),
		uintptr(outerH),
		flags,
	)
	w.Show()
}

func (w *Window) SetPinned(pinned bool) {
	w.pinned.Store(pinned)
}

func (w *Window) ClientToScreen(x, y float32) (geom.Point, bool) {
	if w.hwnd == 0 || w.destroyed.Load() {
		return geom.Point{}, false
	}
	scale := w.currentScale()
	pt := point{
		x: logicalToPhysical(x, scale),
		y: logicalToPhysical(y, scale),
	}
	if r, _, _ := procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&pt))); r == 0 {
		return geom.Point{}, false
	}
	return geom.Point{
		X: float32(pt.x) / scale,
		Y: float32(pt.y) / scale,
	}, true
}

func (w *Window) ShowAtScreen(pos geom.Point) {
	if w.hwnd == 0 || w.destroyed.Load() {
		return
	}
	w.anchored = false
	probe := geom.Rect{Origin: pos}
	workArea, monScale, monDPI := monitorWorkAreaForAnchor(w.hwnd, probe, true, w.currentScale())
	panelW, panelH, _ := w.Size()

	visLeft := workArea.Origin.X
	visTop := workArea.Origin.Y
	visRight := workArea.Origin.X + workArea.Size.Width
	visBottom := workArea.Origin.Y + workArea.Size.Height
	px := pos.X
	if px+panelW > visRight {
		px = pos.X - panelW
	}
	py := pos.Y
	if py+panelH > visBottom {
		py = pos.Y - panelH
	}
	maxX := max(visLeft, visRight-panelW)
	maxY := max(visTop, visBottom-panelH)
	px = min(max(px, visLeft), maxX)
	py = min(max(py, visTop), maxY)

	physX := logicalToPhysical(px, monScale)
	physY := logicalToPhysical(py, monScale)
	physW := max(int32(1), logicalToPhysical(panelW, monScale))
	physH := max(int32(1), logicalToPhysical(panelH, monScale))
	rc := rect{right: physW, bottom: physH}
	w.adjustOuterRect(&rc, monDPI)
	outerW := rc.right - rc.left
	outerH := rc.bottom - rc.top

	insertAfter := uintptr(0)
	flags := uintptr(swpNoActivate)
	if w.role == contract.WindowRolePanel {
		insertAfter = hwndTopMost
	} else {
		flags |= swpNoZOrder
	}
	_, _, _ = procSetWindowPos.Call(
		w.hwnd,
		insertAfter,
		uintptr(physX),
		uintptr(physY),
		uintptr(outerW),
		uintptr(outerH),
		flags,
	)
	w.Show()
}

func (w *Window) Wake() {
	if w.closed.Load() || w.destroyed.Load() || w.hwnd == 0 {
		return
	}
	if w.wakePending.Swap(true) {
		return
	}
	r, _, _ := procPostMessageW.Call(w.hwnd, wmKiteWake, 0, 0)
	if r == 0 {
		w.wakePending.Store(false)
	}
}

func (w *Window) Close() {
	w.closed.Store(true)
	if w.app != nil && !w.app.quit.Load() {
		if windows.GetCurrentThreadId() == w.app.threadID {
			w.app.removeWindow(w)
			if w.hwnd != 0 {
				_, _, _ = procShowWindow.Call(w.hwnd, swHide)
			}
			return
		}
		if w.hwnd != 0 {
			_, _, _ = procPostMessageW.Call(w.hwnd, wmWindowClose, 0, 0)
		}
		return
	}
	if w.running.Load() {
		if w.hwnd != 0 {
			_, _, _ = procPostMessageW.Call(w.hwnd, wmKiteWake, 0, 0)
		}
		return
	}
	w.destroyWindow()
}

func (w *Window) destroyWindow() {
	if w.destroyed.Swap(true) {
		return
	}
	hwnd := w.hwnd
	if hwnd == 0 {
		return
	}
	if w.hmenu != 0 {
		_, _, _ = procSetMenu.Call(hwnd, 0)
		syswin32.DestroyHMENU(w.hmenu, w.menuBitmaps)
		w.hmenu = 0
		w.menuBitmaps = nil
		w.menuActions = nil
		w.hasMenu = false
	}
	windowMu.Lock()
	delete(windowMap, hwnd)
	windowMu.Unlock()
	_, _, _ = procDestroyWindow.Call(hwnd)
}

func (w *Window) Run(handler contract.Handler) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if w.closed.Load() || w.destroyed.Load() || !w.running.CompareAndSwap(false, true) {
		return errors.New("win32: window is closed or already running")
	}
	defer w.running.Store(false)

	w.handler = handler
	if !w.hidden {
		showCmd := uintptr(swShow)
		if w.nonActivating {
			showCmd = swShowNoActivate
		}
		_, _, _ = procShowWindow.Call(w.hwnd, showCmd)
		_, _, _ = procUpdateWindow.Call(w.hwnd)
		wasVisible := w.visible.Swap(true)
		if !wasVisible {
			w.notifyVisibility(true)
		}
		w.needFrame = true
	}
	w.notifyResize()

	var m msg
	for !w.closed.Load() {
		for !w.closed.Load() {
			r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
			if r == 0 {
				break
			}
			if m.message == wmQuit {
				w.closed.Store(true)
				break
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
		if w.closed.Load() {
			break
		}
		if w.needFrame {
			w.needFrame = false
			w.renderFrame()
		}
		if w.closed.Load() {
			break
		}
		if !w.needFrame {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				w.closed.Store(true)
				break
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
	return nil
}

func (w *Window) emit(raw internalevent.RawInput) {
	if w.handler.OnInput != nil {
		w.handler.OnInput(raw)
	}
}

func (w *Window) notifyResize() {
	if w.handler.OnResize != nil {
		width, height, scale := w.Size()
		w.handler.OnResize(width, height, scale)
	}
}

func (w *Window) notifyVisibility(visible bool) {
	if w.handler.OnVisibilityChange != nil {
		w.handler.OnVisibilityChange(visible)
	}
}

func (w *Window) renderFrame() {
	if w.handler.OnFrame != nil && !w.closed.Load() {
		w.handler.OnFrame()
	}
}

// isPrintableVK reports whether vk is a character-producing virtual key that
// WM_CHAR normally delivers when no shortcut modifier is active.
func isPrintableVK(vk uint32) bool {
	if vk == vkSpace {
		return true
	}
	if (vk >= vk0 && vk <= vk9) || (vk >= vkA && vk <= vkZ) {
		return true
	}
	switch vk {
	case vkOem1, vkOemPlus, vkOemComma, vkOemMinus, vkOemPeriod,
		vkOem2, vkOem3, vkOem4, vkOem5, vkOem6, vkOem7:
		return true
	}
	return false
}

func (s *surrogateState) reset() {
	s.high = 0
}

func lookupWindow(hwnd uintptr) *Window {
	windowMu.RLock()
	w := windowMap[hwnd]
	windowMu.RUnlock()
	return w
}

func lookupApp(hwnd uintptr) *App {
	windowMu.RLock()
	a := appMap[hwnd]
	windowMu.RUnlock()
	return a
}

func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	if message == wmNCCreate {
		if cs := cPtr[createStructW](lParam); cs != nil && cs.lpCreateParams != 0 {
			windowMu.Lock()
			if w, ok := pendingWindows[cs.lpCreateParams]; ok {
				w.hwnd = hwnd
				windowMap[hwnd] = w
			}
			windowMu.Unlock()
		}
		r, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
		return r
	}

	if a := lookupApp(hwnd); a != nil {
		return a.handleMessage(hwnd, uint32(message), wParam, lParam)
	}

	w := lookupWindow(hwnd)
	if w == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
		return r
	}

	return w.handleMessage(hwnd, uint32(message), wParam, lParam)
}

func (w *Window) handleMessage(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmKiteWake:
		w.wakePending.Store(false)
		w.needFrame = true
		return 0

	case wmDPIChanged:
		dpi := uint32(wParam & 0xFFFF)
		scale := dpiToScale(dpi)
		width, height, _ := w.Size()
		w.setSize(width, height, scale, dpi)
		if suggested := cPtr[rect](lParam); suggested != nil {
			_, _, _ = procSetWindowPos.Call(
				hwnd,
				0,
				uintptr(suggested.left),
				uintptr(suggested.top),
				uintptr(suggested.right-suggested.left),
				uintptr(suggested.bottom-suggested.top),
				swpNoZOrder|swpNoActivate,
			)
		}
		var clientRC rect
		if r, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&clientRC))); r != 0 {
			cw := clientRC.right - clientRC.left
			ch := clientRC.bottom - clientRC.top
			if cw > 0 && ch > 0 {
				w.setSize(physicalToLogical(cw, scale), physicalToLogical(ch, scale), scale, dpi)
			}
		}
		w.notifyResize()
		w.needFrame = true
		return 0

	case wmSize:
		if wParam == sizeMinimized {
			return 0
		}
		physW := int32(lParam & 0xFFFF)
		physH := int32((lParam >> 16) & 0xFFFF)
		if physW <= 0 || physH <= 0 {
			return 0
		}
		scale := w.currentScale()
		w.setSize(physicalToLogical(physW, scale), physicalToLogical(physH, scale), scale, 0)
		w.notifyResize()
		w.needFrame = true
		if w.inSizeMove {
			w.needFrame = false
			w.renderFrame()
		}
		return 0

	case wmEnterSizeMove:
		w.inSizeMove = true
		if w.handler.OnFocusChange != nil {
			w.handler.OnFocusChange(true)
		}
		return 0

	case wmExitSizeMove:
		w.inSizeMove = false
		w.needFrame = true
		return 0

	case wmGetMinMaxInfo:
		if w.minWidth > 0 || w.minHeight > 0 {
			if mmi := cPtr[minMaxInfo](lParam); mmi != nil {
				dpi := w.currentDPI()
				scale := dpiToScale(dpi)
				rc := rect{
					right:  logicalToPhysical(w.minWidth, scale),
					bottom: logicalToPhysical(w.minHeight, scale),
				}
				w.adjustOuterRect(&rc, dpi)
				if w.minWidth > 0 {
					mmi.ptMinTrackSize.x = rc.right - rc.left
				}
				if w.minHeight > 0 {
					mmi.ptMinTrackSize.y = rc.bottom - rc.top
				}
				return 0
			}
		}

	case wmActivate:
		active := uint16(wParam & 0xFFFF)
		if shouldHidePanelOnActivate(w.hideOnBlur, w.pinned.Load(), w.visible.Load(), w.inPopupMenu, active) {
			w.Hide()
		}

	case wmMouseActivate:
		if w.nonActivating {
			// Deliver mouse input to the popup without activating it so the
			// parent window keeps foreground focus.
			return uintptr(maNoActivate)
		}

	case wmCommand:
		if id, ok := isMenuCommand(wParam, lParam); ok {
			if fn := w.menuActions[id]; fn != nil {
				fn()
			}
			return 0
		}

	case wmPaint:
		var ps paintStruct
		_, _, _ = procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		_, _, _ = procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if w.inSizeMove {
			w.needFrame = false
			w.renderFrame()
		} else {
			w.needFrame = true
		}
		return 0

	case wmEraseBkgnd:
		return 1

	case wmSettingChange, wmDwmColorizationColorChanged:
		sys := readSystemTheme()
		if message == wmDwmColorizationColorChanged && wParam != 0 {
			sys.Accent = syswin32.ParseDwmColorization(uint32(wParam))
		}
		w.themeMu.Lock()
		prev := w.curTheme
		next := prev.WithSystem(sys)
		changed := !next.Equal(prev)
		if changed {
			w.curTheme = next
			w.scheme.Store(uint32(next.Scheme))
		}
		w.themeMu.Unlock()
		if changed {
			if next.Scheme != prev.Scheme {
				dark := next.Scheme == event.ColorSchemeDark
				applyDarkTitleBar(hwnd, dark)
				syswin32.FlushDarkMenuThemes()
				if w.hasMenu {
					_, _, _ = procDrawMenuBar.Call(hwnd)
					syswin32.DrawDarkMenuBarBottomLine(hwnd, dark)
				}
			}
			w.emit(&internalevent.RawTheme{Theme: next})
			w.needFrame = true
		}
		return 0

	case wmNCCalcSize:
		if w.role == contract.WindowRolePanel && (w.style&wsCaption) != 0 && wParam != 0 {
			return 0
		}

	case wmNCHitTest:
		if w.role == contract.WindowRolePanel && (w.style&wsCaption) != 0 {
			return htClient
		}

	case wmNCPaint, wmNCActivate:
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
		if w.hasMenu && w.ColorScheme() == event.ColorSchemeDark {
			syswin32.DrawDarkMenuBarBottomLine(hwnd, true)
		}
		return r

	case syswin32.WMUAHDrawMenu, syswin32.WMUAHDrawMenuItem:
		if handled, res := syswin32.HandleDarkMenuBarMessage(
			hwnd,
			uintptr(message),
			wParam,
			lParam,
			w.ColorScheme() == event.ColorSchemeDark,
		); handled {
			return res
		}

	case wmMouseMove:
		if !w.trackingMouse {
			tme := trackMouseEvent{
				dwFlags:   tmeLeave,
				hwndTrack: hwnd,
			}
			tme.cbSize = uint32(unsafe.Sizeof(tme))
			_, _, _ = procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			w.trackingMouse = true
		}
		px, py := parseLParamSigned(lParam)
		scale := w.currentScale()
		w.emit(&internalevent.RawMouse{
			X:      physicalToLogical(px, scale),
			Y:      physicalToLogical(py, scale),
			Button: activeButtonFromWParam(wParam),
			Move:   true,
			Mod:    currentKeyModifiers(),
		})
		return 0

	case wmMouseLeave:
		w.trackingMouse = false
		w.emit(&internalevent.RawMouse{
			X:    -1,
			Y:    -1,
			Move: true,
			Mod:  currentKeyModifiers(),
		})
		return 0

	case wmLButtonDown:
		w.handleMouseButton(hwnd, event.ButtonLeft, mouseBitLeft, false, lParam)
		return 0
	case wmLButtonUp:
		w.handleMouseButton(hwnd, event.ButtonLeft, mouseBitLeft, true, lParam)
		return 0
	case wmRButtonDown:
		w.handleMouseButton(hwnd, event.ButtonRight, mouseBitRight, false, lParam)
		return 0
	case wmRButtonUp:
		w.handleMouseButton(hwnd, event.ButtonRight, mouseBitRight, true, lParam)
		return 0
	case wmMButtonDown:
		w.handleMouseButton(hwnd, event.ButtonMiddle, mouseBitMiddle, false, lParam)
		return 0
	case wmMButtonUp:
		w.handleMouseButton(hwnd, event.ButtonMiddle, mouseBitMiddle, true, lParam)
		return 0

	case wmCaptureChanged:
		w.pressedButtons = 0
		return 0

	case wmMouseWheel, wmMouseHWheel:
		sx, sy := parseLParamSigned(lParam)
		pt := point{x: sx, y: sy}
		_, _, _ = procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
		scale := w.currentScale()
		lx := physicalToLogical(pt.x, scale)
		ly := physicalToLogical(pt.y, scale)
		delta := wheelDeltaFromWParam(wParam)
		if m := translateWheel(lx, ly, delta, message == wmMouseHWheel, currentKeyModifiers()); m != nil {
			w.emit(m)
		}
		return 0

	case wmSetCursor:
		if uint16(lParam&0xFFFF) == htClient {
			if w.hcursor != 0 {
				_, _, _ = procSetCursor.Call(w.hcursor)
			}
			return 1
		}

	case wmKeyDown, wmSysKeyDown, wmKeyUp, wmSysKeyUp:
		vk := uint32(wParam)
		if vk == vkProcessKey {
			break
		}
		up := message == wmKeyUp || message == wmSysKeyUp
		repeat := !up && isKeyRepeat(lParam)
		mod := currentKeyModifiers()
		if !up && isAltGrHeld() && isPrintableVK(vk) {
			if message == wmKeyDown {
				return 0
			}
			break
		}
		if k, ok := translateVirtualKey(vk, mod, repeat, up); ok {
			w.emit(&internalevent.RawKey{Key: k, Up: up})
		}
		if message == wmSysKeyDown || message == wmSysKeyUp {
			break
		}
		return 0

	case wmChar:
		unit := uint16(wParam)
		repeat := isKeyRepeat(lParam)
		mod := currentKeyModifiers()
		if k, ok := translateChar(&w.surrogate, unit, mod, repeat); ok {
			w.emit(&internalevent.RawKey{Key: k, Up: false})
		}
		return 0

	case wmIMEStartComposition:
		w.inIMEComposition = true
		w.surrogate.reset()
		if w.imeActive {
			w.applyIMECaretPosition(hwnd)
		}

	case wmIMEComposition:
		if lParam&gcsResultStr != 0 {
			if text := readIMEResultString(hwnd); text != "" {
				w.emit(&internalevent.RawPaste{Text: text})
			}
			remaining := lParam &^ gcsResultStr
			if remaining == 0 {
				return 0
			}
			r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, remaining)
			return r
		}

	case wmIMEEndComposition:
		w.inIMEComposition = false

	case wmSetFocus:
		w.emit(&internalevent.RawFocusIn{})
		if w.handler.OnFocusChange != nil {
			w.handler.OnFocusChange(true)
		}
		return 0

	case wmKillFocus:
		w.surrogate.reset()
		w.pressedButtons = 0
		w.emit(&internalevent.RawFocusOut{})
		if w.handler.OnFocusChange != nil {
			w.handler.OnFocusChange(false)
		}
		return 0

	case wmWindowClose:
		if w.app != nil {
			w.app.removeWindow(w)
		}
		w.destroyWindow()
		return 0

	case wmClose:
		if w.handler.OnCloseRequested != nil && !w.handler.OnCloseRequested() {
			return 0
		}
		if w.app != nil {
			w.app.handleWindowClosed(w)
			return 0
		}
		w.closed.Store(true)
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

func (w *Window) handleMouseButton(hwnd uintptr, button event.MouseButton, bit uint8, up bool, lParam uintptr) {
	if !up {
		if w.pressedButtons == 0 {
			_, _, _ = procSetCapture.Call(hwnd)
		}
		w.pressedButtons |= bit
	} else {
		w.pressedButtons &^= bit
		if w.pressedButtons == 0 {
			_, _, _ = procReleaseCapture.Call()
		}
	}
	px, py := parseLParamSigned(lParam)
	scale := w.currentScale()
	w.emit(&internalevent.RawMouse{
		X:      physicalToLogical(px, scale),
		Y:      physicalToLogical(py, scale),
		Button: button,
		Up:     up,
		Mod:    currentKeyModifiers(),
	})
}

func keyDown(vk uint32) bool {
	r, _, _ := procGetKeyState.Call(uintptr(vk))
	return int16(r) < 0
}

func currentKeyModifiers() key.Mod {
	return modifiersFromState(
		keyDown(vkShift),
		keyDown(vkControl),
		keyDown(vkMenu),
		keyDown(vkLWin) || keyDown(vkRWin),
	)
}

func isAltGrHeld() bool {
	return keyDown(vkRMenu) && keyDown(vkLControl)
}

func loadStandardCursor(id uintptr) uintptr {
	h, _, _ := procLoadCursorW.Call(0, id)
	return h
}

func getWindowDPI(hwnd uintptr) uint32 {
	if procGetDpiForWindow.Find() == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi != 0 {
			return uint32(dpi)
		}
	}
	return 96
}

func (w *Window) adjustOuterRect(rc *rect, dpi uint32) {
	if w.role == contract.WindowRolePanel && (w.style&wsCaption) != 0 {
		// WM_NCCALCSIZE collapses the caption/frame to 0 px on backdrop panels.
		return
	}
	adjustWindowRectForDPI(rc, w.style, w.exStyle, w.hasMenu, dpi)
}

func adjustWindowRectForDPI(rc *rect, winStyle, winExStyle uint32, hasMenu bool, dpi uint32) {
	var bMenu uintptr
	if hasMenu {
		bMenu = 1
	}
	if procAdjustWindowRectExForDpi.Find() == nil && dpi != 0 {
		if r, _, _ := procAdjustWindowRectExForDpi.Call(
			uintptr(unsafe.Pointer(rc)),
			uintptr(winStyle),
			bMenu,
			uintptr(winExStyle),
			uintptr(dpi),
		); r != 0 {
			return
		}
	}
	_, _, _ = procAdjustWindowRectEx.Call(
		uintptr(unsafe.Pointer(rc)),
		uintptr(winStyle),
		bMenu,
		uintptr(winExStyle),
	)
}

func getMonitorDPI(mon, fallbackHwnd uintptr) uint32 {
	if mon != 0 && procGetDpiForMonitor.Find() == nil {
		var dpiX, dpiY uint32
		hr, _, _ := procGetDpiForMonitor.Call(
			mon,
			mdtEffectiveDPI,
			uintptr(unsafe.Pointer(&dpiX)),
			uintptr(unsafe.Pointer(&dpiY)),
		)
		if int32(hr) >= 0 && dpiX != 0 {
			return dpiX
		}
	}
	if fallbackHwnd != 0 {
		return getWindowDPI(fallbackHwnd)
	}
	return 96
}

func monitorWorkAreaForAnchor(hwnd uintptr, anchor geom.Rect, hasAnchor bool, fallbackScale float32) (workArea geom.Rect, monScale float32, monDPI uint32) {
	var mon uintptr
	if hasAnchor && procMonitorFromRect.Find() == nil {
		cx := logicalToPhysical(anchor.Origin.X+anchor.Size.Width/2, fallbackScale)
		cy := logicalToPhysical(anchor.Origin.Y+anchor.Size.Height/2, fallbackScale)
		probe := rect{left: cx, top: cy, right: cx + 1, bottom: cy + 1}
		mon, _, _ = procMonitorFromRect.Call(uintptr(unsafe.Pointer(&probe)), monitorDefaultToNearest)
	}
	if mon == 0 {
		mon, _, _ = procMonitorFromWindow.Call(hwnd, monitorDefaultToPrimary)
	}
	monDPI = getMonitorDPI(mon, hwnd)
	monScale = dpiToScale(monDPI)
	if mon == 0 {
		return geom.Rect{Size: geom.Size{Width: 1920, Height: 1080}}, monScale, monDPI
	}
	var mi monitorInfo
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	if r, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return geom.Rect{Size: geom.Size{Width: 1920, Height: 1080}}, monScale, monDPI
	}
	return rectToLogical(mi.rcWork.left, mi.rcWork.top, mi.rcWork.right, mi.rcWork.bottom, monScale), monScale, monDPI
}

func centeredWindowPos(hwnd uintptr, width, height int32) (int32, int32) {
	mon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToPrimary)
	if mon == 0 {
		return 0, 0
	}
	var mi monitorInfo
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	r, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	if r == 0 {
		return 0, 0
	}
	workW := mi.rcWork.right - mi.rcWork.left
	workH := mi.rcWork.bottom - mi.rcWork.top
	x := mi.rcWork.left + (workW-width)/2
	y := mi.rcWork.top + (workH-height)/2
	if x < mi.rcWork.left {
		x = mi.rcWork.left
	}
	if y < mi.rcWork.top {
		y = mi.rcWork.top
	}
	return x, y
}

func readSystemTheme() theme.Theme {
	scheme := readColorScheme()
	return theme.Theme{
		SystemScheme:  scheme,
		Scheme:        scheme,
		Accent:        syswin32.ReadAccentColor(),
		ReducedMotion: syswin32.ReadReducedMotion(),
		HighContrast:  syswin32.ReadHighContrast(),
	}
}

func readColorScheme() event.ColorScheme {
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return parseAppsUseLightTheme(0, false)
	}
	defer k.Close()

	val, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return parseAppsUseLightTheme(0, false)
	}
	return parseAppsUseLightTheme(uint32(val), true)
}

func applyDarkTitleBar(hwnd uintptr, dark bool) {
	syswin32.AllowDarkModeForApp()
	syswin32.AllowDarkModeForWindow(hwnd, dark)
	if procDwmSetWindowAttribute.Find() != nil {
		return
	}
	var val int32
	if dark {
		val = 1
	}
	hr, _, _ := procDwmSetWindowAttribute.Call(
		hwnd,
		dwmwaUseImmersiveDarkMode,
		uintptr(unsafe.Pointer(&val)),
		unsafe.Sizeof(val),
	)
	if int32(hr) < 0 {
		_, _, _ = procDwmSetWindowAttribute.Call(
			hwnd,
			dwmwaUseImmersiveDarkModeBefore20H1,
			uintptr(unsafe.Pointer(&val)),
			unsafe.Sizeof(val),
		)
	}
}

func applyRoundedCorners(hwnd uintptr) {
	if procDwmSetWindowAttribute.Find() == nil {
		pref := int32(dwmwcpRound)
		_, _, _ = procDwmSetWindowAttribute.Call(
			hwnd,
			dwmwaWindowCornerPreference,
			uintptr(unsafe.Pointer(&pref)),
			unsafe.Sizeof(pref),
		)
	}
	_, _, _ = procSetWindowPos.Call(
		hwnd,
		0,
		0,
		0,
		0,
		0,
		swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged,
	)
}

func (w *Window) applyIMECaretPosition(hwnd uintptr) {
	if procImmGetContext.Find() != nil || procImmReleaseContext.Find() != nil {
		return
	}
	himc, _, _ := procImmGetContext.Call(hwnd)
	if himc == 0 {
		return
	}
	defer procImmReleaseContext.Call(hwnd, himc)

	left, top, right, bottom := imeCaretPhysicalRect(w.imeRect, w.currentScale())
	if procImmSetCompositionWindow.Find() == nil {
		comp := compositionForm{
			dwStyle:      cfsPoint,
			ptCurrentPos: point{x: left, y: top},
		}
		_, _, _ = procImmSetCompositionWindow.Call(himc, uintptr(unsafe.Pointer(&comp)))
	}
	if procImmSetCandidateWindow.Find() == nil {
		cand := candidateForm{
			dwIndex:      0,
			dwStyle:      cfsExclude,
			ptCurrentPos: point{x: left, y: bottom},
			rcArea:       rect{left: left, top: top, right: right, bottom: bottom},
		}
		_, _, _ = procImmSetCandidateWindow.Call(himc, uintptr(unsafe.Pointer(&cand)))
	}
}

func readIMEResultString(hwnd uintptr) string {
	if procImmGetContext.Find() != nil || procImmGetCompositionString.Find() != nil || procImmReleaseContext.Find() != nil {
		return ""
	}
	himc, _, _ := procImmGetContext.Call(hwnd)
	if himc == 0 {
		return ""
	}
	defer procImmReleaseContext.Call(hwnd, himc)

	nBytes, _, _ := procImmGetCompositionString.Call(himc, gcsResultStr, 0, 0)
	if int32(nBytes) <= 0 {
		return ""
	}
	count := int(int32(nBytes)) / 2
	if count == 0 {
		return ""
	}
	buf := make([]uint16, count)
	got, _, _ := procImmGetCompositionString.Call(
		himc,
		gcsResultStr,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)*2),
	)
	if int32(got) <= 0 {
		return ""
	}
	units := min(int(int32(got))/2, len(buf))
	return windows.UTF16ToString(buf[:units])
}

// cPtr converts a Win32-owned unmanaged pointer received in wndProc's lParam into *T.
func cPtr[T any](addr uintptr) *T {
	if addr == 0 {
		return nil
	}
	return *(**T)(unsafe.Pointer(&addr))
}

// App implements contract.App, driving multiple Win32 windows and system tray
// items on a single OS-locked Win32 message loop.
type App struct {
	opts        contract.AppOptions
	appHwnd     uintptr
	threadID    uint32
	wakePending atomic.Bool
	quit        atomic.Bool
	running     atomic.Bool

	mu      sync.Mutex
	windows []*Window
	trays   []*syswin32.Tray
}

var _ contract.App = (*App)(nil)

// OpenApp initializes a multi-surface Win32 application loop.
func OpenApp(opts contract.AppOptions) (contract.App, error) {
	runtime.LockOSThread()
	enableDPIAwareness()
	if err := registerWindowClass(); err != nil {
		runtime.UnlockOSThread()
		return nil, err
	}

	hwnd, _, createErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(classNameUTF)),
		0,
		0,
		0, 0, 0, 0,
		hwndMessage,
		0,
		hInstance,
		0,
	)
	if hwnd == 0 {
		runtime.UnlockOSThread()
		return nil, fmt.Errorf("win32: CreateWindowExW app: %w", createErr)
	}

	a := &App{
		opts:     opts,
		appHwnd:  hwnd,
		threadID: windows.GetCurrentThreadId(),
	}
	windowMu.Lock()
	appMap[hwnd] = a
	windowMu.Unlock()
	return a, nil
}

func (a *App) OpenWindow(opts contract.WindowOptions, handler contract.Handler) (contract.Window, error) {
	if a.quit.Load() {
		return nil, errors.New("win32: app is closed")
	}
	w, err := openWindow(opts)
	if err != nil {
		return nil, err
	}
	w.handler = handler
	w.app = a

	a.mu.Lock()
	a.windows = append(a.windows, w)
	a.mu.Unlock()

	if !opts.Hidden {
		showCmd := uintptr(swShow)
		if w.nonActivating {
			showCmd = swShowNoActivate
		}
		_, _, _ = procShowWindow.Call(w.hwnd, showCmd)
		_, _, _ = procUpdateWindow.Call(w.hwnd)
		wasVisible := w.visible.Swap(true)
		if !wasVisible {
			w.notifyVisibility(true)
		}
		w.needFrame = true
	}
	w.notifyResize()
	return w, nil
}

func (a *App) OpenTray() (tray.Tray, error) {
	if a.quit.Load() {
		return nil, errors.New("win32: app is closed")
	}
	t, err := syswin32.NewTrayOnCurrentThread()
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.trays = append(a.trays, t)
	a.mu.Unlock()
	return t, nil
}

func (a *App) Wake() {
	if a.quit.Load() || a.appHwnd == 0 {
		return
	}
	if a.wakePending.Swap(true) {
		return
	}
	r, _, _ := procPostMessageW.Call(a.appHwnd, wmKiteWake, 0, 0)
	if r == 0 {
		a.wakePending.Store(false)
	}
}

func (a *App) Quit() {
	a.quit.Store(true)
	if a.appHwnd != 0 {
		_, _, _ = procPostMessageW.Call(a.appHwnd, wmAppQuit, 0, 0)
	}
}

func dwmFlush() bool {
	if procDwmFlush.Find() == nil {
		hr, _, _ := procDwmFlush.Call()
		if int32(hr) == 0 {
			return true
		}
	}
	return false
}

func (a *App) Run() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer runtime.UnlockOSThread() // balances OpenApp's LockOSThread

	if a.quit.Load() || !a.running.CompareAndSwap(false, true) {
		return errors.New("win32: app is closed or already running")
	}
	defer a.running.Store(false)
	defer a.cleanup()

	var m msg
	for !a.quit.Load() {
		for !a.quit.Load() {
			r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
			if r == 0 {
				break
			}
			if m.message == wmQuit {
				a.quit.Store(true)
				break
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
		if a.quit.Load() {
			break
		}
		presentedAny := false
		for _, w := range a.snapshotWindows() {
			if w.needFrame && !w.closed.Load() {
				w.needFrame = false
				w.renderFrame()
				presentedAny = true
			}
		}
		if a.quit.Load() {
			break
		}
		anyNeedFrame := false
		for _, w := range a.snapshotWindows() {
			if w.needFrame && !w.closed.Load() {
				anyNeedFrame = true
				break
			}
		}
		if !anyNeedFrame {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				a.quit.Store(true)
				break
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		} else if presentedAny && !dwmFlush() {
			time.Sleep(16 * time.Millisecond)
		}
	}
	return nil
}

func (a *App) handleMessage(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmKiteWake:
		a.wakePending.Store(false)
		for _, w := range a.snapshotWindows() {
			if !w.closed.Load() {
				w.needFrame = true
			}
		}
		return 0
	case wmAppQuit:
		a.quit.Store(true)
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	case wmMouseActivate:
		// Non-activating floating menu popups return MA_NOACTIVATE so clicking
		// a menu item never steals activation from the parent window.
		if w := lookupWindow(hwnd); w != nil {
			if r := mouseActivateForNonActivating(w.nonActivating); r != 0 {
				return r
			}
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

// mouseActivateForNonActivating reports the WM_MOUSEACTIVATE result for a
// window: non-activating floating popups return MA_NOACTIVATE so clicks never
// steal foreground activation from the parent window.
func mouseActivateForNonActivating(nonActivating bool) uintptr {
	if nonActivating {
		return uintptr(maNoActivate)
	}
	return 0
}

func (a *App) snapshotWindows() []*Window {
	a.mu.Lock()
	out := make([]*Window, len(a.windows))
	copy(out, a.windows)
	a.mu.Unlock()
	return out
}

func (a *App) snapshotTrays() []*syswin32.Tray {
	a.mu.Lock()
	out := make([]*syswin32.Tray, len(a.trays))
	copy(out, a.trays)
	a.mu.Unlock()
	return out
}

func (a *App) removeWindow(w *Window) {
	a.mu.Lock()
	for i, existing := range a.windows {
		if existing == w {
			a.windows = append(a.windows[:i], a.windows[i+1:]...)
			break
		}
	}
	a.mu.Unlock()
}

func (a *App) activeTrayCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	count := 0
	for _, t := range a.trays {
		if !t.Closed() {
			count++
		}
	}
	return count
}

func (a *App) handleWindowClosed(w *Window) {
	w.closed.Store(true)
	a.removeWindow(w)
	if w.hwnd != 0 {
		_, _, _ = procShowWindow.Call(w.hwnd, swHide)
	}
	if len(a.snapshotWindows()) == 0 && a.activeTrayCount() == 0 {
		a.Quit()
	}
}

func (a *App) cleanup() {
	for _, t := range a.snapshotTrays() {
		_ = t.Close()
	}
	// Do not destroy window HWNDs here: D3D11/DXGI swapchains reference the HWND
	// and must close before w.Close() destroys the native window.
	for _, w := range a.snapshotWindows() {
		w.closed.Store(true)
		w.app = nil
		if w.hwnd != 0 {
			_, _, _ = procShowWindow.Call(w.hwnd, swHide)
		}
	}
	a.mu.Lock()
	a.windows = nil
	a.trays = nil
	a.mu.Unlock()

	if a.appHwnd != 0 {
		hwnd := a.appHwnd
		a.appHwnd = 0
		windowMu.Lock()
		delete(appMap, hwnd)
		windowMu.Unlock()
		_, _, _ = procDestroyWindow.Call(hwnd)
	}
}
