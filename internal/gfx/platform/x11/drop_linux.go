//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"unsafe"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// evSelectionNotify is the X event that answers XConvertSelection.
const evSelectionNotify = 31

// xSelectionEvent mirrors XSelectionEvent from <X11/Xlib.h> on 64-bit LP64.
type xSelectionEvent struct {
	Type      int32
	_         int32
	Serial    uint64
	SendEvent int32
	_         int32
	Display   uintptr
	Requestor uintptr
	Selection uintptr
	Target    uintptr
	Property  uintptr
	Time      uint64
}

// maxURIListLongs caps the text/uri-list property read, in 32-bit units.
const maxURIListLongs = 1 << 20

// dropState tracks the XDND session the window is the target of.
type dropState struct {
	enterAtom, positionAtom, leaveAtom, dropAtom uintptr
	statusAtom, finishedAtom, selectionAtom      uintptr
	typeListAtom, copyAtom, uriListAtom          uintptr
	dropProperty                                 uintptr

	source   uintptr
	accepts  bool
	entered  bool
	position geom.Point
}

// setupDrops advertises XDND support on the window.
func (w *Window) setupDrops() {
	dpy := w.display
	d := &w.drop

	d.enterAtom = internAtom(dpy, "XdndEnter", 0)
	d.positionAtom = internAtom(dpy, "XdndPosition", 0)
	d.leaveAtom = internAtom(dpy, "XdndLeave", 0)
	d.dropAtom = internAtom(dpy, "XdndDrop", 0)
	d.statusAtom = internAtom(dpy, "XdndStatus", 0)
	d.finishedAtom = internAtom(dpy, "XdndFinished", 0)
	d.selectionAtom = internAtom(dpy, "XdndSelection", 0)
	d.typeListAtom = internAtom(dpy, "XdndTypeList", 0)
	d.copyAtom = internAtom(dpy, "XdndActionCopy", 0)
	d.uriListAtom = internAtom(dpy, "text/uri-list", 0)
	d.dropProperty = internAtom(dpy, "KITE_XDND_DROP", 0)

	aware := internAtom(dpy, "XdndAware", 0)
	if aware == 0 || d.enterAtom == 0 {
		return
	}

	version := uintptr(xdndVersion)

	xlib.changeProperty(
		dpy,
		w.window,
		aware,
		xaAtom,
		32,
		propModeReplace,
		unsafe.Pointer(&version),
		1,
	)
}

// handleDropMessage consumes an XDND client message and reports whether it
// was one.
func (w *Window) handleDropMessage(cm *xClientMessageEvent) bool {
	d := &w.drop

	switch cm.MessageType {
	case 0:
		return false
	case d.enterAtom:
		w.dropEnter(cm)
	case d.positionAtom:
		w.dropPosition(cm)
	case d.leaveAtom:
		w.dropLeave()
	case d.dropAtom:
		w.dropRelease(cm)
	default:
		return false
	}

	return true
}

// dropEnter starts a session and checks the source offers file URIs.
func (w *Window) dropEnter(cm *xClientMessageEvent) {
	d := &w.drop
	enter := parseXdndEnter(cm.Data)

	types := enter.types
	if enter.listed {
		types = w.sourceTypes(enter.source)
	}

	d.source = enter.source
	d.accepts = enter.version >= 3 && containsAtom(types, d.uriListAtom)
	d.entered = false
}

// dropPosition answers a pointer move and reports it to the app.
func (w *Window) dropPosition(cm *xClientMessageEvent) {
	d := &w.drop
	if uintptr(cm.Data[0]) != d.source {
		return
	}

	rootX, rootY := xdndPosition(cm.Data[2])
	root := xlib.rootWindow(w.display, xlib.defaultScreen(w.display))

	var x, y int32

	var child uintptr

	xlib.translateCoordinates(w.display, root, w.window, rootX, rootY, &x, &y, &child)

	d.position = geom.Point{
		X: scaleToLogical(x, w.scale),
		Y: scaleToLogical(y, w.scale),
	}

	w.sendDropMessage(buildXdndStatus(w.window, d.source, d.statusAtom, d.copyAtom, d.accepts))

	if !d.accepts {
		return
	}

	phase := backend.DropOver
	if !d.entered {
		phase, d.entered = backend.DropEnter, true
	}

	w.emit(&backend.RawDropEvent{Phase: phase, Position: d.position})
}

// dropLeave ends a session that left without a drop.
func (w *Window) dropLeave() {
	d := &w.drop
	if d.entered {
		w.emit(&backend.RawDropEvent{Phase: backend.DropLeave})
	}

	d.source, d.accepts, d.entered = 0, false, false
}

// dropRelease asks the source for the URI list once the user lets go.
func (w *Window) dropRelease(cm *xClientMessageEvent) {
	d := &w.drop
	if uintptr(cm.Data[0]) != d.source {
		return
	}

	if !d.accepts || xlib.convertSelection == nil {
		w.finishDrop(false)

		return
	}

	xlib.convertSelection(
		w.display,
		d.selectionAtom,
		d.uriListAtom,
		d.dropProperty,
		w.window,
		cm.Data[2],
	)
	xlib.flush(w.display)
}

// handleSelectionNotify turns the converted URI list into a drop.
func (w *Window) handleSelectionNotify(ev *xEvent) {
	d := &w.drop
	sel := (*xSelectionEvent)(unsafe.Pointer(ev))
	if d.source == 0 || sel.Selection != d.selectionAtom {
		return
	}

	var paths []string
	if sel.Property != 0 {
		paths = platform.URIListPaths(string(w.readProperty(w.window, sel.Property)))
	}

	if len(paths) > 0 {
		w.emit(&backend.RawDropEvent{
			Phase:    backend.DropPerform,
			Position: d.position,
			Files:    platform.DroppedPaths(paths),
		})
	}

	w.finishDrop(len(paths) > 0)
}

// finishDrop tells the source the drop is over and resets the session.
func (w *Window) finishDrop(accepted bool) {
	d := &w.drop

	w.sendDropMessage(
		buildXdndFinished(w.window, d.source, d.finishedAtom, d.copyAtom, accepted),
	)

	d.source, d.accepts, d.entered = 0, false, false
}

// sendDropMessage delivers msg to its destination window.
func (w *Window) sendDropMessage(msg xClientMessageEvent) {
	var ev xEvent

	*(*xClientMessageEvent)(unsafe.Pointer(&ev)) = msg

	xlib.sendEvent(w.display, msg.Window, 0, 0, &ev)
	xlib.flush(w.display)
}

// sourceTypes reads the XdndTypeList atoms of the source window.
func (w *Window) sourceTypes(source uintptr) []uintptr {
	raw := w.readPropertyType(source, w.drop.typeListAtom, xaAtom)
	if len(raw) == 0 {
		return nil
	}

	count := len(raw) / int(unsafe.Sizeof(uintptr(0)))

	return append([]uintptr(nil), unsafe.Slice((*uintptr)(unsafe.Pointer(&raw[0])), count)...)
}

// readProperty reads and deletes a byte property of any type.
func (w *Window) readProperty(win, property uintptr) []byte {
	return w.readPropertyType(win, property, 0)
}

// readPropertyType reads a property and returns a copy of its bytes. Format 8
// is one byte per item; formats 16 and 32 use the Xlib word layout.
func (w *Window) readPropertyType(win, property, reqType uintptr) []byte {
	if xlib.getWindowProperty == nil || xlib.free == nil || property == 0 {
		return nil
	}

	var (
		actualType         uintptr
		actualFormat       int32
		nitems, bytesAfter uint64
		prop               *uint64
	)

	del := int32(0)
	if reqType == 0 {
		del = 1
	}

	status := xlib.getWindowProperty(
		w.display, win, property,
		0, maxURIListLongs, del, reqType,
		&actualType, &actualFormat, &nitems, &bytesAfter, &prop,
	)
	if prop == nil {
		return nil
	}

	defer xlib.free(unsafe.Pointer(prop))

	if status != 0 || nitems == 0 {
		return nil
	}

	size := nitems
	switch actualFormat {
	case 16:
		size = nitems * 2
	case 32:
		size = nitems * uint64(unsafe.Sizeof(uintptr(0)))
	}

	return append([]byte(nil), unsafe.Slice((*byte)(unsafe.Pointer(prop)), size)...)
}
