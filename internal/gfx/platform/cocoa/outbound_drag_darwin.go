//go:build darwin

package cocoa

import (
	"image"
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

// placeholderSize is the logical size of the transparent preview an outbound
// drag gets when the app supplies no image: AppKit needs some image to show
// the dragging item.
const placeholderSize float64 = 1

var (
	selBeginDraggingSession = objc.RegisterName(
		"beginDraggingSessionWithItems:event:source:",
	)
	selInitWithPasteboardWriter = objc.RegisterName("initWithPasteboardWriter:")
	selSetDraggingFrame         = objc.RegisterName("setDraggingFrame:contents:")
	selAddObject                = objc.RegisterName("addObject:")
	selMutableArray             = objc.RegisterName("array")

	selSourceOperationMask = objc.RegisterName(
		"draggingSession:sourceOperationMaskForDraggingContext:",
	)
	selSessionEnded = objc.RegisterName("draggingSession:endedAtPoint:operation:")
)

// msgSetDraggingFrame sends setDraggingFrame:contents:, which takes an NSRect.
var msgSetDraggingFrame func(objc.ID, objc.SEL, foundation.Rect, objc.ID)

// outboundSession is one drag the OS runs for a window until it ends.
type outboundSession struct {
	mask uint64
	done func(backend.DragEffect)
}

// sourceClass is the NSDraggingSource class, registered on first use.
var (
	sourceOnce  sync.Once
	sourceClass objc.Class
	sourceErr   error
)

// outboundSessions maps each live dragging source object to its session. Only
// the main thread touches it.
var outboundSessions = map[objc.ID]*outboundSession{}

// trackMouseEvent keeps the event of the held primary button for
// [Window.StartOutboundDrag] and forgets it when the button is released.
func (w *Window) trackMouseEvent(selector objc.SEL, e appkit.Event) {
	switch selector {
	case selMouseDown, selMouseDragged:
		w.rememberMouseEvent(e)
	case selMouseUp:
		w.rememberMouseEvent(appkit.Event{})
	}
}

// rememberMouseEvent retains next and releases the event it replaces.
func (w *Window) rememberMouseEvent(next appkit.Event) {
	if next.ID() != 0 {
		foundation.Retain(next.ID())
	}

	if previous := w.lastMouseEvent; !previous.IsNil() {
		foundation.Release(previous.ID())
	}

	w.lastMouseEvent = next
}

// StartOutboundDrag begins an AppKit dragging session from the window's view
// and calls done once with what the receiving application did. It answers
// none at once when no button is held or nothing can be offered. It runs on the
// main thread.
func (w *Window) StartOutboundDrag(req backend.OutboundDrag, done func(backend.DragEffect)) {
	event := w.lastMouseEvent
	if w.closed.Load() || w.view.IsNil() || event.IsNil() {
		done(backend.DragEffectNone)

		return
	}

	source, ok := newDragSource(req.Allowed, done)
	if !ok {
		done(backend.DragEffectNone)

		return
	}

	items := w.draggingItems(req)
	if items == 0 {
		releaseDragSource(source)
		done(backend.DragEffectNone)

		return
	}

	foundation.Send3(
		w.view.ID(),
		selBeginDraggingSession,
		uintptr(items),
		uintptr(event.ID()),
		uintptr(source),
	)
}

// draggingItems returns an autoreleased NSArray of NSDraggingItem for req, or
// 0 when no data can be offered. The first item carries the preview image.
func (w *Window) draggingItems(req backend.OutboundDrag) objc.ID {
	writers := pasteboardWriters(req.Items)
	if len(writers) == 0 {
		return 0
	}

	preview, size := previewImage(req)
	frame := w.draggingFrame(req, size)
	items := foundation.Send0(objc.ID(objc.GetClass("NSMutableArray")), selMutableArray)

	foundation.RegisterMsgSend(&msgSetDraggingFrame)

	for _, writer := range writers {
		class := objc.ID(objc.GetClass("NSDraggingItem"))
		item := foundation.Send0(class, selAlloc)
		item = foundation.Send1(item, selInitWithPasteboardWriter, uintptr(writer))

		msgSetDraggingFrame(item, selSetDraggingFrame, frame, preview)
		foundation.Send1(items, selAddObject, uintptr(item))
		foundation.Send0(item, selAutorelease)
	}

	return items
}

// draggingFrame returns where the preview sits in view coordinates: its
// hotspot under the pointer position of req.
func (w *Window) draggingFrame(req backend.OutboundDrag, size foundation.Size) foundation.Rect {
	bounds := w.view.Bounds()
	left := float64(req.Position.X - req.Hotspot.X)
	top := float64(req.Position.Y - req.Hotspot.Y)

	return foundation.Rect{
		Origin: foundation.Point{X: left, Y: bounds.Size.Height - top - size.Height},
		Size:   size,
	}
}

// previewImage returns an autoreleased NSImage for the drag and its logical
// size: the supplied bitmap, or a transparent placeholder.
func previewImage(req backend.OutboundDrag) (objc.ID, foundation.Size) {
	bitmap := req.Image
	size := foundation.Size{Width: placeholderSize, Height: placeholderSize}

	if bitmap == nil || bitmap.Bounds().Empty() {
		bitmap = image.NewRGBA(image.Rect(0, 0, 1, 1))
	} else {
		scale := float64(max(req.Scale, 1))
		size = foundation.Size{
			Width:  float64(bitmap.Bounds().Dx()) / scale,
			Height: float64(bitmap.Bounds().Dy()) / scale,
		}
	}

	preview := appkit.NewImageFromGoImage(bitmap, size.Width, size.Height, false)
	if preview.IsNil() {
		return 0, size
	}

	foundation.Send0(preview.ID(), selAutorelease)

	return preview.ID(), size
}

// newDragSource returns a retained NSDraggingSource object that offers the
// allowed effects and reports the outcome to done. It reports false when the
// class cannot be registered.
func newDragSource(allowed backend.DragEffect, done func(backend.DragEffect)) (objc.ID, bool) {
	sourceOnce.Do(registerDragSource)
	if sourceErr != nil {
		return 0, false
	}

	source := foundation.Send0(foundation.Send0(objc.ID(sourceClass), selAlloc), selInit)
	if source == 0 {
		return 0, false
	}

	outboundSessions[source] = &outboundSession{mask: dragOperationMask(allowed), done: done}

	return source, true
}

// releaseDragSource forgets a source that never began a session.
func releaseDragSource(source objc.ID) {
	delete(outboundSessions, source)
	foundation.Release(source)
}

// registerDragSource declares the NSDraggingSource class.
func registerDragSource() {
	methods := []objc.MethodDef{
		{
			Cmd: selSourceOperationMask,
			Fn: func(self objc.ID, _ objc.SEL, _ objc.ID, _ int64) uint64 {
				if session := outboundSessions[self]; session != nil {
					return session.mask
				}

				return dragOperationNone
			},
		},
		{
			Cmd: selSessionEnded,
			Fn: func(self objc.ID, _ objc.SEL, _ objc.ID, _ foundation.Point, operation uint64) {
				finishOutboundSession(self, operation)
			},
		},
	}

	var protocols []*objc.Protocol
	if protocol := objc.GetProtocol("NSDraggingSource"); protocol != nil {
		protocols = append(protocols, protocol)
	}

	sourceClass, sourceErr = objc.RegisterClass(
		"KiteGfxDragSource",
		objc.GetClass("NSObject"),
		protocols,
		nil,
		methods,
	)
}

// finishOutboundSession reports the operation a receiver performed and lets
// go of the source once AppKit is done with it.
func finishOutboundSession(source objc.ID, operation uint64) {
	session := outboundSessions[source]
	if session == nil {
		return
	}

	delete(outboundSessions, source)
	foundation.Send0(source, selAutorelease)

	session.done(dragEffectOf(operation))
}
