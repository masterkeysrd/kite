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

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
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
	uxtheme  = windows.NewLazySystemDLL("uxtheme.dll")

	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procShowWindow                    = user32.NewProc("ShowWindow")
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
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procMsgWaitForMultipleObjectsEx   = user32.NewProc("MsgWaitForMultipleObjectsEx")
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
	procGetSystemMenu                 = user32.NewProc("GetSystemMenu")
	procSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop              = user32.NewProc("BringWindowToTop")
	procIsIconic                      = user32.NewProc("IsIconic")
	procFindWindowW                   = user32.NewProc("FindWindowW")
	procIsWindowVisible               = user32.NewProc("IsWindowVisible")
	procGetWindowRect                 = user32.NewProc("GetWindowRect")
	procCalculatePopupWindowPosition  = user32.NewProc("CalculatePopupWindowPosition")
	procGetWindowLongPtrW             = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW             = user32.NewProc("SetWindowLongPtrW")
	procSetLayeredWindowAttributes    = user32.NewProc("SetLayeredWindowAttributes")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")

	procSetProcessDpiAwareness = shcore.NewProc("SetProcessDpiAwareness")
	procGetDpiForMonitor       = shcore.NewProc("GetDpiForMonitor")

	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")

	procDwmExtendFrameIntoClientArea = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
	procIsZoomed                     = user32.NewProc("IsZoomed")
	procSendMessageW                 = user32.NewProc("SendMessageW")
	procGetSystemMetrics             = user32.NewProc("GetSystemMetrics")

	procImmGetContext           = imm32.NewProc("ImmGetContext")
	procImmGetCompositionString = imm32.NewProc("ImmGetCompositionStringW")
	procImmReleaseContext       = imm32.NewProc("ImmReleaseContext")
	procImmSetCompositionWindow = imm32.NewProc("ImmSetCompositionWindow")
	procImmSetCandidateWindow   = imm32.NewProc("ImmSetCandidateWindow")

	procSetWindowThemeAttribute = uxtheme.NewProc("SetWindowThemeAttribute")
)

// wtaOptions mirrors the Win32 WTA_OPTIONS struct passed to
// SetWindowThemeAttribute (two DWORDs: dwFlags and dwMask).
type wtaOptions struct {
	dwFlags uint32
	dwMask  uint32
}

const (
	wtaNonClient       = 1
	wtncaNoDrawCaption = 0x00000001
	wtncaNoDrawIcon    = 0x00000002
	wtncaNoSysMenu     = 0x00000004
	wtncaNoMirrorHelp  = 0x00000008
	wmNCPaint          = 0x0085
	wmNCActivate       = 0x0086
)

const (
	_ = uint(8 - unsafe.Sizeof(wtaOptions{}))
	_ = uint(unsafe.Sizeof(wtaOptions{}) - 8)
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
	swMinimize       = 6
	swMaximize       = 3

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

	htNowhere    = 0
	htSysMenu    = 0xF000
	tmeLeave     = 0x00000002
	tmeNonClient = 0x00000010
	pmRemove     = 0x0001

	sizeMinimized = 1

	wmIMESetContext            = 0x0281
	iscShowUICompositionWindow = 0x80000000
	gcsCompStr                 = 0x0008
	gcsCompAttr                = 0x0010
	gcsCompClause              = 0x0020
	gcsCursorPos               = 0x0080
	gcsResultStr               = 0x0800
	gcsPreedit                 = gcsCompStr | gcsCompAttr | gcsCompClause | gcsCursorPos

	cfsPoint   uint32 = 0x0002
	cfsExclude uint32 = 0x0080

	dwmwaUseImmersiveDarkModeBefore20H1 = 19
	dwmwaUseImmersiveDarkMode           = 20
	dwmwaWindowCornerPreference         = 33

	dwmwcpRound = 2

	// gwlExStyle selects the extended window style slot for
	// Get/SetWindowLongPtrW (GWL_EXSTYLE == -20).
	gwlExStyle = ^uintptr(19)
	// lwaAlpha selects alpha-blend mode for SetLayeredWindowAttributes.
	lwaAlpha uint32 = 0x0002
	// wmPowerBroadcast arrives when the system power status changes
	// (ENERGYSAVER_ACTIVE / ENERGYSAVER_INACTIVE via lParam).
	wmPowerBroadcast uint32 = 0x0218

	dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4
	processPerMonitorDPIAware            = 2
	hresultAccessDenied                  = 0x80070005

	wmMove                        = 0x0003
	wmSize                        = 0x0005
	wmActivate                    = 0x0006
	wmSetFocus                    = 0x0007
	wmKillFocus                   = 0x0008
	wmPaint                       = 0x000F
	wmClose                       = 0x0010
	wmQueryEndSession             = 0x0011
	wmQuit                        = 0x0012
	wmEraseBkgnd                  = 0x0014
	wmSettingChange               = 0x001A
	wmSetCursor                   = 0x0020
	wmMouseActivate               = 0x0021
	wmGetMinMaxInfo               = 0x0024
	wmEndSession                  = 0x0016
	wmNCCreate                    = 0x0081
	wmNCCalcSize                  = 0x0083
	wmNCHitTest                   = 0x0084
	wmNCMouseMove                 = 0x00A0
	wmNCLButtonDown               = 0x00A1
	wmNCLButtonUp                 = 0x00A2
	wmNCMouseLeave                = 0x02A2
	wmKeyDown                     = 0x0100
	wmKeyUp                       = 0x0101
	wmChar                        = 0x0102
	wmSysKeyDown                  = 0x0104
	wmSysKeyUp                    = 0x0105
	wmIMEStartComposition         = 0x010D
	wmIMEEndComposition           = 0x010E
	wmIMEComposition              = 0x010F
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
	wmMouseLeave                  = 0x02A3
	wmDPIChanged                  = 0x02E0
	wmDwmColorizationColorChanged = 0x0320
	wmApp                         = 0x8000
	wmKiteWake                    = wmApp + 1
	wmWindowClose                 = wmApp + 3

	qsAllInput          = 0x04FF
	mwmoInputAvailable  = 0x0004
	maxWaitMilliseconds = 1<<31 - 1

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

type minMaxInfo struct {
	_              point // ptReserved
	_              point // ptMaxSize
	_              point // ptMaxPosition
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

// margin mirrors the Win32 MARGINS struct passed to DwmExtendFrameIntoClientArea.
type margin struct {
	left, right, top, bottom int32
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
	_ = uint(16 - unsafe.Sizeof(margin{}))
	_ = uint(unsafe.Sizeof(margin{}) - 16)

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

// Window implements backend.Window backed by a native Win32 HWND.
type Window struct {
	resizeTarget platform.ResizeTarget
	refreshHz    int
	inSizeMove   bool
	canvasClass  *uint16
	ticks        windowsTicks
	hwnd         uintptr
	style        uint32
	exStyle      uint32
	minWidth     float32
	minHeight    float32
	maxWidth     float32
	maxHeight    float32
	role         backend.WindowRole

	// fullscreen is set while the window is restyled to cover its monitor;
	// the fs* fields hold what leaving fullscreen puts back.
	fullscreen  bool
	fsStyle     uint32
	fsChrome    uint32
	fsRect      rect
	fsMaximized bool
	fsCustomBar bool
	winID       backend.WindowID
	hideOnBlur  bool
	// nonActivating marks a floating popup that must never take OS activation
	// (menu popups); tray panels keep it false so they activate normally.
	nonActivating bool
	// transparentPopup marks a non-activating popup backed by DirectComposition
	// premultiplied alpha so Kite draws WinUI 3 rounded corners and drop shadow
	// without DWM's inactive flat-gray backdrop fallback.
	transparentPopup bool
	// transparent opts the window into a per-pixel transparent surface
	// (WS_EX_NOREDIRECTIONBITMAP premultiplied-alpha swapchain).
	transparent bool
	// windowsCfg carries optional Windows-specific window overrides.
	windowsCfg backend.WindowsWindowConfig
	// transparency is the current whole-window transparency in [0, 1].
	transparency float32
	// customTitleBar extends content into the titlebar area: WM_NCCALCSIZE
	// removes the top non-client caption while keeping resize borders, and
	// WM_NCHITTEST maps borders/caption strip for drag and resize.
	customTitleBar bool

	// controlRegions are the app-drawn window controls published through
	// SetControlRegions; WM_NCHITTEST reports them as HTMINBUTTON,
	// HTMAXBUTTON and HTCLOSE so Windows 11 shows the Snap Layouts flyout.
	controlMu      sync.RWMutex
	controlRegions []backend.ControlRegion
	// hoveredControl is the HT* code of the drawn control the pointer is over
	// through non-client messages, or 0.
	hoveredControl uintptr

	sizeMu   sync.RWMutex
	logicalW float32
	logicalH float32
	scale    float32
	dpi      uint32

	themeMu           sync.RWMutex
	curTheme          theme.Theme
	requestedBackdrop theme.Backdrop
	backdropActive    atomic.Bool

	scheme      atomic.Uint32
	wakePending atomic.Bool
	closed      atomic.Bool
	destroyed   atomic.Bool
	visible     atomic.Bool
	pinned      atomic.Bool

	// uia serves the accessibility tree to UI Automation once the engine
	// publishes one.
	uia atomic.Pointer[uiaBridge]

	in             backend.Inbox
	lastFrameState backend.RawWindowStateEvent
	app            *App
	inPopupMenu    bool
	hcursor        uintptr
	cursorShape    backend.Cursor
	cursorSet      bool
	needFrame      bool
	trackingMouse  bool
	pressedButtons uint8
	activeButton   mouse.Button
	lastPointerX   float32
	lastPointerY   float32
	ime            imeSession
	surrogate      surrogateState
	imeRect        geom.Rect
	imeActive      bool
	imeRectSet     bool
	anchored       bool
	lastAnchor     geom.Rect
	hasLastAnchor  bool
}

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

// CreateWindow creates a native Win32 window with Per-Monitor DPI v2 sizing and theme styling.
func CreateWindow(opts backend.WindowOptions) (*Window, error) {
	return openWindow(opts)
}

func openWindow(opts backend.WindowOptions) (*Window, error) {
	enableDPIAwareness()
	if err := registerWindowClass(); err != nil {
		return nil, err
	}

	defaults := backend.WindowOptions{
		Title: "Kite", Width: 800, Height: 600, Resizable: true,
	}
	if opts == (backend.WindowOptions{}) {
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
	customTitleBar := wantsCustomTitleBar(opts)
	w := &Window{
		style:            winStyle,
		exStyle:          winExStyle,
		minWidth:         opts.MinWidth,
		minHeight:        opts.MinHeight,
		role:             opts.Role,
		customTitleBar:   customTitleBar,
		winID:            backend.NewWindowID(),
		hideOnBlur:       opts.HideOnBlur,
		nonActivating:    opts.NonActivating,
		transparentPopup: opts.Role == backend.WindowRolePanel && opts.NonActivating && opts.Backdrop != theme.BackdropOpaque,
		transparent:      opts.Backdrop == theme.BackdropTransparent,
		windowsCfg:       opts.Windows,
		logicalW:         opts.Width,
		logicalH:         opts.Height,
		scale:            1.0,
		dpi:              96,
		hcursor:          loadStandardCursor(idcArrow),
	}

	pendingID := nextPendingID.Add(1)
	name, err := windows.UTF16PtrFromString(fmt.Sprintf("%s-%d", windowClassName, pendingID))
	if err != nil {
		return nil, err
	}
	wc := wndClassExW{
		style: csOwnDC, lpfnWndProc: wndProcCB, hInstance: hInstance,
		hCursor: w.hcursor, lpszClassName: name,
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return nil, fmt.Errorf("win32: register canvas class: %w", regErr)
	}
	w.canvasClass = name
	windowMu.Lock()
	pendingWindows[pendingID] = w
	windowMu.Unlock()

	hwnd, _, createErr := procCreateWindowExW.Call(
		uintptr(winExStyle),
		uintptr(unsafe.Pointer(name)),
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
		unregisterCanvasClass(name, hInstance)
		return nil, fmt.Errorf("win32: CreateWindowExW: %w", createErr)
	}

	w.acceptDrops()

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
	applyDarkTitleBar(hwnd, initialTheme.Scheme == theme.SchemeDark)
	if opts.ColorSchemePreference != theme.PreferenceSystem {
		w.SetColorSchemePreference(opts.ColorSchemePreference)
	}
	if opts.Backdrop != theme.BackdropOpaque && !w.transparentPopup {
		w.themeMu.Lock()
		w.requestedBackdrop = opts.Backdrop
		w.themeMu.Unlock()
		w.backdropActive.Store(syswin32.ApplyWindowBackdropOverride(hwnd, opts.Backdrop, uint8(opts.Windows.BackdropMaterial)))
	}
	if override, ok := resolveCornerPreference(opts.Windows.CornerPreference); ok && override != 0 {
		// An explicit corner preference applies even to frameless windows;
		// only the Auto default keeps the frameless guard.
		if !w.transparentPopup || !opts.Frameless {
			applyRoundedCornersForPreference(hwnd, opts.Windows.CornerPreference, opts.Role, opts.Frameless)
		}
	} else if !w.transparentPopup && (opts.Role == backend.WindowRolePanel || !opts.Frameless) {
		applyRoundedCornersForPreference(hwnd, opts.Windows.CornerPreference, opts.Role, opts.Frameless)
	}
	if w.transparent {
		if !w.transparentPopup {
			applyTransparentFrame(hwnd)
		}
		w.backdropActive.Store(true)
	}
	if customTitleBar {
		// Keep WS_CAPTION + WS_THICKFRAME so Win11 rounded corners, DWM shadow,
		// and Aero Snap keep working. Only apply the 1px top DWM shadow margin
		// when a sheet-of-glass OS backdrop is not already active; the
		// {-1,-1,-1,-1} transparent frame already provides full DWM shadow plus
		// per-pixel alpha transparency.
		if !w.backdropActive.Load() && !w.transparent {
			applyCustomTitleBarFrame(hwnd)
		}
		applyCustomTitleBarThemeAttr(hwnd, true)
		_, _, _ = procSetWindowPos.Call(
			hwnd, 0, 0, 0, 0, 0,
			swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged,
		)
	}

	return w, nil
}

// applyTransparentFrame extends the DWM sheet-of-glass frame across the
// entire client area so DirectComposition premultiplied-alpha pixels show
// through on WS_CAPTION windows even when no DWM backdrop material is active.
func applyTransparentFrame(hwnd uintptr) {
	if procDwmExtendFrameIntoClientArea.Find() == nil {
		m := margin{left: -1, right: -1, top: -1, bottom: -1}
		_, _, _ = procDwmExtendFrameIntoClientArea.Call(
			hwnd,
			uintptr(unsafe.Pointer(&m)),
		)
	}
}

// applyCustomTitleBarThemeAttr suppresses (custom == true) or restores DWM's
// native non-client caption painting — icon, system menu, and caption buttons —
// so Windows 11 never draws Min/Max/Close buttons on top of Kite's custom
// titlebar.
func applyCustomTitleBarThemeAttr(hwnd uintptr, custom bool) {
	if procSetWindowThemeAttribute.Find() != nil {
		return
	}
	mask := uint32(wtncaNoDrawCaption | wtncaNoDrawIcon | wtncaNoSysMenu)
	opts := wtaOptions{dwMask: mask}
	if custom {
		opts.dwFlags = mask
	}
	procSetWindowThemeAttribute.Call(
		hwnd,
		uintptr(wtaNonClient),
		uintptr(unsafe.Pointer(&opts)),
		unsafe.Sizeof(opts),
	)
}

// applyCustomTitleBarFrame extends the DWM-rendered frame into the client area
// of a custom-titlebar window so the DWM drop shadow remains visible after
// WM_NCCALCSIZE removes the non-client caption.
func applyCustomTitleBarFrame(hwnd uintptr) {
	if procDwmExtendFrameIntoClientArea.Find() == nil {
		m := margin{top: 1}
		_, _, _ = procDwmExtendFrameIntoClientArea.Call(
			hwnd,
			uintptr(unsafe.Pointer(&m)),
		)
	}
}

// NativeSurface returns the window's HWND.
func (w *Window) NativeSurface() handle.Surface {
	return handle.HWND{Window: w.hwnd}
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

func (w *Window) SetCursor(shape backend.Cursor) {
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

func (w *Window) ColorScheme() theme.Scheme {
	return theme.Scheme(w.scheme.Load())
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
		dark := next.Scheme == theme.SchemeDark
		applyDarkTitleBar(w.hwnd, dark)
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
	if w.transparentPopup && b == theme.BackdropTransparent {
		w.transparent = true
		prev := w.backdropActive.Swap(true)
		if !prev {
			w.emit(&backend.RawBackdropActiveEvent{Active: true})
		}
		w.needFrame = true
		return true
	}
	w.themeMu.Lock()
	w.requestedBackdrop = b
	w.themeMu.Unlock()
	active := syswin32.ApplyWindowBackdropOverride(w.hwnd, b, uint8(w.windowsCfg.BackdropMaterial))
	if w.role == backend.WindowRolePanel || (w.style&wsCaption) != 0 {
		applyRoundedCornersForPreference(w.hwnd, w.windowsCfg.CornerPreference, w.role, false)
	}
	w.transparent = b == theme.BackdropTransparent
	if w.transparent {
		// BackdropTransparent has no DWM material, so the backdrop call reset
		// DwmExtendFrameIntoClientArea to {0,0,0,0}; restore the full
		// sheet-of-glass frame so per-pixel alpha transparency shows through the
		// DirectComposition premultiplied-alpha swapchain.
		applyTransparentFrame(w.hwnd)
		active = true
	} else if w.customTitleBar && !active {
		applyCustomTitleBarFrame(w.hwnd)
	}
	prev := w.backdropActive.Swap(active)
	if active != prev {
		w.emit(&backend.RawBackdropActiveEvent{Active: active})
	}
	w.needFrame = true
	return active
}

// NeedsAlphaSurface reports that non-activating popups always draw to a
// premultiplied alpha surface, whatever their backdrop.
func (w *Window) NeedsAlphaSurface() bool {
	return w.transparentPopup
}

// SetTransparency fades the whole window natively via WS_EX_LAYERED +
// SetLayeredWindowAttributes. It returns false for DirectComposition
// (WS_EX_NOREDIRECTIONBITMAP) windows so Kite's client-side root layer fades
// them without conflicting with the layered-window pipeline.
func (w *Window) SetTransparency(transparency float32) bool {
	clamped := backend.ClampTransparency(transparency)
	w.transparency = clamped
	if !canUseWin32LayeredOpacity(w.exStyle) {
		return false
	}
	if w.hwnd == 0 || w.destroyed.Load() {
		return false
	}
	exStyle := w.exStyle
	if exStyle&wsExLayered == 0 {
		if procGetWindowLongPtrW.Find() != nil || procSetWindowLongPtrW.Find() != nil || procSetLayeredWindowAttributes.Find() != nil {
			return false
		}
		cur, _, _ := procGetWindowLongPtrW.Call(w.hwnd, gwlExStyle)
		exStyle = uint32(cur) | wsExLayered
		_, _, _ = procSetWindowLongPtrW.Call(w.hwnd, gwlExStyle, uintptr(exStyle))
		w.exStyle = exStyle
	}
	_, _, _ = procSetLayeredWindowAttributes.Call(
		w.hwnd,
		0,
		uintptr(opacityToAlphaByte(1-clamped)),
		uintptr(lwaAlpha),
	)
	return true
}

// Transparency returns the current whole-window transparency in [0, 1].
func (w *Window) Transparency() float32 {
	return w.transparency
}

// SetIMECaretRect anchors IMM32 at the focused editor.
func (w *Window) SetIMECaretRect(c backend.IMECaret) {
	rect, active := c.Rect, c.Active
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

// ID returns the window's identity within the backend.
func (w *Window) ID() backend.WindowID { return w.winID }

// HasOverlayControls reports false: Win32 caption buttons are not overlaid.
func (w *Window) HasOverlayControls() bool { return false }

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
	if w.role == backend.WindowRolePanel && w.anchored {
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
	if w.role == backend.WindowRolePanel {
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
	if w.role == backend.WindowRolePanel {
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
			w.app.handleWindowClosed(w)
			return
		}
		if w.hwnd != 0 {
			_, _, _ = procPostMessageW.Call(w.hwnd, wmWindowClose, 0, 0)
		}
		return
	}
	w.destroyWindow()
}

func (w *Window) destroyWindow() {
	if w.destroyed.Swap(true) {
		return
	}
	w.ticks.close()
	w.disconnectAccessibility()
	hwnd := w.hwnd
	if hwnd == 0 {
		return
	}
	windowMu.Lock()
	delete(windowMap, hwnd)
	windowMu.Unlock()
	_, _, _ = procDestroyWindow.Call(hwnd)
	if w.canvasClass != nil {
		unregisterCanvasClass(w.canvasClass, hInstance)
	}
}

// SetCanvasColor updates the background of this HWND's private class.
func (w *Window) SetCanvasColor(c backend.Color) {
	if w.destroyed.Load() || w.canvasClass == nil {
		return
	}
	var brush uintptr
	if c.A > 0 {
		rgb := uint32(c.R*255+0.5) | uint32(c.G*255+0.5)<<8 | uint32(c.B*255+0.5)<<16
		brush = createCanvasBrush(rgb)
		if brush == 0 {
			return
		}
	}
	const backgroundBrush = -10
	if old := setClassBrush(w.hwnd, backgroundBrush, brush); old != 0 {
		deleteCanvasBrush(old)
	}
}

// Emit posts raw to the window's inbox. The window wrapper reports finished
// frames through it, from its renderer goroutine.
func (w *Window) Emit(raw backend.RawEvent) { w.emit(raw) }

func (w *Window) emit(raw backend.RawEvent) {
	if w.in != nil {
		w.in.Post(raw)
	}
}

func (w *Window) sendQuitRequest() {
	if app := w.app; app != nil {
		app.events.send(&backend.RawQuitRequestEvent{})
		app.Wake()
	}
}

const (
	wmEnterSizeMove = 0x0231
	wmExitSizeMove  = 0x0232
)

// BindResize connects sizing messages to the window's frame state.
func (w *Window) BindResize(target platform.ResizeTarget) { w.resizeTarget = target }

func (w *Window) notifyResize() {
	width, height, scale := w.Size()
	size := backend.RawResizeEvent{Width: width, Height: height, Scale: scale}
	if w.inSizeMove && w.resizeTarget != nil {
		platform.ResizeStep(w.resizeTarget, size, w.refreshHz, nil)
		return
	}
	w.emit(&size)
}

func (w *Window) notifyVisibility(visible bool) {
	w.emit(&backend.RawVisibilityEvent{Visible: visible})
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

	case wmEnterSizeMove, wmExitSizeMove:
		w.inSizeMove = message == wmEnterSizeMove
		return 0

	case wmMove, wmSize:
		p, known := w.Position()
		var flags backend.DisplayFlags
		if w.Minimized() {
			flags |= backend.DisplayMinimized
		}
		if w.Maximized() {
			flags |= backend.DisplayMaximized
		}
		if w.Fullscreen() {
			flags |= backend.DisplayFullscreen
		}
		frame := backend.RawWindowStateEvent{
			State:    backend.DisplayStateOf(flags),
			Position: p, PositionKnown: known,
		}
		if frame != w.lastFrameState && w.in != nil {
			w.lastFrameState = frame
			snapshot := frame
			w.emit(&snapshot)
		}
		if message == wmMove || wParam == sizeMinimized {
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
		return 0

	case wmQueryEndSession:
		w.sendQuitRequest()
		return 1

	case wmEndSession:
		if wParam != 0 {
			w.sendQuitRequest()
		}
		return 0

	case wmGetMinMaxInfo:
		if w.applySizeLimits(cPtr[minMaxInfo](lParam)) {
			return 0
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

	case wmPaint:
		var ps paintStruct
		_, _, _ = procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		_, _, _ = procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		w.needFrame = true
		return 0

	case wmEraseBkgnd:
		if w.canvasClass == nil {
			return 1
		}

	case wmSettingChange, wmDwmColorizationColorChanged, wmPowerBroadcast:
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
				dark := next.Scheme == theme.SchemeDark
				applyDarkTitleBar(hwnd, dark)
			}
			w.emit(&backend.RawThemeEvent{Theme: next})
			w.needFrame = true
		}
		if !w.transparentPopup {
			w.themeMu.RLock()
			req := w.requestedBackdrop
			w.themeMu.RUnlock()
			if req != theme.BackdropOpaque {
				w.SetBackdrop(req)
			}
		}
		return 0

	case wmNCCalcSize:
		if w.role == backend.WindowRolePanel && (w.style&wsCaption) != 0 && wParam != 0 {
			return 0
		}
		if w.customTitleBar && wParam != 0 {
			return w.customTitleBarNCCalcSize(hwnd, wParam, lParam)
		}

	case wmNCPaint:
		if w.customTitleBar {
			// Never let GDI/DWM paint the native non-client caption buttons on
			// top of Kite's custom titlebar.
			return 0
		}

	case wmNCActivate:
		if w.customTitleBar {
			// lParam = -1 updates activation state without repainting the
			// non-client chrome (and its caption buttons).
			r, _, _ := procDefWindowProcW.Call(hwnd, wmNCActivate, wParam, ^uintptr(0))
			return r
		}

	case wmNCHitTest:
		if w.role == backend.WindowRolePanel && (w.style&wsCaption) != 0 {
			return htClient
		}
		if w.customTitleBar {
			return uintptr(w.customTitleBarNCHitTest(lParam))
		}

	case wmNCMouseMove:
		if w.customTitleBar && controlSysCommand(wParam, false) != 0 {
			w.hoverControl(hwnd, wParam, lParam)
			return 0
		}

	case wmNCMouseLeave:
		if w.hoveredControl != 0 {
			w.leaveControl()
			return 0
		}

	case wmNCLButtonDown:
		if w.customTitleBar && controlSysCommand(wParam, false) != 0 {
			return 0
		}

	case wmNCLButtonUp:
		if w.customTitleBar && controlSysCommand(wParam, false) != 0 {
			w.activateControl(hwnd, wParam)
			return 0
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
		w.lastPointerX = physicalToLogical(px, scale)
		w.lastPointerY = physicalToLogical(py, scale)
		w.emit(&backend.RawMouseEvent{
			X:      w.lastPointerX,
			Y:      w.lastPointerY,
			Button: activeButtonFromWParam(wParam),
			Action: mouse.ActionMove,
			Mod:    currentKeyModifiers(),
		})
		return 0

	case wmDropFiles:
		w.handleDropFiles(wParam)

		return 0

	case wmMouseLeave:
		w.trackingMouse = false
		w.emit(&backend.RawMouseEvent{
			X:      -1,
			Y:      -1,
			Action: mouse.ActionMove,
			Mod:    currentKeyModifiers(),
		})
		return 0

	case wmLButtonDown:
		w.handleMouseButton(hwnd, mouse.ButtonLeft, mouse.ActionDown, lParam)
		return 0
	case wmLButtonUp:
		w.handleMouseButton(hwnd, mouse.ButtonLeft, mouse.ActionUp, lParam)
		return 0
	case wmRButtonDown:
		w.handleMouseButton(hwnd, mouse.ButtonRight, mouse.ActionDown, lParam)
		return 0
	case wmRButtonUp:
		w.handleMouseButton(hwnd, mouse.ButtonRight, mouse.ActionUp, lParam)
		return 0
	case wmMButtonDown:
		w.handleMouseButton(hwnd, mouse.ButtonMiddle, mouse.ActionDown, lParam)
		return 0
	case wmMButtonUp:
		w.handleMouseButton(hwnd, mouse.ButtonMiddle, mouse.ActionUp, lParam)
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
		axis := wheelVertical
		if message == wmMouseHWheel {
			axis = wheelHorizontal
		}
		at := geom.Point{X: lx, Y: ly}
		if m := translateWheel(at, delta, axis, currentKeyModifiers()); m != nil {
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
			w.emit(&backend.RawKeyEvent{
				Key: k, Up: up, IsComposing: vk == vkProcessKey || w.ime.active,
			})
		}
		if vk == vkProcessKey || message == wmSysKeyDown || message == wmSysKeyUp {
			break
		}
		return 0

	case wmChar:
		unit := uint16(wParam)
		repeat := isKeyRepeat(lParam)
		mod := currentKeyModifiers()
		if k, ok := translateChar(&w.surrogate, unit, mod, repeat); ok {
			w.emit(&backend.RawKeyEvent{Key: k, Up: false})
		}
		return 0

	case wmIMESetContext:
		lParam &^= iscShowUICompositionWindow

	case wmIMEStartComposition:
		w.surrogate.reset()
		w.ime.start(w.emit)
		if w.imeActive {
			w.applyIMECaretPosition(hwnd)
		}

	case wmIMEComposition:
		w.readIMEComposition(hwnd, lParam)

		return 0

	case wmIMEEndComposition:
		w.ime.end("", w.emit)

	case wmSetFocus:
		w.emit(&backend.RawFocusEvent{Focused: true})
		return 0

	case wmKillFocus:
		w.surrogate.reset()
		w.pressedButtons = 0
		w.emit(&backend.RawFocusEvent{Focused: false})
		return 0

	case wmGetObject:
		if int32(lParam) == uiaRootObjectID {
			if result, ok := w.handleGetObject(hwnd, wParam, lParam); ok {
				return result
			}
		}

	case wmWindowClose:
		if w.app != nil {
			w.app.removeWindow(w)
		}
		w.destroyWindow()
		return 0

	case wmClose:
		w.emit(&backend.RawCloseRequestEvent{})
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

func (w *Window) handleMouseButton(
	hwnd uintptr, button mouse.Button, action mouse.Action, lParam uintptr,
) {
	var bit uint8
	switch button {
	case mouse.ButtonLeft:
		bit = mouseBitLeft
	case mouse.ButtonRight:
		bit = mouseBitRight
	case mouse.ButtonMiddle:
		bit = mouseBitMiddle
	default:
		return
	}
	if action == mouse.ActionDown {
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
	w.lastPointerX = physicalToLogical(px, scale)
	w.lastPointerY = physicalToLogical(py, scale)
	if action == mouse.ActionDown {
		w.activeButton = button
	} else if w.activeButton == button {
		w.activeButton = mouse.ButtonNone
	}
	w.emit(&backend.RawMouseEvent{
		X:      w.lastPointerX,
		Y:      w.lastPointerY,
		Button: button,
		Action: action,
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

// Win32 GetSystemMetrics indices for window resize frame borders.
const (
	smCXSizeFrame    = 32 // SM_CXSIZEFRAME / SM_CXFRAME
	smCYSizeFrame    = 33 // SM_CYSIZEFRAME / SM_CYFRAME
	smCXPaddedBorder = 92 // SM_CXPADDEDBORDER
)

// customTitleBarNCCalcSize handles WM_NCCALCSIZE for a custom-titlebar window:
// it removes the top non-client caption while preserving resize borders, and
// compensates for maximized off-screen window overhang.
func (w *Window) customTitleBarNCCalcSize(hwnd, wParam, lParam uintptr) uintptr {
	if cs := cPtr[rect](lParam); cs != nil {
		dpi := w.currentDPI()
		frameX := metricForDPI(smCXSizeFrame, dpi)
		frameY := metricForDPI(smCYSizeFrame, dpi)
		pad := metricForDPI(smCXPaddedBorder, dpi)
		resizable := (w.style & wsThickFrame) != 0
		maximized := isWindowZoomed(hwnd)
		var work rect
		if workRect := w.monitorWorkRect(hwnd); workRect != nil {
			work = *workRect
		}
		l, t, r, b := calcCustomTitleBarClientRect(
			cs.left, cs.top, cs.right, cs.bottom,
			work.left, work.top, work.right, work.bottom,
			frameX, frameY, pad, resizable, maximized,
		)
		cs.left += l
		cs.top += t
		cs.right += r
		cs.bottom += b
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, wmNCCalcSize, wParam, lParam)
	return r
}

// metricForDPI reads a GetSystemMetrics value at the window DPI, preferring
// GetSystemMetricsForDpi on Windows 10 1607+ and falling back to the process
// DPI metric otherwise.
func metricForDPI(index int32, dpi uint32) int32 {
	if dpi != 0 && procGetSystemMetricsForDpi.Find() == nil {
		if v, _, _ := procGetSystemMetricsForDpi.Call(uintptr(index), uintptr(dpi)); v != 0 {
			return int32(v)
		}
	}
	v, _, _ := procGetSystemMetrics.Call(uintptr(index))
	return int32(v)
}

var procGetSystemMetricsForDpi = user32.NewProc("GetSystemMetricsForDpi")

// isWindowZoomed reports whether the window is currently maximized.
func isWindowZoomed(hwnd uintptr) bool {
	if procIsZoomed.Find() != nil {
		return false
	}
	r, _, _ := procIsZoomed.Call(hwnd)
	return r != 0
}

// customTitleBarNCHitTest handles WM_NCHITTEST for a custom-titlebar window,
// mapping the outer resize borders (when resizable and not maximized) to native
// HT* resize codes and keeping the interior HTCLIENT so titlebar widgets stay
// interactive.
func (w *Window) customTitleBarNCHitTest(lParam uintptr) int32 {
	sx, sy := parseLParamSigned(lParam)
	var wr rect
	if ok, _, _ := procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&wr))); ok == 0 {
		return htClient
	}
	lx, ly := sx-wr.left, sy-wr.top
	winW := wr.right - wr.left
	winH := wr.bottom - wr.top
	dpi := w.currentDPI()
	pad := metricForDPI(smCXPaddedBorder, dpi)
	borderX := metricForDPI(smCXSizeFrame, dpi) + pad
	borderY := metricForDPI(smCYSizeFrame, dpi) + pad
	maximized := isWindowZoomed(w.hwnd)
	resizable := (w.style & wsThickFrame) != 0
	hit := hitTestCustomTitleBar(lx, ly, winW, winH, borderX, borderY, resizable, maximized)
	if hit != htClient {
		return hit
	}
	if code := w.controlHitAt(sx, sy); code != 0 {
		return code
	}
	return hit
}

// SetControlRegions replaces the app-drawn window controls reported to
// WM_NCHITTEST. It is safe to call from any goroutine.
func (w *Window) SetControlRegions(regions []backend.ControlRegion) {
	cp := append([]backend.ControlRegion(nil), regions...)
	w.controlMu.Lock()
	w.controlRegions = cp
	w.controlMu.Unlock()
}

// controlHitAt returns the HT* code of the drawn window control under the
// screen point (sx, sy), or 0.
func (w *Window) controlHitAt(sx, sy int32) int32 {
	w.controlMu.RLock()
	regions := w.controlRegions
	w.controlMu.RUnlock()
	if len(regions) == 0 {
		return 0
	}
	pt := point{x: sx, y: sy}
	_, _, _ = procScreenToClient.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))
	return hitTestControlRegions(pt.x, pt.y, w.currentScale(), regions)
}

// hoverControl mirrors a pointer over a drawn window control into Kite as a
// pointer move, because Windows delivers it as a non-client message once
// WM_NCHITTEST reports the control.
func (w *Window) hoverControl(hwnd, code, lParam uintptr) {
	if !w.trackingNCMouse(hwnd) {
		return
	}
	sx, sy := parseLParamSigned(lParam)
	pt := point{x: sx, y: sy}
	_, _, _ = procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	scale := w.currentScale()
	w.hoveredControl = code
	w.lastPointerX = physicalToLogical(pt.x, scale)
	w.lastPointerY = physicalToLogical(pt.y, scale)
	w.emit(&backend.RawMouseEvent{
		X:      w.lastPointerX,
		Y:      w.lastPointerY,
		Action: mouse.ActionMove,
		Mod:    currentKeyModifiers(),
	})
}

// trackingNCMouse asks Windows for WM_NCMOUSELEAVE and reports whether the
// request was accepted.
func (w *Window) trackingNCMouse(hwnd uintptr) bool {
	tme := trackMouseEvent{
		dwFlags:   tmeLeave | tmeNonClient,
		hwndTrack: hwnd,
	}
	tme.cbSize = uint32(unsafe.Sizeof(tme))
	r, _, _ := procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
	return r != 0
}

// leaveControl tells Kite the pointer left the drawn window control it was
// hovering.
func (w *Window) leaveControl() {
	w.hoveredControl = 0
	w.emit(&backend.RawMouseEvent{
		X:      -1,
		Y:      -1,
		Action: mouse.ActionMove,
		Mod:    currentKeyModifiers(),
	})
}

// activateControl performs the action of a drawn window control released
// with the primary button, through the system command Windows would send for
// its native counterpart.
func (w *Window) activateControl(hwnd, code uintptr) {
	cmd := controlSysCommand(code, isWindowZoomed(hwnd))
	if cmd == 0 {
		return
	}
	_, _, _ = procPostMessageW.Call(hwnd, wmSysCommand, cmd, 0)
}

// monitorWorkRect returns the monitor work-area bounds containing the window,
// or nil when unavailable.
func (w *Window) monitorWorkRect(hwnd uintptr) *rect {
	mon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if mon == 0 {
		return nil
	}
	var mi monitorInfo
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	if r, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return nil
	}
	return &mi.rcWork
}

// releaseActiveButton clears the tracked pressed button and emits a synthetic
// release. ReleaseCapture + WM_NCLBUTTONDOWN hands the pointer to the OS move
// loop, which never delivers the matching button-up message, so without this
// the engine would stay stuck in text-selection mode.
func (w *Window) releaseActiveButton() {
	if w.activeButton == mouse.ButtonNone {
		return
	}
	btn := w.activeButton
	w.activeButton = mouse.ButtonNone
	w.emit(&backend.RawMouseEvent{
		X:      w.lastPointerX,
		Y:      w.lastPointerY,
		Button: btn,
		Action: mouse.ActionUp,
	})
}

// StartDrag begins an OS-driven window move by posting the native caption
// drag message.
func (w *Window) StartDrag() {
	if w.hwnd == 0 || w.destroyed.Load() {
		return
	}
	w.releaseActiveButton()
	_, _, _ = procReleaseCapture.Call()
	_, _, _ = procSendMessageW.Call(w.hwnd, wmNCLButtonDown, uintptr(htCaption), 0)
}

// StartResize begins an OS-driven resize along edge by posting the native
// non-client resize message.
func (w *Window) StartResize(edge backend.ResizeEdge) {
	ht := resizeEdgeToHitTest(edge)
	if w.hwnd == 0 || w.destroyed.Load() || ht == 0 {
		return
	}
	w.releaseActiveButton()
	_, _, _ = procReleaseCapture.Call()
	_, _, _ = procSendMessageW.Call(w.hwnd, wmNCLButtonDown, uintptr(ht), 0)
}

// Minimize iconifies the window.
func (w *Window) Minimize() {
	if w.hwnd == 0 || w.destroyed.Load() {
		return
	}
	_, _, _ = procShowWindow.Call(w.hwnd, swMinimize)
}

// ToggleMaximize maximizes the window when restored and restores it when
// maximized.
func (w *Window) ToggleMaximize() {
	if w.hwnd == 0 || w.destroyed.Load() {
		return
	}
	if isWindowZoomed(w.hwnd) {
		_, _, _ = procShowWindow.Call(w.hwnd, swRestore)
	} else {
		_, _, _ = procShowWindow.Call(w.hwnd, swMaximize)
	}
	w.needFrame = true
}

// Maximized reports whether the window is currently maximized.
func (w *Window) Maximized() bool {
	if w.hwnd == 0 || w.destroyed.Load() {
		return false
	}
	return isWindowZoomed(w.hwnd)
}

// ControlsOnLeft reports false on Windows, where caption buttons render on the
// trailing (right) edge of the titlebar.
func (w *Window) ControlsOnLeft() bool {
	return false
}

// SafeInset returns zero: custom-titlebar windows own the full client area on
// Windows (caption buttons are app-drawn or absent).
func (w *Window) SafeInset() geom.Edges {
	return geom.Edges{}
}

// SetTitleBarStyle switches the window between native OS chrome and a custom
// titlebar (WM_NCCALCSIZE removes the non-client caption) at runtime. It
// returns false for destroyed, panel, or caption-less windows.
func (w *Window) SetTitleBarStyle(s backend.TitleBarStyle) bool {
	if w.hwnd == 0 || w.destroyed.Load() || w.role == backend.WindowRolePanel || (w.style&wsCaption) == 0 {
		return false
	}
	custom := s == backend.TitleBarCustom
	w.customTitleBar = custom
	applyCustomTitleBarThemeAttr(w.hwnd, custom)
	if !w.backdropActive.Load() {
		switch win32FrameMarginKind(false, w.transparent, custom) {
		case win32FrameMarginTransparent:
			applyTransparentFrame(w.hwnd)
		case win32FrameMarginCustomTitleBar:
			applyCustomTitleBarFrame(w.hwnd)
		default:
			if procDwmExtendFrameIntoClientArea.Find() == nil {
				m := margin{}
				_, _, _ = procDwmExtendFrameIntoClientArea.Call(
					w.hwnd,
					uintptr(unsafe.Pointer(&m)),
				)
			}
		}
	}
	_, _, _ = procSetWindowPos.Call(
		w.hwnd, 0, 0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged,
	)
	w.needFrame = true
	return true
}

func (w *Window) adjustOuterRect(rc *rect, dpi uint32) {
	if w.role == backend.WindowRolePanel && (w.style&wsCaption) != 0 {
		// WM_NCCALCSIZE collapses the caption/frame to 0 px on backdrop panels.
		return
	}
	if w.customTitleBar {
		// WM_NCCALCSIZE removes the top non-client bar (0 px) and keeps only
		// the invisible left/right/bottom resize borders when resizable.
		if (w.style & wsThickFrame) != 0 {
			pad := metricForDPI(smCXPaddedBorder, dpi)
			sideX := metricForDPI(smCXSizeFrame, dpi) + pad
			sideY := metricForDPI(smCYSizeFrame, dpi) + pad
			rc.left -= sideX
			rc.right += sideX
			rc.bottom += sideY
		}
		return
	}
	adjustWindowRectForDPI(rc, w.style, w.exStyle, dpi)
}

func adjustWindowRectForDPI(rc *rect, winStyle, winExStyle uint32, dpi uint32) {
	if procAdjustWindowRectExForDpi.Find() == nil && dpi != 0 {
		if r, _, _ := procAdjustWindowRectExForDpi.Call(
			uintptr(unsafe.Pointer(rc)),
			uintptr(winStyle),
			0,
			uintptr(winExStyle),
			uintptr(dpi),
		); r != 0 {
			return
		}
	}
	_, _, _ = procAdjustWindowRectEx.Call(
		uintptr(unsafe.Pointer(rc)),
		uintptr(winStyle),
		0,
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
		SystemScheme:        scheme,
		Scheme:              scheme,
		Accent:              syswin32.ReadAccentColor(),
		ReducedMotion:       syswin32.ReadReducedMotion(),
		HighContrast:        syswin32.ReadHighContrast(),
		ReducedTransparency: syswin32.ReadReducedTransparency(),
	}
}

func readColorScheme() theme.Scheme {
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

// applyRoundedCornersForPreference applies the Win11 corner rounding policy
// from WindowsWindowConfig.CornerPreference, falling back to the default
// DWMWCP_ROUND behavior when the preference is Auto.
func applyRoundedCornersForPreference(hwnd uintptr, pref backend.WindowsCornerPreference, role backend.WindowRole, frameless bool) {
	if override, ok := resolveCornerPreference(pref); ok {
		if procDwmSetWindowAttribute.Find() == nil {
			val := int32(override)
			_, _, _ = procDwmSetWindowAttribute.Call(
				hwnd,
				dwmwaWindowCornerPreference,
				uintptr(unsafe.Pointer(&val)),
				unsafe.Sizeof(val),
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
		return
	}
	applyRoundedCorners(hwnd)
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

func (w *Window) readIMEComposition(hwnd, flags uintptr) {
	if procImmGetContext.Find() != nil || procImmGetCompositionString.Find() != nil ||
		procImmReleaseContext.Find() != nil {
		return
	}
	himc, _, _ := procImmGetContext.Call(hwnd)
	if himc == 0 {
		return
	}
	defer procImmReleaseContext.Call(hwnd, himc)

	if flags&gcsResultStr != 0 {
		result := readIMEBuffer[uint16](himc, gcsResultStr)
		w.ime.end(windows.UTF16ToString(result), w.emit)
	}
	if flags&gcsPreedit != 0 {
		text := windows.UTF16ToString(readIMEBuffer[uint16](himc, gcsCompStr))
		cursor, _, _ := procImmGetCompositionString.Call(himc, gcsCursorPos, 0, 0)
		attrs := readIMEBuffer[byte](himc, gcsCompAttr)
		bounds := readIMEBuffer[uint32](himc, gcsCompClause)
		w.ime.update(imeUpdate(text, int(int32(cursor)), attrs, bounds), w.emit)
	}
}

func readIMEBuffer[T byte | uint16 | uint32](himc, index uintptr) []T {
	size := int(unsafe.Sizeof(T(0)))
	nBytes, _, _ := procImmGetCompositionString.Call(himc, index, 0, 0)
	count := int(int32(nBytes)) / size
	if count <= 0 {
		return nil
	}
	buf := make([]T, count)
	got, _, _ := procImmGetCompositionString.Call(
		himc,
		index,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(count*size),
	)
	if int32(got) <= 0 {
		return nil
	}

	return buf[:min(int(int32(got))/size, count)]
}

// cPtr converts a Win32-owned unmanaged pointer received in wndProc's lParam into *T.
func cPtr[T any](addr uintptr) *T {
	if addr == 0 {
		return nil
	}
	return *(**T)(unsafe.Pointer(&addr))
}

// App is the Win32 windowing application, driving multiple Win32 windows and system tray
// items on a single OS-locked Win32 message loop.
type App struct {
	opts        backend.StartOptions
	commands    platform.Queue
	appHwnd     uintptr
	threadID    uint32
	wakePending atomic.Bool
	quit        atomic.Bool
	events      eventBuf

	mu      sync.Mutex
	windows []*Window
	trays   []*syswin32.Tray
}

// OpenApp initializes a multi-surface Win32 application loop.
func OpenApp(opts backend.StartOptions) (*App, error) {
	enableDPIAwareness()
	if err := registerWindowClass(); err != nil {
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

// CreateWindow creates a hidden window; its events are posted to in, also from
// inside the OS modal loops of window moves, resizes and menus.
func (a *App) CreateWindow(opts backend.WindowOptions, in backend.Inbox) (*Window, error) {
	if a.quit.Load() {
		return nil, errors.New("win32: app is closed")
	}
	w, err := openWindow(opts)
	if err != nil {
		return nil, err
	}
	w.in = in
	w.app = a

	a.mu.Lock()
	a.windows = append(a.windows, w)
	a.mu.Unlock()

	w.notifyResize()
	return w, nil
}

// SupportsTray reports true: the Windows notification area always exists.
func (a *App) SupportsTray() bool { return true }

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

// PollEvents waits with MsgWaitForMultipleObjectsEx until a message arrives,
// a Wake posts its message or until passes (the zero until does not wait),
// then dispatches every queued message, which posts the window events to
// their inboxes, and returns the app events.
func (a *App) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	if a.quit.Load() {
		return a.events.take(buf)
	}
	if !a.events.empty() || a.anyNeedFrame() {
		until = time.Time{}
	}
	_, _, _ = procMsgWaitForMultipleObjectsEx.Call(
		0, 0, uintptr(waitMilliseconds(until)), qsAllInput, mwmoInputAvailable,
	)
	a.pump()
	a.clearNeedFrame()
	return a.events.take(buf)
}

// waitMilliseconds converts until into a wait timeout, rounded up so the wait
// never ends before the deadline.
func waitMilliseconds(until time.Time) int64 {
	if until.IsZero() {
		return 0
	}
	d := time.Until(until)
	if d <= 0 {
		return 0
	}
	return int64(min((d+time.Millisecond-1)/time.Millisecond, maxWaitMilliseconds))
}

// pump dispatches the queued messages of the thread until it is empty.
func (a *App) pump() {
	var m msg
	for !a.quit.Load() {
		r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
		if r == 0 {
			return
		}
		if m.message == wmQuit {
			a.events.send(&backend.RawQuitRequestEvent{})
			continue
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (a *App) anyNeedFrame() bool {
	for _, w := range a.snapshotWindows() {
		if w.needFrame && !w.closed.Load() {
			return true
		}
	}
	return false
}

func (a *App) clearNeedFrame() {
	for _, w := range a.snapshotWindows() {
		w.needFrame = false
	}
}

// Close stops the application: it closes the trays, hides the windows and
// destroys the message-only window. The windows themselves are closed by
// their owner afterwards. It is safe to call more than once.
func (a *App) Close() {
	if a.quit.Swap(true) {
		return
	}
	a.cleanup()
}

func (a *App) handleMessage(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmKiteWake:
		a.wakePending.Store(false)
		a.commands.Drain()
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

func (a *App) handleWindowClosed(w *Window) {
	w.closed.Store(true)
	a.removeWindow(w)
	if w.hwnd != 0 {
		_, _, _ = procShowWindow.Call(w.hwnd, swHide)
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
