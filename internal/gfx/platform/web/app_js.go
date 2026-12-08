//go:build js && wasm

package web

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

// App drives one or more browser canvas windows in a shared lifecycle until Quit.
type App struct {
	opts    contract.AppOptions
	mu      sync.Mutex
	windows []*Window
	running bool
	quit    atomic.Bool
	done    chan struct{}
}

var _ contract.App = (*App)(nil)

// OpenApp initializes a browser application lifecycle.
func OpenApp(opts contract.AppOptions) (contract.App, error) {
	return &App{
		opts: opts,
		done: make(chan struct{}),
	}, nil
}

// OpenWindow opens a canvas window, stores its handler, and attaches it to this App.
func (a *App) OpenWindow(opts contract.WindowOptions, handler contract.Handler) (contract.Window, error) {
	if a.quit.Load() {
		return nil, errors.New("web: app has quit")
	}
	w, err := OpenWindow(opts)
	if err != nil {
		return nil, err
	}
	w.handler = handler
	if w.handler.OnResize != nil {
		width, height, scale := w.Size()
		w.handler.OnResize(width, height, scale)
	}

	a.mu.Lock()
	if a.quit.Load() {
		a.mu.Unlock()
		w.Close()
		return nil, errors.New("web: app has quit")
	}
	a.windows = append(a.windows, w)
	a.mu.Unlock()

	w.Wake()
	return w, nil
}

// OpenTray returns ErrUnsupportedPlatform because browsers do not support OS system trays.
func (a *App) OpenTray() (tray.Tray, error) {
	return nil, fmt.Errorf("%w: system tray is not supported in browser", ErrUnsupportedPlatform)
}

// Wake schedules an animation frame on all open windows.
func (a *App) Wake() {
	if a.quit.Load() {
		return
	}
	a.mu.Lock()
	alive := a.windows[:0]
	for _, w := range a.windows {
		if !w.closed {
			alive = append(alive, w)
		}
	}
	a.windows = alive
	windows := make([]*Window, len(alive))
	copy(windows, alive)
	a.mu.Unlock()

	for _, w := range windows {
		w.Wake()
	}
}

// Run drives the open canvas windows until Quit is called.
func (a *App) Run() error {
	a.mu.Lock()
	if a.running || a.quit.Load() {
		a.mu.Unlock()
		return errors.New("web: app is already running or closed")
	}
	a.running = true
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		a.running = false
		a.mu.Unlock()
		a.closeAll()
	}()

	a.Wake()
	<-a.done
	return nil
}

// Quit stops the application loop and closes all managed windows.
func (a *App) Quit() {
	if a.quit.Swap(true) {
		return
	}
	a.mu.Lock()
	running := a.running
	a.mu.Unlock()
	close(a.done)
	if !running {
		a.closeAll()
	}
}

func (a *App) closeAll() {
	a.mu.Lock()
	windows := a.windows
	a.windows = nil
	a.mu.Unlock()
	for _, w := range windows {
		w.Close()
	}
}
