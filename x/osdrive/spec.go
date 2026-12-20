//go:build ignore

//genobjc:standalone
package osdrive

import "github.com/ebitengine/purego/objc"

//gencabi:build linux
//gencabi:lib libX11.so.6
type xLibrary interface {
	//gencabi:sym XInitThreads
	threads() int32
	//gencabi:sym XOpenDisplay
	open(name *byte) uintptr
	//gencabi:sym XCloseDisplay
	close(d uintptr) int32
	//gencabi:sym XDefaultRootWindow
	root(d uintptr) uintptr
	//gencabi:sym XSetErrorHandler
	handler(callback uintptr) uintptr
	//gencabi:sym XSync
	sync(d uintptr, discard int32) int32
	//gencabi:sym XFree
	free(data *byte) int32
	//gencabi:sym XInternAtom
	atom(d uintptr, name string, existing int32) uintptr
	//gencabi:sym XGetWindowProperty
	//gencabi:wrap
	property(
		d, w, atom, offset, length uintptr,
		remove int32,
		want uintptr,
		actual *uintptr,
		format *int32,
		count, after *uintptr,
		data **byte,
	) int32
	//gencabi:sym XGetWindowAttributes
	attributes(d, w uintptr, out *xAttributes) int32
	//gencabi:sym XTranslateCoordinates
	//gencabi:wrap
	translate(d, w, root uintptr, x, y int32, dx, dy *int32, child *uintptr) int32
	//gencabi:sym XQueryTree
	//gencabi:wrap
	tree(d, w uintptr, root, parent *uintptr, children **uintptr, count *uint32) int32
	//gencabi:sym XSendEvent
	send(d, w uintptr, propagate int32, mask uintptr, message *xMessage) int32
	//gencabi:sym XResourceManagerString
	resources(d uintptr) string
	//gencabi:sym XGetImage
	//gencabi:wrap
	image(d, w uintptr, x, y int32, width, height uint32, planes uintptr, format int32) *xImage
	//gencabi:sym XDestroyImage
	destroy(img *xImage) int32
	//gencabi:sym XFreePixmap
	freePixmap(d, pixmap uintptr) int32
	//gencabi:sym XkbGetMap
	keymap(d uintptr, which, device uint32) *xKeyboard
	//gencabi:sym XkbGetNames
	names(d uintptr, which uint32, keyboard *xKeyboard) int32
	//gencabi:sym XkbFreeKeyboard
	freeKeyboard(keyboard *xKeyboard, which uint32, all int32)
	//gencabi:sym XkbGetState
	state(d uintptr, device uint32, out *xState) int32
	//gencabi:sym XkbLockGroup
	lockGroup(d uintptr, device, group uint32) int32
	//gencabi:sym XGetAtomName
	atomName(d, atom uintptr) *byte
	//gencabi:sym XkbKeycodeToKeysym
	symbol(d uintptr, key uint8, group, level int32) uintptr
	//gencabi:sym XGetKeyboardMapping
	mapping(d uintptr, key uint8, count int32, width *int32) *uintptr
	//gencabi:sym XChangeKeyboardMapping
	change(d uintptr, key, width int32, symbols *uintptr, count int32) int32
}

//gencabi:build linux
//gencabi:lib libXtst.so.6
type xTestLibrary interface {
	//gencabi:sym XTestQueryExtension
	query(d uintptr, event, failure, major, minor *int32) int32
	//gencabi:sym XTestFakeKeyEvent
	key(d uintptr, code uint32, press int32, delay uintptr) int32
	//gencabi:sym XTestFakeButtonEvent
	button(d uintptr, button uint32, press int32, delay uintptr) int32
	//gencabi:sym XTestFakeMotionEvent
	move(d uintptr, screen, x, y int32, delay uintptr) int32
}

//gencabi:build linux
//gencabi:lib libXrandr.so.2
type randrLibrary interface {
	//gencabi:sym XRRQueryVersion
	version(d uintptr, major, minor *int32) int32
	//gencabi:sym XRRGetMonitors
	monitors(d, root uintptr, active int32, count *int32) *xMonitor
	//gencabi:sym XRRFreeMonitors
	free(monitors *xMonitor)
}

//gencabi:build linux
//gencabi:lib libXcomposite.so.1
type compositeLibrary interface {
	//gencabi:sym XCompositeQueryVersion
	version(d uintptr, major, minor *int32) int32
	//gencabi:sym XCompositeNameWindowPixmap
	pixmap(d, window uintptr) uintptr
}

//gencabi:build darwin
//gencabi:lib /System/Library/Frameworks/ScreenCaptureKit.framework/ScreenCaptureKit
type screenKit interface{}

//gencabi:build darwin
//gencabi:lib /usr/lib/libSystem.B.dylib
type dispatch interface {
	//gencabi:sym dispatch_get_global_queue
	global(priority int, flags uintptr) uintptr
	//gencabi:sym dispatch_async
	async(queue uintptr, block objc.Block)
}

//gencabi:build darwin
//gencabi:lib /System/Library/Frameworks/ApplicationServices.framework/ApplicationServices
type graphics interface {
	//gencabi:sym AXIsProcessTrusted
	trusted() bool
	//gencabi:sym AXIsProcessTrustedWithOptions
	trustedAsking(options uintptr) bool
	//gencabi:deref kAXTrustedCheckOptionPrompt
	promptOption() uintptr
	//gencabi:sym CGPreflightScreenCaptureAccess
	capture() bool
	//gencabi:sym CGRequestScreenCaptureAccess
	requestCapture() bool
	//gencabi:sym CGSessionCopyCurrentDictionary
	session() uintptr
	//gencabi:sym CGEventCreateKeyboardEvent
	keyboard(source uintptr, code uint16, down bool) uintptr
	//gencabi:sym CGEventKeyboardSetUnicodeString
	unicode(event uintptr, length int, text *uint16)
	//gencabi:sym CGEventSetFlags
	flags(event uintptr, flags uint64)
	//gencabi:sym CGEventCreateMouseEvent
	mouse(source uintptr, kind uint32, point cgPoint, button uint32) uintptr
	//gencabi:sym CGEventSetIntegerValueField
	field(event uintptr, field uint32, value int64)
	//gencabi:sym CGEventPost
	post(tap uint32, event uintptr)
	//gencabi:sym CGWindowListCreateImage
	//gencabi:optional
	screenshot(bounds cgRect, options, window, flags uint32) uintptr
	//gencabi:sym CGGetActiveDisplayList
	active(max uint32, ids *DisplayID, count *uint32) int32
	//gencabi:sym CGDisplayBounds
	bounds(id DisplayID) cgRect
	//gencabi:sym CGDisplayIsMain
	main(id DisplayID) uint32
	//gencabi:sym CGDisplayIsBuiltin
	builtin(id DisplayID) uint32
	//gencabi:sym CGDisplayIsAsleep
	asleep(id DisplayID) uint32
	//gencabi:sym CGDisplayCopyDisplayMode
	mode(id DisplayID) uintptr
	//gencabi:sym CGDisplayModeGetPixelWidth
	pixels(mode uintptr) int
	//gencabi:sym CGWindowListCopyWindowInfo
	windows(options uint32, id WindowID) uintptr
	//gencabi:sym CGRectMakeWithDictionaryRepresentation
	rect(dict uintptr, out *cgRect) bool
	//gencabi:sym CGEventCreateScrollWheelEvent2
	wheel(source uintptr, unit, axes uint32, y, x, z int32) uintptr
	//gencabi:sym AXUIElementCreateApplication
	app(pid int32) uintptr
	//gencabi:sym AXUIElementCopyAttributeValue
	attribute(element, key uintptr, out *uintptr) int32
	//gencabi:sym AXUIElementCopyActionNames
	actions(element uintptr, out *uintptr) int32
	//gencabi:sym AXUIElementSetAttributeValue
	set(element, key, value uintptr) int32
	//gencabi:sym AXUIElementPerformAction
	perform(element, action uintptr) int32
	//gencabi:sym AXUIElementSetMessagingTimeout
	timeout(element uintptr, seconds float32) int32
	//gencabi:sym AXUIElementGetTypeID
	elementType() uintptr
	//gencabi:sym AXValueGetTypeID
	valueType() uintptr
	//gencabi:sym AXValueGetValue
	value(value uintptr, kind uint32, out *cgPoint) bool
	//gencabi:sym CGImageGetWidth
	width(image uintptr) int
	//gencabi:sym CGImageGetHeight
	height(image uintptr) int
	//gencabi:sym CGImageGetBytesPerRow
	stride(image uintptr) int
	//gencabi:sym CGImageGetBitsPerPixel
	bits(image uintptr) int
	//gencabi:sym CGImageGetBitmapInfo
	info(image uintptr) uint32
	//gencabi:sym CGImageGetDataProvider
	provider(image uintptr) uintptr
	//gencabi:sym CGDataProviderCopyData
	data(provider uintptr) uintptr
}

//gencabi:build darwin
//gencabi:lib /System/Library/Frameworks/Carbon.framework/Carbon
type carbon interface {
	//gencabi:sym GetProcessForPID
	serial(pid int32, serial *uint64) int32
	//gencabi:sym ProcessInformationCopyDictionary
	metadata(serial *uint64, options uint32) uintptr
	//gencabi:sym GetFrontProcess
	front(serial *uint64) int32
	//gencabi:sym GetProcessPID
	pid(serial *uint64, pid *int32) int32
	//gencabi:deref kTISPropertyInputSourceCategory
	category() uintptr
	//gencabi:deref kTISCategoryKeyboardInputSource
	keyboard() uintptr
	//gencabi:sym CFEqual
	equal(a, b uintptr) bool
	//gencabi:sym TISCopyCurrentKeyboardInputSource
	current() uintptr
	//gencabi:sym TISGetInputSourceProperty
	property(source, key uintptr) uintptr
	//gencabi:sym TISCreateInputSourceList
	list(filter uintptr, all bool) uintptr
	//gencabi:sym TISSelectInputSource
	choose(source uintptr) int32
	//gencabi:deref kTISPropertyInputSourceID
	id() uintptr
	//gencabi:deref kTISPropertyInputSourceIsSelectCapable
	selectable() uintptr
}

//gencabi:build darwin
//gencabi:lib /System/Library/Frameworks/CoreFoundation.framework/CoreFoundation
type foundation interface {
	//gencabi:sym CFGetTypeID
	typeID(value uintptr) uintptr
	//gencabi:sym CFStringGetTypeID
	stringType() uintptr
	//gencabi:sym CFArrayGetTypeID
	arrayType() uintptr
	//gencabi:sym CFNumberGetTypeID
	numberType() uintptr
	//gencabi:sym CFBooleanGetTypeID
	boolType() uintptr
	//gencabi:sym CFNumberGetValue
	number(value uintptr, kind int, out *float64) bool
	//gencabi:sym CFStringGetLength
	chars(value uintptr) int
	//gencabi:sym CFRetain
	retain(object uintptr) uintptr
	//gencabi:sym CFRelease
	release(object uintptr)
	//gencabi:sym CFArrayGetCount
	count(array uintptr) int
	//gencabi:sym CFArrayGetValueAtIndex
	at(array uintptr, index int) uintptr
	//gencabi:sym CFStringGetCString
	read(str uintptr, buf *byte, length int, encoding uint32) bool
	//gencabi:sym CFStringCreateWithCString
	create(allocator uintptr, str string, encoding uint32) uintptr
	//gencabi:sym CFDictionaryGetValue
	get(dict, key uintptr) uintptr
	//gencabi:sym CFDictionaryCreate
	dictionary(allocator uintptr, keys, values *uintptr, n int, keyCB, valueCB uintptr) uintptr
	//gencabi:addr kCFTypeDictionaryKeyCallBacks
	keyCallbacks() uintptr
	//gencabi:addr kCFTypeDictionaryValueCallBacks
	valueCallbacks() uintptr
	//gencabi:deref kCFBooleanTrue
	booleanTrue() uintptr
	//gencabi:sym CFBooleanGetValue
	boolean(value uintptr) bool
	//gencabi:sym CFDataGetBytePtr
	bytes(data uintptr) *byte
	//gencabi:sym CFDataGetLength
	length(data uintptr) int
}

//genobjc:classes
const (
	clsContent = "SCShareableContent"
	clsManager = "SCScreenshotManager"
	clsFilter  = "SCContentFilter"
	clsConfig  = "SCStreamConfiguration"
	clsArray   = "NSArray"
	clsPool    = "NSAutoreleasePool"
)

type scObject interface {
	//genobjc:sel new
	create() scObject
	//genobjc:sel retain
	retain() scObject
	//genobjc:sel release
	release()
	//genobjc:sel code
	code() int
	//genobjc:sel respondsToSelector:
	//genobjc:sel-var selResponds
	responds(selector objc.SEL) bool
}

type scContent interface {
	//genobjc:sel getShareableContentWithCompletionHandler:
	//genobjc:sel-var selContent
	fetch(done objc.Block)
	//genobjc:sel displays
	displays() uintptr
	//genobjc:sel windows
	windows() uintptr
}

type scTarget interface {
	//genobjc:sel displayID
	displayID() DisplayID
	//genobjc:sel windowID
	windowID() WindowID
	//genobjc:sel isOnScreen
	onScreen() bool
}

type scFilter interface {
	//genobjc:sel alloc
	alloc() scFilter
	//genobjc:sel initWithDesktopIndependentWindow:
	//genobjc:sel-var selWindow
	window(target scTarget) scFilter
	//genobjc:sel initWithDisplay:excludingWindows:
	//genobjc:sel-var selDisplay
	display(target scTarget, excluded scObject) scFilter
	//genobjc:sel pointPixelScale
	//genobjc:sel-var selScale
	scale() float32
}

type scConfig interface {
	//genobjc:sel setWidth:
	width(pixels uintptr)
	//genobjc:sel setHeight:
	height(pixels uintptr)
	//genobjc:sel setSourceRect:
	//genobjc:sel-var selSource
	source(rect cgRect)
	//genobjc:sel setShowsCursor:
	//genobjc:sel-var selCursor
	cursor(show bool)
	//genobjc:sel setIgnoreShadowsSingleWindow:
	//genobjc:sel-var selShadow
	ignoreShadow(ignore bool)
	//genobjc:sel setIgnoreGlobalClipSingleWindow:
	//genobjc:sel-var selClip
	ignoreClip(ignore bool)
	//genobjc:sel setCaptureResolution:
	//genobjc:sel-var selResolution
	resolution(value int)
}

type scManager interface {
	//genobjc:sel captureImageWithFilter:configuration:completionHandler:
	//genobjc:sel-var selImage
	capture(filter scFilter, config scConfig, done objc.Block)
}
