//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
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
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
	"github.com/masterkeysrd/kite/internal/linux/wake"
	"github.com/masterkeysrd/kite/internal/linux/xkb"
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
)

// Static Wayland interface descriptors pinned for C lifetime.
var (
	ifacePinner runtime.Pinner

	wlDisplayIface                  wlInterface
	wlRegistryIface                 wlInterface
	wlCallbackIface                 wlInterface
	wlCompositorIface               wlInterface
	wlShmIface                      wlInterface
	wlShmPoolIface                  wlInterface
	wlBufferIface                   wlInterface
	wlSurfaceIface                  wlInterface
	wlSubcompositorIface            wlInterface
	wlSubsurfaceIface               wlInterface
	wlSeatIface                     wlInterface
	wlPointerIface                  wlInterface
	wlKeyboardIface                 wlInterface
	wlOutputIface                   wlInterface
	xdgWmBaseIface                  wlInterface
	xdgSurfaceIface                 wlInterface
	xdgToplevelIface                wlInterface
	zxdgDecorationManagerV1Iface    wlInterface
	zxdgToplevelDecorationV1Iface   wlInterface
	wpFractionalScaleManagerV1Iface wlInterface
	wpFractionalScaleV1Iface        wlInterface
	wpViewporterIface               wlInterface
	wpViewportIface                 wlInterface
	zwpTextInputManagerV3Iface      wlInterface
	zwpTextInputV3Iface             wlInterface
)

// Static callback listener tables (each element is a purego.NewCallback pointer).
var (
	registryListener       [2]uintptr
	callbackListener       [1]uintptr
	surfaceListener        [4]uintptr
	seatListener           [2]uintptr
	pointerListener        [9]uintptr
	keyboardListener       [6]uintptr
	outputListener         [6]uintptr
	xdgWmBaseListener      [1]uintptr
	xdgSurfaceListener     [1]uintptr
	xdgToplevelListener    [2]uintptr
	decorationListener     [1]uintptr
	fractionalScaleListner [1]uintptr
	textInputListener      [6]uintptr
)

var wl struct {
	once sync.Once
	err  error

	displayConnect          func(name *byte) uintptr
	displayDisconnect       func(display uintptr)
	displayGetFD            func(display uintptr) int32
	displayRoundtrip        func(display uintptr) int32
	displayDispatchPending  func(display uintptr) int32
	displayPrepareRead      func(display uintptr) int32
	displayReadEvents       func(display uintptr) int32
	displayCancelRead       func(display uintptr)
	displayFlush            func(display uintptr) int32
	displayGetError         func(display uintptr) int32
	displayGetProtocolError func(display uintptr, iface ***byte, id *uint32) uint32

	proxyMarshalArrayFlags func(proxy uintptr, opcode uint32, iface *wlInterface, version, flags uint32, args *wlArg) uintptr
	proxyMarshalArray      func(proxy uintptr, opcode uint32, args *wlArg)
	proxyMarshalArrayCtor  func(proxy uintptr, opcode uint32, args *wlArg, iface *wlInterface) uintptr
	proxyGetVersion        func(proxy uintptr) uint32
	proxyAddListener       func(proxy uintptr, impl unsafe.Pointer, data uintptr) int32
	proxyDestroy           func(proxy uintptr)

	cursorThemeLoad      func(name *byte, size int32, shm uintptr) uintptr
	cursorThemeDestroy   func(theme uintptr)
	cursorThemeGetCursor func(theme uintptr, name *byte) *wlCursor
	cursorImageGetBuffer func(image uintptr) uintptr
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

	new                         func(display uintptr, iface *libdecorInterface) uintptr
	unref                       func(context uintptr)
	getFD                       func(context uintptr) int32
	decorate                    func(context, surface uintptr, iface *libdecorFrameInterface, userData uintptr) uintptr
	frameUnref                  func(frame uintptr)
	frameSetTitle               func(frame uintptr, title *byte)
	frameSetAppID               func(frame uintptr, appID *byte)
	frameSetMinContentSize      func(frame uintptr, width, height int32)
	frameSetMaxContentSize      func(frame uintptr, width, height int32)
	frameUnsetCapabilities      func(frame uintptr, capabilities uint32)
	frameMap                    func(frame uintptr)
	frameCommit                 func(frame, state, configuration uintptr)
	configurationGetContentSize func(configuration, frame uintptr, width, height *int32) bool
	stateNew                    func(width, height int32) uintptr
	stateFree                   func(state uintptr)
	dispatch                    func(context uintptr, timeout int32) int32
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

func initInterfaces() {
	set := func(iface *wlInterface, name string, version int32, methods, events []msgSpec) {
		iface.Name = pinCString(name)
		iface.Version = version
		iface.Methods, iface.MethodCount = buildMessages(methods)
		iface.Events, iface.EventCount = buildMessages(events)
	}

	set(&wlDisplayIface, "wl_display", 1,
		[]msgSpec{
			{"sync", "n", []*wlInterface{&wlCallbackIface}},
			{"get_registry", "n", []*wlInterface{&wlRegistryIface}},
		},
		[]msgSpec{
			{"error", "ous", []*wlInterface{nil, nil, nil}},
			{"delete_id", "u", []*wlInterface{nil}},
		},
	)
	set(&wlRegistryIface, "wl_registry", 1,
		[]msgSpec{
			{"bind", "usun", []*wlInterface{nil, nil, nil, nil}},
		},
		[]msgSpec{
			{"global", "usu", []*wlInterface{nil, nil, nil}},
			{"global_remove", "u", []*wlInterface{nil}},
		},
	)
	set(&wlCallbackIface, "wl_callback", 1, nil,
		[]msgSpec{{"done", "u", []*wlInterface{nil}}},
	)
	set(&wlCompositorIface, "wl_compositor", 6,
		[]msgSpec{
			{"create_surface", "n", []*wlInterface{&wlSurfaceIface}},
			{"create_region", "n", []*wlInterface{nil}},
		}, nil,
	)
	set(&wlShmIface, "wl_shm", 1,
		[]msgSpec{{"create_pool", "nhi", []*wlInterface{&wlShmPoolIface, nil, nil}}},
		[]msgSpec{{"format", "u", []*wlInterface{nil}}},
	)
	set(&wlShmPoolIface, "wl_shm_pool", 1,
		[]msgSpec{
			{"create_buffer", "niiiiu", []*wlInterface{&wlBufferIface, nil, nil, nil, nil, nil}},
			{"destroy", "", nil},
			{"resize", "i", []*wlInterface{nil}},
		}, nil,
	)
	set(&wlBufferIface, "wl_buffer", 1,
		[]msgSpec{{"destroy", "", nil}},
		[]msgSpec{{"release", "", nil}},
	)
	set(&wlSubcompositorIface, "wl_subcompositor", 1,
		[]msgSpec{
			{"destroy", "", nil},
			{"get_subsurface", "noo", []*wlInterface{&wlSubsurfaceIface, &wlSurfaceIface, &wlSurfaceIface}},
		}, nil,
	)
	set(&wlSubsurfaceIface, "wl_subsurface", 1,
		[]msgSpec{
			{"destroy", "", nil},
			{"set_position", "ii", []*wlInterface{nil, nil}},
			{"place_above", "o", []*wlInterface{&wlSurfaceIface}},
			{"place_below", "o", []*wlInterface{&wlSurfaceIface}},
			{"set_sync", "", nil},
			{"set_desync", "", nil},
		}, nil,
	)
	set(&wlSurfaceIface, "wl_surface", 6,
		[]msgSpec{
			{"destroy", "", nil},
			{"attach", "?oii", []*wlInterface{&wlBufferIface, nil, nil}},
			{"damage", "iiii", []*wlInterface{nil, nil, nil, nil}},
			{"frame", "n", []*wlInterface{&wlCallbackIface}},
			{"set_opaque_region", "?o", []*wlInterface{nil}},
			{"set_input_region", "?o", []*wlInterface{nil}},
			{"commit", "", nil},
			{"set_buffer_transform", "2i", []*wlInterface{nil}},
			{"set_buffer_scale", "3i", []*wlInterface{nil}},
			{"damage_buffer", "4iiii", []*wlInterface{nil, nil, nil, nil}},
			{"offset", "5ii", []*wlInterface{nil, nil}},
		},
		[]msgSpec{
			{"enter", "o", []*wlInterface{&wlOutputIface}},
			{"leave", "o", []*wlInterface{&wlOutputIface}},
			{"preferred_buffer_scale", "6i", []*wlInterface{nil}},
			{"preferred_buffer_transform", "6u", []*wlInterface{nil}},
		},
	)
	set(&wlSeatIface, "wl_seat", 7,
		[]msgSpec{
			{"get_pointer", "n", []*wlInterface{&wlPointerIface}},
			{"get_keyboard", "n", []*wlInterface{&wlKeyboardIface}},
			{"get_touch", "n", []*wlInterface{nil}},
			{"release", "5", nil},
		},
		[]msgSpec{
			{"capabilities", "u", []*wlInterface{nil}},
			{"name", "2s", []*wlInterface{nil}},
		},
	)
	set(&wlPointerIface, "wl_pointer", 7,
		[]msgSpec{
			{"set_cursor", "u?oii", []*wlInterface{nil, &wlSurfaceIface, nil, nil}},
			{"release", "3", nil},
		},
		[]msgSpec{
			{"enter", "uoff", []*wlInterface{nil, &wlSurfaceIface, nil, nil}},
			{"leave", "uo", []*wlInterface{nil, &wlSurfaceIface}},
			{"motion", "uff", []*wlInterface{nil, nil, nil}},
			{"button", "uuuu", []*wlInterface{nil, nil, nil, nil}},
			{"axis", "uuf", []*wlInterface{nil, nil, nil}},
			{"frame", "5", nil},
			{"axis_source", "5u", []*wlInterface{nil}},
			{"axis_stop", "5uu", []*wlInterface{nil, nil}},
			{"axis_discrete", "5ui", []*wlInterface{nil, nil}},
		},
	)
	set(&wlKeyboardIface, "wl_keyboard", 7,
		[]msgSpec{{"release", "3", nil}},
		[]msgSpec{
			{"keymap", "uhu", []*wlInterface{nil, nil, nil}},
			{"enter", "uoa", []*wlInterface{nil, &wlSurfaceIface, nil}},
			{"leave", "uo", []*wlInterface{nil, &wlSurfaceIface}},
			{"key", "uuuu", []*wlInterface{nil, nil, nil, nil}},
			{"modifiers", "uuuuu", []*wlInterface{nil, nil, nil, nil, nil}},
			{"repeat_info", "4ii", []*wlInterface{nil, nil}},
		},
	)
	set(&wlOutputIface, "wl_output", 4,
		[]msgSpec{{"release", "3", nil}},
		[]msgSpec{
			{"geometry", "iiiiissi", []*wlInterface{nil, nil, nil, nil, nil, nil, nil, nil}},
			{"mode", "uiii", []*wlInterface{nil, nil, nil, nil}},
			{"done", "2", nil},
			{"scale", "2i", []*wlInterface{nil}},
			{"name", "4s", []*wlInterface{nil}},
			{"description", "4s", []*wlInterface{nil}},
		},
	)
	set(&xdgWmBaseIface, "xdg_wm_base", 2,
		[]msgSpec{
			{"destroy", "", nil},
			{"create_positioner", "n", []*wlInterface{nil}},
			{"get_xdg_surface", "no", []*wlInterface{&xdgSurfaceIface, &wlSurfaceIface}},
			{"pong", "u", []*wlInterface{nil}},
		},
		[]msgSpec{{"ping", "u", []*wlInterface{nil}}},
	)
	set(&xdgSurfaceIface, "xdg_surface", 2,
		[]msgSpec{
			{"destroy", "", nil},
			{"get_toplevel", "n", []*wlInterface{&xdgToplevelIface}},
			{"get_popup", "n?oo", []*wlInterface{nil, nil, nil}},
			{"set_window_geometry", "iiii", []*wlInterface{nil, nil, nil, nil}},
			{"ack_configure", "u", []*wlInterface{nil}},
		},
		[]msgSpec{{"configure", "u", []*wlInterface{nil}}},
	)
	set(&xdgToplevelIface, "xdg_toplevel", 2,
		[]msgSpec{
			{"destroy", "", nil},
			{"set_parent", "?o", []*wlInterface{&xdgToplevelIface}},
			{"set_title", "s", []*wlInterface{nil}},
			{"set_app_id", "s", []*wlInterface{nil}},
			{"show_window_menu", "ouii", []*wlInterface{&wlSeatIface, nil, nil, nil}},
			{"move", "ou", []*wlInterface{&wlSeatIface, nil}},
			{"resize", "ouu", []*wlInterface{&wlSeatIface, nil, nil}},
			{"set_max_size", "ii", []*wlInterface{nil, nil}},
			{"set_min_size", "ii", []*wlInterface{nil, nil}},
			{"set_maximized", "", nil},
			{"unset_maximized", "", nil},
			{"set_fullscreen", "?o", []*wlInterface{&wlOutputIface}},
			{"unset_fullscreen", "", nil},
			{"set_minimized", "", nil},
		},
		[]msgSpec{
			{"configure", "iia", []*wlInterface{nil, nil, nil}},
			{"close", "", nil},
		},
	)
	set(&zxdgDecorationManagerV1Iface, "zxdg_decoration_manager_v1", 1,
		[]msgSpec{
			{"destroy", "", nil},
			{"get_toplevel_decoration", "no", []*wlInterface{&zxdgToplevelDecorationV1Iface, &xdgToplevelIface}},
		}, nil,
	)
	set(&zxdgToplevelDecorationV1Iface, "zxdg_toplevel_decoration_v1", 1,
		[]msgSpec{
			{"destroy", "", nil},
			{"set_mode", "u", []*wlInterface{nil}},
			{"unset_mode", "", nil},
		},
		[]msgSpec{{"configure", "u", []*wlInterface{nil}}},
	)
	set(&wpFractionalScaleManagerV1Iface, "wp_fractional_scale_manager_v1", 1,
		[]msgSpec{
			{"destroy", "", nil},
			{"get_fractional_scale", "no", []*wlInterface{&wpFractionalScaleV1Iface, &wlSurfaceIface}},
		}, nil,
	)
	set(&wpFractionalScaleV1Iface, "wp_fractional_scale_v1", 1,
		[]msgSpec{{"destroy", "", nil}},
		[]msgSpec{{"preferred_scale", "u", []*wlInterface{nil}}},
	)
	set(&wpViewporterIface, "wp_viewporter", 1,
		[]msgSpec{
			{"destroy", "", nil},
			{"get_viewport", "no", []*wlInterface{&wpViewportIface, &wlSurfaceIface}},
		}, nil,
	)
	set(&wpViewportIface, "wp_viewport", 1,
		[]msgSpec{
			{"destroy", "", nil},
			{"set_source", "ffff", []*wlInterface{nil, nil, nil, nil}},
			{"set_destination", "ii", []*wlInterface{nil, nil}},
		}, nil,
	)
	set(&zwpTextInputManagerV3Iface, "zwp_text_input_manager_v3", 1,
		[]msgSpec{
			{"destroy", "", nil},
			{"get_text_input", "no", []*wlInterface{&zwpTextInputV3Iface, &wlSeatIface}},
		}, nil,
	)
	set(&zwpTextInputV3Iface, "zwp_text_input_v3", 1,
		[]msgSpec{
			{"destroy", "", nil},
			{"enable", "", nil},
			{"disable", "", nil},
			{"set_surrounding_text", "sii", []*wlInterface{nil, nil, nil}},
			{"set_text_change_cause", "u", []*wlInterface{nil}},
			{"set_content_type", "uu", []*wlInterface{nil, nil}},
			{"set_cursor_rectangle", "iiii", []*wlInterface{nil, nil, nil, nil}},
			{"commit", "", nil},
		},
		[]msgSpec{
			{"enter", "o", []*wlInterface{&wlSurfaceIface}},
			{"leave", "o", []*wlInterface{&wlSurfaceIface}},
			{"preedit_string", "?sii", []*wlInterface{nil, nil, nil}},
			{"commit_string", "?s", []*wlInterface{nil}},
			{"delete_surrounding_text", "uu", []*wlInterface{nil, nil}},
			{"done", "u", []*wlInterface{nil}},
		},
	)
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
}

func initWayland() error {
	wl.once.Do(func() {
		var handle uintptr
		var err error
		for _, name := range []string{"libwayland-client.so.0", "libwayland-client.so"} {
			handle, err = purego.Dlopen(name, purego.RTLD_LAZY|purego.RTLD_LOCAL)
			if err == nil {
				break
			}
		}
		if err != nil {
			wl.err = fmt.Errorf("wayland: libwayland-client.so.0 unavailable: %w", err)
			return
		}
		bind := func(target any, sym string) {
			if wl.err != nil {
				return
			}
			addr, derr := purego.Dlsym(handle, sym)
			if derr != nil || addr == 0 {
				wl.err = fmt.Errorf("wayland: symbol %s unavailable: %w", sym, derr)
				return
			}
			purego.RegisterFunc(target, addr)
		}
		bindOpt := func(target any, sym string) {
			if addr, derr := purego.Dlsym(handle, sym); derr == nil && addr != 0 {
				purego.RegisterFunc(target, addr)
			}
		}
		bind(&wl.displayConnect, "wl_display_connect")
		bind(&wl.displayDisconnect, "wl_display_disconnect")
		bind(&wl.displayGetFD, "wl_display_get_fd")
		bind(&wl.displayRoundtrip, "wl_display_roundtrip")
		bind(&wl.displayDispatchPending, "wl_display_dispatch_pending")
		bind(&wl.displayPrepareRead, "wl_display_prepare_read")
		bind(&wl.displayReadEvents, "wl_display_read_events")
		bind(&wl.displayCancelRead, "wl_display_cancel_read")
		bind(&wl.displayFlush, "wl_display_flush")
		bind(&wl.displayGetError, "wl_display_get_error")
		bindOpt(&wl.displayGetProtocolError, "wl_display_get_protocol_error")
		bind(&wl.proxyAddListener, "wl_proxy_add_listener")
		bind(&wl.proxyDestroy, "wl_proxy_destroy")
		bind(&wl.proxyGetVersion, "wl_proxy_get_version")
		bindOpt(&wl.proxyMarshalArrayFlags, "wl_proxy_marshal_array_flags")
		bindOpt(&wl.proxyMarshalArray, "wl_proxy_marshal_array")
		bindOpt(&wl.proxyMarshalArrayCtor, "wl_proxy_marshal_array_constructor")
		if wl.err == nil && wl.proxyMarshalArrayFlags == nil && (wl.proxyMarshalArray == nil || wl.proxyMarshalArrayCtor == nil) {
			wl.err = errors.New("wayland: wl_proxy_marshal_array_flags unavailable")
		}

		for _, name := range []string{"libwayland-cursor.so.0", "libwayland-cursor.so"} {
			if ch, cerr := purego.Dlopen(name, purego.RTLD_LAZY|purego.RTLD_LOCAL); cerr == nil {
				bindCursor := func(target any, sym string) {
					if addr, derr := purego.Dlsym(ch, sym); derr == nil && addr != 0 {
						purego.RegisterFunc(target, addr)
					}
				}
				bindCursor(&wl.cursorThemeLoad, "wl_cursor_theme_load")
				bindCursor(&wl.cursorThemeDestroy, "wl_cursor_theme_destroy")
				bindCursor(&wl.cursorThemeGetCursor, "wl_cursor_theme_get_cursor")
				bindCursor(&wl.cursorImageGetBuffer, "wl_cursor_image_get_buffer")
				break
			}
		}

		if wl.err == nil {
			initInterfaces()
			initListeners()
		}
	})
	return wl.err
}

func initLibdecor() error {
	ld.once.Do(func() {
		var handle uintptr
		var err error
		for _, name := range []string{"libdecor-0.so.0", "libdecor-0.so"} {
			handle, err = purego.Dlopen(name, purego.RTLD_LAZY|purego.RTLD_LOCAL)
			if err == nil {
				break
			}
		}
		if err != nil {
			ld.err = fmt.Errorf("wayland: libdecor-0.so.0 unavailable: %w", err)
			return
		}
		bind := func(target any, sym string) {
			if ld.err != nil {
				return
			}
			addr, derr := purego.Dlsym(handle, sym)
			if derr != nil || addr == 0 {
				ld.err = fmt.Errorf("wayland: symbol %s unavailable: %w", sym, derr)
				return
			}
			purego.RegisterFunc(target, addr)
		}
		bind(&ld.new, "libdecor_new")
		bind(&ld.unref, "libdecor_unref")
		bind(&ld.getFD, "libdecor_get_fd")
		bind(&ld.decorate, "libdecor_decorate")
		bind(&ld.frameUnref, "libdecor_frame_unref")
		bind(&ld.frameSetTitle, "libdecor_frame_set_title")
		bind(&ld.frameSetAppID, "libdecor_frame_set_app_id")
		bind(&ld.frameSetMinContentSize, "libdecor_frame_set_min_content_size")
		bind(&ld.frameSetMaxContentSize, "libdecor_frame_set_max_content_size")
		bind(&ld.frameUnsetCapabilities, "libdecor_frame_unset_capabilities")
		bind(&ld.frameMap, "libdecor_frame_map")
		bind(&ld.frameCommit, "libdecor_frame_commit")
		bind(&ld.configurationGetContentSize, "libdecor_configuration_get_content_size")
		bind(&ld.stateNew, "libdecor_state_new")
		bind(&ld.stateFree, "libdecor_state_free")
		bind(&ld.dispatch, "libdecor_dispatch")

		if ld.err == nil {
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
		}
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

// Window implements contract.Window and WaylandSurface on Linux Wayland.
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

	xdgWmBase         uintptr
	xdgSurface        uintptr
	xdgToplevel       uintptr
	decorManager      uintptr
	decoration        uintptr
	decorMode         decorationMode
	csd               *builtinCSD
	libdecorCtx       uintptr
	libdecorFrame     uintptr
	libdecorFD        int
	libdecorPumpUntil time.Time
	fracScaleManager  uintptr
	fracScale         uintptr
	viewporter        uintptr
	viewport          uintptr
	textInputManager  uintptr
	textInput         uintptr
	textInputEntered  bool
	ime               imeTracker
	imePendingCommit  string
	imeHasCommit      bool

	surface       uintptr
	cursorSurface uintptr
	cursorTheme   uintptr
	cursorSize    int32

	outputs      map[uintptr]int32 // wl_output proxy -> integer scale
	activeOutput uintptr

	waker   *wake.Waker
	xkb     *xkb.State
	handler contract.Handler

	title              string
	logicalW, logicalH float32
	pendingW, pendingH int32
	scale              float32
	hasFracScale       bool
	hasPrefScale       bool
	configured         bool
	maximized          bool
	activated          bool
	needFrame          bool
	inFrame            bool
	frameCallback      uintptr

	pointerSurface     uintptr
	keyboardSurface    uintptr
	pointerX, pointerY float32
	pointerSerial      uint32
	activeButton       event.MouseButton

	cursor      style.CursorShape
	cursorSet   bool
	colorScheme event.ColorScheme

	closed   atomic.Bool
	mu       sync.Mutex
	running  bool
	disposed bool
}

var (
	_ contract.Window    = (*Window)(nil)
	_ contract.IMETarget = (*Window)(nil)
)

// OpenWindow connects to the Wayland display and creates a configured xdg_toplevel surface.
func OpenWindow(opts contract.WindowOptions) (contract.Window, error) {
	if err := initWayland(); err != nil {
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

	display := wl.displayConnect(nil)
	if display == 0 {
		return nil, errors.New("wayland: wl_display_connect failed")
	}

	waker, err := wake.NewWaker()
	if err != nil {
		wl.displayDisconnect(display)
		return nil, fmt.Errorf("wayland: waker: %w", err)
	}

	w := &Window{
		display:     display,
		displayFD:   int(wl.displayGetFD(display)),
		waker:       waker,
		outputs:     make(map[uintptr]int32),
		title:       opts.Title,
		logicalW:    opts.Width,
		logicalH:    opts.Height,
		scale:       1,
		activated:   true,
		colorScheme: detectColorScheme(),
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

	if w.compositor == 0 || w.xdgWmBase == 0 {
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

	decorEnv := os.Getenv("KITE_WAYLAND_DECOR")
	hasBuiltin := w.subcompositor != 0 && w.shm != 0
	hasLibdecor := initLibdecor() == nil && (hasLibdecorPlugin() || strings.EqualFold(strings.TrimSpace(decorEnv), "libdecor"))
	mode := chooseDecorationMode(decorEnv, opts.Frameless, w.decorManager != 0, hasLibdecor, hasBuiltin)
	if mode == decorationLibdecor && !w.initLibdecorFrame(opts) {
		mode = chooseDecorationMode(decorEnv, opts.Frameless, false, false, hasBuiltin)
	}
	w.decorMode = mode
	if mode != decorationLibdecor {
		// xdg_wm_base::get_xdg_surface (opcode 2)
		w.xdgSurface = marshal(w.xdgWmBase, 2, &xdgSurfaceIface, 0, argPtr(0), argPtr(w.surface))
		if w.xdgSurface == 0 {
			w.dispose()
			return nil, errors.New("wayland: failed to create xdg_surface")
		}
		wl.proxyAddListener(w.xdgSurface, unsafe.Pointer(&xdgSurfaceListener[0]), w.id)

		// xdg_surface::get_toplevel (opcode 1)
		w.xdgToplevel = marshal(w.xdgSurface, 1, &xdgToplevelIface, 0, argPtr(0))
		if w.xdgToplevel == 0 {
			w.dispose()
			return nil, errors.New("wayland: failed to create xdg_toplevel")
		}
		wl.proxyAddListener(w.xdgToplevel, unsafe.Pointer(&xdgToplevelListener[0]), w.id)

		if mode == decorationServerSide && w.decorManager != 0 {
			w.decoration = marshal(w.decorManager, 1, &zxdgToplevelDecorationV1Iface, 0, argPtr(0), argPtr(w.xdgToplevel))
			if w.decoration != 0 {
				wl.proxyAddListener(w.decoration, unsafe.Pointer(&decorationListener[0]), w.id)
				marshal(w.decoration, 1, nil, 0, argUint(xdgDecorationModeServerSide))
			}
		} else if mode == decorationBuiltinCSD {
			w.csd = newBuiltinCSD(w, opts.Title, opts.Resizable)
			if w.csd == nil {
				w.decorMode = decorationNone
			}
		}

		w.SetTitle(opts.Title)
		appID := cString("kite")
		marshal(w.xdgToplevel, 3, nil, 0, argStr(appID))
		runtime.KeepAlive(appID)

		var extraH int32
		if w.decorMode == decorationBuiltinCSD {
			extraH = csdTitlebarHeight
		}
		if !opts.Resizable {
			iw, ih := int32(opts.Width), int32(opts.Height)+extraH
			marshal(w.xdgToplevel, 8, nil, 0, argInt(iw), argInt(ih)) // set_min_size
			marshal(w.xdgToplevel, 7, nil, 0, argInt(iw), argInt(ih)) // set_max_size
		} else if opts.MinWidth > 0 || opts.MinHeight > 0 {
			minH := int32(opts.MinHeight)
			if minH > 0 {
				minH += extraH
			}
			marshal(w.xdgToplevel, 8, nil, 0, argInt(int32(opts.MinWidth)), argInt(minH))
		}

		// Commit surface and roundtrip to receive initial configure & scale events.
		marshal(w.surface, 6, nil, 0) // wl_surface::commit
		wl.displayRoundtrip(display)
	}

	wl.displayRoundtrip(display)
	if w.libdecorCtx != 0 {
		ld.dispatch(w.libdecorCtx, 0)
	}
	if w.csd != nil {
		w.csd.updateLayout(w)
	}

	w.applySurfaceScale()
	wl.displayFlush(display)
	return w, nil
}

func (w *Window) initLibdecorFrame(opts contract.WindowOptions) bool {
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
		n := ld.dispatch(w.libdecorCtx, 0)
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
func hasLibdecorPlugin() bool {
	onMainThread := unix.Getpid() == unix.Gettid()
	usable := func(matches []string) bool {
		for _, m := range matches {
			if onMainThread || !strings.Contains(filepath.Base(m), "gtk") {
				return true
			}
		}
		return false
	}
	if dir := os.Getenv("LIBDECOR_PLUGIN_DIR"); dir != "" {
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

// SurfaceHandle returns the wl_surface pointer.
func (w *Window) SurfaceHandle() uintptr {
	return w.surface
}

// WaylandSurface returns the wl_display and wl_surface pointers for Vulkan presentation.
func (w *Window) WaylandSurface() (display, surface uintptr) {
	return w.display, w.surface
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
func (w *Window) SetCursor(shape style.CursorShape) {
	if w.closed.Load() {
		return
	}
	if w.cursorSet && w.cursor == shape {
		return
	}
	w.cursor = shape
	w.cursorSet = true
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
	desiredSize := int32(24 * w.scale)
	if desiredSize < 16 {
		desiredSize = 16
	}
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

// Wake wakes the event loop from any goroutine.
func (w *Window) Wake() {
	if w.closed.Load() || w.waker == nil {
		return
	}
	w.waker.Wake()
}

// Close marks the window closed and wakes the event loop.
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
	unregisterWindow(w.id)
	if w.frameCallback != 0 {
		wl.proxyDestroy(w.frameCallback)
		w.frameCallback = 0
	}
	if w.cursorSurface != 0 {
		marshal(w.cursorSurface, 0, nil, wlMarshalFlagDestroy)
		w.cursorSurface = 0
	}
	if w.cursorTheme != 0 && wl.cursorThemeDestroy != nil {
		wl.cursorThemeDestroy(w.cursorTheme)
		w.cursorTheme = 0
	}
	if w.viewport != 0 {
		marshal(w.viewport, 0, nil, wlMarshalFlagDestroy)
		w.viewport = 0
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
	if w.fracScale != 0 {
		marshal(w.fracScale, 0, nil, wlMarshalFlagDestroy)
		w.fracScale = 0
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
func (w *Window) Run(handler contract.Handler) error {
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

		if (w.needFrame || w.waker.Pending()) && w.frameCallback == 0 {
			w.waker.Drain()
			w.needFrame = false
			if w.handler.OnFrame != nil {
				// Arm wl_surface_frame before OnFrame so Vulkan's vkQueuePresentKHR commits it.
				cb := marshal(w.surface, 3, &wlCallbackIface, 0, argPtr(0))
				if cb != 0 {
					w.frameCallback = cb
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
				if w.waker.Pending() && w.frameCallback == 0 {
					time.Sleep(time.Until(start.Add(time.Second / 120)))
				}
			}
			continue
		}

		for wl.displayPrepareRead(w.display) != 0 {
			if wl.displayDispatchPending(w.display) < 0 {
				if err := w.displayErr("wl_display_dispatch_pending"); err != nil {
					return err
				}
			}
		}
		if w.closed.Load() {
			wl.displayCancelRead(w.display)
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

		timeout := time.Duration(-1)
		if w.waker.Pending() {
			if w.frameCallback == 0 {
				wl.displayCancelRead(w.display)
				w.waker.Drain()
				w.needFrame = true
				continue
			}
			// Safety timeout in case a frame skipped presenting the armed callback.
			timeout = 16 * time.Millisecond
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
		n, err := wake.Poll(fds, timeout)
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
		} else if n == 0 && w.frameCallback != 0 {
			// Frame callback timed out without a surface commit; release it so future wakes draw.
			wl.proxyDestroy(w.frameCallback)
			w.frameCallback = 0
			w.needFrame = true
		}
	}
	return nil
}

func (w *Window) emit(raw internalevent.RawInput) {
	if w.handler.OnInput != nil {
		w.handler.OnInput(raw)
	}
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
			w.outputs[out] = 1
			wl.proxyAddListener(out, unsafe.Pointer(&outputListener[0]), w.id)
		}
	case "xdg_wm_base":
		if w.xdgWmBase == 0 {
			w.xdgWmBase = bind(&xdgWmBaseIface, 2)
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
	if w.frameCallback == cb {
		w.frameCallback = 0
	}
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
		if factor, ok := w.outputs[output]; ok {
			w.updateScale(integerScale(factor))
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

func onSeatName(uintptr, uintptr, uintptr) {}

func onPointerEnter(data, _ uintptr, serial uint32, surface uintptr, sx, sy int32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	w.pointerSurface = surface
	w.pointerSerial = serial
	lx, ly := wlFixedToFloat32(sx), wlFixedToFloat32(sy)
	if w.csd != nil && w.csd.ownsSurface(surface) {
		w.csd.handlePointerEnter(w, surface, lx, ly)
		return
	}
	if surface != w.surface {
		return
	}
	w.pointerX, w.pointerY = lx, ly
	w.applyCursor()
	w.emit(&internalevent.RawMouse{
		X:      w.pointerX,
		Y:      w.pointerY,
		Button: w.activeButton,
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
	}
	if w.csd != nil && w.csd.ownsSurface(surface) {
		w.csd.handlePointerLeave(w)
		return
	}
	if surface != w.surface {
		return
	}
	w.emit(&internalevent.RawMouse{
		X:      w.pointerX,
		Y:      w.pointerY,
		Button: w.activeButton,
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
	if w.pointerSurface != w.surface {
		return
	}
	w.pointerX, w.pointerY = lx, ly
	w.emit(&internalevent.RawMouse{
		X:      w.pointerX,
		Y:      w.pointerY,
		Button: w.activeButton,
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
	if w.csd != nil && w.csd.ownsSurface(w.pointerSurface) {
		w.csd.handlePointerButton(w, serial, button, state)
		return
	}
	if w.pointerSurface != w.surface {
		return
	}
	raw := translatePointerButton(w.pointerX, w.pointerY, button, state, w.currentMods())
	if raw == nil {
		return
	}
	if !raw.Up {
		w.activeButton = raw.Button
	} else if w.activeButton == raw.Button {
		w.activeButton = event.ButtonNone
	}
	w.emit(raw)
}

func onPointerAxis(data, _ uintptr, _, axis uint32, value int32) {
	w := lookupWindow(data)
	if w == nil || w.pointerSurface != w.surface {
		return
	}
	if raw := translatePointerAxis(w.pointerX, w.pointerY, axis, value, w.currentMods()); raw != nil {
		w.emit(raw)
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
	if w == nil || surface != w.surface {
		return
	}
	w.keyboardSurface = surface
	w.emit(&internalevent.RawFocusIn{})
}

func onKeyboardLeave(data, _ uintptr, _ uint32, surface uintptr) {
	w := lookupWindow(data)
	if w == nil || surface != w.surface {
		return
	}
	if w.keyboardSurface == surface {
		w.keyboardSurface = 0
	}
	w.emit(&internalevent.RawFocusOut{})
}

func onKeyboardKey(data, _ uintptr, _, _, rawKey, state uint32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	if w.xkb == nil {
		return
	}
	k := w.xkb.TranslateKey(rawKey + 8)
	w.emit(&internalevent.RawKey{Key: k, Up: state == 0})
}

func onKeyboardModifiers(data, _ uintptr, _, depressed, latched, locked, group uint32) {
	w := lookupWindow(data)
	if w == nil || w.xkb == nil {
		return
	}
	w.xkb.UpdateMask(depressed, latched, locked, 0, 0, group)
}

func onKeyboardRepeatInfo(uintptr, uintptr, int32, int32) {}

func onOutputGeometry(uintptr, uintptr, int32, int32, int32, int32, int32, uintptr, uintptr, int32) {}
func onOutputMode(uintptr, uintptr, uint32, int32, int32, int32)                                    {}
func onOutputDone(uintptr, uintptr)                                                                 {}

func onOutputScale(data, output uintptr, factor int32) {
	w := lookupWindow(data)
	if w == nil {
		return
	}
	w.outputs[output] = factor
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
		var maximized, activated bool
		if arr.Data != nil && arr.Size >= 4 {
			count := int(arr.Size / 4)
			states := unsafe.Slice(arr.Data, count)
			for _, st := range states {
				switch st {
				case xdgToplevelStateMaximized:
					maximized = true
				case xdgToplevelStateActivated:
					activated = true
				}
			}
		}
		w.maximized = maximized
		w.activated = activated
	}
	if width > 0 && height > 0 {
		if w.decorMode == decorationBuiltinCSD {
			w.pendingW, w.pendingH = csdContentSize(width, height)
		} else {
			w.pendingW, w.pendingH = width, height
		}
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
			w.emit(&internalevent.RawPaste{Text: committed})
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

func onLibdecorDismissPopup(uintptr, *byte, uintptr) {}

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

func newShmBuffer(shm uintptr, width, height int32) (*shmBuffer, error) {
	if shm == 0 || width <= 0 || height <= 0 {
		return nil, errors.New("wayland: invalid shm buffer dimensions")
	}
	stride := width * 4
	size := int(stride) * int(height)

	fd, err := unix.MemfdCreate("kite-csd", unix.MFD_CLOEXEC)
	if err != nil {
		dir := os.Getenv("XDG_RUNTIME_DIR")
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
		buf, err := newShmBuffer(w.shm, width, height)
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
		buf, err := newShmBuffer(w.shm, wPx, hPx)
		if err != nil {
			return
		}
		c.titleBuf = buf
	} else {
		if c.titleBackBuf == nil {
			if back, err := newShmBuffer(w.shm, wPx, hPx); err == nil {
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
