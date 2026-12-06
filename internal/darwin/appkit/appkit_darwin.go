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
	ActivationPolicyRegular ActivationPolicy = 0
)

type WindowStyleMask uintptr

const (
	WindowStyleBorderless     WindowStyleMask = 0
	WindowStyleTitled         WindowStyleMask = 1
	WindowStyleClosable       WindowStyleMask = 2
	WindowStyleMiniaturizable WindowStyleMask = 4
	WindowStyleResizable      WindowStyleMask = 8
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
	EventTypeApplicationDefined EventType = 15
)

type ModifierFlags uintptr

const (
	ModifierShift   ModifierFlags = 1 << 17
	ModifierControl ModifierFlags = 1 << 18
	ModifierOption  ModifierFlags = 1 << 19
	ModifierCommand ModifierFlags = 1 << 20
)

var (
	clsNSApplication  objc.ID
	clsNSWindow       objc.ID
	clsNSEvent        objc.ID
	clsNSCursor       objc.ID
	clsNSMenu         objc.ID
	clsNSTrackingArea objc.ID
	clsNSArray        objc.ID
	defaultMode       objc.ID
	emptyArray        objc.ID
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
		}
	}
	clsNSApplication = class("NSApplication")
	clsNSWindow = class("NSWindow")
	clsNSEvent = class("NSEvent")
	clsNSCursor = class("NSCursor")
	clsNSMenu = class("NSMenu")
	clsNSTrackingArea = class("NSTrackingArea")
	clsNSPasteboard = class("NSPasteboard")
	clsNSWorkspace = class("NSWorkspace")
	clsNSArray = class("NSArray")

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

func class(name string) objc.ID {
	return objc.ID(objc.GetClass(name))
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

type Application struct{ id objc.ID }

func (a Application) SetActivationPolicy(policy ActivationPolicy) {
	foundation.Send1(a.id, selSetActivationPolicy, uintptr(policy))
}

func (a Application) SetMainMenu(menu Menu) {
	foundation.Send1(a.id, selSetMainMenu, uintptr(menu.id))
}

func (a Application) SetWindowsMenu(menu Menu) {
	foundation.Send1(a.id, selSetWindowsMenu, uintptr(menu.id))
}

func (a Application) FinishLaunching() {
	foundation.Send0(a.id, selFinishLaunching)
}

func (a Application) ActivateIgnoringOtherApps(activate bool) {
	foundation.Send1(a.id, selActivateIgnoringOtherApps, foundation.BoolArg(activate))
}

func (a Application) UpdateWindows() {
	foundation.Send0(a.id, selUpdateWindows)
}

func (a Application) PostEvent(event Event, atStart bool) {
	foundation.Send2(a.id, selPostEventAtStart, uintptr(event.id), foundation.BoolArg(atStart))
}

func (a Application) SendEvent(event Event) {
	foundation.Send1(a.id, selSendEvent, uintptr(event.id))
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
