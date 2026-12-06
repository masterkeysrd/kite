package gfx

import (
	"context"
	"runtime"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
	"github.com/masterkeysrd/kite/platform/clipboard"
)

// ErrUnsupportedPlatform is returned by [Engine.Run] when a [Window] host
// cannot open a window on the current operating system.
var ErrUnsupportedPlatform = platform.ErrUnsupportedPlatform

type windowConfig struct {
	platform.WindowOptions
	clearColor style.Color
}

// WindowOption configures a [Window] host.
type WindowOption func(*windowConfig)

// WithCanvasID selects the browser canvas element a [Window] draws into on
// js/wasm.
func WithCanvasID(id string) WindowOption {
	return func(c *windowConfig) {
		c.CanvasID = id
	}
}

// WithTitle sets the window title.
func WithTitle(title string) WindowOption {
	return func(c *windowConfig) {
		c.Title = title
	}
}

// WithSize sets the initial width and height of the content area in points.
func WithSize(w, h float32) WindowOption {
	return func(c *windowConfig) {
		c.Width, c.Height = w, h
	}
}

// WithMinSize sets the minimum width and height of the content area in points.
func WithMinSize(w, h float32) WindowOption {
	return func(c *windowConfig) {
		c.MinWidth, c.MinHeight = w, h
	}
}

// WithResizable controls whether the user can resize the window.
func WithResizable(v bool) WindowOption {
	return func(c *windowConfig) {
		c.Resizable = v
	}
}

// WithFrameless controls whether the window omits its native frame.
func WithFrameless(v bool) WindowOption {
	return func(c *windowConfig) {
		c.Frameless = v
	}
}

// WithClearColor sets the color used to clear the window before drawing.
func WithClearColor(v style.Color) WindowOption {
	return func(c *windowConfig) {
		c.clearColor = v
	}
}

type windowHost struct {
	cfg windowConfig
}

var _ Host = (*windowHost)(nil)

// Window returns a host that draws into a native window, or into a canvas on
// js/wasm. Nothing opens until [Engine.Run]. Opening the window, the macOS
// main-thread requirement and [ErrUnsupportedPlatform] are reported by Run.
//
// The engine uses system fonts, the OS clipboard and the window's color scheme
// and scale factor unless options override the fonts or clipboard. On macOS,
// call Run on the main OS thread.
func Window(opts ...WindowOption) Host {
	h := &windowHost{cfg: windowConfig{
		WindowOptions: platform.DefaultWindowOptions(),
		clearColor:    style.Hex("#edf3f5"),
	}}
	for _, opt := range opts {
		if opt != nil {
			opt(&h.cfg)
		}
	}
	return h
}

func (h *windowHost) configure(o *Options) {
	o.Width, o.Height = h.cfg.Width, h.cfg.Height
	o.ClearColor = h.cfg.clearColor
	o.Fonts = NewSystemFontRegistry()
	o.Clipboard = clipboard.New()
}

func (h *windowHost) driver() Driver { return nil }

func (h *windowHost) Run(ctx context.Context, eng *Engine) (err error) {
	if ctx.Err() != nil {
		return nil
	}
	// Pin the goroutine to one OS thread for the full window lifecycle (OpenWindow through
	// Close) so single-threaded native toolkits (AppKit, GTK/libdecor, Win32) never see
	// calls migrate across OS threads.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	win, err := platform.OpenWindow(h.cfg.WindowOptions)
	if err != nil {
		return err
	}
	defer win.Close()

	driver, err := newWindowDriver(win)
	if err != nil {
		return err
	}
	// The window's surface dies with the window, so the driver must close
	// first. The engine's own teardown runs after this function returns.
	defer func() {
		if cerr := driver.Close(); err == nil {
			err = cerr
		}
	}()
	eng.Bind(borrowedDriver{driver})

	w, ht, scale := win.Size()
	eng.SetColorScheme(win.ColorScheme())
	eng.Resize(w, ht, scale)
	if eng.Err() != nil {
		return nil
	}

	eng.SetWaker(win.Wake)
	defer eng.SetWaker(nil)

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
		case <-eng.Stopping():
		case <-done:
			return
		}
		win.Wake()
	}()

	stopping := func() bool {
		select {
		case <-ctx.Done():
			return true
		case <-eng.Stopping():
			return true
		default:
			return false
		}
	}
	imeTarget, hasIME := win.(contract.IMETarget)
	var lastIMERect geom.Rect
	var lastIMEActive bool
	return win.Run(platform.Handler{
		OnInput:  eng.HandleInput,
		OnResize: eng.Resize,
		OnFrame: func() {
			if stopping() {
				win.Close()
				return
			}
			eng.StepFrame()
			if eng.Err() != nil {
				win.Close()
				return
			}
			win.SetCursor(eng.HoveredCursor())
			if hasIME {
				rect, active := eng.IMECaretRect()
				if active != lastIMEActive || (active && rect != lastIMERect) {
					lastIMERect, lastIMEActive = rect, active
					imeTarget.SetIMECaretRect(rect, active)
				}
			}
		},
	})
}

// borrowedDriver forwards to a driver whose lifetime the window host manages.
type borrowedDriver struct{ Driver }

func (borrowedDriver) Close() error { return nil }
