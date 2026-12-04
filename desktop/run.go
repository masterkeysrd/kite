package desktop

import (
	"errors"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/desktop/style"
	"github.com/masterkeysrd/kite/internal/desktop/platform"
	"github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/platform/clipboard"
)

// ErrUnsupportedPlatform is returned by [Run] and [RunElement] when native
// windowing is unavailable on the current operating system.
var ErrUnsupportedPlatform = platform.ErrUnsupportedPlatform

// WindowConfig configures a native window and its rendering engine.
type WindowConfig struct {
	// WindowOptions sets the native window's title, dimensions and frame style.
	platform.WindowOptions
	// ClearColor is the color used to clear each frame before drawing.
	ClearColor style.Color
	// EngineOptions are applied in order, after the platform clipboard and
	// color scheme but before the window's viewport, scale factor and clear color.
	EngineOptions []Option
}

// WindowOption configures a window before [Run] or [RunElement] opens it.
type WindowOption func(*WindowConfig)

func WithCanvasID(id string) WindowOption {
	return func(c *WindowConfig) {
		c.CanvasID = id
	}
}

// WithTitle sets the native window title.
func WithTitle(title string) WindowOption {
	return func(c *WindowConfig) {
		c.Title = title
	}
}

// WithSize sets the initial width and height of the content area in points.
func WithSize(w, h float32) WindowOption {
	return func(c *WindowConfig) {
		c.Width, c.Height = w, h
	}
}

// WithMinSize sets the minimum width and height of the content area in points.
func WithMinSize(w, h float32) WindowOption {
	return func(c *WindowConfig) {
		c.MinWidth, c.MinHeight = w, h
	}
}

// WithResizable controls whether the user can resize the window.
func WithResizable(v bool) WindowOption {
	return func(c *WindowConfig) {
		c.Resizable = v
	}
}

// WithFrameless controls whether the window omits its native frame.
func WithFrameless(v bool) WindowOption {
	return func(c *WindowConfig) {
		c.Frameless = v
	}
}

// WithClearColor sets the color used to clear the window before drawing.
func WithClearColor(v style.Color) WindowOption {
	return func(c *WindowConfig) {
		c.ClearColor = v
	}
}

// WithEngineOptions appends options for the window's rendering engine.
func WithEngineOptions(opts ...Option) WindowOption {
	return func(c *WindowConfig) {
		c.EngineOptions = append(c.EngineOptions, opts...)
	}
}

// Run renders a Kitex node in a native window and blocks until the window
// closes or an error occurs. On macOS, call Run on the main OS thread.
func Run(root kitex.Node, opts ...WindowOption) error {
	return runWindow(func(e *Engine) {
		CreateRoot(e).Render(root)
	}, opts)
}

// RunElement mounts a DOM element in a native window and blocks until the window
// closes or an error occurs. On macOS, call RunElement on the main OS thread.
func RunElement(root dom.Element, opts ...WindowOption) error {
	return runWindow(func(e *Engine) {
		e.Mount(root)
	}, opts)
}

func runWindow(mount func(*Engine), opts []WindowOption) (err error) {
	cfg := WindowConfig{
		WindowOptions: platform.DefaultWindowOptions(),
		ClearColor:    style.Hex("#edf3f5"),
	}
	for _, opt := range opts {
		opt(&cfg)
	}

	win, err := platform.OpenWindow(cfg.WindowOptions)
	if err != nil {
		return err
	}
	defer win.Close()

	driver, err := newWindowDriver(win.SurfaceHandle())
	if err != nil {
		return err
	}

	w, h, scale := win.Size()
	engineOpts := []Option{
		WithClipboard(clipboard.New()),
		WithColorScheme(win.ColorScheme()),
	}
	engineOpts = append(engineOpts, cfg.EngineOptions...)
	engineOpts = append(engineOpts,
		WithViewport(w, h),
		WithScaleFactor(scale),
		func(o *Options) {
			o.ClearColor = cfg.ClearColor
			if o.Fonts == nil {
				o.Fonts = NewSystemFontRegistry()
			}
		},
	)

	eng := New(driver, engineOpts...)
	defer func() {
		eng.Close()
		err = errors.Join(err, eng.Err())
	}()
	if eng.Err() != nil {
		return nil
	}

	eng.SetWaker(win.Wake)
	mount(eng)
	return win.Run(platform.Handler{
		OnInput: func(raw event.RawInput) {
			eng.HandleInput(raw)
			eng.RequestFrame()
		},
		OnResize: eng.Resize,
		OnFrame: func() {
			eng.StepFrame()
			if eng.Err() != nil {
				win.Close()
				return
			}
			win.SetCursor(eng.HoveredCursor())
		},
	})
}
