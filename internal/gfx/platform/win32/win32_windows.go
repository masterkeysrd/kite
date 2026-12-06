//go:build windows

package win32

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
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
	procMonitorFromWindow             = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")

	procSetProcessDpiAwareness = shcore.NewProc("SetProcessDpiAwareness")

	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")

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

	swShow = 5

	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	monitorDefaultToPrimary = 0x00000001

	htClient = 1
	tmeLeave = 0x00000002
	pmRemove = 0x0001

	sizeMinimized = 1

	gcsResultStr = 0x0800

	cfsPoint   uint32 = 0x0002
	cfsExclude uint32 = 0x0080

	dwmwaUseImmersiveDarkModeBefore20H1 = 19
	dwmwaUseImmersiveDarkMode           = 20

	dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4
	processPerMonitorDPIAware            = 2
	hresultAccessDenied                  = 0x80070005

	wmSize                = 0x0005
	wmSetFocus            = 0x0007
	wmKillFocus           = 0x0008
	wmPaint               = 0x000F
	wmClose               = 0x0010
	wmQuit                = 0x0012
	wmEraseBkgnd          = 0x0014
	wmSettingChange       = 0x001A
	wmSetCursor           = 0x0020
	wmGetMinMaxInfo       = 0x0024
	wmNCCreate            = 0x0081
	wmKeyDown             = 0x0100
	wmKeyUp               = 0x0101
	wmChar                = 0x0102
	wmSysKeyDown          = 0x0104
	wmSysKeyUp            = 0x0105
	wmIMEStartComposition = 0x010D
	wmIMEEndComposition   = 0x010E
	wmIMEComposition      = 0x010F
	wmMouseMove           = 0x0200
	wmLButtonDown         = 0x0201
	wmLButtonUp           = 0x0202
	wmRButtonDown         = 0x0204
	wmRButtonUp           = 0x0205
	wmMButtonDown         = 0x0207
	wmMButtonUp           = 0x0208
	wmMouseWheel          = 0x020A
	wmMouseHWheel         = 0x020E
	wmCaptureChanged      = 0x0215
	wmEnterSizeMove       = 0x0231
	wmExitSizeMove        = 0x0232
	wmMouseLeave          = 0x02A3
	wmDPIChanged          = 0x02E0
	wmApp                 = 0x8000
	wmKiteWake            = wmApp + 1

	mouseBitLeft   uint8 = 1 << 0
	mouseBitMiddle uint8 = 1 << 1
	mouseBitRight  uint8 = 1 << 2
)

// Win32 ABI structures matching LLP64 on windows/amd64 and windows/arm64.
type rect struct {
	left, top, right, bottom int32
}

type point struct {
	x, y int32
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
	nextPendingID  atomic.Uintptr
)

// Window implements contract.Window backed by a native Win32 HWND.
type Window struct {
	hwnd      uintptr
	style     uint32
	exStyle   uint32
	minWidth  float32
	minHeight float32

	sizeMu   sync.RWMutex
	logicalW float32
	logicalH float32
	scale    float32
	dpi      uint32

	scheme      atomic.Uint32
	wakePending atomic.Bool
	running     atomic.Bool
	closed      atomic.Bool
	destroyed   atomic.Bool

	handler          contract.Handler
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
}

var (
	_ contract.Window    = (*Window)(nil)
	_ contract.IMETarget = (*Window)(nil)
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

	winStyle, winExStyle := windowStyles(opts.Frameless, opts.Resizable)
	w := &Window{
		style:     winStyle,
		exStyle:   winExStyle,
		minWidth:  opts.MinWidth,
		minHeight: opts.MinHeight,
		logicalW:  opts.Width,
		logicalH:  opts.Height,
		scale:     1.0,
		dpi:       96,
		hcursor:   loadStandardCursor(idcArrow),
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

	dpi := getWindowDPI(hwnd)
	scale := dpiToScale(dpi)
	physW := max(int32(1), logicalToPhysical(opts.Width, scale))
	physH := max(int32(1), logicalToPhysical(opts.Height, scale))

	rc := rect{right: physW, bottom: physH}
	adjustWindowRectForDPI(&rc, winStyle, winExStyle, dpi)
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

	scheme := readColorScheme()
	w.scheme.Store(uint32(scheme))
	applyDarkTitleBar(hwnd, scheme == event.ColorSchemeDark)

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
	_, _, _ = procShowWindow.Call(w.hwnd, swShow)
	_, _, _ = procUpdateWindow.Call(w.hwnd)
	w.notifyResize()
	w.needFrame = true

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

func (w *Window) renderFrame() {
	if w.handler.OnFrame != nil && !w.closed.Load() {
		w.handler.OnFrame()
	}
}

func lookupWindow(hwnd uintptr) *Window {
	windowMu.RLock()
	w := windowMap[hwnd]
	windowMu.RUnlock()
	return w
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
				adjustWindowRectForDPI(&rc, w.style, w.exStyle, dpi)
				if w.minWidth > 0 {
					mmi.ptMinTrackSize.x = rc.right - rc.left
				}
				if w.minHeight > 0 {
					mmi.ptMinTrackSize.y = rc.bottom - rc.top
				}
				return 0
			}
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

	case wmSettingChange:
		scheme := readColorScheme()
		if scheme != w.ColorScheme() {
			w.scheme.Store(uint32(scheme))
			applyDarkTitleBar(hwnd, scheme == event.ColorSchemeDark)
			w.emit(&internalevent.RawColorScheme{Scheme: scheme})
			w.needFrame = true
		}
		return 0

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
		return 0

	case wmKillFocus:
		w.surrogate.reset()
		w.pressedButtons = 0
		w.emit(&internalevent.RawFocusOut{})
		return 0

	case wmClose:
		if w.handler.OnCloseRequested != nil && !w.handler.OnCloseRequested() {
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

func adjustWindowRectForDPI(rc *rect, winStyle, winExStyle, dpi uint32) {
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
