//go:build darwin

package cocoa

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func init() {
	runtime.LockOSThread()
}

var initialize = sync.OnceValue(func() error {
	if err := appkit.EnsureInitialized(); err != nil {
		return err
	}
	if err := registerView(); err != nil {
		return err
	}
	return registerAppDelegate()
})

// App is the Cocoa windowing application, sharing one main-thread NSApplication event
// loop across multiple windows and system tray status items.
type App struct {
	opts          backend.StartOptions
	nativeApp     appkit.Application
	delegate      objc.ID
	wakeEvent     appkit.Event
	wake          wakeFlag
	closed        atomic.Bool
	running       atomic.Bool
	menuInstalled bool
	events        eventBuf

	modalMu sync.Mutex
	modal   func([]backend.Event)

	mu      sync.Mutex
	windows []*Window
	trays   []*appkit.StatusItem
}

// OpenApp initializes a multi-surface Cocoa application loop on the main thread.
func OpenApp(opts backend.StartOptions) (*App, error) {
	if err := initialize(); err != nil {
		return nil, err
	}
	if !foundation.IsMainThread() {
		return nil, errors.New("cocoa: OpenApp requires the main thread")
	}
	defer foundation.LockThreadWithPool()()

	nativeApp := appkit.SharedApplication()
	if opts.Accessory {
		nativeApp.SetActivationPolicy(appkit.ActivationPolicyAccessory)
	} else {
		nativeApp.SetActivationPolicy(appkit.ActivationPolicyRegular)
	}

	wakeEvent := appkit.NewApplicationDefinedEvent(foundation.Point{})
	if !wakeEvent.IsNil() {
		foundation.Retain(wakeEvent.ID())
	}

	a := &App{
		opts:      opts,
		nativeApp: nativeApp,
		wakeEvent: wakeEvent,
	}
	a.installDelegate()
	return a, nil
}

// CreateWindow creates a hidden window; its events are returned by
// [App.PollEvents].
func (a *App) CreateWindow(opts backend.WindowOptions) (*Window, error) {
	if a.closed.Load() {
		return nil, errors.New("cocoa: app is closed")
	}
	w, err := openWindow(opts, a)
	if err != nil {
		return nil, err
	}

	a.mu.Lock()
	a.windows = append(a.windows, w)
	needDefaultMenu := !a.opts.Accessory && opts.Role != backend.WindowRolePanel && opts.AppMenu == nil && !a.menuInstalled
	if needDefaultMenu {
		a.menuInstalled = true
	}
	a.mu.Unlock()

	if needDefaultMenu {
		installMenu(a.nativeApp, w.native, w.title)
	}

	w.resize()
	return w, nil
}

// SupportsTray reports true: the macOS menu bar always hosts status items.
func (a *App) SupportsTray() bool { return true }

func (a *App) OpenTray() (tray.Tray, error) {
	if a.closed.Load() {
		return nil, errors.New("cocoa: app is closed")
	}
	t, err := appkit.NewStatusItem()
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.trays = append(a.trays, t)
	a.mu.Unlock()
	return t, nil
}

// Wake makes a waiting [App.PollEvents] return by posting an application
// defined NSEvent. Only the call that sets the pending flag posts, so repeated
// calls coalesce into one event; PollEvents clears the flag when its wait ends,
// and a Wake with no wait pending leaves the event queued for the next one.
func (a *App) Wake() {
	if a.closed.Load() || !a.wake.set() {
		return
	}
	a.postWakeEvent()
}

func (a *App) postWakeEvent() {
	defer foundation.LockThreadWithPool()()
	if !a.wakeEvent.IsNil() {
		a.nativeApp.PostEvent(a.wakeEvent, false)
		return
	}
	ev := appkit.NewApplicationDefinedEvent(foundation.Point{})
	a.nativeApp.PostEvent(ev, false)
}

// SetModalDelivery sets fn to receive the pending events immediately while an
// AppKit modal loop (live resize) keeps PollEvents from returning, so the
// window keeps drawing. fn runs on the main thread. It is not part of the
// [backend.Backend] contract.
func (a *App) SetModalDelivery(fn func([]backend.Event)) {
	a.modalMu.Lock()
	a.modal = fn
	a.modalMu.Unlock()
}

// deliverModal hands the pending events to the modal delivery hook, if any.
func (a *App) deliverModal() {
	a.modalMu.Lock()
	fn := a.modal
	a.modalMu.Unlock()
	if fn == nil {
		return
	}
	if evs := a.events.take(nil); len(evs) > 0 {
		fn(evs)
	}
}

// launch finishes the application launch once, before the first event is
// pumped, and brings the windows that are already visible to the front.
func (a *App) launch() {
	if !a.running.CompareAndSwap(false, true) {
		return
	}
	a.nativeApp.FinishLaunching()
	anyVisible := false
	for _, w := range a.snapshotWindows() {
		if !w.closed.Load() && w.visible.Load() {
			w.native.MakeKeyAndOrderFront()
			w.resize()
			anyVisible = true
		}
	}
	if anyVisible {
		a.nativeApp.ActivateIgnoringOtherApps(true)
	}
}

// PollEvents waits in NSApplication's event queue until an event arrives, a
// Wake posts the wake event or until passes (the zero until, or a past one,
// does not wait), sends the AppKit events it gets, drains the ones already
// queued and returns the events the callbacks translated.
func (a *App) PollEvents(until time.Time, buf []backend.Event) []backend.Event {
	if a.closed.Load() || !foundation.IsMainThread() {
		return a.events.take(buf)
	}
	defer foundation.NewAutoreleasePool().Drain()
	a.launch()

	wait := foundation.DistantPast()
	if !until.IsZero() && a.events.empty() {
		wait = foundation.DateAfter(time.Until(until))
	}
	past := foundation.DistantPast()
	hadEvent := false
	for !a.closed.Load() {
		nativeEvent := a.nativeApp.NextEvent(wait)
		a.wake.clear()
		if nativeEvent.IsNil() {
			break
		}
		hadEvent = true
		a.nativeApp.SendEvent(nativeEvent)
		wait = past
	}
	appkit.DrainMainQueue()
	if hadEvent && !a.closed.Load() {
		a.nativeApp.UpdateWindows()
	}
	a.pruneClosedWindows()
	return a.events.take(buf)
}

func (a *App) pruneClosedWindows() (alive []*Window, closedAny bool) {
	a.mu.Lock()
	var closed []*Window
	for _, w := range a.windows {
		if w.closed.Load() {
			closed = append(closed, w)
		} else {
			alive = append(alive, w)
		}
	}
	if len(closed) > 0 {
		a.windows = alive
		closedAny = true
	}
	out := make([]*Window, len(alive))
	copy(out, alive)
	a.mu.Unlock()

	for _, w := range closed {
		if !w.native.IsNil() {
			w.native.OrderOut()
		}
	}
	return out, closedAny
}

func (a *App) snapshotWindows() []*Window {
	a.mu.Lock()
	out := make([]*Window, len(a.windows))
	copy(out, a.windows)
	a.mu.Unlock()
	return out
}

// Close stops the application: it closes the trays, orders the windows out
// and releases the wake event. The windows themselves are closed by their
// owner afterwards. It is safe to call more than once.
func (a *App) Close() {
	if a.closed.Swap(true) {
		return
	}
	a.running.Store(false)
	a.cleanup()
}

func (a *App) cleanup() {
	a.mu.Lock()
	wins := a.windows
	a.windows = nil
	trays := a.trays
	a.trays = nil
	a.mu.Unlock()

	for _, t := range trays {
		_ = t.Close()
	}
	// Do not dispose windows here: Metal/Vulkan drivers must close before
	// w.Close() releases the CAMetalLayer and NSWindow.
	for _, w := range wins {
		w.closed.Store(true)
		w.appOwner = nil
		if !w.native.IsNil() {
			w.native.OrderOut()
		}
	}
	if a.delegate != 0 {
		a.nativeApp.SetDelegateID(0)
		delete(appDelegates, a.delegate)
		foundation.Release(a.delegate)
		a.delegate = 0
	}
	if !a.wakeEvent.IsNil() {
		foundation.Release(a.wakeEvent.ID())
		a.wakeEvent = appkit.Event{}
	}
}

func installMenu(app appkit.Application, window appkit.Window, title string) {
	bar := appkit.NewMenu("")
	defer bar.Release()

	applicationMenu := appkit.NewMenu(title)
	defer applicationMenu.Release()

	windowsMenu := appkit.NewMenu("Window")
	defer windowsMenu.Release()

	bar.
		AddItem(title, 0, "").
		SetSubmenu(applicationMenu)

	bar.
		AddItem("Window", 0, "").
		SetSubmenu(windowsMenu)

	applicationMenu.
		AddItem("Quit "+title, appkit.ActionClose, "q").
		SetTarget(window)

	windowsMenu.
		AddItem("Minimize", appkit.ActionMinimize, "m").
		SetTarget(window)

	windowsMenu.
		AddItem("Close", appkit.ActionClose, "w").
		SetTarget(window)

	app.SetMainMenu(bar)
	app.SetWindowsMenu(windowsMenu)
}
