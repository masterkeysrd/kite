//go:build ignore

//genobjc:standalone
package osdrive

import "github.com/ebitengine/purego/objc"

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
