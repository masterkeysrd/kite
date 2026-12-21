//go:build darwin

package cocoa

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// fileURLType is the pasteboard type NSPasteboardTypeFileURL names.
const fileURLType = "public.file-url"

// dragOperationNone and dragOperationCopy are NSDragOperation values.
const (
	dragOperationNone uint64 = 0
	dragOperationCopy uint64 = 1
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
