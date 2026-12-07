//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func NewWindow(frame foundation.Rect, style WindowStyleMask, backing BackingStoreType) Window {
	allocated := foundation.Send0(clsNSWindow, selAlloc)
	return Window{msgInitWindow(allocated, selInitWithContentRectStyleMaskBackingDefer, frame, style, backing, false)}
}

func (w Window) MakeKeyAndOrderFront() {
	foundation.Send1(w.id, selMakeKeyAndOrderFront, 0)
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
