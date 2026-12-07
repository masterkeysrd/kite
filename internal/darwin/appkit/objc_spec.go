//go:build ignore

package appkit

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
)

//genobjc:classes
const (
	clsNSApplication  = "NSApplication"
	clsNSWindow       = "NSWindow"
	clsNSEvent        = "NSEvent"
	clsNSCursor       = "NSCursor"
	clsNSMenu         = "NSMenu"
	clsNSTrackingArea = "NSTrackingArea"
	clsNSPasteboard   = "NSPasteboard"
	clsNSWorkspace    = "NSWorkspace"
	clsNSArray        = "NSArray"
	clsNSFont         = "NSFont"
	clsNSFontManager  = "NSFontManager"
)

//genobjc:selectors
const (
	selAlloc                                                                                = "alloc"
	selArray                                                                                = "array"
	selArrowCursor                                                                          = "arrowCursor"
	selClearContents                                                                        = "clearContents"
	selConvertPointFromView                                                                 = "convertPoint:fromView:"
	selConvertRectToScreen                                                                  = "convertRectToScreen:"
	selConvertRectToView                                                                    = "convertRect:toView:"
	selDataForType                                                                          = "dataForType:"
	selEffectiveAppearance                                                                  = "effectiveAppearance"
	selGeneralPasteboard                                                                    = "generalPasteboard"
	selIBeamCursor                                                                          = "IBeamCursor"
	selInitWithContentRectStyleMaskBackingDefer                                             = "initWithContentRect:styleMask:backing:defer:"
	selInitWithFrame                                                                        = "initWithFrame:"
	selInitWithRectOptionsOwnerUserInfo                                                     = "initWithRect:options:owner:userInfo:"
	selInitWithTitle                                                                        = "initWithTitle:"
	selInterpretKeyEvents                                                                   = "interpretKeyEvents:"
	selLength                                                                               = "length"
	selMakeKeyAndOrderFront                                                                 = "makeKeyAndOrderFront:"
	selName                                                                                 = "name"
	selNextEventMatchingMaskUntilDateInModeDequeue                                          = "nextEventMatchingMask:untilDate:inMode:dequeue:"
	selOpenHandCursor                                                                       = "openHandCursor"
	selOpenURL                                                                              = "openURL:"
	selOperationNotAllowedCursor                                                            = "operationNotAllowedCursor"
	selOtherEventWithTypeLocationModifierFlagsTimestampWindowNumberContextSubtypeData1Data2 = "otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"
	selPerformClose                                                                         = "performClose:"
	selPerformMiniaturize                                                                   = "performMiniaturize:"
	selPointingHandCursor                                                                   = "pointingHandCursor"
	selResizeLeftRightCursor                                                                = "resizeLeftRightCursor"
	selResizeUpDownCursor                                                                   = "resizeUpDownCursor"
	selRespondsToSelector                                                                   = "respondsToSelector:"
	selSelectURLs                                                                           = "activateFileViewerSelectingURLs:"
	selSetDataForType                                                                       = "setData:forType:"
	selSetStringForType                                                                     = "setString:forType:"
	selSharedApplication                                                                    = "sharedApplication"
	selSharedWorkspace                                                                      = "sharedWorkspace"
	selString                                                                               = "string"
	selStringForType                                                                        = "stringForType:"
	selTypes                                                                                = "types"
	selUniquePasteboard                                                                     = "pasteboardWithUniqueName"
)

//genobjc:trampolines
type appkitTrampolines interface {
	msgConvertPoint(objc.ID, objc.SEL, foundation.Point, objc.ID) foundation.Point
	//genobjc:stret
	msgConvertRect(objc.ID, objc.SEL, foundation.Rect, objc.ID) foundation.Rect
	//genobjc:stret
	msgConvertRectToScreen(objc.ID, objc.SEL, foundation.Rect) foundation.Rect
	msgCreateEvent(objc.ID, objc.SEL, EventType, foundation.Point, ModifierFlags, float64, int, objc.ID, int16, int, int) objc.ID
	msgInitTrackingArea(objc.ID, objc.SEL, foundation.Rect, TrackingOptions, objc.ID, objc.ID) objc.ID
	msgInitView(objc.ID, objc.SEL, foundation.Rect) objc.ID
	msgInitWindow(objc.ID, objc.SEL, foundation.Rect, WindowStyleMask, BackingStoreType, bool) objc.ID
}

type Application interface {
	//genobjc:sel setActivationPolicy:
	SetActivationPolicy(policy ActivationPolicy)
	//genobjc:sel setMainMenu:
	SetMainMenu(menu Menu)
	//genobjc:sel setWindowsMenu:
	SetWindowsMenu(menu Menu)
	//genobjc:sel finishLaunching
	FinishLaunching()
	//genobjc:sel activateIgnoringOtherApps:
	ActivateIgnoringOtherApps(activate bool)
	//genobjc:sel updateWindows
	UpdateWindows()
	//genobjc:sel postEvent:atStart:
	PostEvent(event Event, atStart bool)
	//genobjc:sel sendEvent:
	SendEvent(event Event)
}

//genobjc:release
type Window interface {
	//genobjc:sel setTitle:
	SetTitle(title string)
	//genobjc:sel setReleasedWhenClosed:
	SetReleasedWhenClosed(enabled bool)
	//genobjc:sel setContentView:
	SetContentView(view View)
	//genobjc:sel setDelegate:
	SetDelegate(view View)
	//genobjc:sel makeFirstResponder:
	MakeFirstResponder(view View)
	//genobjc:sel setContentMinSize:
	SetContentMinSize(size foundation.Size)
	//genobjc:sel setAcceptsMouseMovedEvents:
	SetAcceptsMouseMovedEvents(enabled bool)
	//genobjc:sel center
	Center()
	//genobjc:sel close
	Close()
	//genobjc:sel backingScaleFactor
	BackingScaleFactor() float64
	//genobjc:sel invalidateCursorRectsForView:
	InvalidateCursorRects(view View)
}

//genobjc:id
//genobjc:release
type View interface {
	//genobjc:sel setWantsLayer:
	SetWantsLayer(enabled bool)
	//genobjc:sel setLayer:
	//genobjc:id-arg layer
	SetLayer(layer mtl.Layer)
	//genobjc:sel bounds
	//genobjc:stret
	Bounds() foundation.Rect
	//genobjc:sel inLiveResize
	InLiveResize() bool
	//genobjc:sel addTrackingArea:
	AddTrackingArea(area TrackingArea)
	//genobjc:sel addCursorRect:cursor:
	AddCursorRect(rect foundation.Rect, cursor Cursor)
	//genobjc:sel inputContext
	InputContext() InputContext
}

//genobjc:release
type TrackingArea interface{}

//genobjc:id
//genobjc:from-id
type Event interface {
	//genobjc:sel locationInWindow
	LocationInWindow() foundation.Point
	//genobjc:sel modifierFlags
	ModifierFlags() ModifierFlags
	//genobjc:sel characters
	Characters() string
	//genobjc:sel charactersIgnoringModifiers
	CharactersIgnoringModifiers() string
	//genobjc:sel keyCode
	KeyCode() uint16
	//genobjc:sel isARepeat
	IsRepeat() bool
	//genobjc:sel hasPreciseScrollingDeltas
	HasPreciseScrollingDeltas() bool
	//genobjc:sel scrollingDeltaX
	ScrollingDeltaX() float64
	//genobjc:sel scrollingDeltaY
	ScrollingDeltaY() float64
}

//genobjc:release
type Menu interface {
	//genobjc:sel addItemWithTitle:action:keyEquivalent:
	AddItem(title string, action MenuAction, shortcut string) MenuItem
}

type MenuItem interface {
	//genobjc:sel setSubmenu:
	SetSubmenu(menu Menu)
	//genobjc:sel setTarget:
	SetTarget(window Window)
}

type Cursor interface {
	//genobjc:sel set
	Set()
}

// InputContext wraps NSTextInputContext.
type InputContext interface {
	//genobjc:sel discardMarkedText
	DiscardMarkedText()
	//genobjc:sel invalidateCharacterCoordinates
	InvalidateCharacterCoordinates()
}

type Pasteboard interface {
	//genobjc:sel releaseGlobally
	ReleaseGlobally()
}

type Workspace interface{}
