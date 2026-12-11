//go:build js && wasm

package web

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// App drives one or more browser canvas windows in a shared lifecycle until
// Close.
type App struct {
	opts    backend.StartOptions
	events  *eventSink
	mu      sync.Mutex
	windows []*Window
	closed  atomic.Bool
}

// OpenApp initializes a browser application lifecycle.
func OpenApp(opts backend.StartOptions) (*App, error) {
	return &App{opts: opts, events: newEventSink()}, nil
}

// PollEvents waits on an internal channel until a browser callback queues an
// event, Wake is called or until passes, and returns the queued events. The
// zero until never waits.
func (a *App) PollEvents(until time.Time, buf []backend.Event) []backend.Event {
	if !until.IsZero() && a.events.idle() {
		if wait := time.Until(until); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-a.events.signal:
			case <-timer.C:
			}
			timer.Stop()
		}
	}
	a.events.clearWake()
	return a.events.take(buf)
}

// CreateWindow creates a hidden canvas window and attaches it to this App; its
// events are returned by [App.PollEvents].
func (a *App) CreateWindow(opts backend.WindowOptions) (*Window, error) {
	if a.closed.Load() {
		return nil, errors.New("web: app is closed")
	}
	w, err := CreateWindow(opts)
	if err != nil {
		return nil, err
	}
	w.events = a.events
	width, height, scale := w.Size()
	w.emit(&backend.RawResizeEvent{Width: width, Height: height, Scale: scale})

	a.mu.Lock()
	if a.closed.Load() {
		a.mu.Unlock()
		w.Close()
		return nil, errors.New("web: app is closed")
	}
	a.windows = append(a.windows, w)
	a.mu.Unlock()

	w.Wake()
	return w, nil
}

// SupportsTray reports false: browsers have no system tray.
func (a *App) SupportsTray() bool { return false }

// OpenTray returns an in-memory [tray.MemoryTray] because browsers have no OS
// system tray. The tray records its icon, title, tooltip and menu and can be
// clicked programmatically, but nothing is shown outside the page.
func (a *App) OpenTray() (tray.Tray, error) {
	return tray.NewMemoryTray(), nil
}

// Wake makes a waiting PollEvents return, or the next one return at once. It
// is safe from any goroutine, never blocks and does nothing after Close.
func (a *App) Wake() {
	if a.closed.Load() {
		return
	}
	a.events.wake()
}

// Close closes every window the app manages. It is safe to call more than
// once.
func (a *App) Close() {
	if a.closed.Swap(true) {
		return
	}
	a.mu.Lock()
	windows := a.windows
	a.windows = nil
	a.mu.Unlock()
	for _, w := range windows {
		w.Close()
	}
}
