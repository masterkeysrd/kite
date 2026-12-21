package gfxtest

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	internalclip "github.com/masterkeysrd/kite/internal/clipboard"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

// Frames observes presented frames in a stepped environment.
type Frames interface {
	// Record runs on the renderer goroutine. The read-only list and its data
	// are valid only during Record; copy to keep. StepFrame waits for Record
	// and reports errors on the test goroutine.
	Record(*backend.DisplayList) error
}

type document = runtime.Window

// Window is driven exclusively by the test goroutine, including DOM access.
type Window struct {
	application SteppedApp
	*document
	// Driver controls the clock, display ticks and simulated window.
	Driver    headless.Driver
	tb        testing.TB
	be        *headless.Backend
	target    backend.Window
	closeOnce sync.Once
	memory    *clipboard.Memory
	failure   chan error
}

// Clipboard returns the memory clipboard installed for this window, or nil
// when the test supplied its own provider or disabled the default.
func (w *Window) Clipboard() *clipboard.Memory { return w.memory }

// SteppedApp runs application events on the test goroutine.
type SteppedApp struct {
	listeners
	// TrayHandle is the tray configured by WindowConfig, if any.
	TrayHandle *gfx.TrayHandle
}

type listeners interface{ internaldom.ListenerStorage }

var _ event.EventTarget = (*SteppedApp)(nil)

func (a *SteppedApp) DispatchEvent(ev event.Event) bool {
	return internaldom.DispatchLocal(internaldom.DispatchState{}, ev, a)
}

// RegisterTray returns a handle for t and dispatches traychange on the test goroutine.
func (a *SteppedApp) RegisterTray(t gfx.Tray) *gfx.TrayHandle {
	if t == nil {
		return nil
	}

	h := gfx.NewHeadlessTray(t)
	ev := event.New(event.EventTrayChange, event.Init{})
	internaldom.FireLocal(internaldom.DispatchState{}, ev, a)

	return h
}

// SteppedApplication returns the application target for the test document.
func (w *Window) SteppedApplication() event.EventTarget { return &w.application }

var _ gfx.Window = (*Window)(nil)
var _ backend.Inbox = (*windowInbox)(nil)

type windowInbox struct {
	failure chan error
	eng     *runtime.Window
}

// Post queues input for the test goroutine without blocking the renderer.
// The stepped loop consumes frame tokens directly through BeginFrame.
func (in *windowInbox) Post(raw backend.RawEvent) {
	var failure error
	switch err := raw.(type) {
	case *backend.WindowError:
		failure = err
	case *backend.BackendError:
		failure = err
	case *backend.RawBeginFrameEvent, *backend.RawVisibilityEvent:
		// Stepped visibility is owned by the harness, not native presentation.
		return
	default:
		in.eng.PostMacro(func() {
			runtime.DispatchWindow(in.eng, raw)
		})

		return
	}
	select {
	case in.failure <- failure:
	default:
	}
}

// Body returns the root element on the test goroutine.
func (w *Window) Body() dom.Element { return w.Document().Body() }

// Capabilities reads the simulated window capabilities from any goroutine.
func (w *Window) Capabilities() backend.Caps { return w.target.Capabilities() }

// NewWindow creates a manually stepped document on the test goroutine.
func NewWindow(tb testing.TB, cfg WindowConfig) *Window {
	tb.Helper()
	if cfg.Width <= 0 {
		cfg.Width = 800
	}
	if cfg.Height <= 0 {
		cfg.Height = 600
	}
	if cfg.ScaleFactor <= 0 {
		cfg.ScaleFactor = 1
	}
	d := headless.NewDriver(headless.DriverConfig{ManualTicks: true, Start: cfg.Start})
	desktop := headless.Config{
		Driver:      d,
		GPU:         headless.GPURecord,
		ScaleFactor: cfg.ScaleFactor,
		Traits:      cfg.Traits,
		Caps:        cfg.Caps,
	}
	if frames := cfg.Frames; frames != nil {
		desktop.OnFrame = func(_ *headless.Window, list *backend.DisplayList) error {
			return frames.Record(list)
		}
	}

	b := headless.New(desktop)
	if err := b.Start(backend.StartOptions{}); err != nil {
		tb.Fatal(err)
	}
	var supported atomic.Bool
	supported.Store(b.SupportsTray())
	var memory *clipboard.Memory
	if !cfg.NoClipboard {
		memory = installClipboard(&cfg.Clipboard)
	}
	services := runtime.NewPlatformServices(cfg.Clipboard, cfg.Traits, &supported)
	services.SetClipboardPolicy(internalclip.Policy{Strict: cfg.App.StrictClipboard})
	eng := runtime.NewForHandle(runtime.Options{
		Width: cfg.Width, Height: cfg.Height, ScaleFactor: cfg.ScaleFactor,
		Fonts: cfg.App.Fonts, ColorScheme: cfg.ColorScheme,
		Platform: services,
		Theme:    cfg.Theme, ColorSchemePreference: cfg.ColorSchemePreference,
		Backdrop: cfg.Backdrop, BackdropActive: cfg.BackdropActive, AppMenu: cfg.AppMenu.Clone(),
		Hidden: cfg.Hidden,
	})
	runtime.SetFrameClock(eng, d)
	in := &windowInbox{failure: make(chan error, 1), eng: eng}
	target, err := b.CreateWindow(backend.WindowOptions{Width: cfg.Width, Height: cfg.Height}, in)
	if err != nil {
		eng.Close()
		_ = b.Close()
		tb.Fatal(err)
	}
	eng.SetCaps(target.Capabilities())
	runtime.BindWindow(eng, target)
	runtime.BindOutboundDrag(eng, target)
	runtime.BindAccessibility(eng, target)
	runtime.OnReady(eng, target.Show)
	w := &Window{
		document: eng,
		memory:   memory,
		Driver:   d,
		tb:       tb,
		be:       b,
		target:   target,
		failure:  in.failure,
	}
	runtime.BindSteppedHost(eng, w, w.SteppedApplication())
	w.application.listeners = new(internaldom.Target)
	w.application.TrayHandle = w.application.RegisterTray(cfg.Tray)
	tb.Cleanup(w.Close)

	return w
}

// Flush requests a frame and completes one turn on the test goroutine.
func (w *Window) Flush() {
	w.RequestFrame()
	w.StepFrame()
}

// StepFrame delivers a display tick and waits for any resulting presentation
// on the test goroutine. It reports whether a document turn ran.
func (w *Window) StepFrame() bool {
	if w.IsClosed() {
		return false
	}
	w.be.PollEvents(time.Time{}, nil)
	w.Driver.Tick()
	ran := w.document.StepFrame()
	w.be.PollEvents(time.Time{}, nil)
	if err := w.Driver.Settle(); err != nil {
		w.tb.Fatal(err)
	}
	select {
	case err := <-w.failure:
		w.tb.Fatal(err)
	default:
	}

	return ran
}

// Close releases the document and renderer once on the test goroutine.
func (w *Window) Close() {
	w.closeOnce.Do(func() {
		w.document.Close()
		w.target.Close()
		deadline := time.Now().Add(idleTimeout)
		for !w.be.WindowsClosed() && time.Now().Before(deadline) {
			w.be.PollEvents(deadline, nil)
		}
		if !w.be.WindowsClosed() {
			w.tb.Error("headless: window close timed out")
		}
		if err := w.be.Close(); err != nil {
			w.tb.Error(err)
		}
	})
}
