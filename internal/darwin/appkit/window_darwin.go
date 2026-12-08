//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

var kiteWindowClass objc.Class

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
				Fn:  func(objc.ID, objc.SEL) bool { return true },
			},
			{
				Cmd: selCanBecomeMainWindow,
				Fn:  func(objc.ID, objc.SEL) bool { return true },
			},
		},
	)
	return err
}

func NewWindow(frame foundation.Rect, style WindowStyleMask, backing BackingStoreType) Window {
	cls := clsNSWindow
	if kiteWindowClass != 0 {
		cls = objc.ID(kiteWindowClass)
	}
	allocated := foundation.Send0(cls, selAlloc)
	return Window{msgInitWindow(allocated, selInitWithContentRectStyleMaskBackingDefer, frame, style, backing, false)}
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

func (w Window) SetClearBackground() {
	if w.id == 0 || clsNSColor == 0 {
		return
	}
	clear := foundation.Send0(clsNSColor, selClearColor)
	foundation.Send1(w.id, selSetBackgroundColor, uintptr(clear))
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
