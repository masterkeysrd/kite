//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/linux/dbusmenu"
	"github.com/masterkeysrd/kite/internal/linux/sni"
	"github.com/masterkeysrd/kite/internal/linux/wake"
	"github.com/masterkeysrd/kite/internal/linux/xkb"
	"github.com/masterkeysrd/kite/internal/xdg"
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
	evPropertyNotify  = 28
)

// X11 event mask bits (<X11/X.h>).
const (
	keyPressMask             = 1 << 0
	keyReleaseMask           = 1 << 1
	buttonPressMask          = 1 << 2
	buttonReleaseMask        = 1 << 3
	enterWindowMask          = 1 << 4
	leaveWindowMask          = 1 << 5
	pointerMotionMask        = 1 << 6
	exposureMask             = 1 << 15
	structureNotifyMask      = 1 << 17
	substructureNotifyMask   = 1 << 19
	substructureRedirectMask = 1 << 20
	focusChangeMask          = 1 << 21
	propertyChangeMask       = 1 << 22
)

// X11 property & size-hints constants.
const (
	propModeReplace   = 0
	xaAtom            = 4
	xaCardinal        = 6
	xaString          = 31
	mwmHintsDecor     = 1 << 1
	focusNotifyGrab   = 1
	focusNotifyUngrab = 2
)

// XEvent ABI layouts for 64-bit Linux (LP64).
type xEvent [24]int64

func (e *xEvent) typ() int32 {
	return *(*int32)(unsafe.Pointer(e))
}

// xPropertyEvent mirrors XPropertyEvent from <X11/Xlib.h> on 64-bit LP64 Linux.
type xPropertyEvent struct {
	Type      int32
	_         int32
	Serial    uint64
	SendEvent int32
	_         int32
	Display   uintptr
	Window    uintptr
	Atom      uintptr
	Time      uint64
	State     int32
	_         int32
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

type motifWMHints struct {
	Flags       uint64
	Functions   uint64
	Decorations uint64
	InputMode   int64
	Status      uint64
}

// xWMHints mirrors XWMHints from <X11/Xutil.h> on 64-bit LP64 Linux (56 bytes).
type xWMHints struct {
	Flags        int64
	Input        int32
	InitialState int32
	IconPixmap   uintptr
	IconWindow   uintptr
	IconX        int32
	IconY        int32
	IconMask     uintptr
	WindowGroup  uintptr
}

const xwmHintInput int64 = 1 << 0

// xVisualInfo mirrors XVisualInfo from <X11/Xlib.h> on 64-bit LP64 Linux (64 bytes).
type xVisualInfo struct {
	Visual       uintptr // offset 0
	VisualID     uintptr // offset 8
	Screen       int32   // offset 16
	Depth        int32   // offset 20
	Class        int32   // offset 24
	_            int32   // offset 28
	RedMask      uint64  // offset 32
	GreenMask    uint64  // offset 40
	BlueMask     uint64  // offset 48
	ColormapSize int32   // offset 56
	BitsPerRGB   int32   // offset 60
}

// xSetWindowAttributes mirrors XSetWindowAttributes from <X11/Xlib.h> on 64-bit
// LP64 Linux (112 bytes).
type xSetWindowAttributes struct {
	BackgroundPixmap   uintptr // offset 0
	BackgroundPixel    uint64  // offset 8
	BorderPixmap       uintptr // offset 16
	BorderPixel        uint64  // offset 24
	BitGravity         int32   // offset 32
	WinGravity         int32   // offset 36
	BackingStore       int32   // offset 40
	_                  int32   // offset 44
	BackingPlanes      uint64  // offset 48
	BackingPixel       uint64  // offset 56
	SaveUnder          int32   // offset 64
	_                  int32   // offset 68
	EventMask          int64   // offset 72
	DoNotPropagateMask int64   // offset 80
	OverrideRedirect   int32   // offset 88
	_                  int32   // offset 92
	Colormap           uintptr // offset 96
	Cursor             uintptr // offset 104
}

// XCreateWindow attribute mask bits and visual class constants.
const (
	cwBackPixel   uint64 = 1 << 1
	cwBorderPixel uint64 = 1 << 3
	cwColormap    uint64 = 1 << 13

	xInputOutput uint32 = 1
	xTrueColor   int32  = 4
)

var xlib struct {
	once sync.Once
	err  error
	x11Lib
	xcursorLib
}

func initX11() error {
	xlib.once.Do(func() {
		if err := xlib.x11Lib.load(); err != nil {
			xlib.err = err
			return
		}
		xlib.initThreads()
		_ = xlib.xcursorLib.load()
	})
	return xlib.err
}

// Window implements backend.Window and backend.PanelTarget on Linux X11/Xlib.
type Window struct {
	env             backend.Environment
	display         uintptr
	window          uintptr
	connFD          int
	wmDelete        uintptr
	netWMName       uintptr
	utf8String      uintptr
	motifHints      uintptr
	netWMState      uintptr
	netWMStateAtoms []uintptr
	netWMMoveResize uintptr
	netWMStateHorz  uintptr
	netWMStateVert  uintptr
	maximized       bool
	minimized       bool
	fullscreen      bool
	// netWMStateFullscreen, netWMStateAbove, netWMStateHidden and
	// netWMStateAttention are the EWMH state atoms the frame setters use;
	// netActiveWindow is the focus request message type.
	netWMStateFullscreen uintptr
	netWMStateAbove      uintptr
	netWMStateHidden     uintptr
	netWMStateAttention  uintptr
	netActiveWindow      uintptr
	// minWidth..maxHeight are the requested content size limits in logical
	// points; zero means no limit.
	minWidth, minHeight float32
	maxWidth, maxHeight float32
	// cfgX and cfgY are the position the last ConfigureNotify reported.
	cfgX, cfgY         int32
	lastRootX          int32
	lastRootY          int32
	lastX, lastY       float32
	activeButton       event.MouseButton
	waker              *wake.Waker
	xkb                *xkb.State
	app                *App
	appMenu            *dbusmenu.AppMenu
	handler            backend.Handler
	netWMWindowOpacity uintptr
	argbVisual         bool
	colormap           uintptr
	transparency       float32
	physW, physH       int32
	scale              float32
	role               backend.WindowRole
	resizable          bool
	customTitleBar     bool
	hideOnBlur         bool
	nonActivating      bool
	anchored           bool
	hasLastAnchor      bool
	lastAnchor         geom.Rect
	mapped             bool
	focused            bool
	visible            atomic.Bool
	pinned             atomic.Bool
	needFrame          atomic.Bool
	cursor             backend.Cursor
	cursorSet          bool
	cursors            map[backend.Cursor]uintptr
	theme              theme.Theme
	colorScheme        event.ColorScheme
	appMenuRegistrar   *dbusmenu.RegistrarWatcher
	capsChanged        atomic.Pointer[func()]
	// menuRegistered reports that the exported menu is registered with the
	// current Global Menu registrar. Only the window's thread touches it.
	menuRegistered bool
	closed         atomic.Bool
	// seeThrough is set while the backdrop is [theme.BackdropTransparent] on
	// a window with an ARGB visual.
	seeThrough atomic.Bool
	winID      backend.WindowID
	mu         sync.Mutex
	running    bool
	disposed   bool
}

var (
	_ backend.AppMenuHoster = (*Window)(nil)
	_ backend.Anchorer      = (*Window)(nil)
	_ backend.Themer        = (*Window)(nil)
	_ backend.Reporter      = (*Window)(nil)
	_ backend.Backdropper   = (*Window)(nil)
	_ backend.Fader         = (*Window)(nil)
	_ backend.Dragger       = (*Window)(nil)
)

var _ backend.Anchorer = (*Window)(nil)

// HasAppMenuHost reports true on KDE X11 when a Global Menu registrar is
// active on D-Bus; false on other X11 sessions without an AppMenu host.
func (w *Window) HasAppMenuHost() bool {
	return w.appMenuRegistrar.Present()
}

// OnCapsChanged registers fn to run when the Global Menu registrar appears or
// disappears, which changes [backend.CapAppMenu].
func (w *Window) OnCapsChanged(fn func()) {
	if fn == nil {
		w.capsChanged.Store(nil)
		return
	}
	w.capsChanged.Store(&fn)
}

func (w *Window) notifyCapsChanged() {
	if fn := w.capsChanged.Load(); fn != nil {
		(*fn)()
	}
}

// OpenWindow opens a native X11 window.
func CreateWindow(opts backend.WindowOptions) (*Window, error) {
	return openWindow(opts)
}

func openWindow(opts backend.WindowOptions) (*Window, error) {
	if err := initX11(); err != nil {
		return nil, err
	}

	defaults := backend.DefaultWindowOptions()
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
	scale := parseScale(rmStr, opts.Env.GDKScale, opts.Env.QTScaleFactor)
	physW := logicalToPhysical(opts.Width, scale)
	physH := logicalToPhysical(opts.Height, scale)

	screen := xlib.defaultScreen(dpy)
	root := xlib.rootWindow(dpy, screen)
	var win uintptr
	var argbVisual bool
	var colormap uintptr
	if opts.Backdrop == theme.BackdropTransparent {
		var vinfo xVisualInfo
		if xlib.matchVisualInfo(dpy, screen, 32, xTrueColor, &vinfo) != 0 && vinfo.Visual != 0 {
			cmap := xlib.createColormap(dpy, root, vinfo.Visual, 0 /* AllocNone */)
			attrs := xSetWindowAttributes{
				BackgroundPixel: 0,
				BorderPixel:     0,
				Colormap:        cmap,
			}
			if w := xlib.createWindow(dpy, root, 0, 0, uint32(physW), uint32(physH), 0, 32, xInputOutput, vinfo.Visual,
				cwBackPixel|cwBorderPixel|cwColormap, &attrs); w != 0 {
				win = w
				argbVisual = true
				colormap = cmap
			} else if cmap != 0 {
				xlib.freeColormap(dpy, cmap)
			}
		}
	}
	if win == 0 {
		win = xlib.createSimpleWindow(dpy, root, 0, 0, uint32(physW), uint32(physH), 0, 0, 0)
	}
	if win == 0 {
		_ = waker.Close()
		xlib.closeDisplay(dpy)
		return nil, errors.New("x11: XCreateWindow failed")
	}

	initialTheme := xdg.DetectTheme(xdgEnv(opts.Env)).WithPreference(opts.ColorSchemePreference)
	initialTheme.ReducedTransparency = xdg.DetectReducedTransparency()
	initialTransparency := backend.ClampTransparency(opts.Transparency)
	w := &Window{
		winID:          backend.NewWindowID(),
		display:        dpy,
		window:         win,
		connFD:         int(xlib.connectionNumber(dpy)),
		waker:          waker,
		argbVisual:     argbVisual,
		colormap:       colormap,
		transparency:   initialTransparency,
		physW:          physW,
		physH:          physH,
		scale:          scale,
		role:           opts.Role,
		resizable:      opts.Resizable,
		customTitleBar: opts.TitleBarStyle == backend.TitleBarCustom && !opts.Frameless && opts.Role != backend.WindowRolePanel,
		hideOnBlur:     opts.HideOnBlur,
		nonActivating:  opts.NonActivating,
		env:            opts.Env,
		cursors:        make(map[backend.Cursor]uintptr),
		theme:          initialTheme,
		colorScheme:    initialTheme.Scheme,
	}
	if opts.Role != backend.WindowRolePanel && xdg.IsKDE(opts.Env.XDGCurrentDesktop) {
		w.appMenuRegistrar, _ = dbusmenu.WatchAppMenuRegistrar(func(bool) { w.notifyCapsChanged() })
	}
	w.visible.Store(false)
	w.seeThrough.Store(argbVisual)
	if xkbState, xerr := xkb.NewDefaultState(); xerr == nil {
		w.xkb = xkbState
	}

	w.wmDelete = internAtom(dpy, "WM_DELETE_WINDOW", 0)
	w.netWMName = internAtom(dpy, "_NET_WM_NAME", 0)
	w.utf8String = internAtom(dpy, "UTF8_STRING", 0)
	w.motifHints = internAtom(dpy, "_MOTIF_WM_HINTS", 0)
	w.netWMWindowOpacity = internAtom(dpy, "_NET_WM_WINDOW_OPACITY", 0)
	if initialTransparency > 0 {
		w.SetTransparency(initialTransparency)
	}

	if w.wmDelete != 0 {
		protocols := [1]uintptr{w.wmDelete}
		xlib.setWMProtocols(dpy, win, &protocols[0], 1)
	}

	cfg := resolveWindowConfig(opts)
	if cfg.frameless && w.motifHints != 0 {
		hints := motifWMHints{
			Flags:       mwmHintsDecor,
			Decorations: 0,
		}
		xlib.changeProperty(dpy, win, w.motifHints, w.motifHints, 32, propModeReplace, unsafe.Pointer(&hints), 5)
		runtime.KeepAlive(hints)
	}
	w.netWMState = internAtom(dpy, "_NET_WM_STATE", 0)
	w.netWMMoveResize = internAtom(dpy, "_NET_WM_MOVERESIZE", 0)
	w.netWMStateHorz = internAtom(dpy, "_NET_WM_STATE_MAXIMIZED_HORZ", 0)
	w.netWMStateVert = internAtom(dpy, "_NET_WM_STATE_MAXIMIZED_VERT", 0)
	w.netWMStateFullscreen = internAtom(dpy, "_NET_WM_STATE_FULLSCREEN", 0)
	w.netWMStateAbove = internAtom(dpy, "_NET_WM_STATE_ABOVE", 0)
	w.netWMStateHidden = internAtom(dpy, "_NET_WM_STATE_HIDDEN", 0)
	w.netWMStateAttention = internAtom(dpy, "_NET_WM_STATE_DEMANDS_ATTENTION", 0)
	w.netActiveWindow = internAtom(dpy, "_NET_ACTIVE_WINDOW", 0)

	if names := netWMStateAtomNames(cfg); len(names) > 0 {
		for _, name := range names {
			if atom := internAtom(dpy, name, 0); atom != 0 {
				w.netWMStateAtoms = append(w.netWMStateAtoms, atom)
			}
		}
		w.applyNetWMState()
	}

	w.minWidth, w.minHeight = opts.MinWidth, opts.MinHeight
	w.applySizeHints()

	mask := int64(keyPressMask | keyReleaseMask | buttonPressMask | buttonReleaseMask |
		enterWindowMask | leaveWindowMask | pointerMotionMask | exposureMask |
		structureNotifyMask | focusChangeMask | propertyChangeMask)
	xlib.selectInput(dpy, win, mask)
	if opts.NonActivating {
		w.applyNonActivatingHints()
	}
	w.SetTitle(opts.Title)
	if opts.AppMenu != nil && !opts.AppMenu.IsEmpty() {
		w.SetAppMenu(*opts.AppMenu)
	}
	xlib.flush(dpy)
	return w, nil
}

func (w *Window) applyNetWMState() {
	if w.display == 0 || w.window == 0 || w.netWMState == 0 || len(w.netWMStateAtoms) == 0 {
		return
	}
	xlib.changeProperty(
		w.display,
		w.window,
		w.netWMState,
		xaAtom,
		32,
		propModeReplace,
		unsafe.Pointer(&w.netWMStateAtoms[0]),
		int32(len(w.netWMStateAtoms)),
	)
	runtime.KeepAlive(w.netWMStateAtoms)
}

// applyNonActivatingHints configures a floating menu popup so mapping it never
// steals input focus or EWMH active-window status from the parent window:
//   - WM_HINTS input=False tells ICCCM window managers not to focus this window.
//   - _NET_WM_WINDOW_TYPE=_NET_WM_WINDOW_TYPE_POPUP_MENU tells EWMH compositors
//     (Mutter, KWin, Xfwm4, etc.) to treat the window as a non-activating menu.
func (w *Window) applyNonActivatingHints() {
	if w.display == 0 || w.window == 0 {
		return
	}
	if xlib.setWMHints != nil {
		hints := xWMHints{
			Flags: xwmHintInput,
			Input: 0,
		}
		xlib.setWMHints(w.display, w.window, &hints)
		runtime.KeepAlive(hints)
	}
	winTypeProp := internAtom(w.display, "_NET_WM_WINDOW_TYPE", 0)
	popupType := internAtom(w.display, "_NET_WM_WINDOW_TYPE_POPUP_MENU", 0)
	if winTypeProp != 0 && popupType != 0 {
		atoms := [1]uintptr{popupType}
		xlib.changeProperty(
			w.display,
			w.window,
			winTypeProp,
			xaAtom,
			32,
			propModeReplace,
			unsafe.Pointer(&atoms[0]),
			1,
		)
		runtime.KeepAlive(atoms)
	}
}

// NativeSurface returns the window's XID and its Xlib display.
func (w *Window) NativeSurface() handle.Surface {
	return handle.Xlib{Display: w.display, Window: w.window}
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

// SetAppMenu exports the window's application menu over com.canonical.dbusmenu and
// sets _KDE_NET_WM_APPMENU_* properties (plus com.canonical.AppMenu.Registrar)
// for KDE Plasma Global Menu / KWin titlebar Application Menu support.
func (w *Window) SetAppMenu(m menu.Menu) {
	if w.closed.Load() || w.role == backend.WindowRolePanel || w.display == 0 || w.window == 0 {
		return
	}
	svcAtom := internAtom(w.display, "_KDE_NET_WM_APPMENU_SERVICE_NAME", 0)
	pathAtom := internAtom(w.display, "_KDE_NET_WM_APPMENU_OBJECT_PATH", 0)

	if m.IsEmpty() {
		if xlib.deleteProperty != nil {
			if svcAtom != 0 {
				xlib.deleteProperty(w.display, w.window, svcAtom)
			}
			if pathAtom != 0 {
				xlib.deleteProperty(w.display, w.window, pathAtom)
			}
		}
		if w.appMenu != nil {
			am := w.appMenu
			w.appMenu = nil
			xid := uint32(w.window)
			go func() {
				am.UnregisterX11Window(xid)
				_ = am.Close()
			}()
		}
		xlib.flush(w.display)
		return
	}

	if w.appMenu == nil {
		am, err := dbusmenu.NewAppMenu(xdgEnv(w.env))
		if err != nil {
			return
		}
		if w.app != nil {
			am.SetDispatcher(w.app.post)
		}
		w.appMenu = am

		svcBytes := []byte(am.ServiceName())
		pathBytes := []byte(string(am.ObjectPath()))
		if svcAtom != 0 && len(svcBytes) > 0 {
			xlib.changeProperty(w.display, w.window, svcAtom, xaString, 8, propModeReplace, unsafe.Pointer(&svcBytes[0]), int32(len(svcBytes)))
			runtime.KeepAlive(svcBytes)
		}
		if pathAtom != 0 && len(pathBytes) > 0 {
			xlib.changeProperty(w.display, w.window, pathAtom, xaString, 8, propModeReplace, unsafe.Pointer(&pathBytes[0]), int32(len(pathBytes)))
			runtime.KeepAlive(pathBytes)
		}
		xlib.flush(w.display)
		w.menuRegistered = w.HasAppMenuHost()
		go am.RegisterX11Window(uint32(w.window))
	} else if present := w.HasAppMenuHost(); present && !w.menuRegistered {
		w.menuRegistered = true
		go w.appMenu.RegisterX11Window(uint32(w.window))
	} else if !present {
		w.menuRegistered = false
	}
	w.appMenu.SetMenu(m)
}

// SetCursor applies the given cursor shape via libXcursor if available.
func (w *Window) SetCursor(shape backend.Cursor) {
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

// ColorScheme reports the preferred light or dark color scheme from desktop hints.
func (w *Window) ColorScheme() event.ColorScheme {
	w.mu.Lock()
	s := w.colorScheme
	w.mu.Unlock()
	if s != event.ColorSchemeUnknown {
		return s
	}
	return parseColorScheme(w.env.GTKTheme, w.env.XDGCurrentDesktop)
}

// Theme reports the host OS theme snapshot combined with the active color-scheme preference.
func (w *Window) Theme() theme.Theme {
	w.mu.Lock()
	t := w.theme
	w.mu.Unlock()
	if t.SystemScheme == theme.SchemeUnknown && t.Scheme == theme.SchemeUnknown {
		t.SystemScheme = w.ColorScheme()
		t = t.Normalized()
	}
	return t
}

// SetColorSchemePreference updates the app-level light/dark override.
func (w *Window) SetColorSchemePreference(pref theme.Preference) {
	w.mu.Lock()
	w.theme = w.theme.WithPreference(pref)
	w.colorScheme = w.theme.Scheme
	w.mu.Unlock()
}

// BackdropActive reports whether the window is see-through: only
// [theme.BackdropTransparent] on a window created with a 32-bit ARGB visual.
// X11 has no material backdrops.
func (w *Window) BackdropActive() bool {
	return w.seeThrough.Load()
}

// SetBackdrop reports whether the window is see-through afterwards. Only
// [theme.BackdropTransparent] can be, and only when the window was created with
// an ARGB visual (it needs a compositing manager to show the desktop);
// otherwise the window stays opaque.
func (w *Window) SetBackdrop(b theme.Backdrop) bool {
	active := b == theme.BackdropTransparent && w.argbVisual
	w.seeThrough.Store(active)
	return active
}

// SetTransparency fades the whole window via the EWMH _NET_WM_WINDOW_OPACITY
// window property. It returns true when the window manager applied the fade
// natively, or false when the property atom is unavailable (the engine then
// fades the content through a root layer).
func (w *Window) SetTransparency(transparency float32) bool {
	transparency = backend.ClampTransparency(transparency)
	w.mu.Lock()
	w.transparency = transparency
	dpy := w.display
	win := w.window
	atom := w.netWMWindowOpacity
	w.mu.Unlock()
	if w.closed.Load() || dpy == 0 || win == 0 || atom == 0 {
		return false
	}
	if transparency <= 0 {
		xlib.deleteProperty(dpy, win, atom)
		xlib.flush(dpy)
		return true
	}
	val := uint64(opacityToX11Cardinal(1 - transparency))
	xlib.changeProperty(dpy, win, atom, xaCardinal, 32, propModeReplace, unsafe.Pointer(&val), 1)
	runtime.KeepAlive(val)
	xlib.flush(dpy)
	return true
}

// Transparency reports the current whole-window transparency in [0, 1].
func (w *Window) Transparency() float32 {
	w.mu.Lock()
	t := w.transparency
	w.mu.Unlock()
	return t
}

// StartDrag sends an EWMH _NET_WM_MOVERESIZE move client message to the root
// window so the window manager drives the window move.
func (w *Window) StartDrag() {
	if w.closed.Load() || w.display == 0 || w.window == 0 || w.netWMMoveResize == 0 {
		return
	}
	root := xlib.rootWindow(w.display, xlib.defaultScreen(w.display))
	msg := buildMoveResizeMessage(w.window, w.netWMMoveResize, netWMMoveResizeMove, w.lastRootX, w.lastRootY, 1)
	var ev xEvent
	*(*xClientMessageEvent)(unsafe.Pointer(&ev)) = msg
	w.releaseActiveButton()
	xlib.ungrabPointer(w.display, 0)
	xlib.sendEvent(w.display, root, 0, int64(substructureRedirectMask|substructureNotifyMask), &ev)
	xlib.flush(w.display)
}

// StartResize sends an EWMH _NET_WM_MOVERESIZE resize client message for the
// given edge to the root window so the window manager drives the resize.
func (w *Window) StartResize(edge backend.ResizeEdge) {
	if w.closed.Load() || w.display == 0 || w.window == 0 || w.netWMMoveResize == 0 {
		return
	}
	dir, ok := x11MoveResizeDirection(edge)
	if !ok {
		return
	}
	root := xlib.rootWindow(w.display, xlib.defaultScreen(w.display))
	msg := buildMoveResizeMessage(w.window, w.netWMMoveResize, dir, w.lastRootX, w.lastRootY, 1)
	var ev xEvent
	*(*xClientMessageEvent)(unsafe.Pointer(&ev)) = msg
	w.releaseActiveButton()
	xlib.ungrabPointer(w.display, 0)
	xlib.sendEvent(w.display, root, 0, int64(substructureRedirectMask|substructureNotifyMask), &ev)
	xlib.flush(w.display)
}

// Minimize iconifies the window via XIconifyWindow.
func (w *Window) Minimize() {
	if w.closed.Load() || w.display == 0 || w.window == 0 {
		return
	}
	xlib.iconifyWindow(w.display, w.window, xlib.defaultScreen(w.display))
	xlib.flush(w.display)
}

// ToggleMaximize sends an EWMH _NET_WM_STATE client message to the root window
// toggling the maximized horizontal and vertical states.
func (w *Window) ToggleMaximize() {
	if w.closed.Load() || w.display == 0 || w.window == 0 || w.netWMState == 0 || w.netWMStateHorz == 0 || w.netWMStateVert == 0 {
		return
	}
	root := xlib.rootWindow(w.display, xlib.defaultScreen(w.display))
	msg := buildToggleMaximizeMessage(w.window, w.netWMState, w.netWMStateHorz, w.netWMStateVert)
	var ev xEvent
	*(*xClientMessageEvent)(unsafe.Pointer(&ev)) = msg
	xlib.sendEvent(w.display, root, 0, int64(substructureRedirectMask|substructureNotifyMask), &ev)
	xlib.flush(w.display)
}

// Maximized reports the maximized state last observed from _NET_WM_STATE
// property notifications.
func (w *Window) Maximized() bool {
	return w.maximized
}

// ControlsOnLeft reports false on Linux, where caption buttons (when drawn by
// the app) render on the trailing (right) edge of the titlebar.
func (w *Window) ControlsOnLeft() bool {
	return false
}

// SafeInset returns zero: frameless custom-titlebar X11 windows own the full
// window with no native caption-button overlay.
func (w *Window) SafeInset() geom.Edges {
	return geom.Edges{}
}

// SetTitleBarStyle switches the window between native window-manager chrome
// and a custom titlebar (no decorations) at runtime by rewriting the
// _MOTIF_WM_HINTS decoration flag. It returns false when the window is closed,
// unmapped, a panel, or the window manager did not publish motif hints.
func (w *Window) SetTitleBarStyle(s backend.TitleBarStyle) bool {
	if w.closed.Load() || w.display == 0 || w.window == 0 || w.role == backend.WindowRolePanel || w.motifHints == 0 {
		return false
	}
	custom := s == backend.TitleBarCustom
	w.customTitleBar = custom
	decor := uint64(1)
	if custom {
		decor = 0
	}
	hints := motifWMHints{
		Flags:       mwmHintsDecor,
		Decorations: decor,
	}
	xlib.changeProperty(w.display, w.window, w.motifHints, w.motifHints, 32, propModeReplace, unsafe.Pointer(&hints), 5)
	runtime.KeepAlive(hints)
	xlib.flush(w.display)
	return true
}

// handlePropertyNotify tracks _NET_WM_STATE property notifications so
// Maximized() reflects window-manager-confirmed maximize/restore state.
func (w *Window) handlePropertyNotify(ev *xEvent) {
	pe := (*xPropertyEvent)(unsafe.Pointer(ev))
	if pe.Atom != w.netWMState || w.netWMState == 0 {
		return
	}
	var actualType uintptr
	var actualFormat int32
	var nitems, bytesAfter uint64
	var prop *uint64
	rc := xlib.getWindowProperty(
		w.display, w.window, w.netWMState,
		0, 64, 0, xaAtom,
		&actualType, &actualFormat, &nitems, &bytesAfter, &prop,
	)
	if rc != 0 {
		return
	}
	var states []uintptr
	if prop != nil && nitems > 0 {
		states = append(states, unsafe.Slice((*uintptr)(unsafe.Pointer(prop)), nitems)...)
	}
	if prop != nil && xlib.free != nil {
		xlib.free(unsafe.Pointer(prop))
	}
	maximized := isMaximizedState(states, w.netWMStateHorz, w.netWMStateVert)
	minimized := stateContains(states, w.netWMStateHidden)
	fullscreen := stateContains(states, w.netWMStateFullscreen)
	if maximized != w.maximized || minimized != w.minimized || fullscreen != w.fullscreen {
		w.maximized, w.minimized, w.fullscreen = maximized, minimized, fullscreen
		w.needFrame.Store(true)
		w.notifyFrameChanged()
	}
}

// ID returns the window's identity within the backend.
func (w *Window) ID() backend.WindowID { return w.winID }

// HasOverlayControls reports false: X11 has no native controls to overlay.
func (w *Window) HasOverlayControls() bool { return false }

// Show maps and raises the window if currently hidden and notifies OnVisibilityChange.
func (w *Window) Show() {
	if w.closed.Load() {
		return
	}
	if w.visible.Load() && w.mapped {
		if w.display != 0 && w.window != 0 {
			xlib.mapRaised(w.display, w.window)
			xlib.flush(w.display)
		}
		w.needFrame.Store(true)
		w.Wake()
		return
	}
	w.visible.Store(true)
	if w.display != 0 && w.window != 0 {
		w.applyNetWMState()
		xlib.mapRaised(w.display, w.window)
		// Non-activating floating popups never call XSetInputFocus or send
		// _NET_ACTIVE_WINDOW; WM_HINTS/input_focus hints set at creation keep
		// the keyboard focus on the parent window.
		xlib.flush(w.display)
		w.mapped = true
	}
	w.needFrame.Store(true)
	w.Wake()
	if w.handler.OnVisibilityChange != nil {
		w.handler.OnVisibilityChange(true)
	}
}

// Hide unmaps the window and notifies OnVisibilityChange.
func (w *Window) Hide() {
	if w.closed.Load() || !w.visible.Load() {
		return
	}
	wasFocused := w.focused
	w.visible.Store(false)
	w.focused = false
	if w.mapped && w.display != 0 && w.window != 0 {
		xlib.unmapWindow(w.display, w.window)
		xlib.flush(w.display)
		w.mapped = false
	}
	if wasFocused && w.handler.OnFocusChange != nil {
		w.handler.OnFocusChange(false)
	}
	if w.handler.OnVisibilityChange != nil {
		w.handler.OnVisibilityChange(false)
	}
}

// Visible reports whether the window or panel is currently shown.
func (w *Window) Visible() bool {
	return w.visible.Load() && !w.closed.Load()
}

func (w *Window) workAreaPixels() (x, y, width, height int32) {
	if w.display == 0 {
		return 0, 0, 0, 0
	}
	screen := xlib.defaultScreen(w.display)
	screenW := xlib.displayWidth(w.display, screen)
	screenH := xlib.displayHeight(w.display, screen)
	if xlib.getWindowProperty != nil && xlib.free != nil {
		root := xlib.rootWindow(w.display, screen)
		propAtom := internAtom(w.display, "_NET_WORKAREA", 1)
		if root != 0 && propAtom != 0 {
			var actualType uintptr
			var actualFormat int32
			var nitems, bytesAfter uint64
			var propPtr *uint64
			status := xlib.getWindowProperty(
				w.display, root, propAtom,
				0, 4, 0, xaCardinal,
				&actualType, &actualFormat, &nitems, &bytesAfter, &propPtr,
			)
			if propPtr != nil {
				defer xlib.free(unsafe.Pointer(propPtr))
			}
			if status == 0 && actualFormat == 32 && nitems >= 4 && propPtr != nil {
				vals := unsafe.Slice(propPtr, 4)
				wx, wy, ww, wh := int32(vals[0]), int32(vals[1]), int32(vals[2]), int32(vals[3])
				if ww > 0 && wh > 0 {
					return wx, wy, ww, wh
				}
			}
		}
	}
	return 0, 0, screenW, screenH
}

// SetSize resizes the window in logical points (converted to physical pixels).
func (w *Window) SetSize(width, height float32) {
	if w.closed.Load() || width <= 0 || height <= 0 {
		return
	}
	physW := logicalToPhysical(width, w.scale)
	physH := logicalToPhysical(height, w.scale)
	changed := physW != w.physW || physH != w.physH
	w.physW = physW
	w.physH = physH
	if w.display != 0 && w.window != 0 {
		if !w.resizable {
			w.applySizeHints()
		}
		xlib.resizeWindow(w.display, w.window, uint32(physW), uint32(physH))
		if w.role == backend.WindowRolePanel && w.anchored {
			wx, wy, ww, wh := w.workAreaPixels()
			x, y := computePanelPositionInWorkArea(w.lastAnchor, w.hasLastAnchor, w.physW, w.physH, wx, wy, ww, wh)
			xlib.moveWindow(w.display, w.window, x, y)
		}
		xlib.flush(w.display)
	}
	if changed && w.handler.OnResize != nil {
		rw, rh, rs := w.Size()
		w.handler.OnResize(rw, rh, rs)
	}
	w.needFrame.Store(true)
	w.Wake()
}

// ShowAnchored positions the panel relative to anchor clamped to the X11 work
// area, then maps and raises it.
func (w *Window) ShowAnchored(anchor geom.Rect, hasAnchor bool) {
	if w.closed.Load() {
		return
	}
	w.anchored = true
	w.lastAnchor = anchor
	w.hasLastAnchor = hasAnchor
	wasVisible := w.visible.Load() && w.mapped
	var x, y int32
	if w.display != 0 && w.window != 0 {
		wx, wy, ww, wh := w.workAreaPixels()
		x, y = computePanelPositionInWorkArea(anchor, hasAnchor, w.physW, w.physH, wx, wy, ww, wh)
		xlib.moveWindow(w.display, w.window, x, y)
		xlib.flush(w.display)
	}
	w.Show()
	if !wasVisible && w.display != 0 && w.window != 0 {
		xlib.moveWindow(w.display, w.window, x, y)
		xlib.flush(w.display)
	}
}

// SetPinned controls whether a panel suppresses automatic HideOnBlur dismissal.
func (w *Window) SetPinned(pinned bool) {
	w.pinned.Store(pinned)
}

var _ backend.ScreenMapper = (*Window)(nil)
var _ backend.TitleBarStyler = (*Window)(nil)

// ClientToScreen converts logical window coordinates into logical root-screen coordinates.
func (w *Window) ClientToScreen(x, y float32) (geom.Point, bool) {
	if w.closed.Load() || w.display == 0 || w.window == 0 || xlib.translateCoordinates == nil {
		return geom.Point{}, false
	}
	scale := w.scale
	if scale <= 0 {
		scale = 1
	}
	screen := xlib.defaultScreen(w.display)
	root := xlib.rootWindow(w.display, screen)
	var dstX, dstY int32
	var child uintptr
	ok := xlib.translateCoordinates(
		w.display,
		w.window,
		root,
		int32(math.Round(float64(x*scale))),
		int32(math.Round(float64(y*scale))),
		&dstX,
		&dstY,
		&child,
	)
	if ok == 0 {
		return geom.Point{}, false
	}
	return geom.Point{
		X: float32(dstX) / scale,
		Y: float32(dstY) / scale,
	}, true
}

// ShowAtScreen positions the popup window at logical screen coordinates clamped
// to the X11 screen bounds, then maps and raises it.
func (w *Window) ShowAtScreen(pos geom.Point) {
	if w.closed.Load() {
		return
	}
	scale := w.scale
	if scale <= 0 {
		scale = 1
	}
	wasVisible := w.visible.Load() && w.mapped
	var px, py int32
	if w.display != 0 && w.window != 0 {
		screen := xlib.defaultScreen(w.display)
		screenW := xlib.displayWidth(w.display, screen)
		screenH := xlib.displayHeight(w.display, screen)
		px = int32(math.Round(float64(pos.X * scale)))
		py = int32(math.Round(float64(pos.Y * scale)))
		if px+w.physW > screenW {
			px -= w.physW
		}
		if py+w.physH > screenH {
			py -= w.physH
		}
		if px < 0 {
			px = 0
		}
		if py < 0 {
			py = 0
		}
		if maxX := screenW - w.physW; maxX >= 0 && px > maxX {
			px = maxX
		}
		if maxY := screenH - w.physH; maxY >= 0 && py > maxY {
			py = maxY
		}
		xlib.moveWindow(w.display, w.window, px, py)
		xlib.flush(w.display)
	}
	w.Show()
	if !wasVisible && w.display != 0 && w.window != 0 {
		xlib.moveWindow(w.display, w.window, px, py)
		xlib.flush(w.display)
	}
}

// Wake wakes the event loop from any goroutine.
func (w *Window) Wake() {
	if w.closed.Load() {
		return
	}
	if w.waker != nil {
		w.waker.Wake()
	}
	if w.app != nil {
		w.app.Wake()
	}
}

// Close closes the window and wakes the event loop.
func (w *Window) Close() {
	w.closed.Store(true)
	w.mu.Lock()
	waker := w.waker
	app := w.app
	shouldDispose := (app == nil || app.quit.Load()) && !w.running && !w.disposed
	if shouldDispose {
		w.disposed = true
	}
	w.mu.Unlock()
	if waker != nil {
		waker.Wake()
	}
	if app != nil {
		app.Wake()
	}
	if shouldDispose {
		w.dispose()
	}
}

func (w *Window) dispose() {
	if w.appMenuRegistrar != nil {
		w.capsChanged.Store(nil)
		_ = w.appMenuRegistrar.Close()
		w.appMenuRegistrar = nil
	}
	if w.appMenu != nil {
		if w.window != 0 {
			w.appMenu.UnregisterX11Window(uint32(w.window))
		}
		_ = w.appMenu.Close()
		w.appMenu = nil
	}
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
		if w.colormap != 0 {
			xlib.freeColormap(w.display, w.colormap)
			w.colormap = 0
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

// Run maps the X11 window (unless Hidden) and runs the event and frame loop until Close is called.
func (w *Window) Run(handler backend.Handler) error {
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

	if w.visible.Load() && !w.mapped {
		w.applyNetWMState()
		xlib.mapWindow(w.display, w.window)
		xlib.flush(w.display)
		w.mapped = true
	}

	if w.handler.OnResize != nil {
		width, height, scale := w.Size()
		w.handler.OnResize(width, height, scale)
	}
	if w.visible.Load() {
		w.needFrame.Store(true)
	}

	for !w.closed.Load() {
		for !w.closed.Load() && xlib.pending(w.display) > 0 {
			var ev xEvent
			xlib.nextEvent(w.display, &ev)
			w.handleEvent(&ev)
		}
		if w.closed.Load() {
			break
		}
		if w.needFrame.Swap(false) || w.waker.Pending() {
			w.waker.Drain()
			if w.visible.Load() && w.handler.OnFrame != nil {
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
			w.needFrame.Store(true)
		}
	}
	return nil
}

func (w *Window) handleEvent(ev *xEvent) {
	switch ev.typ() {
	case evExpose:
		w.needFrame.Store(true)
	case evConfigureNotify:
		ce := (*xConfigureEvent)(unsafe.Pointer(ev))
		if ce.Width > 0 && ce.Height > 0 && (ce.Width != w.physW || ce.Height != w.physH) {
			w.physW, w.physH = ce.Width, ce.Height
			if w.handler.OnResize != nil {
				width, height, scale := w.Size()
				w.handler.OnResize(width, height, scale)
			}
			w.needFrame.Store(true)
		} else if ce.X != w.cfgX || ce.Y != w.cfgY {
			w.notifyFrameChanged()
		}
		w.cfgX, w.cfgY = ce.X, ce.Y
	case evPropertyNotify:
		w.handlePropertyNotify(ev)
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
			w.focused = true
			w.emit(&backend.RawFocusInEvent{})
			if w.handler.OnFocusChange != nil {
				w.handler.OnFocusChange(true)
			}
		}
	case evFocusOut:
		fe := (*xFocusChangeEvent)(unsafe.Pointer(ev))
		if fe.Mode != focusNotifyGrab && fe.Mode != focusNotifyUngrab {
			wasFocused := w.focused
			w.focused = false
			w.emit(&backend.RawFocusOutEvent{})
			if (wasFocused || w.visible.Load()) && w.handler.OnFocusChange != nil {
				w.handler.OnFocusChange(false)
			}
			if w.hideOnBlur && !w.pinned.Load() && w.visible.Load() {
				w.Hide()
			}
		}
	case evButtonPress:
		be := (*xButtonEvent)(unsafe.Pointer(ev))
		w.lastRootX, w.lastRootY = be.XRoot, be.YRoot
		w.lastX, w.lastY = scaleToLogical(be.X, w.scale), scaleToLogical(be.Y, w.scale)
		if raw := translateButton(be.X, be.Y, be.Button, be.State, false, w.scale); raw != nil {
			if !raw.Up {
				w.activeButton = raw.Button
			}
			w.emit(raw)
		}
	case evButtonRelease:
		be := (*xButtonEvent)(unsafe.Pointer(ev))
		w.lastRootX, w.lastRootY = be.XRoot, be.YRoot
		w.lastX, w.lastY = scaleToLogical(be.X, w.scale), scaleToLogical(be.Y, w.scale)
		if raw := translateButton(be.X, be.Y, be.Button, be.State, true, w.scale); raw != nil {
			if raw.Button != event.ButtonNone && w.activeButton == raw.Button {
				w.activeButton = event.ButtonNone
			}
			w.emit(raw)
		}
	case evMotionNotify, evEnterNotify, evLeaveNotify:
		me := (*xMotionEvent)(unsafe.Pointer(ev))
		w.lastRootX, w.lastRootY = me.XRoot, me.YRoot
		w.lastX, w.lastY = scaleToLogical(me.X, w.scale), scaleToLogical(me.Y, w.scale)
		w.emit(translateMotion(me.X, me.Y, me.State, w.scale))
	case evKeyPress:
		ke := (*xKeyEvent)(unsafe.Pointer(ev))
		w.emit(&backend.RawKeyEvent{Key: w.translateKeyEvent(ke), Up: false})
	case evKeyRelease:
		ke := (*xKeyEvent)(unsafe.Pointer(ev))
		w.emit(&backend.RawKeyEvent{Key: w.translateKeyEvent(ke), Up: true})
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
	return xkb.TranslateKeysym(sym, "", xkb.ModifiersFromX11State(ke.State))
}

func (w *Window) emit(raw backend.RawEvent) {
	if w.handler.OnInput != nil {
		w.handler.OnInput(raw)
	}
}

// releaseActiveButton clears the tracked pressed button and emits a synthetic
// release. The window manager grabs the pointer for _NET_WM_MOVERESIZE
// interactions and may never deliver the matching ButtonRelease, which would
// otherwise leave the engine stuck in text-selection mode.
func (w *Window) releaseActiveButton() {
	if w.activeButton == event.ButtonNone {
		return
	}
	btn := w.activeButton
	w.activeButton = event.ButtonNone
	w.emit(&backend.RawMouseEvent{
		X:      w.lastX,
		Y:      w.lastY,
		Button: btn,
		Up:     true,
	})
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

// App owns a shared X11 event loop capable of hosting multiple X11 windows
// and StatusNotifierItem system trays on the same platform thread.
type App struct {
	opts  backend.StartOptions
	env   backend.Environment
	waker *wake.Waker

	mu      sync.Mutex
	windows []*Window
	trays   []*sni.Item
	pending []func()
	running bool
	quit    atomic.Bool
}

// OpenApp initializes a multi-surface X11 application loop.
func OpenApp(opts backend.StartOptions, env backend.Environment) (*App, error) {
	if err := initX11(); err != nil {
		return nil, err
	}
	waker, err := wake.NewWaker()
	if err != nil {
		return nil, fmt.Errorf("x11: app waker: %w", err)
	}
	return &App{
		opts:  opts,
		env:   env,
		waker: waker,
	}, nil
}

// OpenWindow creates a new X11 window hosted by this App's event loop.
func (a *App) CreateWindow(opts backend.WindowOptions, handler backend.Handler) (*Window, error) {
	if a.quit.Load() {
		return nil, errors.New("x11: app has quit")
	}
	w, err := openWindow(opts)
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	w.app = a
	w.mu.Unlock()
	if w.appMenu != nil {
		w.appMenu.SetDispatcher(a.post)
	}
	w.handler = handler
	if w.visible.Load() && !w.mapped {
		w.applyNetWMState()
		xlib.mapWindow(w.display, w.window)
		xlib.flush(w.display)
		w.mapped = true
		w.needFrame.Store(true)
	}
	if w.handler.OnResize != nil {
		width, height, scale := w.Size()
		w.handler.OnResize(width, height, scale)
	}

	a.mu.Lock()
	if a.quit.Load() {
		a.mu.Unlock()
		w.mu.Lock()
		w.disposed = true
		w.mu.Unlock()
		w.dispose()
		return nil, errors.New("x11: app has quit")
	}
	a.windows = append(a.windows, w)
	a.mu.Unlock()
	a.Wake()
	return w, nil
}

// SupportsTray reports whether the session runs a StatusNotifierItem tray
// host, which stock GNOME lacks without the AppIndicator extension.
func (a *App) SupportsTray() bool { return sni.Available() }

// OpenTray creates a D-Bus StatusNotifierItem tray whose callbacks are marshaled
// onto this App's event loop thread.
func (a *App) OpenTray() (tray.Tray, error) {
	if a.quit.Load() {
		return nil, errors.New("x11: app has quit")
	}
	item, err := sni.New(xdgEnv(a.env))
	if err != nil {
		return nil, err
	}
	item.SetDispatcher(a.post)

	a.mu.Lock()
	if a.quit.Load() {
		a.mu.Unlock()
		_ = item.Close()
		return nil, errors.New("x11: app has quit")
	}
	a.trays = append(a.trays, item)
	a.mu.Unlock()
	return item, nil
}

func (a *App) post(fn func()) {
	if fn == nil || a.quit.Load() {
		return
	}
	a.mu.Lock()
	if !a.quit.Load() {
		a.pending = append(a.pending, fn)
	}
	a.mu.Unlock()
	a.Wake()
}

func (a *App) hasPending() bool {
	a.mu.Lock()
	n := len(a.pending)
	a.mu.Unlock()
	return n > 0
}

func (a *App) drainPending() {
	a.mu.Lock()
	if len(a.pending) == 0 {
		a.mu.Unlock()
		return
	}
	funcs := a.pending
	a.pending = nil
	a.mu.Unlock()
	for _, fn := range funcs {
		if fn != nil {
			fn()
		}
	}
}

// Wake wakes the application event loop from any goroutine.
func (a *App) Wake() {
	if a.quit.Load() || a.waker == nil {
		return
	}
	a.waker.Wake()
}

// Quit stops the application event loop and wakes it if blocked in Poll.
func (a *App) Quit() {
	if a.quit.Swap(true) {
		return
	}
	a.mu.Lock()
	running := a.running
	waker := a.waker
	a.mu.Unlock()
	if waker != nil {
		waker.Wake()
	}
	if !running {
		a.cleanup()
	}
}

func (a *App) cleanup() {
	a.mu.Lock()
	windows := a.windows
	a.windows = nil
	trays := a.trays
	a.trays = nil
	a.pending = nil
	a.mu.Unlock()

	for _, t := range trays {
		_ = t.Close()
	}
	// Do not dispose windows here: GPU drivers (e.g. Vulkan swapchains) reference
	// the X11 Display/Window and must close before w.Close() disposes native
	// window resources.
	for _, w := range windows {
		w.mu.Lock()
		w.app = nil
		w.mu.Unlock()
	}
	if a.waker != nil {
		_ = a.waker.Close()
	}
}

// activeWindows prunes closed windows and returns the ones still open. lastClosed
// reports that this call removed the final window while no tray keeps the app
// alive, so the loop should end as it does on macOS and Windows.
func (a *App) activeWindows() (alive []*Window, lastClosed bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	closedAny := false
	for _, w := range a.windows {
		if w.closed.Load() {
			closedAny = true
		} else {
			alive = append(alive, w)
		}
	}
	if closedAny {
		a.windows = alive
	}
	out := make([]*Window, len(alive))
	copy(out, alive)
	return out, closedAny && len(alive) == 0 && len(a.trays) == 0
}

// Run runs the multiplexed X11 and tray event loop until Quit is called.
func (a *App) Run() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	a.mu.Lock()
	if a.running || a.quit.Load() {
		a.mu.Unlock()
		return errors.New("x11: app is already running or closed")
	}
	a.running = true
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		a.running = false
		a.mu.Unlock()
		a.cleanup()
	}()

	type pollWin struct {
		w        *Window
		connIdx  int
		wakerIdx int
	}

	for !a.quit.Load() {
		a.drainPending()
		if a.quit.Load() {
			break
		}

		windows, lastClosed := a.activeWindows()
		if lastClosed {
			a.quit.Store(true)
			break
		}
		didWork := false

		for _, w := range windows {
			if w.closed.Load() {
				continue
			}
			for !w.closed.Load() && xlib.pending(w.display) > 0 {
				var ev xEvent
				xlib.nextEvent(w.display, &ev)
				w.handleEvent(&ev)
				didWork = true
			}
			if w.closed.Load() {
				continue
			}
			if w.needFrame.Swap(false) || w.waker.Pending() {
				w.waker.Drain()
				if w.handler.OnFrame != nil {
					start := time.Now()
					w.handler.OnFrame()
					if w.visible.Load() {
						xlib.flush(w.display)
					}
					if w.waker.Pending() {
						time.Sleep(time.Until(start.Add(time.Second / 120)))
					}
					didWork = true
				}
			}
		}

		if didWork || a.hasPending() || a.quit.Load() {
			continue
		}

		fds := []unix.PollFd{
			{Fd: int32(a.waker.FD()), Events: unix.POLLIN},
		}
		var polled []pollWin
		needImmediate := false

		for _, w := range windows {
			// A window closed during this pass is left out of the poll set;
			// go back to the top so a last-window close ends the loop instead
			// of blocking in Poll.
			if w.closed.Load() {
				needImmediate = true
				break
			}
			if w.display == 0 {
				continue
			}
			xlib.flush(w.display)
			if xlib.pending(w.display) > 0 || w.needFrame.Load() || w.waker.Pending() {
				needImmediate = true
				break
			}
			connIdx := len(fds)
			fds = append(fds, unix.PollFd{Fd: int32(w.connFD), Events: unix.POLLIN})
			wakerIdx := len(fds)
			fds = append(fds, unix.PollFd{Fd: int32(w.waker.FD()), Events: unix.POLLIN})
			polled = append(polled, pollWin{
				w:        w,
				connIdx:  connIdx,
				wakerIdx: wakerIdx,
			})
		}

		if needImmediate || a.hasPending() || a.quit.Load() {
			continue
		}

		if _, err := wake.Poll(fds, -1); err != nil {
			return err
		}
		if fds[0].Revents&unix.POLLIN != 0 {
			a.waker.Drain()
		}
		for _, pw := range polled {
			w := pw.w
			rev := fds[pw.connIdx].Revents
			if rev&(unix.POLLERR|unix.POLLHUP) != 0 {
				w.closed.Store(true)
			}
			if fds[pw.wakerIdx].Revents&unix.POLLIN != 0 {
				w.waker.Drain()
				w.needFrame.Store(true)
			}
		}
	}
	return nil
}
