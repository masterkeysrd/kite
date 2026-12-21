//go:build ignore

package x11

import "unsafe"

//gencabi:lib libX11.so.6 libX11.so
//gencabi:flags RTLD_LAZY|RTLD_LOCAL
//gencabi:struct x11Lib
type x11ABI interface {
	//gencabi:sym XGetEventData
	eventData(dpy uintptr, cookie *xEvent) int32
	//gencabi:sym XFreeEventData
	freeEventData(dpy uintptr, cookie *xEvent)
	//gencabi:sym XChangeWindowAttributes
	changeAttributes(dpy, window uintptr, mask uint64, attrs *xSetWindowAttributes) int32
	//gencabi:sym XInitThreads
	initThreads() int32
	//gencabi:sym XOpenDisplay
	openDisplay(name *byte) uintptr
	//gencabi:sym XCloseDisplay
	closeDisplay(dpy uintptr) int32
	//gencabi:sym XDefaultScreen
	defaultScreen(dpy uintptr) int32
	//gencabi:sym XDisplayWidth
	displayWidth(dpy uintptr, screen int32) int32
	//gencabi:sym XDisplayHeight
	displayHeight(dpy uintptr, screen int32) int32
	//gencabi:sym XRootWindow
	rootWindow(dpy uintptr, screen int32) uintptr
	//gencabi:sym XCreateSimpleWindow
	createSimpleWindow(dpy, parent uintptr, x, y int32, w, h, borderW uint32, border, bg uint64) uintptr
	//gencabi:sym XSelectInput
	selectInput(dpy, w uintptr, mask int64) int32
	//gencabi:sym XInternAtom
	internAtom(dpy uintptr, name *byte, onlyIfExists int32) uintptr
	//gencabi:sym XGetWindowProperty
	//gencabi:optional
	getWindowProperty(dpy, win, property uintptr, longOffset, longLength int64, del int32, reqType uintptr, actualType *uintptr, actualFormat *int32, nitems, bytesAfter *uint64, prop **uint64) int32
	//gencabi:sym XConvertSelection
	//gencabi:optional
	convertSelection(dpy, selection, target, property, requestor uintptr, time uint64) int32
	//gencabi:sym XFree
	//gencabi:optional
	free(data unsafe.Pointer) int32
	//gencabi:sym XSetWMProtocols
	setWMProtocols(dpy, w uintptr, protocols *uintptr, count int32) int32
	//gencabi:sym XChangeProperty
	changeProperty(dpy, w, property, typ uintptr, format, mode int32, data unsafe.Pointer, nelements int32) int32
	//gencabi:sym XDeleteProperty
	//gencabi:optional
	deleteProperty(dpy, w, property uintptr) int32
	//gencabi:sym XStoreName
	storeName(dpy, w uintptr, name *byte) int32
	//gencabi:sym XSetWMNormalHints
	setWMNormalHints(dpy, w uintptr, hints *xSizeHints)
	//gencabi:sym XSetWMHints
	//gencabi:optional
	setWMHints(dpy, w uintptr, hints *xWMHints) int32
	//gencabi:sym XMapWindow
	mapWindow(dpy, w uintptr) int32
	//gencabi:sym XMapRaised
	mapRaised(dpy, w uintptr) int32
	//gencabi:sym XUnmapWindow
	unmapWindow(dpy, w uintptr) int32
	//gencabi:sym XMoveWindow
	moveWindow(dpy, w uintptr, x, y int32) int32
	//gencabi:sym XResizeWindow
	resizeWindow(dpy, w uintptr, width, height uint32) int32
	//gencabi:sym XTranslateCoordinates
	translateCoordinates(dpy, srcW, destW uintptr, srcX, srcY int32, destX, destY *int32, child *uintptr) int32
	//gencabi:sym XFlush
	flush(dpy uintptr) int32
	//gencabi:sym XPending
	pending(dpy uintptr) int32
	//gencabi:sym XNextEvent
	nextEvent(dpy uintptr, ev *xEvent) int32
	//gencabi:sym XConnectionNumber
	connectionNumber(dpy uintptr) int32
	//gencabi:sym XDestroyWindow
	destroyWindow(dpy, w uintptr) int32
	//gencabi:sym XResourceManagerString
	resourceManagerString(dpy uintptr) *byte
	//gencabi:sym XDefineCursor
	defineCursor(dpy, w, cursor uintptr) int32
	//gencabi:sym XUndefineCursor
	undefineCursor(dpy, w uintptr) int32
	//gencabi:sym XFreeCursor
	freeCursor(dpy, cursor uintptr) int32
	//gencabi:sym XLookupKeysym
	lookupKeysym(ev *xKeyEvent, index int32) uint64
	//gencabi:sym XIconifyWindow
	iconifyWindow(dpy, w uintptr, screen int32) int32
	//gencabi:sym XUngrabPointer
	ungrabPointer(dpy uintptr, time uint64) int32
	//gencabi:sym XSendEvent
	sendEvent(dpy, w uintptr, propagate int32, mask int64, ev *xEvent) int32
	//gencabi:sym XSetSelectionOwner
	setSelectionOwner(dpy, selection, owner uintptr, time uint64) int32
	//gencabi:sym XMatchVisualInfo
	matchVisualInfo(dpy uintptr, screen, depth, class int32, vinfo *xVisualInfo) int32
	//gencabi:sym XCreateColormap
	createColormap(dpy, w, visual uintptr, alloc int32) uintptr
	//gencabi:sym XFreeColormap
	freeColormap(dpy, cmap uintptr) int32
	//gencabi:sym XCreateWindow
	createWindow(dpy, parent uintptr, x, y int32, w, h, borderWidth uint32, depth int32, class uint32, visual uintptr, valuemask uint64, attrs *xSetWindowAttributes) uintptr
}

//gencabi:lib libX11.so.6 libX11.so
//gencabi:struct ximLib
type ximABI interface {
	//gencabi:sym setlocale
	setLocale(category int32, locale string) *byte
	//gencabi:sym XSetLocaleModifiers
	setLocaleModifiers(modifiers string) *byte
	//gencabi:sym XOpenIM
	openIM(display, database, name, class uintptr) uintptr
	//gencabi:sym XCloseIM
	closeIM(im uintptr) int32
	//gencabi:sym XGetIMValues
	getStyles(im uintptr, name string, styles **ximStyles, end uintptr) *byte
	//gencabi:sym XSetIMValues
	setDestroy(im uintptr, name string, callback *ximCallback, end uintptr) *byte
	//gencabi:sym XVaCreateNestedList
	preeditList(
		unused int32,
		start string, a *ximCallback,
		done string, b *ximCallback,
		draw string, c *ximCallback,
		caret string, d *ximCallback,
		end uintptr,
	) unsafe.Pointer
	//gencabi:sym XVaCreateNestedList
	spotList(unused int32, name string, point *[2]int16, end uintptr) unsafe.Pointer
	//gencabi:sym XCreateIC
	createIC(
		im uintptr,
		styleName string, style uintptr,
		clientName string, client uintptr,
		focusName string, focus uintptr,
		attrName *byte, list unsafe.Pointer,
		end uintptr,
	) uintptr
	//gencabi:sym XSetICValues
	setICValues(ic uintptr, name string, list unsafe.Pointer, end uintptr) *byte
	//gencabi:sym XDestroyIC
	destroyIC(ic uintptr)
	//gencabi:sym XSetICFocus
	setICFocus(ic uintptr)
	//gencabi:sym XUnsetICFocus
	unsetICFocus(ic uintptr)
	//gencabi:sym XFilterEvent
	filterEvent(ev *xEvent, window uintptr) int32
	//gencabi:sym Xutf8LookupString
	lookup(ic uintptr, ev *xKeyEvent, buf *byte, size int32, sym *uint64, status *int32) int32
}

//gencabi:lib libXpresent.so.1 libXpresent.so
//gencabi:flags RTLD_LAZY|RTLD_LOCAL
//gencabi:struct presentLib
type presentABI interface {
	//gencabi:sym XPresentQueryExtension
	query(dpy uintptr, opcode, event, fault *int32) int32
	//gencabi:sym XPresentSelectInput
	selectInput(dpy, window uintptr, mask uint32) uintptr
	//gencabi:sym XPresentNotifyMSC
	notify(dpy, window uintptr, serial uint32, target, divisor, remainder uint64)
}

//gencabi:lib libXrandr.so.2 libXrandr.so
//gencabi:flags RTLD_LAZY|RTLD_LOCAL
//gencabi:struct randrLib
type randrABI interface {
	//gencabi:sym XRRGetScreenInfo
	info(dpy, root uintptr) uintptr
	//gencabi:sym XRRConfigCurrentRate
	rate(info uintptr) int16
	//gencabi:sym XRRFreeScreenConfigInfo
	free(info uintptr)
}

//gencabi:lib libXcursor.so.1 libXcursor.so
//gencabi:flags RTLD_LAZY|RTLD_LOCAL
//gencabi:struct xcursorLib
type xcursorABI interface {
	//gencabi:sym XcursorLibraryLoadCursor
	//gencabi:optional
	cursorLoadCursor(dpy uintptr, name *byte) uintptr
}
