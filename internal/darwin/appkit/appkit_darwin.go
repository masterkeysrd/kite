//go:build darwin

package appkit

import (
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

type ActivationPolicy int

const (
	ActivationPolicyRegular   ActivationPolicy = 0
	ActivationPolicyAccessory ActivationPolicy = 1
)

type WindowCollectionBehavior uintptr

const (
	WindowCollectionBehaviorDefault                   WindowCollectionBehavior = 0
	WindowCollectionBehaviorCanJoinAllSpaces          WindowCollectionBehavior = 1 << 0
	WindowCollectionBehaviorMoveToActiveSpace         WindowCollectionBehavior = 1 << 1
	WindowCollectionBehaviorManaged                   WindowCollectionBehavior = 1 << 2
	WindowCollectionBehaviorTransient                 WindowCollectionBehavior = 1 << 3
	WindowCollectionBehaviorStationary                WindowCollectionBehavior = 1 << 4
	WindowCollectionBehaviorParticipatesInCycle       WindowCollectionBehavior = 1 << 5
	WindowCollectionBehaviorIgnoresCycle              WindowCollectionBehavior = 1 << 6
	WindowCollectionBehaviorFullScreenPrimary         WindowCollectionBehavior = 1 << 7
	WindowCollectionBehaviorFullScreenAuxiliary       WindowCollectionBehavior = 1 << 8
	WindowCollectionBehaviorFullScreenNone            WindowCollectionBehavior = 1 << 9
	WindowCollectionBehaviorFullScreenAllowsTiling    WindowCollectionBehavior = 1 << 11
	WindowCollectionBehaviorFullScreenDisallowsTiling WindowCollectionBehavior = 1 << 12
)

type WindowLevel = int

const (
	WindowLevelNormal   WindowLevel = 0
	WindowLevelFloating WindowLevel = 3
	WindowLevelStatus   WindowLevel = 25
)

const VariableStatusItemLength float64 = -1.0

const (
	ControlStateMixed = -1
	ControlStateOff   = 0
	ControlStateOn    = 1
)

type WindowStyleMask uintptr

const (
	WindowStyleBorderless     WindowStyleMask = 0
	WindowStyleTitled         WindowStyleMask = 1
	WindowStyleClosable       WindowStyleMask = 2
	WindowStyleMiniaturizable WindowStyleMask = 4
	WindowStyleResizable      WindowStyleMask = 8

	// WindowStyleFullScreen is set on a window while it is fullscreen.
	WindowStyleFullScreen WindowStyleMask = 1 << 14

	// WindowStyleFullSizeContentView lets the content view extend underneath
	// the titlebar so custom headerbars can render through it.
	WindowStyleFullSizeContentView WindowStyleMask = 1 << 15
)

type BackingStoreType uintptr

const (
	BackingStoreBuffered BackingStoreType = 2
)

type TrackingOptions uintptr

const (
	TrackingMouseEnteredAndExited TrackingOptions = 1
	TrackingMouseMoved            TrackingOptions = 2
	TrackingActiveAlways          TrackingOptions = 0x80
	TrackingInVisibleRect         TrackingOptions = 0x200
)

type EventType uintptr

const (
	EventTypeLeftMouseDown      EventType = 1
	EventTypeLeftMouseUp        EventType = 2
	EventTypeRightMouseDown     EventType = 3
	EventTypeRightMouseUp       EventType = 4
	EventTypeLeftMouseDragged   EventType = 6
	EventTypeApplicationDefined EventType = 15
	EventTypeOtherMouseDown     EventType = 25
	EventTypeOtherMouseUp       EventType = 26
)

type EventMask uintptr

const (
	EventMaskLeftMouseDown  EventMask = 1 << EventTypeLeftMouseDown
	EventMaskLeftMouseUp    EventMask = 1 << EventTypeLeftMouseUp
	EventMaskRightMouseDown EventMask = 1 << EventTypeRightMouseDown
	EventMaskRightMouseUp   EventMask = 1 << EventTypeRightMouseUp
	EventMaskOtherMouseDown EventMask = 1 << EventTypeOtherMouseDown
	EventMaskOtherMouseUp   EventMask = 1 << EventTypeOtherMouseUp
	EventMaskAny            EventMask = ^EventMask(0)
)

type ModifierFlags uintptr

const (
	ModifierShift   ModifierFlags = 1 << 17
	ModifierControl ModifierFlags = 1 << 18
	ModifierOption  ModifierFlags = 1 << 19
	ModifierCommand ModifierFlags = 1 << 20
)

var (
	defaultMode             objc.ID
	commonModes             objc.ID
	emptyArray              objc.ID
	calibratedRGBColorSpace objc.ID
)

var (
	cursorArrow               Cursor
	cursorPointingHand        Cursor
	cursorIBeam               Cursor
	cursorOperationNotAllowed Cursor
	cursorOpenHand            Cursor
	cursorResizeLeftRight     Cursor
	cursorResizeUpDown        Cursor
)

func EnsureInitialized() error {
	return initialize()
}

var initialize = sync.OnceValue(func() error {
	for _, name := range []string{"AppKit", "QuartzCore"} {
		handle, err := purego.Dlopen(
			"/System/Library/Frameworks/"+name+".framework/"+name,
			purego.RTLD_NOW|purego.RTLD_GLOBAL,
		)
		if err != nil {
			return fmt.Errorf("load %s: %w", name, err)
		}
		if name == "AppKit" {
			var lookup func(uintptr, string) *objc.ID
			purego.RegisterLibFunc(&lookup, purego.RTLD_DEFAULT, "dlsym")
			mode := lookup(handle, "NSDefaultRunLoopMode")
			if mode == nil {
				return fmt.Errorf("cocoa: NSDefaultRunLoopMode not found")
			}
			defaultMode = *mode
			common := lookup(handle, "NSRunLoopCommonModes")
			if common == nil {
				return fmt.Errorf("cocoa: NSRunLoopCommonModes not found")
			}
			commonModes = *common
			if cs := lookup(handle, "NSCalibratedRGBColorSpace"); cs != nil {
				calibratedRGBColorSpace = *cs
			}
		}
	}
	loadClasses()
	if err := registerMenuTarget(); err != nil {
		return err
	}
	if err := registerWindowClass(); err != nil {
		return err
	}

	defer foundation.LockThreadWithPool()()
	emptyArray = foundation.Retain(foundation.Send0(clsNSArray, selArray))
	cursor := func(sel objc.SEL) Cursor {
		return Cursor{foundation.Retain(foundation.Send0(clsNSCursor, sel))}
	}
	cursorArrow = cursor(selArrowCursor)
	cursorPointingHand = cursor(selPointingHandCursor)
	cursorIBeam = cursor(selIBeamCursor)
	cursorOperationNotAllowed = cursor(selOperationNotAllowedCursor)
	cursorOpenHand = cursor(selOpenHandCursor)
	cursorResizeLeftRight = cursor(selResizeLeftRightCursor)
	cursorResizeUpDown = cursor(selResizeUpDownCursor)
	return nil
})

func DefaultRunLoopMode() objc.ID {
	return defaultMode
}

// CommonRunLoopModes returns Foundation's NSRunLoopCommonModes constant. The
// run loop recognises the common modes by this object's identity, so a string
// with the same text registers a separate mode that never runs.
func CommonRunLoopModes() objc.ID {
	return commonModes
}

var sharedApplication = sync.OnceValue(func() Application {
	return Application{foundation.Send0(clsNSApplication, selSharedApplication)}
})

func SharedApplication() Application {
	if initialize() != nil {
		return Application{}
	}
	return sharedApplication()
}

// SetDelegateID sets the application delegate to the Objective-C object
// delegate. NSApplication does not retain it: the caller keeps it alive.
func (a Application) SetDelegateID(delegate objc.ID) {
	foundation.Send1(a.id, selSetDelegate, uintptr(delegate))
}

func (a Application) NextEvent(until foundation.Date) Event {
	const anyEventMask = ^uintptr(0)
	return Event{foundation.Send4(
		a.id,
		selNextEventMatchingMaskUntilDateInModeDequeue,
		anyEventMask,
		uintptr(until.ID()),
		uintptr(DefaultRunLoopMode()),
		1,
	)}
}
