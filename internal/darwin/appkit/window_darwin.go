//go:build darwin

package appkit

import (
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

var (
	kiteWindowClass      objc.Class
	nonActivatingMu      sync.RWMutex
	nonActivatingWindows = map[objc.ID]bool{}
)

func registerWindowClass() error {
	if kiteWindowClass != 0 {
		return nil
	}
	var err error
	kiteWindowClass, err = objc.RegisterClass(
		"KiteWindow",
		objc.GetClass("NSWindow"),
		nil,
		nil,
		[]objc.MethodDef{
			{
				Cmd: selCanBecomeKeyWindow,
				Fn: func(self objc.ID, _ objc.SEL) bool {
					return !isNonActivatingID(self)
				},
			},
			{
				Cmd: selCanBecomeMainWindow,
				Fn: func(self objc.ID, _ objc.SEL) bool {
					return !isNonActivatingID(self)
				},
			},
		},
	)
	return err
}

func isNonActivatingID(id objc.ID) bool {
	if id == 0 {
		return false
	}
	nonActivatingMu.RLock()
	v := nonActivatingWindows[id]
	nonActivatingMu.RUnlock()
	return v
}

func NewWindow(frame foundation.Rect, style WindowStyleMask, backing BackingStoreType) Window {
	cls := clsNSWindow
	if kiteWindowClass != 0 {
		cls = objc.ID(kiteWindowClass)
	}
	allocated := foundation.Send0(cls, selAlloc)
	return Window{msgInitWindow(allocated, selInitWithContentRectStyleMaskBackingDefer, frame, style, backing, false)}
}

// SetNonActivating marks a KiteWindow so its canBecomeKeyWindow /
// canBecomeMainWindow overrides return false: the window can still receive
// mouse hover and clicks without stealing key/main status (and thus OS
// activation) from the parent window. Floating menu popups opt in; normal
// windows and tray panels leave it false. Call with false on dispose to
// release the entry.
func SetNonActivating(w Window, nonActivating bool) {
	if w.id == 0 {
		return
	}
	nonActivatingMu.Lock()
	if nonActivating {
		nonActivatingWindows[w.id] = true
	} else {
		delete(nonActivatingWindows, w.id)
	}
	nonActivatingMu.Unlock()
}

// IsNonActivating reports whether a window was marked non-activating.
func IsNonActivating(w Window) bool {
	return isNonActivatingID(w.id)
}

func (w Window) MakeKeyAndOrderFront() {
	foundation.Send1(w.id, selMakeKeyAndOrderFront, 0)
}

func (w Window) OrderFront() {
	foundation.Send1(w.id, selOrderFront, 0)
}

func (w Window) OrderOut() {
	foundation.Send1(w.id, selOrderOut, 0)
}

func (w Window) Miniaturize() {
	foundation.Send1(w.id, selMiniaturize, 0)
}

func (w Window) Zoom() {
	foundation.Send1(w.id, selZoom, 0)
}

// Deminiaturize restores a window from the Dock.
func (w Window) Deminiaturize() {
	foundation.Send1(w.id, selDeminiaturize, 0)
}

// ToggleFullScreen enters or leaves fullscreen. The window needs the
// [WindowCollectionBehaviorFullScreenPrimary] collection behavior.
func (w Window) ToggleFullScreen() {
	foundation.Send1(w.id, selToggleFullScreen, 0)
}

func (w Window) SetClearBackground() {
	if w.id == 0 || clsNSColor == 0 {
		return
	}
	clear := foundation.Send0(clsNSColor, selClearColor)
	foundation.Send1(w.id, selSetBackgroundColor, uintptr(clear))
}

// SetNearlyClearBackground sets the window background to
// [NSColor colorWithWhite:0 alpha:0.001]. macOS special-cases exact clearColor
// (alpha == 0) by skipping the system titlebar background; a 0.001 alpha keeps
// the native titlebar chrome intact while letting per-pixel transparent
// CAMetalLayer content show the desktop behind it.
func (w Window) SetNearlyClearBackground() {
	if w.id == 0 || clsNSColor == 0 {
		return
	}
	c := msgColorWithWhiteAlpha(clsNSColor, selColorWithWhiteAlpha, 0, 0.001)
	if c != 0 {
		foundation.Send1(w.id, selSetBackgroundColor, uintptr(c))
	}
}

// SetDefaultBackground restores the standard opaque NSWindow background color
// (windowBackgroundColor), undoing a previous SetClearBackground.
func (w Window) SetDefaultBackground() {
	if w.id == 0 || clsNSColor == 0 {
		return
	}
	bg := foundation.Send0(clsNSColor, selWindowBackgroundColor)
	foundation.Send1(w.id, selSetBackgroundColor, uintptr(bg))
}

// SetCanvas sets an opaque sRGB window background.
func (w Window) SetCanvas(r, g, b float32) {
	c := msgCanvas(clsNSColor, CanvasSelector, float64(r), float64(g), float64(b), 1)
	foundation.Send1(w.id, selSetBackgroundColor, uintptr(c))
}

func MainScreen() Screen {
	if EnsureInitialized() != nil {
		return Screen{}
	}
	return Screen{foundation.Send0(clsNSScreen, selMainScreen)}
}

func Screens() []Screen {
	if EnsureInitialized() != nil {
		return nil
	}
	arr := foundation.ArrayFromID(foundation.Send0(clsNSScreen, selScreens))
	count := arr.Count()
	if count <= 0 {
		return nil
	}
	screens := make([]Screen, count)
	for i := range screens {
		screens[i] = Screen{arr.ObjectAt(i)}
	}
	return screens
}

func (w Window) ConvertRectToScreen(rect foundation.Rect) foundation.Rect {
	if w.id == 0 {
		return rect
	}
	return msgConvertRectToScreen(w.id, selConvertRectToScreen, rect)
}

func NewView(viewClass objc.Class, frame foundation.Rect) View {
	allocated := foundation.Send0(objc.ID(viewClass), selAlloc)
	return View{msgInitView(allocated, selInitWithFrame, frame)}
}

// NewToolbar allocates an NSToolbar with the given identifier. Callers must
// Release() the toolbar when it is removed from a window or on teardown.
func NewToolbar(identifier string) Toolbar {
	if EnsureInitialized() != nil || clsNSToolbar == 0 {
		return Toolbar{}
	}
	allocated := foundation.Send0(clsNSToolbar, selAlloc)
	nsStr := foundation.NewString(identifier)
	return Toolbar{foundation.Send1(allocated, selInitWithIdentifier, uintptr(nsStr.ID()))}
}

func (v View) AppearanceName() string {
	appearance := foundation.Send0(v.id, selEffectiveAppearance)
	return foundation.StringFromID(foundation.Send0(appearance, selName)).GoString()
}

func (v View) ConvertPointFromWindow(point foundation.Point) foundation.Point {
	return msgConvertPoint(v.id, selConvertPointFromView, point, objc.ID(0))
}

func (v View) ConvertRectToWindow(rect foundation.Rect) foundation.Rect {
	if v.id == 0 {
		return rect
	}
	return msgConvertRect(v.id, selConvertRectToView, rect, objc.ID(0))
}

func (v View) InterpretKeyEvents(event Event) {
	if v.id == 0 || event.IsNil() {
		return
	}
	events := foundation.NewArrayWithObject(event.ID())
	foundation.Send1(v.id, selInterpretKeyEvents, uintptr(events.ID()))
}

func NewTrackingArea(rect foundation.Rect, options TrackingOptions, owner View) TrackingArea {
	allocated := foundation.Send0(clsNSTrackingArea, selAlloc)
	return TrackingArea{msgInitTrackingArea(allocated, selInitWithRectOptionsOwnerUserInfo, rect, options, owner.id, objc.ID(0))}
}
