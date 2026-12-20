//go:build ignore

package appkit

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
)

//genobjc:selectors
const (
	DisplayLinkSelector    = "displayLinkWithTarget:selector:"
	MaxRateSelector        = "maximumFramesPerSecond"
	CanvasSelector         = "colorWithSRGBRed:green:blue:alpha:"
	MainRunLoopSelector    = "mainRunLoop"
	AddLinkSelector        = "addToRunLoop:forMode:"
	PauseLinkSelector      = "setPaused:"
	InvalidateLinkSelector = "invalidate"
)

//genobjc:classes
const (
	RunLoopClass          = "NSRunLoop"
	clsNSApplication      = "NSApplication"
	clsNSWindow           = "NSWindow"
	clsNSEvent            = "NSEvent"
	clsNSCursor           = "NSCursor"
	clsNSMenu             = "NSMenu"
	clsNSMenuItem         = "NSMenuItem"
	clsNSTrackingArea     = "NSTrackingArea"
	clsNSPasteboard       = "NSPasteboard"
	clsNSWorkspace        = "NSWorkspace"
	clsNSArray            = "NSArray"
	clsNSFont             = "NSFont"
	clsNSFontManager      = "NSFontManager"
	clsNSImage            = "NSImage"
	clsNSBitmapImageRep   = "NSBitmapImageRep"
	clsNSStatusBar        = "NSStatusBar"
	clsNSScreen           = "NSScreen"
	clsNSColor            = "NSColor"
	clsNSColorSpace       = "NSColorSpace"
	clsNSAppearance       = "NSAppearance"
	clsNSVisualEffectView = "NSVisualEffectView"
	clsNSGlassEffectView  = "NSGlassEffectView"
	clsNSToolbar          = "NSToolbar"
)

//genobjc:selectors
const (
	selAddRepresentation                                                                    = "addRepresentation:"
	selAlloc                                                                                = "alloc"
	selAppearanceNamed                                                                      = "appearanceNamed:"
	selArray                                                                                = "array"
	selArrowCursor                                                                          = "arrowCursor"
	selBitmapData                                                                           = "bitmapData"
	selCanBecomeKeyWindow                                                                   = "canBecomeKeyWindow"
	selCanBecomeMainWindow                                                                  = "canBecomeMainWindow"
	selChangeCount                                                                          = "changeCount"
	selClearColor                                                                           = "clearColor"
	selClearContents                                                                        = "clearContents"
	selColorWithWhiteAlpha                                                                  = "colorWithWhite:alpha:"
	selWindowBackgroundColor                                                                = "windowBackgroundColor"
	selControlAccentColor                                                                   = "controlAccentColor"
	selConvertPointFromView                                                                 = "convertPoint:fromView:"
	selConvertRectToScreen                                                                  = "convertRectToScreen:"
	selConvertRectToView                                                                    = "convertRect:toView:"
	selCopy                                                                                 = "copy:"
	selCount                                                                                = "count"
	selCut                                                                                  = "cut:"
	selDataForType                                                                          = "dataForType:"
	selDeminiaturize                                                                        = "deminiaturize:"
	selEffectiveAppearance                                                                  = "effectiveAppearance"
	selGeneralPasteboard                                                                    = "generalPasteboard"
	selIBeamCursor                                                                          = "IBeamCursor"
	selInitWithBitmapDataPlanes                                                             = "initWithBitmapDataPlanes:pixelsWide:pixelsHigh:bitsPerSample:samplesPerPixel:hasAlpha:isPlanar:colorSpaceName:bytesPerRow:bitsPerPixel:"
	selInitWithContentRectStyleMaskBackingDefer                                             = "initWithContentRect:styleMask:backing:defer:"
	selInitWithFrame                                                                        = "initWithFrame:"
	selInitWithRectOptionsOwnerUserInfo                                                     = "initWithRect:options:owner:userInfo:"
	selInitWithSize                                                                         = "initWithSize:"
	selInitWithTitle                                                                        = "initWithTitle:"
	selInitWithIdentifier                                                                   = "initWithIdentifier:"
	selDoubleClickInterval                                                                  = "doubleClickInterval"
	selInterpretKeyEvents                                                                   = "interpretKeyEvents:"
	selLayer                                                                                = "layer"
	selLength                                                                               = "length"
	selMainScreen                                                                           = "mainScreen"
	selMakeKeyAndOrderFront                                                                 = "makeKeyAndOrderFront:"
	selMenuItemClicked                                                                      = "menuItemClicked:"
	selMiniaturize                                                                          = "miniaturize:"
	selName                                                                                 = "name"
	selNew                                                                                  = "new"
	selNextEventMatchingMaskUntilDateInModeDequeue                                          = "nextEventMatchingMask:untilDate:inMode:dequeue:"
	selObjectAtIndex                                                                        = "objectAtIndex:"
	selOpenHandCursor                                                                       = "openHandCursor"
	selOpenURL                                                                              = "openURL:"
	selOperationNotAllowedCursor                                                            = "operationNotAllowedCursor"
	selOrderFront                                                                           = "orderFront:"
	selOrderFrontStandardAboutPanel                                                         = "orderFrontStandardAboutPanel:"
	selOrderOut                                                                             = "orderOut:"
	selOtherEventWithTypeLocationModifierFlagsTimestampWindowNumberContextSubtypeData1Data2 = "otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"
	selPaste                                                                                = "paste:"
	selPerformClose                                                                         = "performClose:"
	selPerformMiniaturize                                                                   = "performMiniaturize:"
	selPerformSelectorOnMainThreadWithObjectWaitUntilDone                                   = "performSelectorOnMainThread:withObject:waitUntilDone:"
	selPerformZoom                                                                          = "performZoom:"
	selPointingHandCursor                                                                   = "pointingHandCursor"
	selPopUpMenuPositioningItemAtLocationInView                                             = "popUpMenuPositioningItem:atLocation:inView:"
	selRedo                                                                                 = "redo:"
	selResizeLeftRightCursor                                                                = "resizeLeftRightCursor"
	selResizeUpDownCursor                                                                   = "resizeUpDownCursor"
	selRespondsToSelector                                                                   = "respondsToSelector:"
	selRunMainQueue                                                                         = "runMainQueue:"
	selScreens                                                                              = "screens"
	selSelectAll                                                                            = "selectAll:"
	selSelectURLs                                                                           = "activateFileViewerSelectingURLs:"
	selSeparatorItem                                                                        = "separatorItem"
	selSetAppearance                                                                        = "setAppearance:"
	selSetBackgroundColor                                                                   = "setBackgroundColor:"
	selSetCapInsets                                                                         = "setCapInsets:"
	selSetDataForType                                                                       = "setData:forType:"
	selSetStringForType                                                                     = "setString:forType:"
	selSetToolbar                                                                           = "setToolbar:"
	selSetToolbarStyle                                                                      = "setToolbarStyle:"
	selSetShowsBaselineSeparator                                                            = "setShowsBaselineSeparator:"
	selSetVisible                                                                           = "setVisible:"
	selSharedApplication                                                                    = "sharedApplication"
	selSharedWorkspace                                                                      = "sharedWorkspace"
	selSRGBColorSpace                                                                       = "sRGBColorSpace"
	selStatusItemClicked                                                                    = "statusItemClicked:"
	selString                                                                               = "string"
	selStringForType                                                                        = "stringForType:"
	selSystemStatusBar                                                                      = "systemStatusBar"
	selTerminate                                                                            = "terminate:"
	selToggleFullScreen                                                                     = "toggleFullScreen:"
	selTypes                                                                                = "types"
	selUndo                                                                                 = "undo:"
	selUniquePasteboard                                                                     = "pasteboardWithUniqueName"
	selZoom                                                                                 = "zoom:"
)

//genobjc:trampolines
type appkitTrampolines interface {
	msgInterval(objc.ID, objc.SEL) float64
	msgCanvas(objc.ID, objc.SEL, float64, float64, float64, float64) objc.ID
	msgColorWithWhiteAlpha(objc.ID, objc.SEL, float64, float64) objc.ID
	msgConvertPoint(objc.ID, objc.SEL, foundation.Point, objc.ID) foundation.Point
	//genobjc:stret
	msgConvertRect(objc.ID, objc.SEL, foundation.Rect, objc.ID) foundation.Rect
	//genobjc:stret
	msgConvertRectToScreen(objc.ID, objc.SEL, foundation.Rect) foundation.Rect
	msgCreateEvent(objc.ID, objc.SEL, EventType, foundation.Point, ModifierFlags, float64, int, objc.ID, int16, int, int) objc.ID
	msgInitBitmap(objc.ID, objc.SEL, uintptr, int, int, int, int, bool, bool, objc.ID, int, int) objc.ID
	msgInitTrackingArea(objc.ID, objc.SEL, foundation.Rect, TrackingOptions, objc.ID, objc.ID) objc.ID
	msgInitView(objc.ID, objc.SEL, foundation.Rect) objc.ID
	msgInitWindow(objc.ID, objc.SEL, foundation.Rect, WindowStyleMask, BackingStoreType, bool) objc.ID
	msgInitWithSize(objc.ID, objc.SEL, foundation.Size) objc.ID
	msgPopUpMenu(objc.ID, objc.SEL, objc.ID, foundation.Point, objc.ID) bool
	msgSetCapInsets(objc.ID, objc.SEL, EdgeInsets)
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
	//genobjc:sel currentEvent
	CurrentEvent() Event
	//genobjc:sel requestUserAttention:
	RequestUserAttention(kind int)
}

//genobjc:release
type Window interface {
	//genobjc:sel setTitle:
	SetTitle(title string)
	//genobjc:sel styleMask
	StyleMask() WindowStyleMask
	//genobjc:sel setStyleMask:
	SetStyleMask(mask WindowStyleMask)
	//genobjc:sel isOpaque
	IsOpaque() bool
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
	//genobjc:sel setContentMaxSize:
	SetContentMaxSize(size foundation.Size)
	//genobjc:sel isMiniaturized
	IsMiniaturized() bool
	//genobjc:sel occlusionState
	OcclusionState() int
	//genobjc:sel setFrameOrigin:
	SetFrameOrigin(pt foundation.Point)
	//genobjc:sel screen
	Screen() Screen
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
	//genobjc:sel invalidateShadow
	InvalidateShadow()
	//genobjc:sel isVisible
	IsVisible() bool
	//genobjc:sel isKeyWindow
	IsKeyWindow() bool
	//genobjc:sel setLevel:
	SetLevel(level int)
	//genobjc:sel setCollectionBehavior:
	SetCollectionBehavior(behavior WindowCollectionBehavior)
	//genobjc:sel setFrame:display:
	SetFrame(frame foundation.Rect, display bool)
	//genobjc:sel setContentSize:
	SetContentSize(size foundation.Size)
	//genobjc:sel setFrameTopLeftPoint:
	SetFrameTopLeftPoint(pt foundation.Point)
	//genobjc:sel frame
	//genobjc:stret
	Frame() foundation.Rect
	//genobjc:sel setHidesOnDeactivate:
	SetHidesOnDeactivate(enabled bool)
	//genobjc:sel setOpaque:
	SetOpaque(opaque bool)
	//genobjc:sel setHasShadow:
	SetHasShadow(hasShadow bool)
	//genobjc:sel setTitlebarAppearsTransparent:
	SetTitlebarAppearsTransparent(transparent bool)
	//genobjc:sel setTitleVisibility:
	SetTitleVisibility(visibility int)
	//genobjc:sel setTitlebarSeparatorStyle:
	SetTitlebarSeparatorStyle(style int)
	//genobjc:sel isZoomed
	IsZoomed() bool
	//genobjc:sel performWindowDragWithEvent:
	PerformWindowDrag(event Event)
	//genobjc:sel standardWindowButton:
	//genobjc:trampoline
	StandardWindowButton(button int) View
	//genobjc:sel contentLayoutRect
	//genobjc:stret
	ContentLayoutRect() foundation.Rect
	//genobjc:sel setAlphaValue:
	SetAlphaValue(alpha float64)
	//genobjc:sel alphaValue
	AlphaValue() float64
	//genobjc:sel setToolbar:
	//genobjc:id-arg toolbar
	SetToolbar(toolbar Toolbar)
	//genobjc:sel setToolbarStyle:
	SetToolbarStyle(style int)
}

//genobjc:id
//genobjc:release
type View interface {
	//genobjc:sel respondsToSelector:
	SupportsSelector(sel objc.SEL) bool
	//genobjc:sel displayLinkWithTarget:selector:
	DisplayLink(target objc.ID, selector objc.SEL) objc.ID
	//genobjc:sel setWantsLayer:
	SetWantsLayer(enabled bool)
	//genobjc:sel setLayer:
	//genobjc:id-arg layer
	SetLayer(layer mtl.Layer)
	//genobjc:sel bounds
	//genobjc:stret
	Bounds() foundation.Rect
	//genobjc:sel frame
	//genobjc:stret
	Frame() foundation.Rect
	//genobjc:sel setFrame:
	SetFrame(frame foundation.Rect)
	//genobjc:sel setAutoresizingMask:
	SetAutoresizingMask(mask uint)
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
	//genobjc:sel type
	Type() EventType
	//genobjc:sel buttonNumber
	ButtonNumber() int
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

//genobjc:id
//genobjc:release
type Menu interface {
	//genobjc:sel addItemWithTitle:action:keyEquivalent:
	AddItem(title string, action MenuAction, shortcut string) MenuItem
	//genobjc:sel addItem:
	AddMenuItem(item MenuItem)
	//genobjc:sel removeAllItems
	RemoveAllItems()
	//genobjc:sel setAutoenablesItems:
	SetAutoenablesItems(enabled bool)
	//genobjc:sel autoenablesItems
	AutoenablesItems() bool
	//genobjc:sel numberOfItems
	NumberOfItems() int
	//genobjc:sel itemAtIndex:
	ItemAtIndex(index int) MenuItem
	//genobjc:sel setTitle:
	SetTitle(title string)
	//genobjc:sel title
	Title() string
}

//genobjc:id
//genobjc:from-id
type MenuItem interface {
	//genobjc:sel setSubmenu:
	SetSubmenu(menu Menu)
	//genobjc:sel setTarget:
	SetTarget(window Window)
	//genobjc:sel setImage:
	SetImage(image Image)
	//genobjc:sel setKeyEquivalent:
	SetKeyEquivalent(key string)
	//genobjc:sel setKeyEquivalentModifierMask:
	SetKeyEquivalentModifierMask(mask ModifierFlags)
	//genobjc:sel setEnabled:
	SetEnabled(enabled bool)
	//genobjc:sel isEnabled
	IsEnabled() bool
	//genobjc:sel setState:
	SetState(state int)
	//genobjc:sel state
	State() int
	//genobjc:sel setAction:
	SetAction(action MenuAction)
	//genobjc:sel setTag:
	SetTag(tag int)
	//genobjc:sel tag
	Tag() int
	//genobjc:sel title
	Title() string
	//genobjc:sel keyEquivalent
	KeyEquivalent() string
	//genobjc:sel keyEquivalentModifierMask
	KeyEquivalentModifierMask() ModifierFlags
	//genobjc:sel isSeparatorItem
	IsSeparatorItem() bool
	//genobjc:sel submenu
	Submenu() Menu
}

//genobjc:id
//genobjc:release
type Image interface {
	//genobjc:sel setTemplate:
	SetTemplate(template bool)
	//genobjc:sel isTemplate
	IsTemplate() bool
	//genobjc:sel setSize:
	SetSize(size foundation.Size)
	//genobjc:sel size
	Size() foundation.Size
	//genobjc:sel setResizingMode:
	SetResizingMode(mode int)
}

type StatusBar interface {
	//genobjc:sel statusItemWithLength:
	StatusItemWithLength(length float64) StatusItemHandle
	//genobjc:sel removeStatusItem:
	RemoveStatusItem(item StatusItemHandle)
}

//genobjc:id
//genobjc:release
type StatusItemHandle interface {
	//genobjc:sel button
	Button() StatusBarButton
}

//genobjc:id
type StatusBarButton interface {
	//genobjc:sel setImage:
	SetImage(image Image)
	//genobjc:sel setTitle:
	SetTitle(title string)
	//genobjc:sel title
	Title() string
	//genobjc:sel setToolTip:
	SetToolTip(tooltip string)
	//genobjc:sel toolTip
	ToolTip() string
	//genobjc:sel setAction:
	SetAction(action objc.SEL)
	//genobjc:sel setTag:
	SetTag(tag int)
	//genobjc:sel tag
	Tag() int
	//genobjc:sel sendActionOn:
	SendActionOn(mask EventMask) int
	//genobjc:sel window
	Window() Window
	//genobjc:sel frame
	//genobjc:stret
	Frame() foundation.Rect
	//genobjc:sel bounds
	//genobjc:stret
	Bounds() foundation.Rect
}

//genobjc:id
type Screen interface {
	//genobjc:sel respondsToSelector:
	SupportsSelector(sel objc.SEL) bool
	//genobjc:sel frame
	//genobjc:stret
	Frame() foundation.Rect
	//genobjc:sel visibleFrame
	//genobjc:stret
	VisibleFrame() foundation.Rect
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

type Workspace interface {
	//genobjc:sel accessibilityDisplayShouldReduceMotion
	AccessibilityDisplayShouldReduceMotion() bool
	//genobjc:sel accessibilityDisplayShouldIncreaseContrast
	AccessibilityDisplayShouldIncreaseContrast() bool
	//genobjc:sel accessibilityDisplayShouldReduceTransparency
	AccessibilityDisplayShouldReduceTransparency() bool
}

//genobjc:id
type Appearance interface {
	//genobjc:sel name
	Name() string
}

//genobjc:id
//genobjc:release
type VisualEffectView interface {
	//genobjc:sel setMaterial:
	SetMaterial(material int)
	//genobjc:sel material
	Material() int
	//genobjc:sel setBlendingMode:
	SetBlendingMode(mode int)
	//genobjc:sel setState:
	SetState(state int)
	//genobjc:sel setAutoresizingMask:
	SetAutoresizingMask(mask uint)
	//genobjc:sel addSubview:
	AddSubview(view View)
	//genobjc:sel setWantsLayer:
	SetWantsLayer(enabled bool)
	//genobjc:sel setMaskImage:
	SetMaskImage(image Image)
	//genobjc:sel maskImage
	MaskImage() Image
}

//genobjc:id
//genobjc:release
type GlassEffectView interface {
	//genobjc:sel setContentView:
	SetContentView(view View)
	//genobjc:sel setCornerRadius:
	SetCornerRadius(radius float64)
	//genobjc:sel cornerRadius
	CornerRadius() float64
	//genobjc:sel setStyle:
	SetStyle(style int)
	//genobjc:sel style
	Style() int
	//genobjc:sel setClipsToBounds:
	SetClipsToBounds(clips bool)
	//genobjc:sel clipsToBounds
	ClipsToBounds() bool
	//genobjc:sel setAutoresizingMask:
	SetAutoresizingMask(mask uint)
}

type ColorSpace interface{}

//genobjc:id
//genobjc:release
type Toolbar interface {
	//genobjc:sel setShowsBaselineSeparator:
	SetShowsBaselineSeparator(shows bool)
	//genobjc:sel setVisible:
	SetVisible(visible bool)
}

type Color interface {
	//genobjc:sel colorUsingColorSpace:
	ColorUsingColorSpace(space ColorSpace) Color
	//genobjc:sel redComponent
	RedComponent() float64
	//genobjc:sel greenComponent
	GreenComponent() float64
	//genobjc:sel blueComponent
	BlueComponent() float64
	//genobjc:sel alphaComponent
	AlphaComponent() float64
}
