//go:build js && wasm

package web

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// App drives one or more browser canvas windows in a shared lifecycle until
// Close.
type App struct {
	opts    backend.StartOptions
	canvas  string
	events  *eventSink
	mu      sync.Mutex
	windows []*Window
	closed  atomic.Bool
}

// OpenApp initializes a browser application lifecycle. The first window draws
// into the canvas element with the given id, or the first canvas of the page
// when canvas is empty; every further window gets a canvas the platform
// creates.
func OpenApp(opts backend.StartOptions, canvas string) (*App, error) {
	return &App{opts: opts, canvas: canvas, events: newEventSink()}, nil
}

// PollEvents waits on an internal channel until an app event is queued, Wake
// is called or until passes, and returns the queued app events. The zero until
// never waits. Window events never pass through it; they go to the windows'
// inboxes.
func (a *App) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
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
// events are posted to in.
func (a *App) CreateWindow(opts backend.WindowOptions, in backend.Inbox) (*Window, error) {
	if a.closed.Load() {
		return nil, errors.New("web: app is closed")
	}
	a.mu.Lock()
	choice := Canvas{ID: a.canvas, New: len(a.windows) > 0}
	a.mu.Unlock()
	w, err := CreateWindow(opts, choice)
	if err != nil {
		return nil, err
	}
	w.in = in
	w.reportState()
	w.reportOcclusion()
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
