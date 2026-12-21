//go:build darwin

package cocoa

import (
	"strings"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// fileURLType is the pasteboard type NSPasteboardTypeFileURL names.
const fileURLType = "public.file-url"

// The NSDragOperation values a drag source offers and a receiver performs.
const (
	dragOperationNone    uint64 = 0
	dragOperationCopy    uint64 = 1
	dragOperationLink    uint64 = 2
	dragOperationGeneric uint64 = 4
	dragOperationMove    uint64 = 16
	dragOperationDelete  uint64 = 32
)

// Pasteboard types an outbound text drag offers for the common MIME types.
const (
	plainTextType = "public.utf8-plain-text"
	htmlType      = "public.html"
	urlType       = "public.url"
)

var (
	selDraggingEntered      = objc.RegisterName("draggingEntered:")
	selDraggingUpdated      = objc.RegisterName("draggingUpdated:")
	selDraggingExited       = objc.RegisterName("draggingExited:")
	selPerformDragOperation = objc.RegisterName("performDragOperation:")
	selRegisterForDragged   = objc.RegisterName("registerForDraggedTypes:")
	selDraggingLocation     = objc.RegisterName("draggingLocation")
	selDraggingPasteboard   = objc.RegisterName("draggingPasteboard")
	selPasteboardItems      = objc.RegisterName("pasteboardItems")
	selStringForType        = objc.RegisterName("stringForType:")
	selArrayWithObject      = objc.RegisterName("arrayWithObject:")
	selCount                = objc.RegisterName("count")
	selObjectAtIndex        = objc.RegisterName("objectAtIndex:")

	selPrepareForDragOperation = objc.RegisterName("prepareForDragOperation:")
	selURLWithString           = objc.RegisterName("URLWithString:")
	selFilePathURL             = objc.RegisterName("filePathURL")
	selPath                    = objc.RegisterName("path")

	selAlloc         = objc.RegisterName("alloc")
	selInit          = objc.RegisterName("init")
	selAutorelease   = objc.RegisterName("autorelease")
	selSetStringType = objc.RegisterName("setString:forType:")
)

// msgDraggingLocation sends draggingLocation, which returns an NSPoint.
var msgDraggingLocation func(objc.ID, objc.SEL) foundation.Point

// dropMethods lists the NSDraggingDestination methods of the view class.
func dropMethods() []objc.MethodDef {
	foundation.RegisterMsgSend(&msgDraggingLocation)

	phase := func(selector objc.SEL, phase backend.DropPhase) objc.MethodDef {
		return objc.MethodDef{
			Cmd: selector,
			Fn: func(self objc.ID, _ objc.SEL, info objc.ID) uint64 {
				w := windows[self]
				if w == nil {
					return dragOperationNone
				}

				w.dragging(phase, info)

				return dragOperationCopy
			},
		}
	}

	exited := objc.MethodDef{
		Cmd: selDraggingExited,
		Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if w := windows[self]; w != nil {
				w.emit(&backend.RawDropEvent{Phase: backend.DropLeave})
			}
		},
	}

	prepare := objc.MethodDef{
		Cmd: selPrepareForDragOperation,
		Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) bool {
			return windows[self] != nil
		},
	}

	perform := objc.MethodDef{
		Cmd: selPerformDragOperation,
		Fn: func(self objc.ID, _ objc.SEL, info objc.ID) bool {
			w := windows[self]

			return w != nil && w.performDrop(info)
		},
	}

	return []objc.MethodDef{
		phase(selDraggingEntered, backend.DropEnter),
		phase(selDraggingUpdated, backend.DropOver),
		exited,
		prepare,
		perform,
	}
}

// registerForDrops makes the view accept file drags from other apps.
func (w *Window) registerForDrops() {
	fileType := foundation.NewString(fileURLType)
	types := foundation.Send1(
		objc.ID(objc.GetClass("NSArray")),
		selArrayWithObject,
		uintptr(fileType.ID()),
	)

	foundation.Send1(w.view.ID(), selRegisterForDragged, uintptr(types))
}

// dragging reports an enter or an update of the drag in info.
func (w *Window) dragging(phase backend.DropPhase, info objc.ID) {
	w.emit(&backend.RawDropEvent{Phase: phase, Position: w.draggingPoint(info)})
}

// performDrop reports the dropped files and answers whether any arrived.
func (w *Window) performDrop(info objc.ID) bool {
	paths := draggedPaths(info)
	if len(paths) == 0 {
		return false
	}

	w.emit(&backend.RawDropEvent{
		Phase:    backend.DropPerform,
		Position: w.draggingPoint(info),
		Files:    platform.DroppedPaths(paths),
	})

	return true
}

// draggingPoint returns the drag location in logical top-left coordinates.
func (w *Window) draggingPoint(info objc.ID) geom.Point {
	point := w.view.ConvertPointFromWindow(msgDraggingLocation(info, selDraggingLocation))
	bounds := w.view.Bounds()

	return geom.Point{
		X: float32(point.X),
		Y: FlipY(point.Y, bounds.Size.Height),
	}
}

// draggedPaths reads the local file paths from the dragging pasteboard.
func draggedPaths(info objc.ID) []string {
	board := foundation.Send0(info, selDraggingPasteboard)
	items := foundation.Send0(board, selPasteboardItems)
	if items == 0 {
		return nil
	}

	fileType := foundation.NewString(fileURLType)
	count := int(foundation.Send0(items, selCount))

	var paths []string

	for index := range count {
		item := foundation.Send1(items, selObjectAtIndex, uintptr(index))
		urlID := foundation.Send1(item, selStringForType, uintptr(fileType.ID()))

		if path, ok := resolveDraggedURL(urlID); ok {
			paths = append(paths, path)
		}
	}

	return paths
}

// resolveDraggedURL turns a dragged file URL string into a POSIX path. It
// resolves Finder file-reference URLs (file:///.file/id=...) through NSURL
// and falls back to parsing a plain file URI.
func resolveDraggedURL(urlID objc.ID) (string, bool) {
	if urlID == 0 {
		return "", false
	}

	nsURL := foundation.Send1(objc.ID(objc.GetClass("NSURL")), selURLWithString, uintptr(urlID))
	if nsURL != 0 {
		if path, ok := filePathOf(nsURL); ok {
			return path, true
		}
	}

	return platform.FileURIPath(foundation.StringFromID(urlID).GoString())
}

// filePathOf returns the POSIX path of an NSURL that names a file.
func filePathOf(nsURL objc.ID) (string, bool) {
	pathURL := foundation.Send0(nsURL, selFilePathURL)
	if pathURL == 0 {
		return "", false
	}

	pathID := foundation.Send0(pathURL, selPath)
	if pathID == 0 {
		return "", false
	}

	path := foundation.StringFromID(pathID).GoString()

	return path, path != ""
}

// dragOperationMask maps the effects a source allows to an NSDragOperation
// mask.
func dragOperationMask(effects backend.DragEffect) uint64 {
	var mask uint64

	if effects.Has(backend.DragEffectCopy) {
		mask |= dragOperationCopy
	}

	if effects.Has(backend.DragEffectMove) {
		mask |= dragOperationMove
	}

	if effects.Has(backend.DragEffectLink) {
		mask |= dragOperationLink
	}

	return mask
}

// dragEffectOf maps the NSDragOperation a receiver performed to an effect.
// A generic operation is a copy and a delete is the move that removes the
// source.
func dragEffectOf(operation uint64) backend.DragEffect {
	switch {
	case operation&(dragOperationMove|dragOperationDelete) != 0:
		return backend.DragEffectMove
	case operation&(dragOperationCopy|dragOperationGeneric) != 0:
		return backend.DragEffectCopy
	case operation&dragOperationLink != 0:
		return backend.DragEffectLink
	default:
		return backend.DragEffectNone
	}
}

// pasteboardTypeOf maps a MIME type to the pasteboard type receivers on macOS
// read. Types without a system equivalent travel under their own name.
func pasteboardTypeOf(mime string) string {
	switch strings.ToLower(mime) {
	case "", "text", "text/plain":
		return plainTextType
	case "text/html":
		return htmlType
	case "text/uri-list", "url":
		return urlType
	default:
		return strings.ToLower(mime)
	}
}

// newTextPasteboardItem returns an autoreleased NSPasteboardItem that carries
// every text item of items under its pasteboard type, or 0 when there is none.
func newTextPasteboardItem(items []backend.OutboundDragItem) objc.ID {
	var board objc.ID

	for _, item := range items {
		if item.IsFile {
			continue
		}

		if board == 0 {
			if appkit.EnsureInitialized() != nil {
				return 0
			}

			class := objc.ID(objc.GetClass("NSPasteboardItem"))
			board = foundation.Send0(foundation.Send0(class, selAlloc), selInit)
		}

		foundation.Send2(
			board,
			selSetStringType,
			uintptr(foundation.NewString(item.Data).ID()),
			uintptr(foundation.NewString(pasteboardTypeOf(item.Type)).ID()),
		)
	}

	if board != 0 {
		foundation.Send0(board, selAutorelease)
	}

	return board
}

// pasteboardWriters returns the NSPasteboardWriting objects an outbound drag
// offers: one pasteboard item with all the text, then one NSURL per file that
// has a path. Files held in memory have no path to offer and are skipped. Every
// writer is autoreleased: the dragging items that take them retain them.
func pasteboardWriters(items []backend.OutboundDragItem) []objc.ID {
	var writers []objc.ID

	if text := newTextPasteboardItem(items); text != 0 {
		writers = append(writers, text)
	}

	for _, item := range items {
		if item.IsFile && item.File.Path != "" {
			writers = append(writers, foundation.NewFileURL(item.File.Path).ID())
		}
	}

	return writers
}
