package event

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
)

// Event is the notification contract defined by [dom.Event].
type Event = dom.Event

// EventTarget is the listener and dispatch contract defined by [dom.EventTarget].
type EventTarget = dom.EventTarget

// EventType is the event name defined by [dom.EventType].
type EventType = dom.EventType

// Listener is the event callback defined by [dom.Listener].
type Listener = dom.Listener

// Subscription is the cancellable registration defined by [dom.Subscription].
type Subscription = dom.Subscription

// ListenerOption is the registration option defined by [dom.ListenerOption].
type ListenerOption = dom.ListenerOption

// Capture returns the capture listener option from [dom.Capture].
func Capture() ListenerOption { return dom.Capture() }

// Once returns the single-invocation listener option from [dom.Once].
func Once() ListenerOption { return dom.Once() }

// Passive returns the passive listener option from [dom.Passive].
func Passive() ListenerOption { return dom.Passive() }

// MouseButton is the button identifier defined by [mouse.Button].
type MouseButton = mouse.Button

const (
	// ButtonNone is the no-button value from [mouse.ButtonNone].
	ButtonNone MouseButton = mouse.ButtonNone
	// ButtonLeft is the left button from [mouse.ButtonLeft].
	ButtonLeft MouseButton = mouse.ButtonLeft
	// ButtonMiddle is the middle button from [mouse.ButtonMiddle].
	ButtonMiddle MouseButton = mouse.ButtonMiddle
	// ButtonRight is the right button from [mouse.ButtonRight].
	ButtonRight MouseButton = mouse.ButtonRight
)

// MouseButtons is the pressed-button bitmask defined by [mouse.Buttons].
type MouseButtons = mouse.Buttons

const (
	// ButtonsPrimary is the primary button bit from [mouse.ButtonsPrimary].
	ButtonsPrimary MouseButtons = mouse.ButtonsPrimary
	// ButtonsSecondary is the secondary button bit from [mouse.ButtonsSecondary].
	ButtonsSecondary MouseButtons = mouse.ButtonsSecondary
	// ButtonsAuxiliary is the auxiliary button bit from [mouse.ButtonsAuxiliary].
	ButtonsAuxiliary MouseButtons = mouse.ButtonsAuxiliary
	// ButtonsBack is the back button bit from [mouse.ButtonsBack].
	ButtonsBack MouseButtons = mouse.ButtonsBack
	// ButtonsForward is the forward button bit from [mouse.ButtonsForward].
	ButtonsForward MouseButtons = mouse.ButtonsForward
)

// Modifiers is the keyboard modifier mask defined by core/key.
type Modifiers = key.Mod

const (
	// ModCtrl is the Control modifier from [key.ModCtrl].
	ModCtrl Modifiers = key.ModCtrl
	// ModAlt is the Alt modifier from [key.ModAlt].
	ModAlt Modifiers = key.ModAlt
	// ModShift is the Shift modifier from [key.ModShift].
	ModShift Modifiers = key.ModShift
	// ModMeta is the Meta modifier from [key.ModMeta].
	ModMeta Modifiers = key.ModMeta
)
