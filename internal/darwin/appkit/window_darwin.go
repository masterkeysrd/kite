//go:build darwin

package appkit

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
)

func NewWindow(frame foundation.Rect, style WindowStyleMask, backing BackingStoreType) Window {
	allocated := foundation.Send0(clsNSWindow, selAlloc)
	return Window{msgInitWindow(allocated, selInitWithContentRectStyleMaskBackingDefer, frame, style, backing, false)}
}

type Window struct{ id objc.ID }

func (w Window) IsNil() bool {
	return w.id == 0
}

func (w Window) Release() {
	foundation.Release(w.id)
}

func (w Window) SetReleasedWhenClosed(enabled bool) {
	foundation.Send1(w.id, selSetReleasedWhenClosed, foundation.BoolArg(enabled))
}

func (w Window) SetContentView(view View) {
	foundation.Send1(w.id, selSetContentView, uintptr(view.id))
}

func (w Window) SetDelegate(view View) {
	foundation.Send1(w.id, selSetDelegate, uintptr(view.id))
}

func (w Window) MakeFirstResponder(view View) {
	foundation.Send1(w.id, selMakeFirstResponder, uintptr(view.id))
}

func (w Window) SetContentMinSize(size foundation.Size) {
	msgSetSize(w.id, selSetContentMinSize, size)
}

func (w Window) SetAcceptsMouseMovedEvents(enabled bool) {
	foundation.Send1(w.id, selSetAcceptsMouseMovedEvents, foundation.BoolArg(enabled))
}

func (w Window) Center() {
	foundation.Send0(w.id, selCenter)
}

func (w Window) Close() {
	foundation.Send0(w.id, selClose)
}

func (w Window) MakeKeyAndOrderFront() {
	foundation.Send1(w.id, selMakeKeyAndOrderFront, 0)
}

func (w Window) SetTitle(title string) {
	foundation.Send1(w.id, selSetTitle, uintptr(foundation.NewString(title).ID()))
}

func (w Window) BackingScaleFactor() float64 {
	return msgDouble(w.id, selBackingScaleFactor)
}

func (w Window) InvalidateCursorRects(view View) {
	foundation.Send1(w.id, selInvalidateCursorRectsForView, uintptr(view.id))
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

type View struct{ id objc.ID }

func (v View) IsNil() bool {
	return v.id == 0
}

func (v View) Release() {
	foundation.Release(v.id)
}

func (v View) ID() objc.ID {
	return v.id
}

func (v View) SetWantsLayer(enabled bool) {
	foundation.Send1(v.id, selSetWantsLayer, foundation.BoolArg(enabled))
}

func (v View) SetLayer(layer mtl.Layer) {
	foundation.Send1(v.id, selSetLayer, uintptr(layer.ID()))
}

func (v View) Bounds() foundation.Rect {
	return msgBounds(v.id, selBounds)
}

func (v View) InLiveResize() bool {
	return foundation.SendBool(v.id, selInLiveResize)
}

func (v View) AppearanceName() string {
	appearance := foundation.Send0(v.id, selEffectiveAppearance)
	return foundation.StringFromID(foundation.Send0(appearance, selName)).GoString()
}

func (v View) AddTrackingArea(area TrackingArea) {
	foundation.Send1(v.id, selAddTrackingArea, uintptr(area.id))
}

func (v View) AddCursorRect(rect foundation.Rect, cursor Cursor) {
	msgAddCursorRect(v.id, selAddCursorRectCursor, rect, cursor.id)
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

func (v View) InputContext() InputContext {
	if v.id == 0 {
		return InputContext{}
	}
	return InputContext{foundation.Send0(v.id, selInputContext)}
}

func NewTrackingArea(rect foundation.Rect, options TrackingOptions, owner View) TrackingArea {
	allocated := foundation.Send0(clsNSTrackingArea, selAlloc)
	return TrackingArea{msgInitTrackingArea(allocated, selInitWithRectOptionsOwnerUserInfo, rect, options, owner.id, objc.ID(0))}
}

type TrackingArea struct{ id objc.ID }

func (t TrackingArea) Release() {
	foundation.Release(t.id)
}
