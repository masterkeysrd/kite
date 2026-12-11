//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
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

func init() {
	// Pin the main goroutine to the process's initial OS thread (gettid() == getpid()),
	// matching internal/gfx/platform/cocoa. libdecor-gtk.so checks getpid() == gettid()
	// during plugin init and refuses to load on any other OS thread.
	runtime.LockOSThread()
}

// Wayland ABI types mirroring <wayland-util.h> and <wayland-cursor.h> on 64-bit Linux.
type wlMessage struct {
	Name      uintptr
	Signature uintptr
	Types     uintptr
}

type wlInterface struct {
	Name        uintptr
	Version     int32
	MethodCount int32
	Methods     uintptr
	EventCount  int32
	Events      uintptr
}

type wlArg uint64

func argInt(v int32) wlArg {
	var a wlArg
	*(*int32)(unsafe.Pointer(&a)) = v
	return a
}

func argUint(v uint32) wlArg {
	var a wlArg
	*(*uint32)(unsafe.Pointer(&a)) = v
	return a
}

func argPtr(p uintptr) wlArg {
	return wlArg(p)
}

func argStr(b []byte) wlArg {
	if len(b) == 0 {
		return 0
	}
	return wlArg(uintptr(unsafe.Pointer(&b[0])))
}

type wlCursorImage struct {
	Width    uint32
	Height   uint32
	HotspotX uint32
	HotspotY uint32
	Delay    uint32
}

type wlCursor struct {
	ImageCount uint32
	_          uint32
	Images     **wlCursorImage
	Name       *byte
}

type wlArray struct {
	Size  uint64
	Alloc uint64
	Data  *uint32
}

// libdecor-0 ABI types mirroring <libdecor-0/libdecor.h> on 64-bit Linux.
type libdecorInterface struct {
	Error    uintptr
	Reserved [10]uintptr
}

type libdecorFrameInterface struct {
	Configure    uintptr
	Close        uintptr
	Commit       uintptr
	DismissPopup uintptr
	Reserved     [10]uintptr
}

// Protocol constants.
const (
	wlMarshalFlagDestroy = 1 << 0

	wlSeatCapPointer  uint32 = 1 << 0
	wlSeatCapKeyboard uint32 = 1 << 1

	wlKeyboardKeymapFormatXKBV1 uint32 = 1

	xdgDecorationModeServerSide uint32 = 2

	xdgToplevelStateMaximized  uint32 = 1
	xdgToplevelStateFullscreen uint32 = 2
	xdgToplevelStateResizing   uint32 = 3
	xdgToplevelStateActivated  uint32 = 4

	wlShmFormatARGB8888 uint32 = 0

	libdecorActionMove       uint32 = 1 << 0
	libdecorActionResize     uint32 = 1 << 1
	libdecorActionMinimize   uint32 = 1 << 2
	libdecorActionFullscreen uint32 = 1 << 3
	libdecorActionClose      uint32 = 1 << 4

	libdecorStateMaximized uint32 = 1 << 1

	layerShellLayerTop     uint32 = 2
	layerShellLayerOverlay uint32 = 3

	layerKeyboardInteractivityExclusive uint32 = 1
	layerKeyboardInteractivityOnDemand  uint32 = 2
)

// Pinner keeping Wayland interface descriptor strings and message tables alive for C lifetime.
var ifacePinner runtime.Pinner

// Static callback listener tables (each element is a purego.NewCallback pointer).
var (
	registryListener        [2]uintptr
	callbackListener        [1]uintptr
	surfaceListener         [4]uintptr
	seatListener            [2]uintptr
	pointerListener         [9]uintptr
	keyboardListener        [6]uintptr
	outputListener          [6]uintptr
	xdgWmBaseListener       [1]uintptr
	xdgSurfaceListener      [1]uintptr
	xdgToplevelListener     [2]uintptr
	xdgPopupListener        [3]uintptr
	decorationListener      [1]uintptr
	fractionalScaleListner  [1]uintptr
	textInputListener       [6]uintptr
	layerSurfaceListener    [2]uintptr
	activationTokenListener [1]uintptr
	bgEffectManagerListener [1]uintptr
)

const extBackgroundEffectCapBlur uint32 = 1

var wl struct {
	once sync.Once
	err  error
	wlClientLib
	wlCursorLib
}

var (
	libdecorPinner     runtime.Pinner
	libdecorIface      libdecorInterface
	libdecorFrameIface libdecorFrameInterface

	libdecorErrMu sync.Mutex
	libdecorErrs  = map[uintptr]string{}
)

var ld struct {
	once sync.Once
	err  error
	libdecorLib
}

var (
	winMu     sync.RWMutex
	winNextID uintptr = 1
	winMap            = make(map[uintptr]*Window)
)

func registerWindow(w *Window) uintptr {
	winMu.Lock()
	defer winMu.Unlock()
	id := winNextID
	winNextID++
	winMap[id] = w
	return id
}

func unregisterWindow(id uintptr) {
	winMu.Lock()
	defer winMu.Unlock()
	delete(winMap, id)
}

func lookupWindow(id uintptr) *Window {
	winMu.RLock()
	w := winMap[id]
	winMu.RUnlock()
	return w
}

func pinCString(s string) uintptr {
	b := cString(s)
	ifacePinner.Pin(&b[0])
	return uintptr(unsafe.Pointer(&b[0]))
}

type msgSpec struct {
	name  string
	sig   string
	types []*wlInterface
}

func buildMessages(specs []msgSpec) (uintptr, int32) {
	if len(specs) == 0 {
		return 0, 0
	}
	msgs := make([]wlMessage, len(specs))
	ifacePinner.Pin(&msgs[0])
	for i, sp := range specs {
		var typesPtr uintptr
		if len(sp.types) > 0 {
			types := make([]uintptr, len(sp.types))
			for j, t := range sp.types {
				if t != nil {
					types[j] = uintptr(unsafe.Pointer(t))
				}
			}
			ifacePinner.Pin(&types[0])
			typesPtr = uintptr(unsafe.Pointer(&types[0]))
		}
		msgs[i] = wlMessage{
			Name:      pinCString(sp.name),
			Signature: pinCString(sp.sig),
			Types:     typesPtr,
		}
	}
	return uintptr(unsafe.Pointer(&msgs[0])), int32(len(msgs))
}

func initListeners() {
	registryListener = [2]uintptr{
		purego.NewCallback(onRegistryGlobal),
		purego.NewCallback(onRegistryGlobalRemove),
	}
	callbackListener = [1]uintptr{
		purego.NewCallback(onCallbackDone),
	}
	surfaceListener = [4]uintptr{
		purego.NewCallback(onSurfaceEnter),
		purego.NewCallback(onSurfaceLeave),
		purego.NewCallback(onSurfacePreferredScale),
		purego.NewCallback(onSurfacePreferredTransform),
	}
	seatListener = [2]uintptr{
		purego.NewCallback(onSeatCapabilities),
		purego.NewCallback(onSeatName),
	}
	pointerListener = [9]uintptr{
		purego.NewCallback(onPointerEnter),
		purego.NewCallback(onPointerLeave),
		purego.NewCallback(onPointerMotion),
		purego.NewCallback(onPointerButton),
		purego.NewCallback(onPointerAxis),
		purego.NewCallback(onPointerFrame),
		purego.NewCallback(onPointerAxisSource),
		purego.NewCallback(onPointerAxisStop),
		purego.NewCallback(onPointerAxisDiscrete),
	}
	keyboardListener = [6]uintptr{
		purego.NewCallback(onKeyboardKeymap),
		purego.NewCallback(onKeyboardEnter),
		purego.NewCallback(onKeyboardLeave),
		purego.NewCallback(onKeyboardKey),
		purego.NewCallback(onKeyboardModifiers),
		purego.NewCallback(onKeyboardRepeatInfo),
	}
	outputListener = [6]uintptr{
		purego.NewCallback(onOutputGeometry),
		purego.NewCallback(onOutputMode),
		purego.NewCallback(onOutputDone),
		purego.NewCallback(onOutputScale),
		purego.NewCallback(onOutputName),
		purego.NewCallback(onOutputDescription),
	}
	xdgWmBaseListener = [1]uintptr{
		purego.NewCallback(onXdgWmBasePing),
	}
	xdgSurfaceListener = [1]uintptr{
		purego.NewCallback(onXdgSurfaceConfigure),
	}
	xdgToplevelListener = [2]uintptr{
		purego.NewCallback(onXdgToplevelConfigure),
		purego.NewCallback(onXdgToplevelClose),
	}
	xdgPopupListener = [3]uintptr{
		purego.NewCallback(onXdgPopupConfigure),
		purego.NewCallback(onXdgPopupDone),
		purego.NewCallback(onXdgPopupRepositioned),
	}
	decorationListener = [1]uintptr{
		purego.NewCallback(onDecorationConfigure),
	}
	fractionalScaleListner = [1]uintptr{
		purego.NewCallback(onFractionalScalePreferred),
	}
	textInputListener = [6]uintptr{
		purego.NewCallback(onTextInputEnter),
		purego.NewCallback(onTextInputLeave),
		purego.NewCallback(onTextInputPreeditString),
		purego.NewCallback(onTextInputCommitString),
		purego.NewCallback(onTextInputDeleteSurroundingText),
		purego.NewCallback(onTextInputDone),
	}
	layerSurfaceListener = [2]uintptr{
		purego.NewCallback(onLayerSurfaceConfigure),
		purego.NewCallback(onLayerSurfaceClosed),
	}
	activationTokenListener = [1]uintptr{
		purego.NewCallback(onActivationTokenDone),
	}
	bgEffectManagerListener = [1]uintptr{
		purego.NewCallback(onBgEffectCapabilities),
	}
}

func initClient() error {
	wl.once.Do(func() {
		if err := wl.wlClientLib.load(); err != nil {
			wl.err = err
			return
		}
		if wl.proxyMarshalArrayFlags == nil && (wl.proxyMarshalArray == nil || wl.proxyMarshalArrayCtor == nil) {
			wl.err = errors.New("wayland: wl_proxy_marshal_array_flags unavailable")
			return
		}
		_ = wl.wlCursorLib.load()
		initInterfaces()
		initListeners()
	})
	return wl.err
}

func initLibdecor() error {
	ld.once.Do(func() {
		if err := ld.load(); err != nil {
			ld.err = err
			return
		}
		libdecorIface = libdecorInterface{
			Error: purego.NewCallback(onLibdecorError),
		}
		libdecorFrameIface = libdecorFrameInterface{
			Configure:    purego.NewCallback(onLibdecorConfigure),
			Close:        purego.NewCallback(onLibdecorClose),
			Commit:       purego.NewCallback(onLibdecorCommit),
			DismissPopup: purego.NewCallback(onLibdecorDismissPopup),
		}
		libdecorPinner.Pin(&libdecorIface)
		libdecorPinner.Pin(&libdecorFrameIface)
	})
	return ld.err
}

func marshal(proxy uintptr, opcode uint32, iface *wlInterface, flags uint32, args ...wlArg) uintptr {
	var argPtr *wlArg
	if len(args) > 0 {
		argPtr = &args[0]
	}
	if wl.proxyMarshalArrayFlags != nil {
		var ver uint32 = 1
		if proxy != 0 {
			ver = wl.proxyGetVersion(proxy)
		}
		res := wl.proxyMarshalArrayFlags(proxy, opcode, iface, ver, flags, argPtr)
		runtime.KeepAlive(args)
		return res
	}
	var res uintptr
	if iface != nil {
		res = wl.proxyMarshalArrayCtor(proxy, opcode, argPtr, iface)
	} else {
		wl.proxyMarshalArray(proxy, opcode, argPtr)
	}
	runtime.KeepAlive(args)
	if flags&wlMarshalFlagDestroy != 0 {
		wl.proxyDestroy(proxy)
	}
	return res
}

func marshalVersioned(proxy uintptr, opcode uint32, iface *wlInterface, version uint32, args ...wlArg) uintptr {
	var argPtr *wlArg
	if len(args) > 0 {
		argPtr = &args[0]
	}
	if wl.proxyMarshalArrayFlags != nil {
		res := wl.proxyMarshalArrayFlags(proxy, opcode, iface, version, 0, argPtr)
		runtime.KeepAlive(args)
		return res
	}
	res := wl.proxyMarshalArrayCtor(proxy, opcode, argPtr, iface)
	runtime.KeepAlive(args)
	return res
}

type wlOutputInfo struct {
	scale     int32
	modeW     int32
	modeH     int32
	transform int32
}

// Window implements backend.Window on Linux Wayland.
type Window struct {
	id            uintptr
	display       uintptr
	displayFD     int
	registry      uintptr
	compositor    uintptr
	subcompositor uintptr
	shm           uintptr
	seat          uintptr
	pointer       uintptr
	keyboard      uintptr

	xdgWmBase            uintptr
	xdgSurface           uintptr
	xdgToplevel          uintptr
	xdgPopup             uintptr
	popupGrabbed         bool
	popupLibdecorGrabbed bool
	repositionToken      uint32
	decorManager         uintptr
	decoration           uintptr
	decorMode            decorationMode
	csd                  *builtinCSD
	libdecorCtx          uintptr
	libdecorFrame        uintptr
	libdecorFD           int
	libdecorPumpUntil    time.Time
	inLibdecor           bool
	pendingUnmap         bool
	fracScaleManager     uintptr
	fracScale            uintptr
	viewporter           uintptr
	viewport             uintptr
	textInputManager     uintptr
	textInput            uintptr
	textInputEntered     bool
	ime                  imeTracker
	imePendingCommit     string
	imeHasCommit         bool
	layerShell           uintptr
	layerSurface         uintptr
	xdgActivation        uintptr
	activationToken      string
	appMenuManager       uintptr
	kdeAppMenu           uintptr
	appMenu              *dbusmenu.AppMenu
	appMenuRegistrar     *dbusmenu.RegistrarWatcher
	capsChanged          atomic.Pointer[func()]
	blurManager          uintptr
	kdeBlur              uintptr
	bgEffectManager      uintptr
	bgEffectSurface      uintptr
	bgEffectCaps         uint32
	bgEffectCapsSeen     bool
	backdrop             theme.Backdrop
	backdropActive       bool
	transparent          bool
	linuxCfg             backend.LinuxWindowConfig
	env                  backend.Environment
	transparency         float32

	surface       uintptr
	cursorSurface uintptr
	cursorTheme   uintptr
	cursorSize    int32

	outputs      map[uintptr]*wlOutputInfo // wl_output proxy -> mode/transform/scale
	activeOutput uintptr

	waker   *wake.Waker
	xkb     *xkb.State
	handler backend.Handler
	app     *App

	title              string
	logicalW, logicalH float32
	pendingW, pendingH int32
	scale              float32
	role               backend.WindowRole
	titleBarStyle      backend.TitleBarStyle
	frameless          bool
	resizable          bool
	minW, minH         float32
	maxW, maxH         float32
	fullscreen         bool
	minimized          bool
	visible            bool
	winID              backend.WindowID
	pinned             bool
	hideOnBlur         bool
	focused            bool
	wasActivated       bool
	hasAnchor          bool
	anchor             geom.Rect
	hasFracScale       bool
	hasPrefScale       bool
	configured         bool
	maximized          bool
	activated          bool
	needFrame          bool
	inFrame            bool
	pacer              framePacer

	pointerSurface     uintptr
	keyboardSurface    uintptr
	pointerTarget      *Window
	keyboardTarget     *Window
	pointerX, pointerY float32
	pointerSerial      uint32
	lastInputSerial    uint32
	seatName           string
	activeButton       event.MouseButton

	ownsDisplay   bool
	rootOwner     *Window
	popupParent   *Window
	childSurfaces map[uintptr]*Window
	activePopups  []*Window

	cursor      backend.Cursor
	cursorSet   bool
	theme       theme.Theme
	colorScheme event.ColorScheme

	closed   atomic.Bool
	mu       sync.Mutex
	running  bool
	disposed bool
}

var (
	_ backend.IMECaretSetter   = (*Window)(nil)
	_ backend.AppMenuHoster    = (*Window)(nil)
	_ backend.WindowMenuShower = (*Window)(nil)
	_ backend.Anchorer         = (*Window)(nil)
	_ backend.FrameSyncTarget  = (*Window)(nil)
	_ backend.Themer           = (*Window)(nil)
	_ backend.Reporter         = (*Window)(nil)
	_ backend.Backdropper      = (*Window)(nil)
	_ backend.Fader            = (*Window)(nil)
	_ backend.Dragger          = (*Window)(nil)
)

// Display reports false: a Wayland client cannot know which monitor it is on.
func (w *Window) Display() (backend.DisplayInfo, bool) { return backend.DisplayInfo{}, false }

// HasOverlayControls reports false: Wayland has no native controls to overlay.
func (w *Window) HasOverlayControls() bool { return false }

// OpenWindow connects to the Wayland display and creates a configured xdg_toplevel or panel surface.
func CreateWindow(opts backend.WindowOptions) (*Window, error) {
	return openWindow(opts)
}

func openWindow(opts backend.WindowOptions) (*Window, error) {
	if err := initClient(); err != nil {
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
	frameless := wantsFramelessDecorations(opts)

	display := wl.displayConnect(nil)
	if display == 0 {
		return nil, errors.New("wayland: wl_display_connect failed")
	}

	waker, err := wake.NewWaker()
	if err != nil {
		wl.displayDisconnect(display)
		return nil, fmt.Errorf("wayland: waker: %w", err)
	}

	initialTheme := xdg.DetectTheme(xdgEnv(opts.Env)).WithPreference(opts.ColorSchemePreference)
	initialTheme.ReducedTransparency = xdg.DetectReducedTransparency()
	initialTransparency := backend.ClampTransparency(opts.Transparency)
	w := &Window{
		display:       display,
		displayFD:     int(wl.displayGetFD(display)),
		ownsDisplay:   true,
		waker:         waker,
		outputs:       make(map[uintptr]*wlOutputInfo),
		childSurfaces: make(map[uintptr]*Window),
		title:         opts.Title,
		logicalW:      opts.Width,
		logicalH:      opts.Height,
		scale:         1,
		role:          opts.Role,
		titleBarStyle: opts.TitleBarStyle,
		frameless:     frameless,
		resizable:     opts.Resizable,
		minW:          opts.MinWidth,
		minH:          opts.MinHeight,
		visible:       false,
		winID:         backend.NewWindowID(),
		hideOnBlur:    opts.HideOnBlur,
		activated:     true,
		backdrop:      opts.Backdrop,
		theme:         initialTheme,
		colorScheme:   initialTheme.Scheme,
		transparent:   wantsTransparentSurface(opts),
		linuxCfg:      opts.Linux,
		env:           opts.Env,
		transparency:  initialTransparency,
	}
	w.id = registerWindow(w)

	if xkbState, xerr := xkb.NewContext(); xerr == nil {
		w.xkb = xkbState
	}

	// wl_display::get_registry (opcode 1)
	w.registry = marshal(display, 1, &wlRegistryIface, 0, argPtr(0))
	if w.registry == 0 {
		w.dispose()
		return nil, errors.New("wayland: failed to obtain wl_registry")
	}
	wl.proxyAddListener(w.registry, unsafe.Pointer(&registryListener[0]), w.id)
	wl.displayRoundtrip(display)
	// Second roundtrip delivers initial wl_output mode/scale and wl_seat name/caps.
	wl.displayRoundtrip(display)

	if w.compositor == 0 || (w.xdgWmBase == 0 && w.layerShell == 0) {
		w.dispose()
		return nil, errors.New("wayland: compositor missing wl_compositor or xdg_wm_base")
	}

	// wl_compositor::create_surface (opcode 0)
	w.surface = marshal(w.compositor, 0, &wlSurfaceIface, 0, argPtr(0))
	if w.surface == 0 {
		w.dispose()
		return nil, errors.New("wayland: failed to create wl_surface")
	}
	wl.proxyAddListener(w.surface, unsafe.Pointer(&surfaceListener[0]), w.id)

	if w.fracScaleManager != 0 {
		w.fracScale = marshal(w.fracScaleManager, 1, &wpFractionalScaleV1Iface, 0, argPtr(0), argPtr(w.surface))
		if w.fracScale != 0 {
			wl.proxyAddListener(w.fracScale, unsafe.Pointer(&fractionalScaleListner[0]), w.id)
		}
		if w.viewporter != 0 {
			w.viewport = marshal(w.viewporter, 1, &wpViewportIface, 0, argPtr(0), argPtr(w.surface))
		}
	}

	if w.role != backend.WindowRolePanel {
		if err := w.mapSurface(); err != nil {
			w.dispose()
			return nil, err
		}
	} else {
		w.applySurfaceScale()
		wl.displayFlush(display)
	}
	if opts.Backdrop != theme.BackdropOpaque {
		w.applyBackdrop(opts.Backdrop)
	}
	if opts.AppMenu != nil && !opts.AppMenu.IsEmpty() {
		w.SetAppMenu(*opts.AppMenu)
	}
	w.applySurfaceTransparency()
	return w, nil
}

// applySurfaceTransparency clears the surface opaque region (NULL) so the
// compositor composites the premultiplied-alpha swapchain for transparent
// surfaces, custom-titlebar windows, and partial whole-window opacity.
func (w *Window) applySurfaceTransparency() {
	if w.surface == 0 || !w.needsOpaqueRegionClear() {
		return
	}
	marshal(w.surface, wlSurfaceOpSetOpaqueRegion, nil, 0, argPtr(0))
	marshal(w.surface, wlSurfaceOpCommit, nil, 0)
	if w.display != 0 {
		wl.displayFlush(w.display)
	}
}

// needsOpaqueRegionClear reports whether the surface must composite with
// per-pixel alpha (cleared opaque region) instead of the opaque default.
func (w *Window) needsOpaqueRegionClear() bool {
	if w.transparent || w.transparency > 0 {
		return true
	}
	return w.titleBarStyle == backend.TitleBarCustom && w.role != backend.WindowRolePanel
}

func (w *Window) mapSurface() error {
	if w.surface == 0 {
		return errors.New("wayland: missing wl_surface")
	}
	if w.layerSurface != 0 || w.xdgToplevel != 0 || w.libdecorFrame != 0 {
		return nil
	}

	if w.role == backend.WindowRolePanel && w.layerShell != 0 {
		ns := cString("kite-panel")
		w.layerSurface = marshal(w.layerShell, zwlrLayerShellV1OpGetLayerSurface, &zwlrLayerSurfaceV1Iface, 0,
			argPtr(0), argPtr(w.surface), argPtr(0), argUint(layerShellLayerTop), argStr(ns))
		runtime.KeepAlive(ns)
		if w.layerSurface != 0 {
			wl.proxyAddListener(w.layerSurface, unsafe.Pointer(&layerSurfaceListener[0]), w.id)
			w.applyLayerSurfaceConfig()
			marshal(w.surface, wlSurfaceOpCommit, nil, 0)
			wl.displayRoundtrip(w.display)
			w.applySurfaceScale()
			wl.displayFlush(w.display)
			return nil
		}
	}

	if w.xdgWmBase == 0 {
		return errors.New("wayland: compositor missing xdg_wm_base")
	}

	decorEnv := resolveDecorOverride(w.linuxCfg.WaylandDecoration)
	hasBuiltin := w.subcompositor != 0 && w.shm != 0
	hasLibdecor := initLibdecor() == nil && (hasLibdecorPlugin(w.env.LibdecorPluginDir) || strings.EqualFold(strings.TrimSpace(decorEnv), "libdecor"))
	mode := chooseDecorationMode(decorEnv, w.frameless, w.decorManager != 0, hasLibdecor, hasBuiltin)
	if mode == decorationLibdecor && !w.initLibdecorFrame(backend.WindowOptions{
		Title:     w.title,
		Width:     w.logicalW,
		Height:    w.logicalH,
		MinWidth:  w.minW,
		MinHeight: w.minH,
		Resizable: w.resizable,
	}) {
		mode = chooseDecorationMode(decorEnv, w.frameless, false, false, hasBuiltin)
	}
	w.decorMode = mode
	if mode != decorationLibdecor {
		// xdg_wm_base::get_xdg_surface (opcode 2)
		w.xdgSurface = marshal(w.xdgWmBase, 2, &xdgSurfaceIface, 0, argPtr(0), argPtr(w.surface))
		if w.xdgSurface == 0 {
			return errors.New("wayland: failed to create xdg_surface")
		}
		wl.proxyAddListener(w.xdgSurface, unsafe.Pointer(&xdgSurfaceListener[0]), w.id)

		// xdg_surface::get_toplevel (opcode 1)
		w.xdgToplevel = marshal(w.xdgSurface, 1, &xdgToplevelIface, 0, argPtr(0))
		if w.xdgToplevel == 0 {
			return errors.New("wayland: failed to create xdg_toplevel")
		}
		wl.proxyAddListener(w.xdgToplevel, unsafe.Pointer(&xdgToplevelListener[0]), w.id)

		if mode == decorationServerSide && w.decorManager != 0 {
			w.decoration = marshal(w.decorManager, 1, &zxdgToplevelDecorationV1Iface, 0, argPtr(0), argPtr(w.xdgToplevel))
			if w.decoration != 0 {
				wl.proxyAddListener(w.decoration, unsafe.Pointer(&decorationListener[0]), w.id)
				marshal(w.decoration, 1, nil, 0, argUint(xdgDecorationModeServerSide))
			}
		} else if mode == decorationBuiltinCSD {
			w.csd = newBuiltinCSD(w, w.title, w.resizable)
			if w.csd == nil {
				w.decorMode = decorationNone
			}
		}

		w.SetTitle(w.title)
		appID := cString("kite")
		marshal(w.xdgToplevel, 3, nil, 0, argStr(appID))
		runtime.KeepAlive(appID)

		var extraH int32
		if w.decorMode == decorationBuiltinCSD {
			extraH = csdTitlebarHeight
		}
		if !w.resizable {
			iw, ih := int32(w.logicalW), int32(w.logicalH)+extraH
			marshal(w.xdgToplevel, 8, nil, 0, argInt(iw), argInt(ih)) // set_min_size
			marshal(w.xdgToplevel, 7, nil, 0, argInt(iw), argInt(ih)) // set_max_size
		} else if w.minW > 0 || w.minH > 0 {
			minH := int32(w.minH)
			if minH > 0 {
				minH += extraH
			}
			marshal(w.xdgToplevel, 8, nil, 0, argInt(int32(w.minW)), argInt(minH))
		}

		// Commit surface and roundtrip to receive initial configure & scale events.
		marshal(w.surface, 6, nil, 0) // wl_surface::commit
		wl.displayRoundtrip(w.display)
	}

	wl.displayRoundtrip(w.display)
	if w.libdecorCtx != 0 {
		ld.dispatch(w.libdecorCtx, 0)
	}
	if w.csd != nil {
		w.csd.updateLayout(w)
	}

	w.applySurfaceScale()
	if w.role != backend.WindowRolePanel && w.appMenuManager != 0 && xdg.IsKDE(w.env.XDGCurrentDesktop) {
		w.appMenuRegistrar, _ = dbusmenu.WatchAppMenuRegistrar(func(bool) { w.notifyCapsChanged() })
	}
	w.attachKDEAppMenu()
	wl.displayFlush(w.display)
	return nil
}

// HasAppMenuHost reports true on KDE Wayland when KWin's AppMenu manager
// and an active com.canonical.AppMenu.Registrar daemon are present; false on
// GNOME and other Wayland sessions without a Global Menu host.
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

func (w *Window) activeOutputLogicalSize() (float32, float32) {
	resolve := func(info *wlOutputInfo) (float32, float32) {
		if info == nil || info.modeW <= 0 || info.modeH <= 0 {
			return 0, 0
		}
		sc := integerScale(info.scale)
		if (w.hasFracScale || w.hasPrefScale) && w.scale > 0 {
			sc = w.scale
		}
		return outputLogicalSize(info.modeW, info.modeH, info.transform, sc)
	}
	if w.activeOutput != 0 {
		if sw, sh := resolve(w.outputs[w.activeOutput]); sw > 0 && sh > 0 {
			return sw, sh
		}
	}
	for _, info := range w.outputs {
		if sw, sh := resolve(info); sw > 0 && sh > 0 {
			return sw, sh
		}
	}
	return 0, 0
}

func detectKDEPanelConfig(env backend.Environment) kdePanelConfig {
	if !isKDEDesktop(env.XDGCurrentDesktop) {
		return kdePanelConfig{}
	}
	cfgDir := xdgEnv(env).UserConfigHome()
	if cfgDir == "" {
		return kdePanelConfig{}
	}
	appletsData, err := os.ReadFile(filepath.Join(cfgDir, "plasma-org.kde.plasma.desktop-appletsrc"))
	if err != nil {
		return kdePanelConfig{}
	}
	shellData, _ := os.ReadFile(filepath.Join(cfgDir, "plasmashellrc"))
	return parseKDEPanelConfig(string(appletsData), string(shellData))
}

func (w *Window) applyLayerSurfaceConfig() {
	if w.layerSurface == 0 {
		return
	}
	iw := uint32(max(1, int32(math.Round(float64(w.logicalW)))))
	ih := uint32(max(1, int32(math.Round(float64(w.logicalH)))))
	marshal(w.layerSurface, zwlrLayerSurfaceV1OpSetSize, nil, 0, argUint(iw), argUint(ih))

	screenW, screenH := w.activeOutputLogicalSize()
	xdgDesktop := w.env.XDGCurrentDesktop
	kdeCfg := detectKDEPanelConfig(w.env)
	anchorFlags, top, right, bottom, left := computeLayerAnchor(w.anchor, w.hasAnchor, w.logicalW, w.logicalH, screenW, screenH, xdgDesktop, kdeCfg)
	marshal(w.layerSurface, zwlrLayerSurfaceV1OpSetAnchor, nil, 0, argUint(anchorFlags))
	marshal(w.layerSurface, zwlrLayerSurfaceV1OpSetMargin, nil, 0, argInt(top), argInt(right), argInt(bottom), argInt(left))
	marshal(w.layerSurface, zwlrLayerSurfaceV1OpSetExclusiveZone, nil, 0, argInt(0))

	kbMode := layerKeyboardInteractivityExclusive
	if wl.proxyGetVersion(w.layerSurface) >= 4 {
		kbMode = layerKeyboardInteractivityOnDemand
	}
	marshal(w.layerSurface, zwlrLayerSurfaceV1OpSetKeyboardInteractivity, nil, 0, argUint(kbMode))
}

func (w *Window) unmapSurface() {
	if w.ownsDisplay && len(w.activePopups) > 0 {
		w.dismissPopupsFrom(0)
	} else if !w.ownsDisplay && w.rootOwner != nil && w.xdgPopup != 0 {
		w.rootOwner.dismissPopupsAbove(w)
	}

	w.configured = false
	w.activated = false
	w.wasActivated = false
	w.focused = false
	if cb := w.pacer.reset(); cb != 0 {
		wl.proxyDestroy(cb)
	}
	if w.popupLibdecorGrabbed && w.rootOwner != nil {
		if w.rootOwner.libdecorFrame != 0 && ld.framePopupUngrab != nil && w.rootOwner.seatName != "" {
			sn := cString(w.rootOwner.seatName)
			ld.framePopupUngrab(w.rootOwner.libdecorFrame, &sn[0])
			runtime.KeepAlive(sn)
		}
		w.popupLibdecorGrabbed = false
	}
	w.popupGrabbed = false
	if w.surface != 0 {
		// Commit a nil buffer BEFORE destroying role objects so the surface
		// cleanly unmaps per the xdg-shell specification and can be re-mapped later.
		marshal(w.surface, wlSurfaceOpAttach, nil, 0, argPtr(0), argInt(0), argInt(0))
		marshal(w.surface, wlSurfaceOpCommit, nil, 0)
	}
	if w.xdgPopup != 0 {
		marshal(w.xdgPopup, xdgPopupOpDestroy, nil, wlMarshalFlagDestroy)
		w.xdgPopup = 0
	}
	if w.kdeAppMenu != 0 {
		marshal(w.kdeAppMenu, orgKdeKwinAppmenuOpRelease, nil, wlMarshalFlagDestroy)
		w.kdeAppMenu = 0
	}
	if w.layerSurface != 0 {
		marshal(w.layerSurface, zwlrLayerSurfaceV1OpDestroy, nil, wlMarshalFlagDestroy)
		w.layerSurface = 0
	}
	if w.decoration != 0 {
		marshal(w.decoration, 0, nil, wlMarshalFlagDestroy)
		w.decoration = 0
	}
	if w.csd != nil {
		w.csd.destroy()
		w.csd = nil
	}
	if w.libdecorFrame != 0 {
		ld.frameUnref(w.libdecorFrame)
		w.libdecorFrame = 0
	}
	if w.libdecorCtx != 0 {
		_ = w.takeLibdecorError()
		ld.unref(w.libdecorCtx)
		w.libdecorCtx = 0
		w.libdecorFD = -1
	}
	if w.xdgToplevel != 0 {
		marshal(w.xdgToplevel, 0, nil, wlMarshalFlagDestroy)
		w.xdgToplevel = 0
	}
	if w.xdgSurface != 0 {
		marshal(w.xdgSurface, 0, nil, wlMarshalFlagDestroy)
		w.xdgSurface = 0
	}
	if !w.ownsDisplay && w.rootOwner != nil {
		w.rootOwner.removeActivePopup(w)
		if w.rootOwner.pointerTarget == w {
			w.rootOwner.pointerTarget = nil
			w.rootOwner.pointerSurface = 0
		}
		if w.rootOwner.keyboardTarget == w {
			w.rootOwner.keyboardTarget = nil
			w.rootOwner.keyboardSurface = 0
		}
		w.popupParent = nil
	}
	if w.surface != 0 {
		marshal(w.surface, wlSurfaceOpCommit, nil, 0)
	}
	if w.display != 0 {
		wl.displayFlush(w.display)
	}
}

func (w *Window) initLibdecorFrame(opts backend.WindowOptions) bool {
	ctx := ld.new(w.display, &libdecorIface)
	if ctx == 0 {
		return false
	}
	// Let libdecor finish binding its own Wayland globals before creating the frame.
	wl.displayRoundtrip(w.display)
	ld.dispatch(ctx, 0)

	frame := ld.decorate(ctx, w.surface, &libdecorFrameIface, w.id)
	if frame == 0 {
		ld.unref(ctx)
		return false
	}
	w.libdecorCtx = ctx
	w.libdecorFrame = frame
	w.libdecorFD = int(ld.getFD(ctx))

	w.SetTitle(opts.Title)
	appID := cString("kite")
	ld.frameSetAppID(frame, &appID[0])
	runtime.KeepAlive(appID)

	if !opts.Resizable {
		iw, ih := int32(opts.Width), int32(opts.Height)
		ld.frameSetMinContentSize(frame, iw, ih)
		ld.frameSetMaxContentSize(frame, iw, ih)
		ld.frameUnsetCapabilities(frame, libdecorActionResize)
	} else if opts.MinWidth > 0 || opts.MinHeight > 0 {
		ld.frameSetMinContentSize(frame, int32(opts.MinWidth), int32(opts.MinHeight))
	}

	ld.frameMap(frame)
	for range 40 {
		ld.dispatch(ctx, 10)
		if w.configured {
			break
		}
		wl.displayRoundtrip(w.display)
	}
	// Drain any follow-up GLib/GTK idle work (e.g. initial headerbar paint) after configure.
	for range 16 {
		if ld.dispatch(ctx, 0) <= 0 {
			break
		}
	}
	wl.displayRoundtrip(w.display)
	w.libdecorPumpUntil = time.Now().Add(750 * time.Millisecond)
	return true
}

func (w *Window) drainLibdecor() error {
	if w.libdecorCtx == 0 {
		return nil
	}
	for range 32 {
		if w.libdecorCtx == 0 {
			return nil
		}
		w.inLibdecor = true
		n := ld.dispatch(w.libdecorCtx, 0)
		w.inLibdecor = false
		if w.pendingUnmap {
			w.pendingUnmap = false
			w.unmapSurface()
			return nil
		}
		if n < 0 {
			if err := w.displayErr("libdecor_dispatch"); err != nil {
				return err
			}
			return nil
		}
		if n == 0 {
			return nil
		}
	}
	return nil
}

// hasLibdecorPlugin reports whether a usable libdecor plugin (.so) is installed in
// LIBDECOR_PLUGIN_DIR or the standard system plugin directories. When no plugin is
// present, libdecor_new still succeeds using its blank built-in dummy plugin.
// Additionally, libdecor-gtk.so refuses to initialize unless getpid() == gettid(), so on
// non-main OS threads we only consider non-GTK plugins (such as libdecor-cairo.so).
func hasLibdecorPlugin(pluginDir string) bool {
	onMainThread := unix.Getpid() == unix.Gettid()
	usable := func(matches []string) bool {
		for _, m := range matches {
			if onMainThread || !strings.Contains(filepath.Base(m), "gtk") {
				return true
			}
		}
		return false
	}
	if dir := pluginDir; dir != "" {
		matches, _ := filepath.Glob(filepath.Join(dir, "*.so"))
		return usable(matches)
	}
	patterns := []string{
		"/usr/lib/*/libdecor/plugins-1/*.so",
		"/usr/lib64/libdecor/plugins-1/*.so",
		"/usr/lib/libdecor/plugins-1/*.so",
		"/usr/local/lib/*/libdecor/plugins-1/*.so",
		"/usr/local/lib64/libdecor/plugins-1/*.so",
		"/usr/local/lib/libdecor/plugins-1/*.so",
	}
	for _, pat := range patterns {
		if matches, _ := filepath.Glob(pat); usable(matches) {
			return true
		}
	}
	return false
}

// NativeSurface returns the window's wl_surface and its wl_display.
func (w *Window) NativeSurface() handle.Surface {
	return handle.Wayland{Display: w.display, Surface: w.surface}
}

// Size returns the logical width, logical height, and HiDPI scale factor.
func (w *Window) Size() (width, height, scaleFactor float32) {
	return w.logicalW, w.logicalH, w.scale
}

// SetTitle sets the window title via libdecor or xdg_toplevel.
func (w *Window) SetTitle(title string) {
	if w.closed.Load() {
		return
	}
	w.title = title
	if w.libdecorFrame != 0 {
		buf := cString(title)
		ld.frameSetTitle(w.libdecorFrame, &buf[0])
		runtime.KeepAlive(buf)
		return
	}
	if w.xdgToplevel == 0 {
		return
	}
	buf := cString(title)
	marshal(w.xdgToplevel, 2, nil, 0, argStr(buf)) // xdg_toplevel::set_title
	runtime.KeepAlive(buf)
	if w.csd != nil {
		w.csd.setTitle(w, title)
	}
}

// SetCursor applies the given cursor shape via libwayland-cursor if available.
func (w *Window) SetCursor(shape backend.Cursor) {
	if w.closed.Load() {
		return
	}
	if w.cursorSet && w.cursor == shape {
		return
	}
	w.cursor = shape
	w.cursorSet = true
	if !w.ownsDisplay && w.rootOwner != nil {
		if w.rootOwner.pointerSurface == w.surface {
			w.rootOwner.applyCursorFromNames(cursorNames(shape))
		}
		return
	}
	if w.pointerSurface == w.surface {
		w.applyCursor()
	}
}

func (w *Window) applyCursor() {
	w.applyCursorFromNames(cursorNames(w.cursor))
}

func (w *Window) applyCursorFromNames(names []string) {
	if w.pointer == 0 || w.pointerSerial == 0 || w.shm == 0 || wl.cursorThemeLoad == nil {
		return
	}
	desiredSize := max(int32(24*w.scale), 16)
	if w.cursorTheme == 0 || w.cursorSize != desiredSize {
		if w.cursorTheme != 0 {
			wl.cursorThemeDestroy(w.cursorTheme)
		}
		w.cursorTheme = wl.cursorThemeLoad(nil, desiredSize, w.shm)
		w.cursorSize = desiredSize
	}
	if w.cursorTheme == 0 {
		return
	}
	var cur *wlCursor
	for _, name := range names {
		cname := cString(name)
		cur = wl.cursorThemeGetCursor(w.cursorTheme, &cname[0])
		runtime.KeepAlive(cname)
		if cur != nil {
			break
		}
	}
	if cur == nil {
		return
	}
	if cur.ImageCount == 0 || cur.Images == nil {
		return
	}
	img := *cur.Images
	buf := wl.cursorImageGetBuffer(uintptr(unsafe.Pointer(img)))
	if buf == 0 {
		return
	}
	if w.cursorSurface == 0 && w.compositor != 0 {
		w.cursorSurface = marshal(w.compositor, 0, &wlSurfaceIface, 0, argPtr(0))
	}
	if w.cursorSurface == 0 {
		return
	}
	marshal(w.cursorSurface, 1, nil, 0, argPtr(buf), argInt(0), argInt(0))
	marshal(w.cursorSurface, 2, nil, 0, argInt(0), argInt(0), argInt(int32(img.Width)), argInt(int32(img.Height)))
	marshal(w.cursorSurface, 6, nil, 0)
	marshal(w.pointer, 0, nil, 0, argUint(w.pointerSerial), argPtr(w.cursorSurface), argInt(int32(img.HotspotX)), argInt(int32(img.HotspotY)))
}

// ColorScheme reports the preferred light or dark color scheme from desktop hints.
func (w *Window) ColorScheme() event.ColorScheme {
	w.mu.Lock()
	s := w.colorScheme
	w.mu.Unlock()
	if s != event.ColorSchemeUnknown {
		return s
	}
	return parseColorSchemeOutput("", w.env.GTKTheme, w.env.XDGCurrentDesktop)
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

// SetColorSchemePreference updates the app-level light/dark override and refreshes
// built-in CSD chrome tinting when active.
func (w *Window) SetColorSchemePreference(pref theme.Preference) {
	w.mu.Lock()
	w.theme = w.theme.WithPreference(pref)
	w.colorScheme = w.theme.Scheme
	csd := w.csd
	display := w.display
	w.mu.Unlock()
	if csd != nil {
		csd.renderTitlebar(w)
		if display != 0 {
			wl.displayFlush(display)
		}
	}
}

// BackdropActive reports whether KDE Wayland blur backdrop is currently active on this surface.
func (w *Window) BackdropActive() bool {
	w.mu.Lock()
	active := w.backdropActive
	w.mu.Unlock()
	return active
}

// SetBackdrop requests or clears the KDE Wayland blur backdrop on this surface.
// It returns true when native blur is active, or false on compositors without
// org_kde_kwin_blur_manager (e.g. stock GNOME Wayland), when the typed Linux
// config suppresses backdrops (LinuxBackdropNone), or when cleared to
// BackdropOpaque. BackdropTransparent needs no blur: it only clears the opaque
// region so the surface composites with alpha, and reports true.
func (w *Window) SetBackdrop(b theme.Backdrop) bool {
	return w.applyBackdrop(b)
}

// NeedsAlphaSurface reports whether the GPU swapchain should use translucent
// composite alpha even without a see-through backdrop: partial whole-window
// opacity, custom-titlebar rounded corners, or rounded child xdg_popup menus
// composite cleanly against the Wayland compositor.
func (w *Window) NeedsAlphaSurface() bool {
	if w.transparent || w.transparency > 0 {
		return true
	}
	if w.titleBarStyle == backend.TitleBarCustom && w.role != backend.WindowRolePanel {
		return true
	}
	return !w.ownsDisplay && w.role == backend.WindowRolePanel
}

// SetTransparency adjusts the whole-window transparency. Wayland has no native
// whole-window fade protocol, so it always returns false and the engine fades
// the content through a root layer over the transparent swapchain. Partial
// transparency clears the surface opaque region so premultiplied alpha
// composites.
func (w *Window) SetTransparency(transparency float32) bool {
	transparency = backend.ClampTransparency(transparency)
	w.mu.Lock()
	w.transparency = transparency
	closed := w.closed.Load()
	surface := w.surface
	display := w.display
	w.mu.Unlock()
	if closed || transparency <= 0 || surface == 0 {
		return false
	}
	marshal(surface, wlSurfaceOpSetOpaqueRegion, nil, 0, argPtr(0))
	marshal(surface, wlSurfaceOpCommit, nil, 0)
	if display != 0 {
		wl.displayFlush(display)
	}
	return false
}

// Transparency reports the current whole-window transparency in [0, 1].
func (w *Window) Transparency() float32 {
	w.mu.Lock()
	t := w.transparency
	w.mu.Unlock()
	return t
}

func (w *Window) applyBackdrop(b theme.Backdrop) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	materialBackdrop := b != theme.BackdropOpaque && b != theme.BackdropTransparent
	if materialBackdrop && !wantsNativeBackdrop(w.linuxCfg.BackdropMode) {
		b = theme.BackdropOpaque
	}
	w.backdrop = b
	if !materialBackdrop || b == theme.BackdropOpaque {
		wasActive := w.backdropActive
		if w.bgEffectSurface != 0 {
			marshal(w.bgEffectSurface, extBackgroundEffectSurfaceV1OpSetBlurRegion, nil, 0, argPtr(0))
			marshal(w.bgEffectSurface, extBackgroundEffectSurfaceV1OpDestroy, nil, wlMarshalFlagDestroy)
			w.bgEffectSurface = 0
		}
		if w.kdeBlur != 0 {
			marshal(w.kdeBlur, orgKdeKwinBlurOpRelease, nil, wlMarshalFlagDestroy)
			w.kdeBlur = 0
		}
		if w.blurManager != 0 && w.surface != 0 && wasActive {
			marshal(w.blurManager, orgKdeKwinBlurManagerOpUnset, nil, 0, argPtr(w.surface))
		}
		seeThrough := b == theme.BackdropTransparent && w.surface != 0
		if seeThrough {
			marshal(w.surface, wlSurfaceOpSetOpaqueRegion, nil, 0, argPtr(0))
		}
		if w.surface != 0 && (wasActive || seeThrough) {
			marshal(w.surface, wlSurfaceOpCommit, nil, 0)
		}
		w.backdropActive = seeThrough
		if w.display != 0 && (wasActive || seeThrough) {
			wl.displayFlush(w.display)
		}
		return seeThrough
	}
	if w.surface == 0 {
		w.backdropActive = false
		return false
	}

	// Prefer the upstream Wayland ext-background-effect-v1 protocol (used by
	// KDE Plasma 6.7+ after org_kde_kwin_blur_manager removal).
	if w.bgEffectManager != 0 {
		if w.bgEffectCapsSeen && w.bgEffectCaps&extBackgroundEffectCapBlur == 0 {
			if w.bgEffectSurface != 0 {
				marshal(w.bgEffectSurface, extBackgroundEffectSurfaceV1OpSetBlurRegion, nil, 0, argPtr(0))
				marshal(w.surface, wlSurfaceOpCommit, nil, 0)
				if w.display != 0 {
					wl.displayFlush(w.display)
				}
			}
			w.backdropActive = false
			return false
		}
		if w.compositor != 0 {
			if w.bgEffectSurface == 0 {
				w.bgEffectSurface = marshal(w.bgEffectManager, extBackgroundEffectManagerV1OpGetBackgroundEffect, &extBackgroundEffectSurfaceV1Iface, 0, argPtr(0), argPtr(w.surface))
			}
			if w.bgEffectSurface != 0 {
				if w.setExtBlurRegionLocked() {
					marshal(w.surface, wlSurfaceOpSetOpaqueRegion, nil, 0, argPtr(0))
					marshal(w.surface, wlSurfaceOpCommit, nil, 0)
					w.backdropActive = true
					if w.display != 0 {
						wl.displayFlush(w.display)
					}
					return true
				}
			}
		}
	}

	// Fallback for KDE Plasma 5 / 6.0-6.6 via org_kde_kwin_blur_manager.
	if w.blurManager == 0 {
		w.backdropActive = false
		return false
	}
	if w.kdeBlur == 0 {
		w.kdeBlur = marshal(w.blurManager, orgKdeKwinBlurManagerOpCreate, &orgKdeKwinBlurIface, 0, argPtr(0), argPtr(w.surface))
		if w.kdeBlur == 0 {
			w.backdropActive = false
			return false
		}
	}
	w.setKDEBlurRegionLocked()
	marshal(w.surface, wlSurfaceOpSetOpaqueRegion, nil, 0, argPtr(0))
	marshal(w.surface, wlSurfaceOpCommit, nil, 0)
	w.backdropActive = true
	if w.display != 0 {
		wl.displayFlush(w.display)
	}
	return true
}

const panelBlurCornerRadius int32 = 10

func blurRegionRects(w, h, radius int32) [][4]int32 {
	if w <= 0 || h <= 0 {
		return nil
	}
	r := min(radius, min(w/2, h/2))
	if r <= 0 {
		return [][4]int32{{0, 0, w, h}}
	}
	rects := make([][4]int32, 0, int(r)*2+1)
	rf := float64(r)
	for i := range r {
		dy := rf - (float64(i) + 0.5)
		span := math.Sqrt(max(0, rf*rf-dy*dy))
		inset := int32(math.Round(rf - span))
		if rw := w - 2*inset; rw > 0 {
			rects = append(rects, [4]int32{inset, i, rw, 1})
		}
	}
	if mid := h - 2*r; mid > 0 {
		rects = append(rects, [4]int32{0, r, w, mid})
	}
	for i := r - 1; i >= 0; i-- {
		dy := rf - (float64(i) + 0.5)
		span := math.Sqrt(max(0, rf*rf-dy*dy))
		inset := int32(math.Round(rf - span))
		if rw := w - 2*inset; rw > 0 {
			rects = append(rects, [4]int32{inset, h - 1 - i, rw, 1})
		}
	}
	return rects
}

func (w *Window) createBlurRegionLocked() uintptr {
	if w.compositor == 0 {
		return 0
	}
	reg := marshal(w.compositor, wlCompositorOpCreateRegion, &wlRegionIface, 0, argPtr(0))
	if reg == 0 {
		return 0
	}
	bw := max(int32(1), int32(math.Round(float64(w.logicalW))))
	bh := max(int32(1), int32(math.Round(float64(w.logicalH))))
	var radius int32
	if w.role == backend.WindowRolePanel {
		if !w.ownsDisplay {
			if xdg.IsKDE(w.env.XDGCurrentDesktop) {
				radius = 6
			} else {
				radius = 12
			}
		} else {
			radius = panelBlurCornerRadius
		}
	}
	for _, rc := range blurRegionRects(bw, bh, radius) {
		marshal(reg, wlRegionOpAdd, nil, 0, argInt(rc[0]), argInt(rc[1]), argInt(rc[2]), argInt(rc[3]))
	}
	return reg
}

func (w *Window) setExtBlurRegionLocked() bool {
	if w.bgEffectSurface == 0 {
		return false
	}
	reg := w.createBlurRegionLocked()
	if reg == 0 {
		return false
	}
	marshal(w.bgEffectSurface, extBackgroundEffectSurfaceV1OpSetBlurRegion, nil, 0, argPtr(reg))
	marshal(reg, wlRegionOpDestroy, nil, wlMarshalFlagDestroy)
	return true
}

func (w *Window) setKDEBlurRegionLocked() {
	if w.kdeBlur == 0 {
		return
	}
	if w.role == backend.WindowRolePanel {
		if reg := w.createBlurRegionLocked(); reg != 0 {
			marshal(w.kdeBlur, orgKdeKwinBlurOpSetRegion, nil, 0, argPtr(reg))
			marshal(w.kdeBlur, orgKdeKwinBlurOpCommit, nil, 0)
			marshal(reg, wlRegionOpDestroy, nil, wlMarshalFlagDestroy)
			return
		}
	}
	marshal(w.kdeBlur, orgKdeKwinBlurOpSetRegion, nil, 0, argPtr(0))
	marshal(w.kdeBlur, orgKdeKwinBlurOpCommit, nil, 0)
}

// SetIMECaretRect updates zwp_text_input_v3 enablement and cursor rectangle.
func (w *Window) SetIMECaretRect(rect geom.Rect, active bool) {
	action, q := w.ime.update(rect, active)
	if action == imeActionNone || w.textInput == 0 || !w.textInputEntered {
		return
	}
	switch action {
	case imeActionEnable:
		w.sendTextInputEnable(q)
	case imeActionUpdateRect:
		w.sendTextInputCursorRect(q)
	case imeActionDisable:
		w.sendTextInputDisable()
	}
}

func (w *Window) ensureTextInput() {
	if w.textInput != 0 || w.textInputManager == 0 || w.seat == 0 {
		return
	}
	w.textInput = marshal(w.textInputManager, 1, &zwpTextInputV3Iface, 0, argPtr(0), argPtr(w.seat))
	if w.textInput != 0 {
		wl.proxyAddListener(w.textInput, unsafe.Pointer(&textInputListener[0]), w.id)
	}
}

func (w *Window) sendTextInputEnable(q imeCursorRect) {
	if w.textInput == 0 {
		return
	}
	marshal(w.textInput, 1, nil, 0) // enable
	marshal(w.textInput, 6, nil, 0, argInt(q.x), argInt(q.y), argInt(q.w), argInt(q.h))
	marshal(w.textInput, 7, nil, 0) // commit
	if w.display != 0 {
		wl.displayFlush(w.display)
	}
}

func (w *Window) sendTextInputCursorRect(q imeCursorRect) {
	if w.textInput == 0 {
		return
	}
	marshal(w.textInput, 6, nil, 0, argInt(q.x), argInt(q.y), argInt(q.w), argInt(q.h))
	marshal(w.textInput, 7, nil, 0) // commit
	if w.display != 0 {
		wl.displayFlush(w.display)
	}
}

func (w *Window) sendTextInputDisable() {
	if w.textInput == 0 {
		return
	}
	marshal(w.textInput, 2, nil, 0) // disable
	marshal(w.textInput, 7, nil, 0) // commit
	if w.display != 0 {
		wl.displayFlush(w.display)
	}
}

// SetAppMenu exports the window's application menu over com.canonical.dbusmenu
// and advertises it to KDE KWin via org_kde_kwin_appmenu when supported.
func (w *Window) SetAppMenu(m menu.Menu) {
	if w.closed.Load() || !w.ownsDisplay || w.role == backend.WindowRolePanel {
		return
	}
	if w.app != nil && !w.app.onLoopThread() {
		cloned := m.Clone()
		w.app.post(func() { w.SetAppMenu(cloned) })
		return
	}
	if m.IsEmpty() {
		if w.kdeAppMenu != 0 {
			marshal(w.kdeAppMenu, orgKdeKwinAppmenuOpRelease, nil, wlMarshalFlagDestroy)
			w.kdeAppMenu = 0
		}
		if w.appMenu != nil {
			_ = w.appMenu.Close()
			w.appMenu = nil
		}
		if w.display != 0 {
			wl.displayFlush(w.display)
		}
		return
	}
	if w.appMenuManager == 0 {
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
	}
	w.appMenu.SetMenu(m)
	w.attachKDEAppMenu()
}

func (w *Window) attachKDEAppMenu() {
	if w.appMenu == nil || w.appMenuManager == 0 || w.surface == 0 || w.kdeAppMenu != 0 {
		return
	}
	obj := marshal(w.appMenuManager, orgKdeKwinAppmenuManagerOpCreate, &orgKdeKwinAppmenuIface, 0, argPtr(0), argPtr(w.surface))
	if obj == 0 {
		return
	}
	w.kdeAppMenu = obj
	svc := cString(w.appMenu.ServiceName())
	path := cString(string(w.appMenu.ObjectPath()))
	marshal(w.kdeAppMenu, orgKdeKwinAppmenuOpSetAddress, nil, 0, argStr(svc), argStr(path))
	runtime.KeepAlive(svc)
	runtime.KeepAlive(path)
	if w.display != 0 {
		wl.displayFlush(w.display)
	}
}

// ShowWindowMenu invokes the compositor's native window system menu at logical
// window coordinates (x, y) using the active seat and last pointer serial.
func (w *Window) ShowWindowMenu(x, y float32) bool {
	if w.closed.Load() || w.display == 0 || w.seat == 0 || w.pointerSerial == 0 {
		return false
	}
	ix := int32(math.Round(float64(x)))
	iy := int32(math.Round(float64(y)))
	if w.xdgToplevel != 0 {
		marshal(w.xdgToplevel, xdgToplevelOpShowWindowMenu, nil, 0,
			argPtr(w.seat), argUint(w.pointerSerial), argInt(ix), argInt(iy))
		wl.displayFlush(w.display)
		return true
	}
	if w.libdecorFrame != 0 && ld.frameShowWindowMenu != nil {
		ld.frameShowWindowMenu(w.libdecorFrame, w.seat, w.pointerSerial, ix, iy)
		wl.displayFlush(w.display)
		return true
	}
	return false
}

// StartDrag requests a compositor-driven window move using the last input
// serial on the active seat.
func (w *Window) StartDrag() {
	serial := w.lastInputSerial
	if serial == 0 {
		serial = w.pointerSerial
	}
	if w.closed.Load() || w.display == 0 || w.seat == 0 || serial == 0 {
		return
	}
	if w.xdgToplevel != 0 {
		w.releaseActiveButton()
		marshal(w.xdgToplevel, xdgToplevelOpMove, nil, 0, argPtr(w.seat), argUint(serial))
		wl.displayFlush(w.display)
		return
	}
	if w.libdecorFrame != 0 && ld.frameMove != nil {
		w.releaseActiveButton()
		ld.frameMove(w.libdecorFrame, w.seat, serial)
		wl.displayFlush(w.display)
	}
}

// StartResize requests a compositor-driven resize along edge using the last
// input serial on the active seat.
func (w *Window) StartResize(edge backend.ResizeEdge) {
	wlEdge := resizeEdge(edge)
	serial := w.lastInputSerial
	if serial == 0 {
		serial = w.pointerSerial
	}
	if w.closed.Load() || w.display == 0 || w.seat == 0 || serial == 0 || wlEdge == xdgResizeEdgeNone {
		return
	}
	if w.xdgToplevel != 0 {
		w.releaseActiveButton()
		marshal(w.xdgToplevel, xdgToplevelOpResize, nil, 0, argPtr(w.seat), argUint(serial), argUint(wlEdge))
		wl.displayFlush(w.display)
		return
	}
	if w.libdecorFrame != 0 && ld.frameResize != nil {
		w.releaseActiveButton()
		ld.frameResize(w.libdecorFrame, w.seat, serial, wlEdge)
		wl.displayFlush(w.display)
	}
}

// Minimize requests the compositor to iconify the window.
func (w *Window) Minimize() {
	if w.closed.Load() || w.display == 0 {
		return
	}
	w.minimized = true
	if w.xdgToplevel != 0 {
		marshal(w.xdgToplevel, xdgToplevelOpSetMinimized, nil, 0)
		wl.displayFlush(w.display)
		return
	}
	if w.libdecorFrame != 0 && ld.frameSetMinimized != nil {
		ld.frameSetMinimized(w.libdecorFrame)
		wl.displayFlush(w.display)
	}
}

// ToggleMaximize maximizes the window when restored and un-maximizes it when
// maximized; the compositor confirms the state via xdg_toplevel::configure.
func (w *Window) ToggleMaximize() {
	if w.closed.Load() || w.display == 0 {
		return
	}
	if w.xdgToplevel != 0 {
		if w.maximized {
			marshal(w.xdgToplevel, xdgToplevelOpUnsetMaximized, nil, 0)
		} else {
			marshal(w.xdgToplevel, xdgToplevelOpSetMaximized, nil, 0)
		}
		wl.displayFlush(w.display)
		return
	}
	if w.libdecorFrame == 0 {
		return
	}
	if w.maximized {
		if ld.frameUnsetMaximized != nil {
			ld.frameUnsetMaximized(w.libdecorFrame)
		}
	} else if ld.frameSetMaximized != nil {
		ld.frameSetMaximized(w.libdecorFrame)
	}
	wl.displayFlush(w.display)
}

// Maximized reports the maximized state last confirmed by
// xdg_toplevel::configure.
func (w *Window) Maximized() bool {
	return w.maximized
}

// ControlsOnLeft reports false on Linux, where caption buttons (when drawn by
// the app) render on the trailing (right) edge of the titlebar.
func (w *Window) ControlsOnLeft() bool {
	return false
}

// SafeInset returns zero: frameless custom-titlebar Wayland windows own the
// full surface with no native caption-button overlay.
func (w *Window) SafeInset() geom.Edges {
	return geom.Edges{}
}

// SetTitleBarStyle switches the window between compositor-provided decorations
// and a custom titlebar at runtime: zxdg_toplevel_decoration_v1 mode flips
// between server-side and client-side, and libdecor frames toggle visibility.
// It returns true when a native decoration handle was updated.
func (w *Window) SetTitleBarStyle(s backend.TitleBarStyle) bool {
	if w.closed.Load() || w.display == 0 || w.role == backend.WindowRolePanel {
		return false
	}
	custom := s == backend.TitleBarCustom
	w.titleBarStyle = s
	w.frameless = custom
	updated := false
	if w.decoration != 0 {
		mode := xdgDecorationModeServerSide
		if custom {
			mode = 1 // client_side
		}
		marshal(w.decoration, 1, nil, 0, argUint(mode)) // zxdg_toplevel_decoration_v1::set_mode
		marshal(w.surface, wlSurfaceOpCommit, nil, 0)
		wl.displayFlush(w.display)
		updated = true
	} else if w.libdecorFrame != 0 && ld.frameSetVisibility != nil {
		ld.frameSetVisibility(w.libdecorFrame, !custom)
		updated = true
	}
	if custom {
		w.applySurfaceTransparency()
	}
	return updated || w.xdgToplevel != 0
}

// ID returns the window's identity within the backend.
func (w *Window) ID() backend.WindowID { return w.winID }

// Show maps the window or panel surface if currently hidden and raises/activates it.
func (w *Window) Show() {
	if w.closed.Load() {
		return
	}
	if w.app != nil && !w.app.onLoopThread() {
		w.app.post(w.Show)
		return
	}
	w.pendingUnmap = false
	if w.visible {
		w.requestActivation()
		w.needFrame = true
		w.Wake()
		return
	}
	if !w.ownsDisplay {
		// Child xdg_popup windows are mapped exclusively via ShowRelativeToParent.
		return
	}
	w.visible = true
	if err := w.mapSurface(); err != nil {
		w.visible = false
		return
	}
	// Trigger a resize so Vulkan rebuilds a fresh swapchain onto the newly mapped
	// role surface and marks the engine dirty to submit the initial frame buffer.
	if w.handler.OnResize != nil {
		w.handler.OnResize(w.logicalW, w.logicalH, w.scale)
	}
	w.requestActivation()
	w.needFrame = true
	w.Wake()
	if w.handler.OnVisibilityChange != nil {
		w.handler.OnVisibilityChange(true)
	}
}

// Hide unmaps the window or panel surface and notifies OnVisibilityChange.
func (w *Window) Hide() {
	if w.closed.Load() {
		return
	}
	if w.app != nil && !w.app.onLoopThread() {
		w.app.post(w.Hide)
		return
	}
	if !w.visible {
		return
	}
	wasFocused := w.focused
	w.visible = false
	if w.inLibdecor {
		// Defer tearing down libdecorCtx/libdecorFrame until ld.dispatch returns
		// so we never free the libdecor context while it is on the C call stack.
		w.pendingUnmap = true
	} else {
		w.unmapSurface()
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
	return w.visible && !w.closed.Load()
}

// SetSize updates the logical dimensions of the window or panel.
func (w *Window) SetSize(width, height float32) {
	if w.closed.Load() || width <= 0 || height <= 0 {
		return
	}
	if w.app != nil && !w.app.onLoopThread() {
		w.app.post(func() { w.SetSize(width, height) })
		return
	}
	changed := w.logicalW != width || w.logicalH != height
	w.logicalW = width
	w.logicalH = height
	if w.layerSurface != 0 {
		w.applyLayerSurfaceConfig()
	} else if w.xdgToplevel != 0 && !w.resizable {
		iw := int32(math.Round(float64(width)))
		ih := int32(math.Round(float64(height)))
		if w.decorMode == decorationBuiltinCSD {
			ih += csdTitlebarHeight
		}
		marshal(w.xdgToplevel, xdgToplevelOpSetMinSize, nil, 0, argInt(iw), argInt(ih))
		marshal(w.xdgToplevel, xdgToplevelOpSetMaxSize, nil, 0, argInt(iw), argInt(ih))
	}
	w.applySurfaceScale()
	if w.csd != nil {
		w.csd.updateLayout(w)
	}
	if !w.inFrame {
		// When called outside OnFrame, commit and flush immediately. When called
		// inside OnFrame (e.g. auto-height syncAutoHeight before Present), leave
		// the double-buffered layer size and viewport pending so Vulkan's
		// vkQueuePresentKHR commits the new size and new buffer atomically in a
		// single Wayland frame (preventing 1-frame resize flicker).
		if w.layerSurface != 0 && w.surface != 0 {
			marshal(w.surface, wlSurfaceOpCommit, nil, 0)
		}
		if w.display != 0 {
			wl.displayFlush(w.display)
		}
	}
	if changed && w.handler.OnResize != nil {
		w.handler.OnResize(w.logicalW, w.logicalH, w.scale)
	}
	if !w.inFrame {
		w.needFrame = true
		w.Wake()
	}
}

// ShowAnchored positions the panel relative to anchor (when supported by
// zwlr_layer_shell_v1) and shows it.
func (w *Window) ShowAnchored(anchor geom.Rect, hasAnchor bool) {
	if w.closed.Load() {
		return
	}
	if w.app != nil && !w.app.onLoopThread() {
		w.app.post(func() { w.ShowAnchored(anchor, hasAnchor) })
		return
	}
	w.anchor = anchor
	w.hasAnchor = hasAnchor
	if w.visible && w.layerSurface != 0 {
		w.applyLayerSurfaceConfig()
		marshal(w.surface, wlSurfaceOpCommit, nil, 0)
		if w.display != 0 {
			wl.displayFlush(w.display)
		}
		w.needFrame = true
		w.Wake()
		return
	}
	w.Show()
}

// SetPinned controls whether a panel suppresses automatic HideOnBlur dismissal.
func (w *Window) SetPinned(pinned bool) {
	if w.closed.Load() {
		return
	}
	if w.app != nil && !w.app.onLoopThread() {
		w.app.post(func() { w.SetPinned(pinned) })
		return
	}
	w.pinned = pinned
}

func (w *Window) createActivationToken() string {
	if w.xdgActivation == 0 || w.display == 0 {
		return ""
	}
	tok := marshal(w.xdgActivation, xdgActivationV1OpGetActivationToken, &xdgActivationTokenV1Iface, 0, argPtr(0))
	if tok == 0 {
		return ""
	}
	w.activationToken = ""
	wl.proxyAddListener(tok, unsafe.Pointer(&activationTokenListener[0]), w.id)
	if w.seat != 0 && w.lastInputSerial != 0 {
		marshal(tok, xdgActivationTokenV1OpSetSerial, nil, 0, argUint(w.lastInputSerial), argPtr(w.seat))
	}
	appID := cString("kite")
	marshal(tok, xdgActivationTokenV1OpSetAppId, nil, 0, argStr(appID))
	runtime.KeepAlive(appID)
	if w.surface != 0 && w.visible {
		marshal(tok, xdgActivationTokenV1OpSetSurface, nil, 0, argPtr(w.surface))
	}
	marshal(tok, xdgActivationTokenV1OpCommit, nil, 0)
	wl.displayRoundtrip(w.display)
	marshal(tok, xdgActivationTokenV1OpDestroy, nil, wlMarshalFlagDestroy)
	return w.activationToken
}

func (w *Window) requestActivation() {
	if w.xdgActivation == 0 || w.surface == 0 || w.display == 0 {
		return
	}
	var token string
	if w.app != nil {
		w.app.mu.Lock()
		src := w.app.lastInputWin
		w.app.mu.Unlock()
		if src != nil && !src.closed.Load() && src.ownsDisplay {
			token = src.createActivationToken()
		}
	}
	if token == "" {
		token = w.createActivationToken()
	}
	if token == "" {
		return
	}
	ctok := cString(token)
	marshal(w.xdgActivation, xdgActivationV1OpActivate, nil, 0, argStr(ctok), argPtr(w.surface))
	runtime.KeepAlive(ctok)
	wl.displayFlush(w.display)
}

// SyncFrame notifies the Wayland surface whether the current OnFrame turn
// submitted a frame. When presented is false, any uncommitted
// wl_surface.frame callback is released immediately so subsequent input frames
// never stall waiting for a wl_callback.done that will never arrive.
func (w *Window) SyncFrame(presented bool) {
	if stale := w.pacer.endFrame(presented); stale != 0 {
		wl.proxyDestroy(stale)
	}
}

func (w *Window) rootDisplayWindow() *Window {
	if w.rootOwner != nil {
		return w.rootOwner
	}
	return w
}

func (w *Window) resolveSurface(surface uintptr) *Window {
	if surface == 0 {
		return nil
	}
	if surface == w.surface {
		return w
	}
	if w.childSurfaces != nil {
		if child := w.childSurfaces[surface]; child != nil && !child.closed.Load() {
			return child
		}
	}
	return nil
}

func (w *Window) removeActivePopup(p *Window) {
	for i, cur := range w.activePopups {
		if cur == p {
			w.activePopups = append(w.activePopups[:i], w.activePopups[i+1:]...)
			return
		}
	}
}

func (w *Window) dismissPopupsFrom(idx int) {
	if idx < 0 {
		idx = 0
	}
	for len(w.activePopups) > idx {
		top := w.activePopups[len(w.activePopups)-1]
		w.activePopups = w.activePopups[:len(w.activePopups)-1]
		if top != nil && top.visible {
			top.Hide()
		}
	}
}

func (w *Window) dismissPopupsAbove(p *Window) {
	for i, cur := range w.activePopups {
		if cur == p {
			w.dismissPopupsFrom(i + 1)
			return
		}
	}
}

// OpenChildPopup creates a hidden Wayland surface sharing this window's
// wl_display connection so it can be mapped as an xdg_popup parented to this
// window or to another child popup on the same connection.
func (w *Window) OpenChildPopup(opts backend.WindowOptions, handler backend.Handler) (*Window, error) {
	root := w.rootDisplayWindow()
	if root.closed.Load() || root.display == 0 || root.compositor == 0 || root.xdgWmBase == 0 {
		return nil, errors.New("wayland: parent display unavailable for child popup")
	}
	waker, err := wake.NewWaker()
	if err != nil {
		return nil, fmt.Errorf("wayland: child popup waker: %w", err)
	}

	width := opts.Width
	if width <= 0 {
		width = 220
	}
	height := opts.Height
	if height <= 0 {
		height = 120
	}

	childTheme := root.Theme()
	if opts.ColorSchemePreference != theme.PreferenceSystem {
		childTheme = childTheme.WithPreference(opts.ColorSchemePreference)
	}
	childTransparency := backend.ClampTransparency(opts.Transparency)
	child := &Window{
		display:          root.display,
		displayFD:        root.displayFD,
		ownsDisplay:      false,
		rootOwner:        root,
		compositor:       root.compositor,
		xdgWmBase:        root.xdgWmBase,
		seat:             root.seat,
		shm:              root.shm,
		fracScaleManager: root.fracScaleManager,
		viewporter:       root.viewporter,
		blurManager:      root.blurManager,
		bgEffectManager:  root.bgEffectManager,
		bgEffectCaps:     root.bgEffectCaps,
		bgEffectCapsSeen: root.bgEffectCapsSeen,
		waker:            waker,
		handler:          handler,
		app:              root.app,
		title:            opts.Title,
		logicalW:         width,
		logicalH:         height,
		scale:            root.scale,
		role:             backend.WindowRolePanel,
		titleBarStyle:    opts.TitleBarStyle,
		frameless:        true,
		visible:          false,
		winID:            backend.NewWindowID(),
		backdrop:         opts.Backdrop,
		theme:            childTheme,
		colorScheme:      childTheme.Scheme,
		transparent:      wantsTransparentSurface(opts),
		linuxCfg:         root.linuxCfg,
		env:              root.env,
		transparency:     childTransparency,
	}
	child.id = registerWindow(child)

	child.surface = marshal(root.compositor, 0, &wlSurfaceIface, 0, argPtr(0))
	if child.surface == 0 {
		child.dispose()
		return nil, errors.New("wayland: failed to create child popup wl_surface")
	}
	wl.proxyAddListener(child.surface, unsafe.Pointer(&surfaceListener[0]), child.id)

	if root.fracScaleManager != 0 {
		child.fracScale = marshal(root.fracScaleManager, 1, &wpFractionalScaleV1Iface, 0, argPtr(0), argPtr(child.surface))
		if child.fracScale != 0 {
			wl.proxyAddListener(child.fracScale, unsafe.Pointer(&fractionalScaleListner[0]), child.id)
		}
		if root.viewporter != 0 {
			child.viewport = marshal(root.viewporter, 1, &wpViewportIface, 0, argPtr(0), argPtr(child.surface))
		}
	}

	if root.childSurfaces == nil {
		root.childSurfaces = make(map[uintptr]*Window)
	}
	root.childSurfaces[child.surface] = child

	child.applySurfaceScale()
	if opts.Backdrop != theme.BackdropOpaque {
		child.applyBackdrop(opts.Backdrop)
	}
	child.applySurfaceTransparency()
	wl.displayFlush(root.display)

	if root.app != nil {
		root.app.mu.Lock()
		if !root.app.quit.Load() {
			root.app.windows = append(root.app.windows, child)
		}
		root.app.mu.Unlock()
		root.app.Wake()
	}
	return child, nil
}

func (w *Window) parentPopupAnchor(anchor geom.Rect) (parentXdg, parentLayer uintptr, offX, offY int32, ok bool) {
	if !w.visible || w.closed.Load() {
		return 0, 0, 0, 0, false
	}
	if w.libdecorFrame != 0 && ld.frameGetXdgSurface != nil {
		parentXdg = ld.frameGetXdgSurface(w.libdecorFrame)
		if parentXdg == 0 {
			return 0, 0, 0, 0, false
		}
		if ld.frameTranslateCoordinate != nil {
			sx := int32(math.Round(float64(anchor.Origin.X)))
			sy := int32(math.Round(float64(anchor.Origin.Y)))
			var fx, fy int32
			ld.frameTranslateCoordinate(w.libdecorFrame, sx, sy, &fx, &fy)
			offX = fx - sx
			offY = fy - sy
		}
		return parentXdg, 0, offX, offY, true
	}
	if w.xdgSurface != 0 {
		if w.decorMode == decorationBuiltinCSD {
			offY = csdTitlebarHeight
		}
		return w.xdgSurface, 0, 0, offY, true
	}
	if w.layerSurface != 0 {
		return 0, w.layerSurface, 0, 0, true
	}
	return 0, 0, 0, 0, false
}

func (w *Window) createPopupPositioner(anchor geom.Rect, offX, offY int32, width, height float32) (uintptr, popupPositionerParams) {
	p := computePopupPositioner(anchor, offX, offY, width, height)
	pos := marshal(w.xdgWmBase, xdgWmBaseOpCreatePositioner, &xdgPositionerIface, 0, argPtr(0))
	if pos == 0 {
		return 0, p
	}
	marshal(pos, xdgPositionerOpSetSize, nil, 0, argInt(p.width), argInt(p.height))
	marshal(pos, xdgPositionerOpSetAnchorRect, nil, 0, argInt(p.anchorX), argInt(p.anchorY), argInt(p.anchorW), argInt(p.anchorH))
	marshal(pos, xdgPositionerOpSetAnchor, nil, 0, argUint(p.anchor))
	marshal(pos, xdgPositionerOpSetGravity, nil, 0, argUint(p.gravity))
	marshal(pos, xdgPositionerOpSetConstraintAdjustment, nil, 0, argUint(p.constraintAdjustment))
	if p.offsetX != 0 || p.offsetY != 0 {
		marshal(pos, xdgPositionerOpSetOffset, nil, 0, argInt(p.offsetX), argInt(p.offsetY))
	}
	if wl.proxyGetVersion(pos) >= 3 {
		marshal(pos, xdgPositionerOpSetReactive, nil, 0)
	}
	return pos, p
}

func (w *Window) repositionRelative(parentWin *Window, anchor geom.Rect, width, height float32) bool {
	if w.closed.Load() || w.xdgPopup == 0 || !w.visible || w.popupParent != parentWin {
		return false
	}
	if wl.proxyGetVersion(w.xdgPopup) < 3 {
		return false
	}
	root := w.rootDisplayWindow()
	if parentWin.rootDisplayWindow() != root {
		return false
	}

	// Dismiss any deeper submenus above this popup before repositioning in place.
	root.dismissPopupsAbove(w)

	_, _, offX, offY, ok := parentWin.parentPopupAnchor(anchor)
	if !ok {
		return false
	}
	pos, p := w.createPopupPositioner(anchor, offX, offY, width, height)
	if pos == 0 {
		return false
	}
	w.repositionToken++
	marshal(w.xdgPopup, xdgPopupOpReposition, nil, 0, argPtr(pos), argUint(w.repositionToken))
	marshal(pos, xdgPositionerOpDestroy, nil, wlMarshalFlagDestroy)

	w.logicalW = float32(p.width)
	w.logicalH = float32(p.height)
	w.scale = root.scale
	wl.displayRoundtrip(w.display)
	w.applySurfaceScale()
	wl.displayFlush(w.display)

	if w.xdgPopup == 0 || !w.visible {
		return false
	}
	w.needFrame = true
	w.Wake()
	return true
}

// ShowRelativeToParent maps this child popup as an xdg_popup anchored relative
// to parent's logical client coordinates. On xdg_shell v3+ compositors, an
// already-mapped popup with the same parent is repositioned in place so active
// pointer/keyboard grabs stay intact without flicker.
func (w *Window) ShowRelativeToParent(parent *Window, anchor geom.Rect, width, height float32, grab bool) bool {
	if parent != nil {
		if w.repositionRelative(parent, anchor, width, height) {
			return true
		}
	}
	if w.showRelativeOnce(parent, anchor, width, height, grab) {
		return true
	}
	if grab {
		// Some compositors (e.g. Mutter) dismiss xdg_popup::grab immediately when a
		// menu is opened on button release (after the implicit pointer grab ended).
		// Retry once without an explicit grab; same-client clicks and parent
		// deactivation still dismiss the popup cleanly.
		return w.showRelativeOnce(parent, anchor, width, height, false)
	}
	return false
}

func (w *Window) showRelativeOnce(parent *Window, anchor geom.Rect, width, height float32, grab bool) bool {
	if w.closed.Load() || w.surface == 0 || w.xdgWmBase == 0 {
		return false
	}
	parentWin := parent
	if parentWin == nil {
		return false
	}
	root := w.rootDisplayWindow()
	if parentWin.rootDisplayWindow() != root {
		return false
	}

	// If this popup is already mapped, unmap cleanly (LIFO) before remapping.
	if w.xdgPopup != 0 || w.xdgSurface != 0 {
		w.visible = false
		w.unmapSurface()
	}

	parentXdg, parentLayer, offX, offY, ok := parentWin.parentPopupAnchor(anchor)
	if !ok {
		return false
	}

	pos, p := w.createPopupPositioner(anchor, offX, offY, width, height)
	if pos == 0 {
		return false
	}

	xdgSurf := marshal(w.xdgWmBase, xdgWmBaseOpGetXdgSurface, &xdgSurfaceIface, 0, argPtr(0), argPtr(w.surface))
	if xdgSurf == 0 {
		marshal(pos, xdgPositionerOpDestroy, nil, wlMarshalFlagDestroy)
		return false
	}
	wl.proxyAddListener(xdgSurf, unsafe.Pointer(&xdgSurfaceListener[0]), w.id)

	popup := marshal(xdgSurf, xdgSurfaceOpGetPopup, &xdgPopupIface, 0, argPtr(0), argPtr(parentXdg), argPtr(pos))
	marshal(pos, xdgPositionerOpDestroy, nil, wlMarshalFlagDestroy)
	if popup == 0 {
		marshal(xdgSurf, xdgSurfaceOpDestroy, nil, wlMarshalFlagDestroy)
		return false
	}
	wl.proxyAddListener(popup, unsafe.Pointer(&xdgPopupListener[0]), w.id)

	if parentLayer != 0 {
		marshal(parentLayer, zwlrLayerSurfaceV1OpGetPopup, nil, 0, argPtr(popup))
	}

	w.xdgSurface = xdgSurf
	w.xdgPopup = popup
	w.popupParent = parentWin
	w.popupGrabbed = false
	w.popupLibdecorGrabbed = false
	w.logicalW = float32(p.width)
	w.logicalH = float32(p.height)
	w.scale = root.scale
	w.configured = false
	w.visible = true

	grabbed := false
	if grab && root.seat != 0 && root.lastInputSerial != 0 {
		marshal(popup, xdgPopupOpGrab, nil, 0, argPtr(root.seat), argUint(root.lastInputSerial))
		w.popupGrabbed = true
		grabbed = true
	}

	root.activePopups = append(root.activePopups, w)
	w.applySurfaceScale()
	marshal(w.surface, wlSurfaceOpCommit, nil, 0)
	if grabbed && root.libdecorFrame != 0 && ld.framePopupGrab != nil && root.seatName != "" {
		sn := cString(root.seatName)
		ld.framePopupGrab(root.libdecorFrame, &sn[0])
		runtime.KeepAlive(sn)
		w.popupLibdecorGrabbed = true
	}
	wl.displayRoundtrip(w.display)
	wl.displayFlush(w.display)

	// If the compositor dismissed the popup immediately (e.g. stale grab serial),
	// report false so ShowRelativeToParent can retry or fall back cleanly.
	if w.xdgPopup == 0 || !w.visible {
		return false
	}
	w.needFrame = true
	w.Wake()
	return true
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

// Close marks the window closed and wakes the event loop.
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
	unregisterWindow(w.id)
	if w.ownsDisplay && len(w.activePopups) > 0 {
		w.dismissPopupsFrom(0)
	} else if !w.ownsDisplay && w.rootOwner != nil {
		if w.xdgPopup != 0 {
			w.rootOwner.dismissPopupsAbove(w)
		}
		if w.popupLibdecorGrabbed && w.rootOwner.libdecorFrame != 0 && ld.framePopupUngrab != nil && w.rootOwner.seatName != "" {
			sn := cString(w.rootOwner.seatName)
			ld.framePopupUngrab(w.rootOwner.libdecorFrame, &sn[0])
			runtime.KeepAlive(sn)
		}
		w.popupLibdecorGrabbed = false
		w.rootOwner.removeActivePopup(w)
		if w.surface != 0 && w.rootOwner.childSurfaces != nil {
			delete(w.rootOwner.childSurfaces, w.surface)
		}
		if w.rootOwner.pointerTarget == w {
			w.rootOwner.pointerTarget = nil
			w.rootOwner.pointerSurface = 0
		}
		if w.rootOwner.keyboardTarget == w {
			w.rootOwner.keyboardTarget = nil
			w.rootOwner.keyboardSurface = 0
		}
	}
	if cb := w.pacer.reset(); cb != 0 {
		wl.proxyDestroy(cb)
	}
	if w.viewport != 0 {
		marshal(w.viewport, 0, nil, wlMarshalFlagDestroy)
		w.viewport = 0
	}
	if w.fracScale != 0 {
		marshal(w.fracScale, 0, nil, wlMarshalFlagDestroy)
		w.fracScale = 0
	}
	if w.bgEffectSurface != 0 {
		marshal(w.bgEffectSurface, extBackgroundEffectSurfaceV1OpDestroy, nil, wlMarshalFlagDestroy)
		w.bgEffectSurface = 0
	}
	if w.kdeBlur != 0 {
		marshal(w.kdeBlur, orgKdeKwinBlurOpRelease, nil, wlMarshalFlagDestroy)
		w.kdeBlur = 0
	}
	w.backdropActive = false
	if w.xdgPopup != 0 {
		marshal(w.xdgPopup, xdgPopupOpDestroy, nil, wlMarshalFlagDestroy)
		w.xdgPopup = 0
	}
	if !w.ownsDisplay {
		if w.xdgSurface != 0 {
			marshal(w.xdgSurface, 0, nil, wlMarshalFlagDestroy)
			w.xdgSurface = 0
		}
		if w.surface != 0 {
			marshal(w.surface, 0, nil, wlMarshalFlagDestroy)
			w.surface = 0
		}
		if w.display != 0 {
			wl.displayFlush(w.display)
		}
		if w.waker != nil {
			_ = w.waker.Close()
			w.waker = nil
		}
		w.display = 0
		w.rootOwner = nil
		w.popupParent = nil
		return
	}
	if w.cursorSurface != 0 {
		marshal(w.cursorSurface, 0, nil, wlMarshalFlagDestroy)
		w.cursorSurface = 0
	}
	if w.cursorTheme != 0 && wl.cursorThemeDestroy != nil {
		wl.cursorThemeDestroy(w.cursorTheme)
		w.cursorTheme = 0
	}
	if w.viewporter != 0 {
		marshal(w.viewporter, 0, nil, wlMarshalFlagDestroy)
		w.viewporter = 0
	}
	if w.textInput != 0 {
		marshal(w.textInput, 0, nil, wlMarshalFlagDestroy)
		w.textInput = 0
	}
	if w.textInputManager != 0 {
		marshal(w.textInputManager, 0, nil, wlMarshalFlagDestroy)
		w.textInputManager = 0
	}
	if w.fracScaleManager != 0 {
		marshal(w.fracScaleManager, 0, nil, wlMarshalFlagDestroy)
		w.fracScaleManager = 0
	}
	if w.decoration != 0 {
		marshal(w.decoration, 0, nil, wlMarshalFlagDestroy)
		w.decoration = 0
	}
	if w.decorManager != 0 {
		marshal(w.decorManager, 0, nil, wlMarshalFlagDestroy)
		w.decorManager = 0
	}
	if w.csd != nil {
		w.csd.destroy()
		w.csd = nil
	}
	if w.libdecorFrame != 0 {
		ld.frameUnref(w.libdecorFrame)
		w.libdecorFrame = 0
	}
	if w.libdecorCtx != 0 {
		_ = w.takeLibdecorError()
		ld.unref(w.libdecorCtx)
		w.libdecorCtx = 0
	}
	if w.xdgToplevel != 0 {
		marshal(w.xdgToplevel, 0, nil, wlMarshalFlagDestroy)
		w.xdgToplevel = 0
	}
	if w.layerSurface != 0 {
		marshal(w.layerSurface, zwlrLayerSurfaceV1OpDestroy, nil, wlMarshalFlagDestroy)
		w.layerSurface = 0
	}
	if w.xdgSurface != 0 {
		marshal(w.xdgSurface, 0, nil, wlMarshalFlagDestroy)
		w.xdgSurface = 0
	}
	if w.surface != 0 {
		marshal(w.surface, 0, nil, wlMarshalFlagDestroy)
		w.surface = 0
	}
	if w.pointer != 0 {
		wl.proxyDestroy(w.pointer)
		w.pointer = 0
	}
	if w.keyboard != 0 {
		wl.proxyDestroy(w.keyboard)
		w.keyboard = 0
	}
	if w.seat != 0 {
		wl.proxyDestroy(w.seat)
		w.seat = 0
	}
	for out := range w.outputs {
		wl.proxyDestroy(out)
	}
	w.outputs = nil
	if w.layerShell != 0 {
		if wl.proxyGetVersion(w.layerShell) >= 3 {
			marshal(w.layerShell, zwlrLayerShellV1OpDestroy, nil, wlMarshalFlagDestroy)
		} else {
			wl.proxyDestroy(w.layerShell)
		}
		w.layerShell = 0
	}
	if w.xdgActivation != 0 {
		marshal(w.xdgActivation, xdgActivationV1OpDestroy, nil, wlMarshalFlagDestroy)
		w.xdgActivation = 0
	}
	if w.kdeAppMenu != 0 {
		marshal(w.kdeAppMenu, orgKdeKwinAppmenuOpRelease, nil, wlMarshalFlagDestroy)
		w.kdeAppMenu = 0
	}
	if w.appMenu != nil {
		_ = w.appMenu.Close()
		w.appMenu = nil
	}
	if w.appMenuRegistrar != nil {
		w.capsChanged.Store(nil)
		_ = w.appMenuRegistrar.Close()
		w.appMenuRegistrar = nil
	}
	if w.appMenuManager != 0 {
		if wl.proxyGetVersion(w.appMenuManager) >= 2 {
			marshal(w.appMenuManager, orgKdeKwinAppmenuManagerOpRelease, nil, wlMarshalFlagDestroy)
		} else {
			wl.proxyDestroy(w.appMenuManager)
		}
		w.appMenuManager = 0
	}
	if w.bgEffectManager != 0 {
		marshal(w.bgEffectManager, extBackgroundEffectManagerV1OpDestroy, nil, wlMarshalFlagDestroy)
		w.bgEffectManager = 0
	}
	if w.blurManager != 0 {
		wl.proxyDestroy(w.blurManager)
		w.blurManager = 0
	}
	if w.xdgWmBase != 0 {
		marshal(w.xdgWmBase, 0, nil, wlMarshalFlagDestroy)
		w.xdgWmBase = 0
	}
	if w.subcompositor != 0 {
		marshal(w.subcompositor, 0, nil, wlMarshalFlagDestroy)
		w.subcompositor = 0
	}
	if w.shm != 0 {
		wl.proxyDestroy(w.shm)
		w.shm = 0
	}
	if w.compositor != 0 {
		wl.proxyDestroy(w.compositor)
		w.compositor = 0
	}
	if w.registry != 0 {
		wl.proxyDestroy(w.registry)
		w.registry = 0
	}
	if w.display != 0 {
		wl.displayDisconnect(w.display)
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

// Run runs the Wayland event loop and frame pacing until Close is called.
func (w *Window) Run(handler backend.Handler) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w.mu.Lock()
	if w.closed.Load() || w.running || w.disposed {
		w.mu.Unlock()
		return errors.New("wayland: window is closed or running")
	}
	w.running = true
	w.mu.Unlock()
	w.handler = handler
	defer func() {
		w.mu.Lock()
		w.running = false
		w.mu.Unlock()
	}()

	if w.handler.OnResize != nil {
		w.handler.OnResize(w.logicalW, w.logicalH, w.scale)
	}
	w.needFrame = true

	for !w.closed.Load() {
		if err := w.drainLibdecor(); err != nil {
			return err
		}
		if wl.displayDispatchPending(w.display) < 0 {
			if err := w.displayErr("wl_display_dispatch_pending"); err != nil {
				return err
			}
		}
		if w.closed.Load() {
			break
		}

		if w.waker.Pending() {
			w.waker.Drain()
			w.needFrame = true
		}
		if stale := w.pacer.expireIfStale(w.needFrame, time.Now()); stale != 0 {
			wl.proxyDestroy(stale)
		}
		if w.needFrame && !w.pacer.active() {
			w.needFrame = false
			if w.handler.OnFrame != nil {
				if w.visible {
					// Arm wl_surface_frame before OnFrame so Vulkan's vkQueuePresentKHR commits it.
					cb := marshal(w.surface, 3, &wlCallbackIface, 0, argPtr(0))
					if cb != 0 {
						w.pacer.arm(cb, time.Now())
						wl.proxyAddListener(cb, unsafe.Pointer(&callbackListener[0]), w.id)
					}
					start := time.Now()
					w.inFrame = true
					w.handler.OnFrame()
					w.inFrame = false
					wl.displayFlush(w.display)
					if err := w.drainLibdecor(); err != nil {
						return err
					}
					if w.waker.Pending() && !w.pacer.active() {
						time.Sleep(time.Until(start.Add(time.Second / 120)))
					}
				} else {
					w.handler.OnFrame()
				}
			}
			continue
		}

		prepared, prepErr := prepareDisplayRead(
			func() int32 { return wl.displayPrepareRead(w.display) },
			func() int32 { return wl.displayDispatchPending(w.display) },
			func() error { return w.displayErr("wl_display_dispatch_pending") },
		)
		if prepErr != nil {
			return prepErr
		}
		if w.closed.Load() {
			if prepared {
				wl.displayCancelRead(w.display)
			}
			break
		}
		wantWrite := false
		if wl.displayFlush(w.display) < 0 {
			if err := w.displayErr("wl_display_flush"); err != nil {
				wl.displayCancelRead(w.display)
				return err
			}
			// EAGAIN: outgoing Wayland socket buffer is full; poll for POLLOUT.
			wantWrite = true
		}

		if w.waker.Pending() {
			w.waker.Drain()
			w.needFrame = true
		}
		timeout := time.Duration(-1)
		if w.needFrame {
			pt := w.pacer.pollTimeout(true, time.Now())
			if pt == 0 {
				if stale := w.pacer.reset(); stale != 0 {
					wl.proxyDestroy(stale)
				}
				wl.displayCancelRead(w.display)
				continue
			}
			timeout = pt
		}
		// libdecor-gtk's GLib idle/frame-clock sources do not expose a separate fd; pump
		// briefly after open/configure so GTK finishes painting its headerbar subsurface.
		if w.libdecorCtx != 0 && time.Now().Before(w.libdecorPumpUntil) {
			if timeout < 0 || timeout > 25*time.Millisecond {
				timeout = 25 * time.Millisecond
			}
		}

		wlEvents := int16(unix.POLLIN)
		if wantWrite {
			wlEvents |= unix.POLLOUT
		}
		fds := []unix.PollFd{
			{Fd: int32(w.displayFD), Events: wlEvents},
			{Fd: int32(w.waker.FD()), Events: unix.POLLIN},
		}
		if w.libdecorCtx != 0 && w.libdecorFD >= 0 && w.libdecorFD != w.displayFD {
			fds = append(fds, unix.PollFd{Fd: int32(w.libdecorFD), Events: unix.POLLIN})
		}
		_, err := wake.Poll(fds, timeout)
		if err != nil {
			wl.displayCancelRead(w.display)
			return err
		}

		if fds[0].Revents&unix.POLLIN != 0 {
			if wl.displayReadEvents(w.display) < 0 {
				if err := w.displayErr("wl_display_read_events"); err != nil {
					return err
				}
			}
		} else {
			wl.displayCancelRead(w.display)
		}
		if fds[0].Revents&(unix.POLLERR|unix.POLLHUP) != 0 {
			if w.closed.Load() {
				break
			}
			if err := w.displayErr("display poll"); err != nil {
				return err
			}
			return errors.New("wayland: display connection closed")
		}
		if fds[1].Revents&unix.POLLIN != 0 {
			w.waker.Drain()
			w.needFrame = true
		}
	}
	return nil
}

func (w *Window) emit(raw backend.RawEvent) {
	if w.handler.OnInput != nil {
		w.handler.OnInput(raw)
	}
}

// releaseActiveButton synthesizes the missing button release when the
// compositor grabs the pointer for a move/resize interaction. Per the
// xdg-shell spec the compositor never delivers wl_pointer::button release
// after xdg_toplevel::move/resize (or libdecor_frame_move/resize), so without
// this the engine would stay stuck in text-selection mode.
func (w *Window) releaseActiveButton() {
	if w.activeButton == event.ButtonNone {
		return
	}
	btn := w.activeButton
	w.activeButton = event.ButtonNone
	w.emit(&backend.RawMouseEvent{
		X:      w.pointerX,
		Y:      w.pointerY,
		Button: btn,
		Up:     true,
		Mod:    w.currentMods(),
	})
}

func (w *Window) currentMods() key.Mod {
	if w.xkb == nil {
		return 0
	}
	return w.xkb.Modifiers()
}

func isIntegerScale(s float32) bool {
	return s >= 1 && s == float32(int32(s))
}

// applySurfaceScale configures wl_surface buffer_scale for integer scales (1x, 2x, 3x)
// and reserves wp_viewport destination scaling strictly for fractional scales. Using
// native buffer_scale on integer scales ensures compositors like WSLg Weston RDP treat
// the surface as crisp native HiDPI instead of upscaling a 1x surface.
func (w *Window) applySurfaceScale() {
	if w.surface == 0 {
		return
	}
	if w.viewport != 0 && !isIntegerScale(w.scale) {
		if wl.proxyGetVersion(w.surface) >= 3 {
			marshal(w.surface, 8, nil, 0, argInt(1)) // wl_surface::set_buffer_scale
		}
		marshal(w.viewport, 2, nil, 0, argInt(int32(w.logicalW)), argInt(int32(w.logicalH)))
		return
	}
	if w.viewport != 0 {
		marshal(w.viewport, 2, nil, 0, argInt(-1), argInt(-1))
	}
	if wl.proxyGetVersion(w.surface) >= 3 {
		scale := max(int32(1), int32(w.scale))
		marshal(w.surface, 8, nil, 0, argInt(scale)) // wl_surface::set_buffer_scale
	}
	if w.backdropActive {
		if w.bgEffectSurface != 0 {
			w.setExtBlurRegionLocked()
			marshal(w.surface, wlSurfaceOpSetOpaqueRegion, nil, 0, argPtr(0))
		} else if w.kdeBlur != 0 && w.role == backend.WindowRolePanel {
			w.setKDEBlurRegionLocked()
			marshal(w.surface, wlSurfaceOpSetOpaqueRegion, nil, 0, argPtr(0))
		}
	}
}

func (w *Window) updateScale(newScale float32) {
	if newScale <= 0 || newScale == w.scale {
		return
	}
	w.scale = newScale
	w.applySurfaceScale()
	if w.csd != nil {
		w.csd.updateLayout(w)
	}
	if w.handler.OnResize != nil {
		w.handler.OnResize(w.logicalW, w.logicalH, w.scale)
	}
	w.needFrame = true
}

// --- Wayland C listener callbacks ---

func onRegistryGlobal(data, registry uintptr, name uint32, ifacePtr *byte, version uint32) {
	w := lookupWindow(data)
	if w == nil || ifacePtr == nil {
		return
	}
	iface := cGoString(ifacePtr)
	bind := func(target *wlInterface, maxVer uint32) uintptr {
		v := min(version, maxVer)
		cname := cString(iface)
		p := marshalVersioned(registry, 0, target, v, argUint(name), argStr(cname), argUint(v), argPtr(0))
		runtime.KeepAlive(cname)
		return p
	}
	switch iface {
	case "wl_compositor":
		if w.compositor == 0 {
			w.compositor = bind(&wlCompositorIface, 6)
		}
	case "wl_subcompositor":
		if w.subcompositor == 0 {
			w.subcompositor = bind(&wlSubcompositorIface, 1)
		}
	case "wl_shm":
		if w.shm == 0 {
			w.shm = bind(&wlShmIface, 1)
		}
	case "wl_seat":
		if w.seat == 0 {
			w.seat = bind(&wlSeatIface, 7)
			if w.seat != 0 {
				wl.proxyAddListener(w.seat, unsafe.Pointer(&seatListener[0]), w.id)
				w.ensureTextInput()
			}
		}
	case "wl_output":
		if out := bind(&wlOutputIface, 4); out != 0 {
			w.outputs[out] = &wlOutputInfo{scale: 1}
			wl.proxyAddListener(out, unsafe.Pointer(&outputListener[0]), w.id)
		}
	case "xdg_wm_base":
		if w.xdgWmBase == 0 {
			w.xdgWmBase = bind(&xdgWmBaseIface, 3)
			if w.xdgWmBase != 0 {
				wl.proxyAddListener(w.xdgWmBase, unsafe.Pointer(&xdgWmBaseListener[0]), w.id)
			}
		}
	case "zxdg_decoration_manager_v1":
		if w.decorManager == 0 {
			w.decorManager = bind(&zxdgDecorationManagerV1Iface, 1)
		}
	case "wp_fractional_scale_manager_v1":
		if w.fracScaleManager == 0 {
			w.fracScaleManager = bind(&wpFractionalScaleManagerV1Iface, 1)
		}
	case "wp_viewporter":
		if w.viewporter == 0 {
			w.viewporter = bind(&wpViewporterIface, 1)
		}
	case "zwp_text_input_manager_v3":
		if w.textInputManager == 0 {
			w.textInputManager = bind(&zwpTextInputManagerV3Iface, 1)
			w.ensureTextInput()
		}
	case "zwlr_layer_shell_v1":
		if w.layerShell == 0 {
			w.layerShell = bind(&zwlrLayerShellV1Iface, 4)
		}
	case "xdg_activation_v1":
		if w.xdgActivation == 0 {
			w.xdgActivation = bind(&xdgActivationV1Iface, 1)
		}
	case "org_kde_kwin_appmenu_manager":
		if w.appMenuManager == 0 {
			w.appMenuManager = bind(&orgKdeKwinAppmenuManagerIface, 2)
		}
	case "org_kde_kwin_blur_manager":
		if w.blurManager == 0 {
			w.blurManager = bind(&orgKdeKwinBlurManagerIface, 1)
		}
	case "ext_background_effect_manager_v1":
		if w.bgEffectManager == 0 {
			w.bgEffectManager = bind(&extBackgroundEffectManagerV1Iface, 1)
			if w.bgEffectManager != 0 {
				wl.proxyAddListener(w.bgEffectManager, unsafe.Pointer(&bgEffectManagerListener[0]), w.id)
			}
		}
	}
}

func onBgEffectCapabilities(data, _ uintptr, flags uint32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	w.mu.Lock()
	w.bgEffectCaps = flags
	w.bgEffectCapsSeen = true
	req := w.backdrop
	prevActive := w.backdropActive
	hasSurface := w.surface != 0
	children := make([]*Window, 0, len(w.childSurfaces))
	for _, ch := range w.childSurfaces {
		children = append(children, ch)
	}
	w.mu.Unlock()

	if hasSurface && req != theme.BackdropOpaque {
		next := w.applyBackdrop(req)
		if next != prevActive && w.handler.OnInput != nil {
			w.handler.OnInput(&backend.RawBackdropActiveEvent{Active: next})
		}
	}
	for _, ch := range children {
		ch.mu.Lock()
		ch.bgEffectCaps = flags
		ch.bgEffectCapsSeen = true
		chReq := ch.backdrop
		chPrev := ch.backdropActive
		chHasSurface := ch.surface != 0
		ch.mu.Unlock()
		if chHasSurface && chReq != theme.BackdropOpaque {
			chNext := ch.applyBackdrop(chReq)
			if chNext != chPrev && ch.handler.OnInput != nil {
				ch.handler.OnInput(&backend.RawBackdropActiveEvent{Active: chNext})
			}
		}
	}
}

func onRegistryGlobalRemove(uintptr, uintptr, uint32) {}

func onCallbackDone(data, cb uintptr, _ uint32) {
	w := lookupWindow(data)
	if cb != 0 {
		wl.proxyDestroy(cb)
	}
	if w == nil {
		return
	}
	w.pacer.done(cb)
	if w.waker != nil && w.waker.Pending() {
		w.needFrame = true
	}
}

func onSurfaceEnter(data, _ uintptr, output uintptr) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	w.activeOutput = output
	if !w.hasFracScale && !w.hasPrefScale {
		if info, ok := w.outputs[output]; ok && info != nil {
			w.updateScale(integerScale(info.scale))
		}
	}
}

func onSurfaceLeave(uintptr, uintptr, uintptr) {}

func onSurfacePreferredScale(data, _ uintptr, factor int32) {
	w := lookupWindow(data)
	if w == nil || w.hasFracScale {
		return
	}
	w.hasPrefScale = true
	w.updateScale(integerScale(factor))
}

func onSurfacePreferredTransform(uintptr, uintptr, uint32) {}

func onSeatCapabilities(data, seat uintptr, caps uint32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	if caps&wlSeatCapPointer != 0 && w.pointer == 0 {
		w.pointer = marshal(seat, 0, &wlPointerIface, 0, argPtr(0))
		if w.pointer != 0 {
			wl.proxyAddListener(w.pointer, unsafe.Pointer(&pointerListener[0]), w.id)
		}
	} else if caps&wlSeatCapPointer == 0 && w.pointer != 0 {
		wl.proxyDestroy(w.pointer)
		w.pointer = 0
	}
	if caps&wlSeatCapKeyboard != 0 && w.keyboard == 0 {
		w.keyboard = marshal(seat, 1, &wlKeyboardIface, 0, argPtr(0))
		if w.keyboard != 0 {
			wl.proxyAddListener(w.keyboard, unsafe.Pointer(&keyboardListener[0]), w.id)
		}
	} else if caps&wlSeatCapKeyboard == 0 && w.keyboard != 0 {
		wl.proxyDestroy(w.keyboard)
		w.keyboard = 0
	}
}

func onSeatName(data, _ uintptr, namePtr *byte) {
	w := lookupWindow(data)
	if w == nil || namePtr == nil {
		return
	}
	w.seatName = cGoString(namePtr)
}

func onPointerEnter(data, _ uintptr, serial uint32, surface uintptr, sx, sy int32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	w.pointerSurface = surface
	w.pointerSerial = serial
	if w.lastInputSerial == 0 {
		w.lastInputSerial = serial
	}
	lx, ly := wlFixedToFloat32(sx), wlFixedToFloat32(sy)
	if w.csd != nil && w.csd.ownsSurface(surface) {
		w.pointerTarget = nil
		w.csd.handlePointerEnter(w, surface, lx, ly)
		return
	}
	target := w.resolveSurface(surface)
	w.pointerTarget = target
	if target == nil {
		return
	}
	target.pointerX, target.pointerY = lx, ly
	if target == w {
		w.applyCursor()
	} else {
		w.applyCursorFromNames(cursorNames(target.cursor))
	}
	target.emit(&backend.RawMouseEvent{
		X:      target.pointerX,
		Y:      target.pointerY,
		Button: target.activeButton,
		Move:   true,
		Mod:    w.currentMods(),
	})
}

func onPointerLeave(data, _ uintptr, _ uint32, surface uintptr) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	if w.pointerSurface == surface {
		w.pointerSurface = 0
		w.pointerTarget = nil
	}
	if w.csd != nil && w.csd.ownsSurface(surface) {
		w.csd.handlePointerLeave(w)
		return
	}
	target := w.resolveSurface(surface)
	if target == nil {
		return
	}
	if target.activeButton != event.ButtonNone {
		target.releaseActiveButton()
	}
	target.emit(&backend.RawMouseEvent{
		X:      target.pointerX,
		Y:      target.pointerY,
		Button: target.activeButton,
		Move:   true,
		Mod:    w.currentMods(),
	})
}

func onPointerMotion(data, _ uintptr, _ uint32, sx, sy int32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	lx, ly := wlFixedToFloat32(sx), wlFixedToFloat32(sy)
	if w.csd != nil && w.csd.ownsSurface(w.pointerSurface) {
		w.csd.handlePointerMotion(w, lx, ly)
		return
	}
	target := w.pointerTarget
	if target == nil || target.closed.Load() {
		return
	}
	target.pointerX, target.pointerY = lx, ly
	target.emit(&backend.RawMouseEvent{
		X:      target.pointerX,
		Y:      target.pointerY,
		Button: target.activeButton,
		Move:   true,
		Mod:    w.currentMods(),
	})
}

func onPointerButton(data, _ uintptr, serial, _, button, state uint32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	w.pointerSerial = serial
	if state == pointerButtonPressed {
		w.lastInputSerial = serial
		if w.app != nil {
			w.app.mu.Lock()
			w.app.lastInputWin = w
			w.app.mu.Unlock()
		}
	}
	if w.csd != nil && w.csd.ownsSurface(w.pointerSurface) {
		if state == pointerButtonPressed && len(w.activePopups) > 0 {
			w.dismissPopupsFrom(0)
		}
		w.csd.handlePointerButton(w, serial, button, state)
		return
	}
	target := w.pointerTarget
	if target == nil || target.closed.Load() {
		return
	}
	// Per the Wayland xdg_popup grab spec (and libdecor demo.c), clicks on the
	// same client's parent surface are delivered normally instead of firing
	// popup_done, so dismiss active popups when the user presses on the parent.
	if state == pointerButtonPressed && target == w && len(w.activePopups) > 0 {
		w.dismissPopupsFrom(0)
	}
	raw := translatePointerButton(target.pointerX, target.pointerY, button, state, w.currentMods())
	if raw == nil {
		return
	}
	if !raw.Up {
		target.activeButton = raw.Button
	} else if target.activeButton == raw.Button {
		target.activeButton = event.ButtonNone
	}
	target.emit(raw)
}

func onPointerAxis(data, _ uintptr, _, axis uint32, value int32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	target := w.pointerTarget
	if target == nil || target.closed.Load() {
		return
	}
	if raw := translatePointerAxis(target.pointerX, target.pointerY, axis, value, w.currentMods()); raw != nil {
		target.emit(raw)
	}
}

func onPointerFrame(uintptr, uintptr)                       {}
func onPointerAxisSource(uintptr, uintptr, uint32)          {}
func onPointerAxisStop(uintptr, uintptr, uint32, uint32)    {}
func onPointerAxisDiscrete(uintptr, uintptr, uint32, int32) {}

func onKeyboardKeymap(data, _ uintptr, format uint32, fd int32, size uint32) {
	defer unix.Close(int(fd))
	w := lookupWindow(data)
	if w == nil || w.xkb == nil || format != wlKeyboardKeymapFormatXKBV1 || size == 0 {
		return
	}
	mapped, err := unix.Mmap(int(fd), 0, int(size), unix.PROT_READ, unix.MAP_PRIVATE)
	if err != nil {
		return
	}
	defer unix.Munmap(mapped)
	_ = w.xkb.LoadKeymapFromString(mapped)
}

func onKeyboardEnter(data, _ uintptr, _ uint32, surface uintptr, _ uintptr) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	target := w.resolveSurface(surface)
	if target == nil {
		return
	}
	w.keyboardSurface = surface
	w.keyboardTarget = target
	target.focused = true
	target.emit(&backend.RawFocusInEvent{})
	if target.handler.OnFocusChange != nil {
		target.handler.OnFocusChange(true)
	}
}

func onKeyboardLeave(data, _ uintptr, _ uint32, surface uintptr) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	target := w.resolveSurface(surface)
	if w.keyboardSurface == surface {
		w.keyboardSurface = 0
		w.keyboardTarget = nil
	}
	if target == nil {
		return
	}
	target.focused = false
	target.emit(&backend.RawFocusOutEvent{})
	if target.handler.OnFocusChange != nil {
		target.handler.OnFocusChange(false)
	}
	if target.role == backend.WindowRolePanel && target.hideOnBlur && !target.pinned && target.visible && len(target.activePopups) == 0 {
		target.Hide()
	}
}

func onKeyboardKey(data, _ uintptr, serial, _, rawKey, state uint32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	if state != 0 {
		w.lastInputSerial = serial
		if w.app != nil {
			w.app.mu.Lock()
			w.app.lastInputWin = w
			w.app.mu.Unlock()
		}
	}
	if w.xkb == nil {
		return
	}
	k := w.xkb.TranslateKey(rawKey + 8)
	target := w.keyboardTarget
	if len(w.activePopups) > 0 && (target == nil || target == w) {
		target = w.activePopups[len(w.activePopups)-1]
	}
	if target == nil || target.closed.Load() {
		target = w
	}
	target.emit(&backend.RawKeyEvent{Key: k, Up: state == 0})
}

func onKeyboardModifiers(data, _ uintptr, _, depressed, latched, locked, group uint32) {
	w := lookupWindow(data)
	if w == nil || w.xkb == nil {
		return
	}
	w.xkb.UpdateMask(depressed, latched, locked, 0, 0, group)
}

func onKeyboardRepeatInfo(uintptr, uintptr, int32, int32) {}

func (w *Window) ensureOutputInfo(output uintptr) *wlOutputInfo {
	if w.outputs == nil {
		w.outputs = make(map[uintptr]*wlOutputInfo)
	}
	info := w.outputs[output]
	if info == nil {
		info = &wlOutputInfo{scale: 1}
		w.outputs[output] = info
	}
	return info
}

func onOutputGeometry(data, output uintptr, _, _, _, _, _ int32, _, _ uintptr, transform int32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	w.ensureOutputInfo(output).transform = transform
}

func onOutputMode(data, output uintptr, flags uint32, width, height, _ int32) {
	w := lookupWindow(data)
	if w == nil || flags&1 == 0 {
		return
	}
	info := w.ensureOutputInfo(output)
	info.modeW = width
	info.modeH = height
}

func onOutputDone(uintptr, uintptr) {}

func onOutputScale(data, output uintptr, factor int32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	w.ensureOutputInfo(output).scale = factor
	if !w.hasFracScale && !w.hasPrefScale && (w.activeOutput == 0 || w.activeOutput == output) {
		w.updateScale(integerScale(factor))
	}
}

func onOutputName(uintptr, uintptr, uintptr)        {}
func onOutputDescription(uintptr, uintptr, uintptr) {}

func onXdgWmBasePing(_ uintptr, wmBase uintptr, serial uint32) {
	marshal(wmBase, 3, nil, 0, argUint(serial)) // xdg_wm_base::pong
}

func onXdgSurfaceConfigure(data, xdgSurf uintptr, serial uint32) {
	w := lookupWindow(data)
	marshal(xdgSurf, 4, nil, 0, argUint(serial)) // xdg_surface::ack_configure
	if w == nil {
		return
	}
	w.configured = true
	resized := false
	if w.pendingW > 0 && w.pendingH > 0 {
		nw, nh := float32(w.pendingW), float32(w.pendingH)
		if nw != w.logicalW || nh != w.logicalH {
			w.logicalW, w.logicalH = nw, nh
			resized = true
		}
		w.pendingW, w.pendingH = 0, 0
	}
	w.applySurfaceScale()
	if w.csd != nil {
		w.csd.updateLayout(w)
	}
	if resized && w.handler.OnResize != nil {
		w.handler.OnResize(w.logicalW, w.logicalH, w.scale)
	}
	w.needFrame = true
}

func onXdgToplevelConfigure(data, _ uintptr, width, height int32, arr *wlArray) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	if arr != nil {
		var maximized, activated, fullscreen bool
		if arr.Data != nil && arr.Size >= 4 {
			count := int(arr.Size / 4)
			states := unsafe.Slice(arr.Data, count)
			for _, st := range states {
				switch st {
				case xdgToplevelStateFullscreen:
					fullscreen = true
				case xdgToplevelStateMaximized:
					maximized = true
				case xdgToplevelStateActivated:
					activated = true
				}
			}
		}
		prevActivated := w.activated
		if activated {
			w.wasActivated = true
		}
		w.maximized = maximized
		w.fullscreen = fullscreen
		if activated {
			w.minimized = false
		}
		w.activated = activated
		if w.wasActivated && prevActivated && !activated {
			if len(w.activePopups) > 0 && !w.activePopups[0].popupGrabbed {
				w.dismissPopupsFrom(0)
			}
			if w.focused {
				w.focused = false
				if w.handler.OnFocusChange != nil {
					w.handler.OnFocusChange(false)
				}
			}
			if w.role == backend.WindowRolePanel && w.hideOnBlur && !w.pinned && w.visible && len(w.activePopups) == 0 {
				w.Hide()
			}
		}
	}
	if width > 0 && height > 0 {
		if w.decorMode == decorationBuiltinCSD {
			w.pendingW, w.pendingH = csdContentSize(width, height)
		} else {
			w.pendingW, w.pendingH = width, height
		}
	}
}

func onLayerSurfaceConfigure(data, layerSurf uintptr, serial, width, height uint32) {
	w := lookupWindow(data)
	marshal(layerSurf, zwlrLayerSurfaceV1OpAckConfigure, nil, 0, argUint(serial))
	if w == nil {
		return
	}
	w.configured = true
	resized := false
	if width > 0 && height > 0 {
		nw, nh := float32(width), float32(height)
		if nw != w.logicalW || nh != w.logicalH {
			w.logicalW, w.logicalH = nw, nh
			resized = true
		}
	}
	w.applySurfaceScale()
	if resized && w.handler.OnResize != nil {
		w.handler.OnResize(w.logicalW, w.logicalH, w.scale)
	}
	w.needFrame = true
}

func onLayerSurfaceClosed(data, _ uintptr) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	if w.role == backend.WindowRolePanel {
		w.Hide()
		return
	}
	if w.handler.OnCloseRequested == nil || w.handler.OnCloseRequested() {
		w.closed.Store(true)
	}
}

func onXdgToplevelClose(data, _ uintptr) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	if w.handler.OnCloseRequested == nil || w.handler.OnCloseRequested() {
		w.closed.Store(true)
	}
}

func onXdgPopupConfigure(data, _ uintptr, _, _, width, height int32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	if width > 0 && height > 0 {
		w.pendingW, w.pendingH = width, height
	}
}

func onXdgPopupDone(data, _ uintptr) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	w.Hide()
}

func onXdgPopupRepositioned(uintptr, uintptr, uint32) {}

func onActivationTokenDone(data, _ uintptr, tokenPtr *byte) {
	w := lookupWindow(data)
	if w == nil || tokenPtr == nil {
		return
	}
	w.activationToken = cGoString(tokenPtr)
}

func onDecorationConfigure(uintptr, uintptr, uint32) {}

func onFractionalScalePreferred(data, _ uintptr, scale120 uint32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	w.hasFracScale = true
	w.updateScale(fractionalScale(scale120))
}

func onTextInputEnter(data, _, surface uintptr) {
	w := lookupWindow(data)
	if w == nil || surface != w.surface {
		return
	}
	w.textInputEntered = true
	w.imePendingCommit = ""
	w.imeHasCommit = false
	if w.ime.active {
		w.sendTextInputEnable(w.ime.rect)
	}
}

func onTextInputLeave(data, _, surface uintptr) {
	w := lookupWindow(data)
	if w == nil || surface != w.surface {
		return
	}
	w.textInputEntered = false
	w.imePendingCommit = ""
	w.imeHasCommit = false
}

func onTextInputPreeditString(uintptr, uintptr, *byte, int32, int32) {}

func onTextInputCommitString(data, _ uintptr, textPtr *byte) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	if textPtr != nil {
		w.imePendingCommit = cGoString(textPtr)
		w.imeHasCommit = true
	} else {
		w.imePendingCommit = ""
		w.imeHasCommit = false
	}
}

func onTextInputDeleteSurroundingText(uintptr, uintptr, uint32, uint32) {}

func onTextInputDone(data, _ uintptr, _ uint32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	if w.imeHasCommit {
		committed := w.imePendingCommit
		w.imePendingCommit = ""
		w.imeHasCommit = false
		if committed != "" {
			w.emit(&backend.RawPasteEvent{Text: committed})
		}
	}
}

func onLibdecorError(ctx uintptr, errCode int32, msg *byte) {
	text := ""
	if msg != nil {
		text = cGoString(msg)
	}
	libdecorErrMu.Lock()
	libdecorErrs[ctx] = fmt.Sprintf("libdecor error %d: %s", errCode, text)
	libdecorErrMu.Unlock()
}

func (w *Window) takeLibdecorError() string {
	if w.libdecorCtx == 0 {
		return ""
	}
	libdecorErrMu.Lock()
	msg := libdecorErrs[w.libdecorCtx]
	delete(libdecorErrs, w.libdecorCtx)
	libdecorErrMu.Unlock()
	return msg
}

// displayErr inspects wl_display_get_error (and any recorded libdecor error) after a
// negative Wayland/libdecor return code. Transient EINTR/EAGAIN (e.g. Go's SIGURG
// preemption interrupting poll inside libdecor_dispatch) leaves wl_display_get_error == 0
// and returns nil so the event loop continues cleanly.
func (w *Window) displayErr(op string) error {
	ldMsg := w.takeLibdecorError()
	code := wl.displayGetError(w.display)
	if code == 0 && ldMsg == "" {
		return nil
	}
	if code == int32(unix.EPROTO) && wl.displayGetProtocolError != nil {
		var iface **byte
		var objID uint32
		protoErr := wl.displayGetProtocolError(w.display, &iface, &objID)
		ifaceName := "unknown"
		if iface != nil && *iface != nil {
			ifaceName = cGoString(*iface)
		}
		if ldMsg != "" {
			return fmt.Errorf("wayland: %s: protocol error %s@%d code %d (%s)", op, ifaceName, objID, protoErr, ldMsg)
		}
		return fmt.Errorf("wayland: %s: protocol error %s@%d code %d", op, ifaceName, objID, protoErr)
	}
	if code != 0 && ldMsg != "" {
		return fmt.Errorf("wayland: %s: display error %d (%v; %s)", op, code, unix.Errno(code), ldMsg)
	}
	if code != 0 {
		return fmt.Errorf("wayland: %s: display error %d (%v)", op, code, unix.Errno(code))
	}
	return fmt.Errorf("wayland: %s: %s", op, ldMsg)
}

func onLibdecorConfigure(frame, configuration, data uintptr) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	var cw, ch int32
	if !ld.configurationGetContentSize(configuration, frame, &cw, &ch) || cw <= 0 || ch <= 0 {
		cw, ch = int32(w.logicalW), int32(w.logicalH)
	}
	state := ld.stateNew(cw, ch)
	if state != 0 {
		ld.frameCommit(frame, state, configuration)
		ld.stateFree(state)
	}

	// Track the maximized state confirmed by the libdecor plugin so
	// ToggleMaximize stays in sync when the plugin reports window state.
	if ld.configurationGetWindowState != nil {
		var ws uint32
		if ld.configurationGetWindowState(configuration, &ws) {
			w.maximized = (ws & libdecorStateMaximized) != 0
		}
	}

	w.configured = true
	w.libdecorPumpUntil = time.Now().Add(500 * time.Millisecond)
	nw, nh := float32(cw), float32(ch)
	resized := nw != w.logicalW || nh != w.logicalH
	w.logicalW, w.logicalH = nw, nh
	w.applySurfaceScale()
	if resized && w.handler.OnResize != nil {
		w.handler.OnResize(w.logicalW, w.logicalH, w.scale)
	}
	w.needFrame = true
}

func onLibdecorClose(_, data uintptr) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	if w.handler.OnCloseRequested == nil || w.handler.OnCloseRequested() {
		w.closed.Store(true)
	}
}

func onLibdecorCommit(_, data uintptr) {
	w := lookupWindow(data)
	if w == nil || w.surface == 0 {
		return
	}
	w.libdecorPumpUntil = time.Now().Add(250 * time.Millisecond)
	if w.running && !w.inFrame {
		marshal(w.surface, 6, nil, 0) // wl_surface::commit
		wl.displayFlush(w.display)
	}
	w.needFrame = true
}

func onLibdecorDismissPopup(_ uintptr, _ *byte, data uintptr) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	w.dismissPopupsFrom(0)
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

// --- Built-in pure-Go client-side decorations (Tier 3) ---

type shmBuffer struct {
	buf    uintptr
	fd     int
	data   []byte
	width  int32
	height int32
}

func newShmBuffer(shm uintptr, runtimeDir string, width, height int32) (*shmBuffer, error) {
	if shm == 0 || width <= 0 || height <= 0 {
		return nil, errors.New("wayland: invalid shm buffer dimensions")
	}
	stride := width * 4
	size := int(stride) * int(height)

	fd, err := unix.MemfdCreate("kite-csd", unix.MFD_CLOEXEC)
	if err != nil {
		dir := runtimeDir
		if dir == "" {
			dir = os.TempDir()
		}
		f, cerr := os.CreateTemp(dir, "kite-csd-*")
		if cerr != nil {
			return nil, cerr
		}
		_ = os.Remove(f.Name())
		dupFD, derr := unix.Dup(int(f.Fd()))
		_ = f.Close()
		if derr != nil {
			return nil, derr
		}
		unix.CloseOnExec(dupFD)
		fd = dupFD
	}

	if err := unix.Ftruncate(fd, int64(size)); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	data, err := unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		_ = unix.Close(fd)
		return nil, err
	}

	pool := marshal(shm, 0, &wlShmPoolIface, 0, argPtr(0), argInt(int32(fd)), argInt(int32(size)))
	if pool == 0 {
		_ = unix.Munmap(data)
		_ = unix.Close(fd)
		return nil, errors.New("wayland: wl_shm.create_pool failed")
	}
	buf := marshal(pool, 0, &wlBufferIface, 0, argPtr(0), argInt(0), argInt(width), argInt(height), argInt(stride), argUint(wlShmFormatARGB8888))
	marshal(pool, 1, nil, wlMarshalFlagDestroy)
	if buf == 0 {
		_ = unix.Munmap(data)
		_ = unix.Close(fd)
		return nil, errors.New("wayland: wl_shm_pool.create_buffer failed")
	}

	return &shmBuffer{
		buf:    buf,
		fd:     fd,
		data:   data,
		width:  width,
		height: height,
	}, nil
}

func (b *shmBuffer) destroy() {
	if b == nil {
		return
	}
	if b.buf != 0 {
		marshal(b.buf, 0, nil, wlMarshalFlagDestroy)
		b.buf = 0
	}
	if b.data != nil {
		_ = unix.Munmap(b.data)
		b.data = nil
	}
	if b.fd >= 0 {
		_ = unix.Close(b.fd)
		b.fd = -1
	}
}

type csdBorderStrip struct {
	surface    uintptr
	subsurface uintptr
	buf        *shmBuffer
	w, h       int32
	mapped     bool
}

func (s *csdBorderStrip) init(w *Window) {
	if w.compositor == 0 || w.subcompositor == 0 || w.surface == 0 {
		return
	}
	surf := marshal(w.compositor, 0, &wlSurfaceIface, 0, argPtr(0))
	if surf == 0 {
		return
	}
	sub := marshal(w.subcompositor, 1, &wlSubsurfaceIface, 0, argPtr(0), argPtr(surf), argPtr(w.surface))
	if sub == 0 {
		marshal(surf, 0, nil, wlMarshalFlagDestroy)
		return
	}
	marshal(sub, 5, nil, 0) // wl_subsurface::set_desync
	s.surface = surf
	s.subsurface = sub
}

func (s *csdBorderStrip) update(w *Window, show bool, x, y, width, height int32) {
	if s.surface == 0 || s.subsurface == 0 {
		return
	}
	if !show || width <= 0 || height <= 0 {
		if s.mapped {
			marshal(s.surface, 1, nil, 0, argPtr(0), argInt(0), argInt(0))
			marshal(s.surface, 6, nil, 0)
			s.mapped = false
		}
		return
	}
	if s.buf == nil || s.w != width || s.h != height {
		s.buf.destroy()
		buf, err := newShmBuffer(w.shm, xdgEnv(w.env).UserRuntimeDir(), width, height)
		if err != nil {
			s.buf = nil
			return
		}
		s.buf = buf
		s.w = width
		s.h = height
	}
	marshal(s.subsurface, 1, nil, 0, argInt(x), argInt(y))
	marshal(s.surface, 1, nil, 0, argPtr(s.buf.buf), argInt(0), argInt(0))
	marshal(s.surface, 2, nil, 0, argInt(0), argInt(0), argInt(width), argInt(height))
	marshal(s.surface, 6, nil, 0)
	s.mapped = true
}

func (s *csdBorderStrip) destroy() {
	if s.subsurface != 0 {
		marshal(s.subsurface, 0, nil, wlMarshalFlagDestroy)
		s.subsurface = 0
	}
	if s.surface != 0 {
		marshal(s.surface, 0, nil, wlMarshalFlagDestroy)
		s.surface = 0
	}
	s.buf.destroy()
	s.buf = nil
	s.mapped = false
}

type builtinCSD struct {
	title         string
	resizable     bool
	hover         csdHitZone
	hoverX        float32
	hoverY        float32
	lastCursor    string
	lastMoveClick time.Time

	titleSurface    uintptr
	titleSubsurface uintptr
	titleBuf        *shmBuffer
	titleBackBuf    *shmBuffer

	renderedW       int32
	renderedScale   int
	renderedTitle   string
	renderedDark    bool
	renderedHover   csdHitZone
	renderedFocused bool
	renderedResiz   bool
	renderedMax     bool

	leftBorder   csdBorderStrip
	rightBorder  csdBorderStrip
	bottomBorder csdBorderStrip
}

func newBuiltinCSD(w *Window, title string, resizable bool) *builtinCSD {
	if w.compositor == 0 || w.subcompositor == 0 || w.shm == 0 || w.surface == 0 {
		return nil
	}
	surf := marshal(w.compositor, 0, &wlSurfaceIface, 0, argPtr(0))
	if surf == 0 {
		return nil
	}
	sub := marshal(w.subcompositor, 1, &wlSubsurfaceIface, 0, argPtr(0), argPtr(surf), argPtr(w.surface))
	if sub == 0 {
		marshal(surf, 0, nil, wlMarshalFlagDestroy)
		return nil
	}
	marshal(sub, 5, nil, 0) // wl_subsurface::set_desync
	marshal(sub, 1, nil, 0, argInt(0), argInt(-csdTitlebarHeight))

	c := &builtinCSD{
		title:           title,
		resizable:       resizable,
		titleSurface:    surf,
		titleSubsurface: sub,
	}
	if resizable {
		c.leftBorder.init(w)
		c.rightBorder.init(w)
		c.bottomBorder.init(w)
	}
	return c
}

func (c *builtinCSD) destroy() {
	if c == nil {
		return
	}
	c.leftBorder.destroy()
	c.rightBorder.destroy()
	c.bottomBorder.destroy()
	if c.titleSubsurface != 0 {
		marshal(c.titleSubsurface, 0, nil, wlMarshalFlagDestroy)
		c.titleSubsurface = 0
	}
	if c.titleSurface != 0 {
		marshal(c.titleSurface, 0, nil, wlMarshalFlagDestroy)
		c.titleSurface = 0
	}
	c.titleBuf.destroy()
	c.titleBuf = nil
	c.titleBackBuf.destroy()
	c.titleBackBuf = nil
}

func (c *builtinCSD) ownsSurface(surf uintptr) bool {
	if c == nil || surf == 0 {
		return false
	}
	return surf == c.titleSurface ||
		surf == c.leftBorder.surface ||
		surf == c.rightBorder.surface ||
		surf == c.bottomBorder.surface
}

func (c *builtinCSD) setTitle(w *Window, title string) {
	if c == nil || c.title == title {
		return
	}
	c.title = title
	c.renderTitlebar(w)
}

func (c *builtinCSD) updateLayout(w *Window) {
	if c == nil || w.surface == 0 {
		return
	}
	cw := max(int32(1), int32(w.logicalW))
	ch := max(int32(1), int32(w.logicalH))

	if w.xdgSurface != 0 {
		gx, gy, gw, gh := csdWindowGeometry(cw, ch, w.maximized)
		marshal(w.xdgSurface, 3, nil, 0, argInt(gx), argInt(gy), argInt(gw), argInt(gh))
	}

	marshal(c.titleSubsurface, 1, nil, 0, argInt(0), argInt(-csdTitlebarHeight))
	c.renderTitlebar(w)

	showBorders := c.resizable && !w.maximized
	c.leftBorder.update(w, showBorders, -csdBorderWidth, -csdTitlebarHeight, csdBorderWidth, ch+csdTitlebarHeight)
	c.rightBorder.update(w, showBorders, cw, -csdTitlebarHeight, csdBorderWidth, ch+csdTitlebarHeight)
	c.bottomBorder.update(w, showBorders, -csdBorderWidth, ch, cw+2*csdBorderWidth, csdBorderWidth)
}

func (h csdHitZone) isResize() bool {
	return h >= csdHitResizeTop && h <= csdHitResizeBottomRight
}

func csdIntScale(scale float32) int {
	if scale <= 1 {
		return 1
	}
	return max(int(math.Ceil(float64(scale))), 1)
}

func (c *builtinCSD) renderTitlebar(w *Window) {
	if c == nil || c.titleSurface == 0 || w.shm == 0 {
		return
	}
	cw := max(int32(1), int32(w.logicalW))
	scale := csdIntScale(w.scale)
	if wl.proxyGetVersion(c.titleSurface) < 3 {
		scale = 1
	}
	dark := w.ColorScheme() == event.ColorSchemeDark
	focused := w.activated
	maximized := w.maximized

	if c.titleBuf != nil &&
		c.renderedW == cw &&
		c.renderedScale == scale &&
		c.renderedTitle == c.title &&
		c.renderedDark == dark &&
		c.renderedHover == c.hover &&
		c.renderedFocused == focused &&
		c.renderedResiz == c.resizable &&
		c.renderedMax == maximized {
		return
	}

	wPx := cw * int32(scale)
	hPx := csdTitlebarHeight * int32(scale)

	if c.titleBuf == nil || c.renderedW != cw || c.renderedScale != scale {
		c.titleBuf.destroy()
		c.titleBackBuf.destroy()
		c.titleBuf = nil
		c.titleBackBuf = nil
		buf, err := newShmBuffer(w.shm, xdgEnv(w.env).UserRuntimeDir(), wPx, hPx)
		if err != nil {
			return
		}
		c.titleBuf = buf
	} else {
		if c.titleBackBuf == nil {
			if back, err := newShmBuffer(w.shm, xdgEnv(w.env).UserRuntimeDir(), wPx, hPx); err == nil {
				c.titleBackBuf = back
			}
		}
		if c.titleBackBuf != nil {
			c.titleBuf, c.titleBackBuf = c.titleBackBuf, c.titleBuf
		}
	}

	renderCSDTitlebar(c.titleBuf.data, int(wPx), int(hPx), scale, c.title, dark, c.hover, focused, c.resizable, maximized)

	if wl.proxyGetVersion(c.titleSurface) >= 3 {
		marshal(c.titleSurface, 8, nil, 0, argInt(int32(scale))) // wl_surface::set_buffer_scale
	}
	marshal(c.titleSurface, 1, nil, 0, argPtr(c.titleBuf.buf), argInt(0), argInt(0))
	marshal(c.titleSurface, 2, nil, 0, argInt(0), argInt(0), argInt(cw), argInt(csdTitlebarHeight))
	marshal(c.titleSurface, 6, nil, 0)

	c.renderedW = cw
	c.renderedScale = scale
	c.renderedTitle = c.title
	c.renderedDark = dark
	c.renderedHover = c.hover
	c.renderedFocused = focused
	c.renderedResiz = c.resizable
	c.renderedMax = maximized
}

func (c *builtinCSD) hitTestSurface(w *Window, surf uintptr, lx, ly float32) csdHitZone {
	cw := float32(max(int32(1), int32(w.logicalW)))
	ch := float32(max(int32(1), int32(w.logicalH)))
	tbH := float32(csdTitlebarHeight)
	corner := float32(csdCornerWidth)

	switch surf {
	case c.titleSurface:
		return csdHitTest(lx, ly, cw, ch+tbH, c.resizable, w.maximized)
	case c.leftBorder.surface:
		if !c.resizable || w.maximized {
			return csdHitNone
		}
		if ly < corner {
			return csdHitResizeTopLeft
		}
		if ly >= ch+tbH-corner {
			return csdHitResizeBottomLeft
		}
		return csdHitResizeLeft
	case c.rightBorder.surface:
		if !c.resizable || w.maximized {
			return csdHitNone
		}
		if ly < corner {
			return csdHitResizeTopRight
		}
		if ly >= ch+tbH-corner {
			return csdHitResizeBottomRight
		}
		return csdHitResizeRight
	case c.bottomBorder.surface:
		if !c.resizable || w.maximized {
			return csdHitNone
		}
		if lx < corner {
			return csdHitResizeBottomLeft
		}
		if lx >= cw+float32(2*csdBorderWidth)-corner {
			return csdHitResizeBottomRight
		}
		return csdHitResizeBottom
	default:
		return csdHitNone
	}
}

func (c *builtinCSD) updateHoverAndCursor(w *Window, surf uintptr, lx, ly float32) {
	c.hoverX, c.hoverY = lx, ly
	hit := c.hitTestSurface(w, surf, lx, ly)
	if hit != c.hover {
		c.hover = hit
		c.renderTitlebar(w)
	}
	shape := hit.cursorShapeName()
	if shape != c.lastCursor {
		c.lastCursor = shape
		w.applyCursorFromNames(hit.cursorNames())
	}
}

func (c *builtinCSD) handlePointerEnter(w *Window, surf uintptr, lx, ly float32) {
	c.lastCursor = ""
	c.updateHoverAndCursor(w, surf, lx, ly)
}

func (c *builtinCSD) handlePointerMotion(w *Window, lx, ly float32) {
	c.updateHoverAndCursor(w, w.pointerSurface, lx, ly)
}

func (c *builtinCSD) handlePointerLeave(w *Window) {
	c.lastCursor = ""
	if c.hover != csdHitNone {
		c.hover = csdHitNone
		c.renderTitlebar(w)
	}
}

func (c *builtinCSD) handlePointerButton(w *Window, serial, button, state uint32) {
	if button != btnLeft || state != pointerButtonPressed {
		return
	}
	hit := c.hitTestSurface(w, w.pointerSurface, c.hoverX, c.hoverY)
	switch hit {
	case csdHitClose:
		onXdgToplevelClose(w.id, w.xdgToplevel)
	case csdHitMinimize:
		if w.xdgToplevel != 0 {
			marshal(w.xdgToplevel, 13, nil, 0) // xdg_toplevel::set_minimized
		}
	case csdHitMaximize:
		if c.resizable && w.xdgToplevel != 0 {
			if w.maximized {
				marshal(w.xdgToplevel, 10, nil, 0) // unset_maximized
			} else {
				marshal(w.xdgToplevel, 9, nil, 0) // set_maximized
			}
		}
	case csdHitMove:
		if w.xdgToplevel == 0 {
			return
		}
		now := time.Now()
		if c.resizable && !c.lastMoveClick.IsZero() && now.Sub(c.lastMoveClick) <= 400*time.Millisecond {
			c.lastMoveClick = time.Time{}
			if w.maximized {
				marshal(w.xdgToplevel, 10, nil, 0)
			} else {
				marshal(w.xdgToplevel, 9, nil, 0)
			}
			return
		}
		c.lastMoveClick = now
		if w.seat != 0 {
			marshal(w.xdgToplevel, 5, nil, 0, argPtr(w.seat), argUint(serial)) // xdg_toplevel::move
		}
	default:
		if hit.isResize() && c.resizable && !w.maximized && w.xdgToplevel != 0 && w.seat != 0 {
			marshal(w.xdgToplevel, 6, nil, 0, argPtr(w.seat), argUint(serial), argUint(hit.resizeEdge())) // xdg_toplevel::resize
		}
	}
}

// App owns a shared Wayland event loop capable of hosting multiple Wayland
// windows and StatusNotifierItem system trays on the same platform thread.
type App struct {
	opts  backend.StartOptions
	env   backend.Environment
	waker *wake.Waker

	mu           sync.Mutex
	windows      []*Window
	trays        []*sni.Item
	pending      []func()
	lastInputWin *Window
	running      bool
	loopTID      atomic.Int64
	quit         atomic.Bool
}

func (a *App) onLoopThread() bool {
	tid := a.loopTID.Load()
	return tid == 0 || tid == int64(unix.Gettid())
}

var _ backend.TitleBarStyler = (*Window)(nil)

// OpenApp initializes a multi-surface Wayland application loop.
func OpenApp(opts backend.StartOptions, env backend.Environment) (*App, error) {
	if err := initClient(); err != nil {
		return nil, err
	}
	waker, err := wake.NewWaker()
	if err != nil {
		return nil, fmt.Errorf("wayland: app waker: %w", err)
	}
	return &App{
		opts:  opts,
		env:   env,
		waker: waker,
	}, nil
}

// OpenWindow creates a new Wayland window hosted by this App's event loop.
func (a *App) CreateWindow(opts backend.WindowOptions, handler backend.Handler) (*Window, error) {
	if a.quit.Load() {
		return nil, errors.New("wayland: app has quit")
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
	if w.handler.OnResize != nil {
		w.handler.OnResize(w.logicalW, w.logicalH, w.scale)
	}
	if w.visible {
		w.needFrame = true
	}

	a.mu.Lock()
	if a.quit.Load() {
		a.mu.Unlock()
		w.dispose()
		return nil, errors.New("wayland: app has quit")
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
		return nil, errors.New("wayland: app has quit")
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
		return nil, errors.New("wayland: app has quit")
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
	// the Wayland wl_display/wl_surface and must close before w.Close() disposes
	// the native window resources.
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

// Run runs the multiplexed Wayland and tray event loop until Quit is called.
func (a *App) Run() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	a.mu.Lock()
	if a.running || a.quit.Load() {
		a.mu.Unlock()
		return errors.New("wayland: app is already running or closed")
	}
	a.running = true
	a.loopTID.Store(int64(unix.Gettid()))
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		a.running = false
		a.loopTID.Store(0)
		a.mu.Unlock()
		a.cleanup()
	}()

	type pollWin struct {
		w          *Window
		displayIdx int
		wakerIdx   int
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
			if w.ownsDisplay {
				if err := w.drainLibdecor(); err != nil {
					w.closed.Store(true)
					continue
				}
				if wl.displayDispatchPending(w.display) < 0 {
					if err := w.displayErr("wl_display_dispatch_pending"); err != nil {
						w.closed.Store(true)
						continue
					}
				}
			}
			if w.closed.Load() {
				continue
			}

			if w.waker.Pending() {
				w.waker.Drain()
				w.needFrame = true
			}
			if stale := w.pacer.expireIfStale(w.needFrame, time.Now()); stale != 0 {
				wl.proxyDestroy(stale)
			}
			if w.needFrame && !w.pacer.active() {
				w.needFrame = false
				if w.handler.OnFrame != nil {
					if w.visible {
						cb := marshal(w.surface, 3, &wlCallbackIface, 0, argPtr(0))
						if cb != 0 {
							w.pacer.arm(cb, time.Now())
							wl.proxyAddListener(cb, unsafe.Pointer(&callbackListener[0]), w.id)
						}
						w.inFrame = true
						w.handler.OnFrame()
						w.inFrame = false
						if w.display != 0 {
							wl.displayFlush(w.display)
						}
						if w.ownsDisplay {
							_ = w.drainLibdecor()
						}
					} else {
						// Drain scheduled tasks (e.g. tray menu actions) on hidden windows
						// without scheduling a Wayland surface frame callback.
						w.handler.OnFrame()
					}
					didWork = true
				}
			}
		}

		if didWork || a.hasPending() || a.quit.Load() {
			continue
		}

		if a.waker.Pending() {
			a.waker.Drain()
			if a.hasPending() || a.quit.Load() {
				continue
			}
		}

		fds := []unix.PollFd{
			{Fd: int32(a.waker.FD()), Events: unix.POLLIN},
		}
		var polled []pollWin
		needImmediate := false
		timeout := time.Duration(-1)

		for _, w := range windows {
			// A window closed during this pass (for example by a close event
			// dispatched while preparing the read) would be left out of the
			// poll set. If it was the last one, only the app waker remains and
			// Poll blocks forever, so go back to the top instead.
			if w.closed.Load() {
				needImmediate = true
				continue
			}
			if w.display == 0 {
				continue
			}
			dispIdx := -1
			if w.ownsDisplay {
				prepared, prepErr := prepareDisplayRead(
					func() int32 { return wl.displayPrepareRead(w.display) },
					func() int32 { return wl.displayDispatchPending(w.display) },
					func() error { return w.displayErr("wl_display_dispatch_pending") },
				)
				if prepErr != nil {
					w.closed.Store(true)
				}
				if w.closed.Load() {
					if prepared {
						wl.displayCancelRead(w.display)
					}
					needImmediate = true
					continue
				}
				wantWrite := false
				if wl.displayFlush(w.display) < 0 {
					if err := w.displayErr("wl_display_flush"); err != nil {
						wl.displayCancelRead(w.display)
						w.closed.Store(true)
						needImmediate = true
						continue
					}
					wantWrite = true
				}
				wlEvents := int16(unix.POLLIN)
				if wantWrite {
					wlEvents |= unix.POLLOUT
				}
				dispIdx = len(fds)
				fds = append(fds, unix.PollFd{Fd: int32(w.displayFD), Events: wlEvents})
			}
			if w.waker.Pending() {
				w.waker.Drain()
				w.needFrame = true
			}
			if w.needFrame {
				pt := w.pacer.pollTimeout(true, time.Now())
				if pt == 0 {
					if stale := w.pacer.reset(); stale != 0 {
						wl.proxyDestroy(stale)
					}
					if dispIdx >= 0 {
						wl.displayCancelRead(w.display)
					}
					needImmediate = true
					break
				}
				if timeout < 0 || pt < timeout {
					timeout = pt
				}
			}
			if w.ownsDisplay && w.libdecorCtx != 0 && time.Now().Before(w.libdecorPumpUntil) {
				if timeout < 0 || timeout > 25*time.Millisecond {
					timeout = 25 * time.Millisecond
				}
			}

			wakerIdx := len(fds)
			fds = append(fds, unix.PollFd{Fd: int32(w.waker.FD()), Events: unix.POLLIN})
			if w.ownsDisplay && w.libdecorCtx != 0 && w.libdecorFD >= 0 && w.libdecorFD != w.displayFD {
				fds = append(fds, unix.PollFd{Fd: int32(w.libdecorFD), Events: unix.POLLIN})
			}
			polled = append(polled, pollWin{
				w:          w,
				displayIdx: dispIdx,
				wakerIdx:   wakerIdx,
			})
		}

		if needImmediate || a.hasPending() || a.quit.Load() {
			for _, pw := range polled {
				if pw.displayIdx >= 0 {
					wl.displayCancelRead(pw.w.display)
				}
			}
			continue
		}

		_, err := wake.Poll(fds, timeout)
		if err != nil {
			for _, pw := range polled {
				if pw.displayIdx >= 0 {
					wl.displayCancelRead(pw.w.display)
				}
			}
			return err
		}

		if fds[0].Revents&unix.POLLIN != 0 {
			a.waker.Drain()
		}
		for _, pw := range polled {
			w := pw.w
			if pw.displayIdx >= 0 {
				rev := fds[pw.displayIdx].Revents
				if rev&unix.POLLIN != 0 {
					if wl.displayReadEvents(w.display) < 0 {
						if err := w.displayErr("wl_display_read_events"); err != nil {
							w.closed.Store(true)
						}
					}
				} else {
					wl.displayCancelRead(w.display)
				}
				if rev&(unix.POLLERR|unix.POLLHUP) != 0 {
					w.closed.Store(true)
				}
			}
			if fds[pw.wakerIdx].Revents&unix.POLLIN != 0 {
				w.waker.Drain()
				w.needFrame = true
			}
		}
	}
	return nil
}
