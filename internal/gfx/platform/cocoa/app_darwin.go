//go:build darwin

package cocoa

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func init() {
	runtime.LockOSThread()
}

var initialize = sync.OnceValue(func() error {
	if err := appkit.EnsureInitialized(); err != nil {
		return err
	}
	return registerView()
})

// App implements [contract.App], sharing one main-thread NSApplication event
// loop across multiple windows and system tray status items.
type App struct {
	opts          contract.AppOptions
	nativeApp     appkit.Application
	wakeEvent     appkit.Event
	batch         wakeBatch
	quit          atomic.Bool
	running       atomic.Bool
	menuInstalled bool

	mu      sync.Mutex
	windows []*Window
	trays   []*appkit.StatusItem
}

var _ contract.App = (*App)(nil)

// OpenApp initializes a multi-surface Cocoa application loop on the main thread.
func OpenApp(opts contract.AppOptions) (contract.App, error) {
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

	return &App{
		opts:      opts,
		nativeApp: nativeApp,
		wakeEvent: wakeEvent,
	}, nil
}

func (a *App) OpenWindow(opts contract.WindowOptions, handler contract.Handler) (contract.Window, error) {
	if a.quit.Load() {
		return nil, errors.New("cocoa: app is closed")
	}
	w, err := openWindow(opts, a)
	if err != nil {
		return nil, err
	}
	w.handler = handler

	a.mu.Lock()
	a.windows = append(a.windows, w)
	needDefaultMenu := !a.opts.Accessory && opts.Role != contract.WindowRolePanel && opts.MenuBar == nil && !a.menuInstalled
	if needDefaultMenu {
		a.menuInstalled = true
	}
	a.mu.Unlock()

	if needDefaultMenu {
		installMenu(a.nativeApp, w.native, w.title)
	}

	if !opts.Hidden {
		w.visible.Store(true)
		w.needFrame.Store(true)
		if a.running.Load() {
			w.native.MakeKeyAndOrderFront()
			a.nativeApp.ActivateIgnoringOtherApps(true)
		}
		if w.handler.OnVisibilityChange != nil {
			w.handler.OnVisibilityChange(true)
		}
	}
	w.resize()
	return w, nil
}

func (a *App) OpenTray() (tray.Tray, error) {
	if a.quit.Load() {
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

func (a *App) Wake() {
	if a.quit.Load() || !a.batch.request() {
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

func (a *App) Quit() {
	if a.quit.Swap(true) {
		return
	}
	a.postWakeEvent()
	if !a.running.Load() && foundation.IsMainThread() {
		a.cleanup()
	}
}

func (a *App) Run() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if a.quit.Load() || !a.running.CompareAndSwap(false, true) {
		return errors.New("cocoa: app is closed or already running")
	}
	if !foundation.IsMainThread() {
		a.running.Store(false)
		return errors.New("cocoa: Run requires the main thread")
	}
	defer a.running.Store(false)
	defer a.cleanup()

	func() {
		defer foundation.NewAutoreleasePool().Drain()
		a.nativeApp.FinishLaunching()
		anyVisible := false
		for _, w := range a.snapshotWindows() {
			if !w.closed.Load() && !w.hidden {
				w.native.MakeKeyAndOrderFront()
				w.resize()
				anyVisible = true
			}
		}
		if anyVisible {
			a.nativeApp.ActivateIgnoringOtherApps(true)
		}
	}()

	a.Wake()
	for !a.quit.Load() {
		a.iteration()
	}
	return nil
}

func (a *App) iteration() {
	defer foundation.NewAutoreleasePool().Drain()
	past := foundation.DistantPast()
	until := past
	sleeping := a.batch.beginSleep()
	if sleeping {
		until = foundation.DistantFuture()
	}
	hadEvent := false
	for !a.quit.Load() {
		nativeEvent := a.nativeApp.NextEvent(until)
		if sleeping {
			a.batch.endSleep()
			sleeping = false
		}
		if nativeEvent.IsNil() {
			break
		}
		hadEvent = true
		a.nativeApp.SendEvent(nativeEvent)
		until = past
	}
	if sleeping {
		a.batch.endSleep()
	}
	appkit.DrainMainQueue()
	if a.quit.Load() {
		return
	}
	if hadEvent {
		a.nativeApp.UpdateWindows()
	}
	a.batch.consume()

	alive, closedAny := a.pruneClosedWindows()
	if closedAny && len(alive) == 0 && a.activeTrayCount() == 0 {
		a.quit.Store(true)
		return
	}

	start := time.Now()
	for _, w := range alive {
		if !w.closed.Load() && (w.visible.Load() || w.needFrame.Load()) && w.handler.OnFrame != nil {
			w.needFrame.Store(false)
			w.handler.OnFrame()
		}
	}
	if a.batch.pending.Load() {
		time.Sleep(time.Until(start.Add(time.Second / 120)))
	}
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

func (a *App) activeTrayCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	count := 0
	for _, t := range a.trays {
		if !t.Closed() {
			count++
		}
	}
	return count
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
