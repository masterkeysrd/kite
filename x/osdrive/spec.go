//go:build ignore

//genobjc:standalone
package osdrive

import "github.com/ebitengine/purego/objc"

//gencabi:lib /System/Library/Frameworks/ScreenCaptureKit.framework/ScreenCaptureKit
type screenKit interface{}

//gencabi:lib /usr/lib/libSystem.B.dylib
type dispatch interface {
	//gencabi:sym dispatch_get_global_queue
	global(priority int, flags uintptr) uintptr
	//gencabi:sym dispatch_async
	async(queue uintptr, block objc.Block)
}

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
