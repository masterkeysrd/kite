//go:build js && wasm

package web

import (
	"errors"
	"sync"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// App drives one or more browser canvas windows in a shared lifecycle until Quit.
type App struct {
	opts    backend.StartOptions
	mu      sync.Mutex
	windows []*Window
	running bool
	quit    atomic.Bool
	done    chan struct{}
}

// OpenApp initializes a browser application lifecycle.
func OpenApp(opts backend.StartOptions) (*App, error) {
	return &App{
		opts: opts,
		done: make(chan struct{}),
	}, nil
}

// OpenWindow opens a canvas window, stores its handler, and attaches it to this App.
func (a *App) CreateWindow(opts backend.WindowOptions, handler backend.Handler) (*Window, error) {
	if a.quit.Load() {
		return nil, errors.New("web: app has quit")
	}
	w, err := CreateWindow(opts)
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

// SupportsTray reports false: browsers have no system tray.
func (a *App) SupportsTray() bool { return false }

// OpenTray returns an in-memory [tray.MemoryTray] because browsers have no OS
// system tray. The tray records its icon, title, tooltip and menu and can be
// clicked programmatically, but nothing is shown outside the page.
func (a *App) OpenTray() (tray.Tray, error) {
	return tray.NewMemoryTray(), nil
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
