//go:build windows

package win32

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

const (
	// wmDropFiles is sent when the user releases files over the window.
	wmDropFiles = 0x0233

	// dragQueryCount asks DragQueryFileW for the number of dropped files.
	dragQueryCount = 0xFFFFFFFF
)

var (
	shell32 = windows.NewLazySystemDLL("shell32.dll")

	procDragAcceptFiles = shell32.NewProc("DragAcceptFiles")
	procDragQueryFileW  = shell32.NewProc("DragQueryFileW")
	procDragQueryPoint  = shell32.NewProc("DragQueryPoint")
	procDragFinish      = shell32.NewProc("DragFinish")
)

// acceptDrops lets the window receive WM_DROPFILES.
func (w *Window) acceptDrops() {
	_, _, _ = procDragAcceptFiles.Call(w.hwnd, 1)
}

// handleDropFiles reports a finished drop as enter, over and perform events.
// WM_DROPFILES carries no earlier drag feedback, so the three arrive together.
func (w *Window) handleDropFiles(hdrop uintptr) {
	defer func() { _, _, _ = procDragFinish.Call(hdrop) }()

	at := w.dropPoint(hdrop)
	files := platform.DroppedPaths(droppedPaths(hdrop))

	w.emit(&backend.RawDropEvent{Phase: backend.DropEnter, Position: at})
	w.emit(&backend.RawDropEvent{Phase: backend.DropOver, Position: at})
	w.emit(&backend.RawDropEvent{
		Phase:    backend.DropPerform,
		Position: at,
		Files:    files,
	})
}

// dropPoint returns the drop location in logical window units.
func (w *Window) dropPoint(hdrop uintptr) geom.Point {
	var pt point

	_, _, _ = procDragQueryPoint.Call(hdrop, uintptr(unsafe.Pointer(&pt)))
	scale := w.currentScale()

	return geom.Point{
		X: physicalToLogical(pt.x, scale),
		Y: physicalToLogical(pt.y, scale),
	}
}

// droppedPaths lists the file system paths held by hdrop.
func droppedPaths(hdrop uintptr) []string {
	count, _, _ := procDragQueryFileW.Call(hdrop, dragQueryCount, 0, 0)
	paths := make([]string, 0, count)

	for index := range uintptr(count) {
		length, _, _ := procDragQueryFileW.Call(hdrop, index, 0, 0)
		if length == 0 {
			continue
		}

		buf := make([]uint16, length+1)
		_, _, _ = procDragQueryFileW.Call(
			hdrop,
			index,
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
		)

		paths = append(paths, windows.UTF16ToString(buf))
	}

	return paths
}
