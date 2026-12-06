//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
	"github.com/masterkeysrd/kite/internal/linux/wake"
	"github.com/masterkeysrd/kite/internal/linux/xkb"
	"golang.org/x/sys/unix"
)

// X11 event type constants.
const (
	evKeyPress        = 2
	evKeyRelease      = 3
	evButtonPress     = 4
	evButtonRelease   = 5
	evMotionNotify    = 6
	evEnterNotify     = 7
	evLeaveNotify     = 8
	evFocusIn         = 9
	evFocusOut        = 10
	evExpose          = 12
	evConfigureNotify = 22
	evClientMessage   = 33
)

// X11 event mask bits.
const (
	keyPressMask        = 1 << 0
	keyReleaseMask      = 1 << 1
	buttonPressMask     = 1 << 2
	buttonReleaseMask   = 1 << 3
	enterWindowMask     = 1 << 4
	leaveWindowMask     = 1 << 5
	pointerMotionMask   = 1 << 6
	exposureMask        = 1 << 15
	structureNotifyMask = 1 << 17
	focusChangeMask     = 1 << 21
)

// X11 property & size-hints constants.
const (
	propModeReplace   = 0
	xaAtom            = 4
	sizeHintPMinSize  = 1 << 4
	sizeHintPMaxSize  = 1 << 5
	mwmHintsDecor     = 1 << 1
	focusNotifyGrab   = 1
	focusNotifyUngrab = 2
)

// XEvent ABI layouts for 64-bit Linux (LP64).
type xEvent [24]int64

func (e *xEvent) typ() int32 {
	return *(*int32)(unsafe.Pointer(e))
}

type xKeyEvent struct {
	Type       int32
	_          int32
	Serial     uint64
	SendEvent  int32
	_          int32
	Display    uintptr
	Window     uintptr
	Root       uintptr
	Subwindow  uintptr
	Time       uint64
	X, Y       int32
	XRoot      int32
	YRoot      int32
	State      uint32
	Keycode    uint32
	SameScreen int32
	_          int32
}

type xButtonEvent struct {
	Type       int32
	_          int32
	Serial     uint64
	SendEvent  int32
	_          int32
	Display    uintptr
	Window     uintptr
	Root       uintptr
	Subwindow  uintptr
	Time       uint64
	X, Y       int32
	XRoot      int32
	YRoot      int32
	State      uint32
	Button     uint32
	SameScreen int32
	_          int32
}

type xMotionEvent struct {
	Type       int32
	_          int32
	Serial     uint64
	SendEvent  int32
	_          int32
	Display    uintptr
	Window     uintptr
	Root       uintptr
	Subwindow  uintptr
	Time       uint64
	X, Y       int32
	XRoot      int32
	YRoot      int32
	State      uint32
	IsHint     byte
	_          [3]byte
	SameScreen int32
	_          int32
}

type xConfigureEvent struct {
	Type             int32
	_                int32
	Serial           uint64
	SendEvent        int32
	_                int32
	Display          uintptr
	Event            uintptr
	Window           uintptr
	X, Y             int32
	Width, Height    int32
	BorderWidth      int32
	_                int32
	Above            uintptr
	OverrideRedirect int32
	_                int32
}

type xClientMessageEvent struct {
	Type        int32
	_           int32
	Serial      uint64
	SendEvent   int32
	_           int32
	Display     uintptr
	Window      uintptr
	MessageType uintptr
	Format      int32
	_           int32
	Data        [5]uint64
}

type xFocusChangeEvent struct {
	Type      int32
	_         int32
	Serial    uint64
	SendEvent int32
	_         int32
	Display   uintptr
	Window    uintptr
	Mode      int32
	Detail    int32
}

type xSizeHints struct {
	Flags                  int64
	X, Y                   int32
	Width, Height          int32
	MinWidth, MinHeight    int32
	MaxWidth, MaxHeight    int32
	WidthInc, HeightInc    int32
	MinAspectX, MinAspectY int32
	MaxAspectX, MaxAspectY int32
	BaseWidth, BaseHeight  int32
	WinGravity             int32
	_                      int32
}

type motifWMHints struct {
	Flags       uint64
	Functions   uint64
	Decorations uint64
	InputMode   int64
	Status      uint64
}

var xlib struct {
	once sync.Once
	err  error

	initThreads           func() int32
	openDisplay           func(name *byte) uintptr
	closeDisplay          func(dpy uintptr) int32
	defaultScreen         func(dpy uintptr) int32
	rootWindow            func(dpy uintptr, screen int32) uintptr
	createSimpleWindow    func(dpy, parent uintptr, x, y int32, w, h, borderW uint32, border, bg uint64) uintptr
	selectInput           func(dpy, w uintptr, mask int64) int32
	internAtom            func(dpy uintptr, name *byte, onlyIfExists int32) uintptr
	setWMProtocols        func(dpy, w uintptr, protocols *uintptr, count int32) int32
	changeProperty        func(dpy, w, property, typ uintptr, format, mode int32, data unsafe.Pointer, nelements int32) int32
	storeName             func(dpy, w uintptr, name *byte) int32
	setWMNormalHints      func(dpy, w uintptr, hints *xSizeHints)
	mapWindow             func(dpy, w uintptr) int32
	flush                 func(dpy uintptr) int32
	pending               func(dpy uintptr) int32
	nextEvent             func(dpy uintptr, ev *xEvent) int32
	connectionNumber      func(dpy uintptr) int32
	destroyWindow         func(dpy, w uintptr) int32
	resourceManagerString func(dpy uintptr) *byte
	defineCursor          func(dpy, w, cursor uintptr) int32
	undefineCursor        func(dpy, w uintptr) int32
	freeCursor            func(dpy, cursor uintptr) int32
	lookupKeysym          func(ev *xKeyEvent, index int32) uint64

	cursorLoadCursor func(dpy uintptr, name *byte) uintptr
}

func initX11() error {
	xlib.once.Do(func() {
		var handle uintptr
		var err error
		for _, name := range []string{"libX11.so.6", "libX11.so"} {
			handle, err = purego.Dlopen(name, purego.RTLD_LAZY|purego.RTLD_LOCAL)
			if err == nil {
				break
			}
		}
		if err != nil {
			xlib.err = fmt.Errorf("x11: libX11.so.6 unavailable: %w", err)
			return
		}
		bind := func(target any, sym string) {
			if xlib.err != nil {
				return
			}
			addr, derr := purego.Dlsym(handle, sym)
			if derr != nil || addr == 0 {
				xlib.err = fmt.Errorf("x11: symbol %s unavailable: %w", sym, derr)
				return
			}
			purego.RegisterFunc(target, addr)
		}
		bind(&xlib.initThreads, "XInitThreads")
		bind(&xlib.openDisplay, "XOpenDisplay")
		bind(&xlib.closeDisplay, "XCloseDisplay")
		bind(&xlib.defaultScreen, "XDefaultScreen")
		bind(&xlib.rootWindow, "XRootWindow")
		bind(&xlib.createSimpleWindow, "XCreateSimpleWindow")
		bind(&xlib.selectInput, "XSelectInput")
		bind(&xlib.internAtom, "XInternAtom")
		bind(&xlib.setWMProtocols, "XSetWMProtocols")
		bind(&xlib.changeProperty, "XChangeProperty")
		bind(&xlib.storeName, "XStoreName")
		bind(&xlib.setWMNormalHints, "XSetWMNormalHints")
		bind(&xlib.mapWindow, "XMapWindow")
		bind(&xlib.flush, "XFlush")
		bind(&xlib.pending, "XPending")
		bind(&xlib.nextEvent, "XNextEvent")
		bind(&xlib.connectionNumber, "XConnectionNumber")
		bind(&xlib.destroyWindow, "XDestroyWindow")
		bind(&xlib.resourceManagerString, "XResourceManagerString")
		bind(&xlib.defineCursor, "XDefineCursor")
		bind(&xlib.undefineCursor, "XUndefineCursor")
		bind(&xlib.freeCursor, "XFreeCursor")
		bind(&xlib.lookupKeysym, "XLookupKeysym")

		if xlib.err == nil {
			xlib.initThreads()
		}

		for _, name := range []string{"libXcursor.so.1", "libXcursor.so"} {
			if ch, cerr := purego.Dlopen(name, purego.RTLD_LAZY|purego.RTLD_LOCAL); cerr == nil {
				if addr, derr := purego.Dlsym(ch, "XcursorLibraryLoadCursor"); derr == nil && addr != 0 {
					purego.RegisterFunc(&xlib.cursorLoadCursor, addr)
				}
				break
			}
		}
	})
	return xlib.err
}

// Window implements contract.Window and X11Surface on Linux X11/Xlib.
type Window struct {
	display      uintptr
	window       uintptr
	connFD       int
	wmDelete     uintptr
	netWMName    uintptr
	utf8String   uintptr
	motifHints   uintptr
	waker        *wake.Waker
	xkb          *xkb.State
	handler      contract.Handler
	physW, physH int32
	scale        float32
	cursor       style.CursorShape
	cursorSet    bool
	cursors      map[style.CursorShape]uintptr
	colorScheme  event.ColorScheme
	closed       atomic.Bool
	mu           sync.Mutex
	running      bool
	disposed     bool
}

var _ contract.Window = (*Window)(nil)

// OpenWindow opens a native X11 window.
func OpenWindow(opts contract.WindowOptions) (contract.Window, error) {
	if err := initX11(); err != nil {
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

	dpy := xlib.openDisplay(nil)
	if dpy == 0 {
		return nil, errors.New("x11: XOpenDisplay failed")
	}

	waker, err := wake.NewWaker()
	if err != nil {
		xlib.closeDisplay(dpy)
		return nil, fmt.Errorf("x11: waker: %w", err)
	}

	rmStr := cGoString(xlib.resourceManagerString(dpy))
	scale := parseScale(rmStr, os.Getenv("GDK_SCALE"), os.Getenv("QT_SCALE_FACTOR"))
	physW := logicalToPhysical(opts.Width, scale)
	physH := logicalToPhysical(opts.Height, scale)

	screen := xlib.defaultScreen(dpy)
	root := xlib.rootWindow(dpy, screen)
	win := xlib.createSimpleWindow(dpy, root, 0, 0, uint32(physW), uint32(physH), 0, 0, 0)
	if win == 0 {
		_ = waker.Close()
		xlib.closeDisplay(dpy)
		return nil, errors.New("x11: XCreateSimpleWindow failed")
	}

	w := &Window{
		display:     dpy,
		window:      win,
		connFD:      int(xlib.connectionNumber(dpy)),
		waker:       waker,
		physW:       physW,
		physH:       physH,
		scale:       scale,
		cursors:     make(map[style.CursorShape]uintptr),
		colorScheme: detectColorScheme(),
	}
	if xkbState, xerr := xkb.NewDefaultState(); xerr == nil {
		w.xkb = xkbState
	}

	w.wmDelete = internAtom(dpy, "WM_DELETE_WINDOW", 0)
	w.netWMName = internAtom(dpy, "_NET_WM_NAME", 0)
	w.utf8String = internAtom(dpy, "UTF8_STRING", 0)
	w.motifHints = internAtom(dpy, "_MOTIF_WM_HINTS", 0)

	if w.wmDelete != 0 {
		protocols := [1]uintptr{w.wmDelete}
		xlib.setWMProtocols(dpy, win, &protocols[0], 1)
	}

	if opts.Frameless && w.motifHints != 0 {
		hints := motifWMHints{
			Flags:       mwmHintsDecor,
			Decorations: 0,
		}
		xlib.changeProperty(dpy, win, w.motifHints, w.motifHints, 32, propModeReplace, unsafe.Pointer(&hints), 5)
		runtime.KeepAlive(hints)
	}

	var sizeHints xSizeHints
	if !opts.Resizable {
		sizeHints.Flags |= sizeHintPMinSize | sizeHintPMaxSize
		sizeHints.MinWidth, sizeHints.MinHeight = physW, physH
		sizeHints.MaxWidth, sizeHints.MaxHeight = physW, physH
	} else if opts.MinWidth > 0 || opts.MinHeight > 0 {
		sizeHints.Flags |= sizeHintPMinSize
		if opts.MinWidth > 0 {
			sizeHints.MinWidth = logicalToPhysical(opts.MinWidth, scale)
		}
		if opts.MinHeight > 0 {
			sizeHints.MinHeight = logicalToPhysical(opts.MinHeight, scale)
		}
	}
	if sizeHints.Flags != 0 {
		xlib.setWMNormalHints(dpy, win, &sizeHints)
	}

	mask := int64(keyPressMask | keyReleaseMask | buttonPressMask | buttonReleaseMask |
		enterWindowMask | leaveWindowMask | pointerMotionMask | exposureMask |
		structureNotifyMask | focusChangeMask)
	xlib.selectInput(dpy, win, mask)
	w.SetTitle(opts.Title)
	xlib.flush(dpy)
	return w, nil
}

// SurfaceHandle returns the X11 Window XID.
func (w *Window) SurfaceHandle() uintptr {
	return w.window
}

// X11Surface returns the X11 Display pointer and Window XID for Vulkan presentation.
func (w *Window) X11Surface() (display, window uintptr) {
	return w.display, w.window
}

// Size returns the logical width, logical height, and HiDPI scale factor.
func (w *Window) Size() (width, height, scaleFactor float32) {
	return scaleToLogical(w.physW, w.scale), scaleToLogical(w.physH, w.scale), w.scale
}

// SetTitle sets the X11 window title (both WM_NAME and _NET_WM_NAME UTF-8).
func (w *Window) SetTitle(title string) {
	if w.display == 0 || w.window == 0 || w.closed.Load() {
		return
	}
	buf := cString(title)
	xlib.storeName(w.display, w.window, &buf[0])
	if w.netWMName != 0 && w.utf8String != 0 {
		var ptr unsafe.Pointer
		if len(title) > 0 {
			ptr = unsafe.Pointer(&buf[0])
		}
		xlib.changeProperty(w.display, w.window, w.netWMName, w.utf8String, 8, propModeReplace, ptr, int32(len(title)))
	}
	runtime.KeepAlive(buf)
}

// SetCursor applies the given cursor shape via libXcursor if available.
func (w *Window) SetCursor(shape style.CursorShape) {
	if w.display == 0 || w.window == 0 || w.closed.Load() {
		return
	}
	if w.cursorSet && w.cursor == shape {
		return
	}
	w.cursor = shape
	w.cursorSet = true

	if xlib.cursorLoadCursor == nil {
		return
	}
	cur, ok := w.cursors[shape]
	if !ok {
		for _, name := range cursorFallbacks(shape) {
			cname := cString(name)
			cur = xlib.cursorLoadCursor(w.display, &cname[0])
			runtime.KeepAlive(cname)
			if cur != 0 {
				break
			}
		}
		w.cursors[shape] = cur
	}
	if cur != 0 {
		xlib.defineCursor(w.display, w.window, cur)
	} else {
		xlib.undefineCursor(w.display, w.window)
	}
}

func detectColorScheme() event.ColorScheme {
	gtkTheme := os.Getenv("GTK_THEME")
	gtkLower := strings.ToLower(gtkTheme)
	var gsettingsOut string
	if !strings.Contains(gtkLower, "dark") && !strings.Contains(gtkLower, "light") {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.desktop.interface", "color-scheme").Output(); err == nil {
			gsettingsOut = string(out)
		}
	}
	return parseColorSchemeOutput(gsettingsOut, gtkTheme, os.Getenv("XDG_CURRENT_DESKTOP"))
}

// ColorScheme reports the preferred light or dark color scheme from desktop hints.
func (w *Window) ColorScheme() event.ColorScheme {
	if w.colorScheme != event.ColorSchemeUnknown {
		return w.colorScheme
	}
	return parseColorScheme(os.Getenv("GTK_THEME"), os.Getenv("XDG_CURRENT_DESKTOP"))
}

// Wake wakes the event loop from any goroutine.
func (w *Window) Wake() {
	if w.closed.Load() || w.waker == nil {
		return
	}
	w.waker.Wake()
}

// Close closes the window and wakes the event loop.
func (w *Window) Close() {
	w.closed.Store(true)
	w.mu.Lock()
	waker := w.waker
	shouldDispose := !w.running && !w.disposed
	if shouldDispose {
		w.disposed = true
	}
	w.mu.Unlock()
	if waker != nil {
		waker.Wake()
	}
	if shouldDispose {
		w.dispose()
	}
}

func (w *Window) dispose() {
	if w.display != 0 {
		for _, cur := range w.cursors {
			if cur != 0 {
				xlib.freeCursor(w.display, cur)
			}
		}
		w.cursors = nil
		if w.window != 0 {
			xlib.destroyWindow(w.display, w.window)
			w.window = 0
		}
		xlib.closeDisplay(w.display)
		w.display = 0
	}
	if w.xkb != nil {
		w.xkb.Close()
		w.xkb = nil
	}
	if w.waker != nil {
		_ = w.waker.Close()
		w.waker = nil
	}
}

// Run maps the X11 window and runs the event and frame loop until Close is called.
func (w *Window) Run(handler contract.Handler) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w.mu.Lock()
	if w.closed.Load() || w.running || w.disposed {
		w.mu.Unlock()
		return errors.New("x11: window is closed or running")
	}
	w.running = true
	w.mu.Unlock()
	w.handler = handler
	defer func() {
		w.mu.Lock()
		w.running = false
		w.mu.Unlock()
	}()

	xlib.mapWindow(w.display, w.window)
	xlib.flush(w.display)

	if w.handler.OnResize != nil {
		width, height, scale := w.Size()
		w.handler.OnResize(width, height, scale)
	}
	needFrame := true

	for !w.closed.Load() {
		for !w.closed.Load() && xlib.pending(w.display) > 0 {
			var ev xEvent
			xlib.nextEvent(w.display, &ev)
			w.handleEvent(&ev, &needFrame)
		}
		if w.closed.Load() {
			break
		}
		if needFrame || w.waker.Pending() {
			w.waker.Drain()
			needFrame = false
			if w.handler.OnFrame != nil {
				start := time.Now()
				w.handler.OnFrame()
				xlib.flush(w.display)
				if w.waker.Pending() {
					time.Sleep(time.Until(start.Add(time.Second / 120)))
				}
			}
			continue
		}
		xlib.flush(w.display)
		if xlib.pending(w.display) > 0 || w.waker.Pending() {
			continue
		}
		fds := []unix.PollFd{
			{Fd: int32(w.connFD), Events: unix.POLLIN},
			{Fd: int32(w.waker.FD()), Events: unix.POLLIN},
		}
		if _, err := wake.Poll(fds, -1); err != nil {
			return err
		}
		if fds[1].Revents&unix.POLLIN != 0 {
			w.waker.Drain()
			needFrame = true
		}
	}
	return nil
}

func (w *Window) handleEvent(ev *xEvent, needFrame *bool) {
	switch ev.typ() {
	case evExpose:
		*needFrame = true
	case evConfigureNotify:
		ce := (*xConfigureEvent)(unsafe.Pointer(ev))
		if ce.Width > 0 && ce.Height > 0 && (ce.Width != w.physW || ce.Height != w.physH) {
			w.physW, w.physH = ce.Width, ce.Height
			if w.handler.OnResize != nil {
				width, height, scale := w.Size()
				w.handler.OnResize(width, height, scale)
			}
			*needFrame = true
		}
	case evClientMessage:
		cm := (*xClientMessageEvent)(unsafe.Pointer(ev))
		if w.wmDelete != 0 && uintptr(cm.Data[0]) == w.wmDelete {
			if w.handler.OnCloseRequested == nil || w.handler.OnCloseRequested() {
				w.closed.Store(true)
			}
		}
	case evFocusIn:
		fe := (*xFocusChangeEvent)(unsafe.Pointer(ev))
		if fe.Mode != focusNotifyGrab && fe.Mode != focusNotifyUngrab {
			w.emit(&internalevent.RawFocusIn{})
		}
	case evFocusOut:
		fe := (*xFocusChangeEvent)(unsafe.Pointer(ev))
		if fe.Mode != focusNotifyGrab && fe.Mode != focusNotifyUngrab {
			w.emit(&internalevent.RawFocusOut{})
		}
	case evButtonPress:
		be := (*xButtonEvent)(unsafe.Pointer(ev))
		if raw := translateButton(be.X, be.Y, be.Button, be.State, false, w.scale); raw != nil {
			w.emit(raw)
		}
	case evButtonRelease:
		be := (*xButtonEvent)(unsafe.Pointer(ev))
		if raw := translateButton(be.X, be.Y, be.Button, be.State, true, w.scale); raw != nil {
			w.emit(raw)
		}
	case evMotionNotify, evEnterNotify, evLeaveNotify:
		me := (*xMotionEvent)(unsafe.Pointer(ev))
		w.emit(translateMotion(me.X, me.Y, me.State, w.scale))
	case evKeyPress:
		ke := (*xKeyEvent)(unsafe.Pointer(ev))
		w.emit(&internalevent.RawKey{Key: w.translateKeyEvent(ke), Up: false})
	case evKeyRelease:
		ke := (*xKeyEvent)(unsafe.Pointer(ev))
		w.emit(&internalevent.RawKey{Key: w.translateKeyEvent(ke), Up: true})
	}
}

func (w *Window) translateKeyEvent(ke *xKeyEvent) key.Key {
	if w.xkb != nil {
		const xkbMod2Mask = 1 << 4
		group := (ke.State >> 13) & 0x3
		w.xkb.UpdateMask(ke.State&0xff, 0, ke.State&(xkb.X11LockMask|xkbMod2Mask), group, 0, 0)
		return w.xkb.TranslateKey(ke.Keycode)
	}
	idx := int32(0)
	if ke.State&xkb.X11ShiftMask != 0 {
		idx = 1
	}
	sym := uint32(xlib.lookupKeysym(ke, idx))
	if sym == 0 && idx == 1 {
		sym = uint32(xlib.lookupKeysym(ke, 0))
	}
	return xkb.TranslateKeysym(sym, "", modifiersFromState(ke.State))
}

func (w *Window) emit(raw internalevent.RawInput) {
	if w.handler.OnInput != nil {
		w.handler.OnInput(raw)
	}
}

func internAtom(dpy uintptr, name string, onlyIfExists int32) uintptr {
	buf := cString(name)
	defer runtime.KeepAlive(buf)
	return xlib.internAtom(dpy, &buf[0], onlyIfExists)
}

func cString(s string) []byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return b
}

func cGoString(p *byte) string {
	if p == nil {
		return ""
	}
	var n int
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}
