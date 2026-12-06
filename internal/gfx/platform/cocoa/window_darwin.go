//go:build darwin

package cocoa

import (
	"errors"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

type Window struct {
	app            appkit.Application
	native         appkit.Window
	view           appkit.View
	layer          mtl.Layer
	wakeEvent      appkit.Event
	handler        contract.Handler
	cursor         style.CursorShape
	batch          wakeBatch
	closed         atomic.Bool
	running        bool
	cursorSet      bool
	imeRect        geom.Rect
	imeActive      bool
	imeRectSet     bool
	markedLen      uint64
	markedSelected appkit.Range
	inKeyDown      bool
	imeHandledKey  bool
	keyDownMod     key.Mod
	keyDownRepeat  bool
}

var (
	_ contract.Window    = (*Window)(nil)
	_ contract.IMETarget = (*Window)(nil)
)

func OpenWindow(opts contract.WindowOptions) (contract.Window, error) {
	if err := initialize(); err != nil {
		return nil, err
	}

	defer foundation.LockThreadWithPool()()
	if !foundation.IsMainThread() {
		return nil, errors.New("cocoa: OpenWindow requires the main thread")
	}

	defaults := contract.DefaultWindowOptions()
	if opts == (contract.WindowOptions{}) {
		opts = defaults
	}
	if opts.Title == "" {
		opts.Title = defaults.Title
	}
	if opts.Width <= 0 {
		opts.Width = defaults.Width
	}
	if opts.Height <= 0 {
		opts.Height = defaults.Height
	}

	w := &Window{app: appkit.SharedApplication()}
	w.app.SetActivationPolicy(appkit.ActivationPolicyRegular)
	frame := foundation.Rect{
		Size: foundation.Size{
			Width:  float64(opts.Width),
			Height: float64(opts.Height),
		},
	}

	mask := appkit.WindowStyleBorderless
	if !opts.Frameless {
		mask = appkit.WindowStyleTitled | appkit.WindowStyleClosable | appkit.WindowStyleMiniaturizable
	}
	if opts.Resizable {
		mask |= appkit.WindowStyleResizable
	}

	w.native = appkit.NewWindow(frame, mask, appkit.BackingStoreBuffered)
	if w.native.IsNil() {
		return nil, errors.New("cocoa: cannot create NSWindow")
	}

	w.native.SetReleasedWhenClosed(false)
	w.view = appkit.NewView(viewClass, frame)
	w.layer = mtl.NewLayer()
	if w.view.IsNil() || w.layer.IsNil() {
		w.view.Release()
		w.native.Release()
		return nil, errors.New("cocoa: cannot create Metal view")
	}
	w.wakeEvent = appkit.NewApplicationDefinedEvent(foundation.Point{})
	if !w.wakeEvent.IsNil() {
		foundation.Retain(w.wakeEvent.ID())
	}

	windows[w.view.ID()] = w
	w.view.SetWantsLayer(true)
	w.view.SetLayer(w.layer)
	w.native.SetContentView(w.view)
	w.native.SetDelegate(w.view)
	w.native.MakeFirstResponder(w.view)
	w.native.SetContentMinSize(foundation.Size{
		Width:  float64(opts.MinWidth),
		Height: float64(opts.MinHeight),
	})
	w.native.SetAcceptsMouseMovedEvents(true)
	w.addTrackingArea()
	w.SetTitle(opts.Title)
	w.native.Center()
	w.resize()
	installMenu(w.app, w.native, opts.Title)
	return w, nil
}

func (w *Window) SurfaceHandle() uintptr {
	return w.layer.Ptr()
}

func (w *Window) Size() (float32, float32, float32) {
	b := w.view.Bounds()
	return float32(b.Size.Width),
		float32(b.Size.Height),
		float32(w.native.BackingScaleFactor())
}

func (w *Window) resize() {
	width, height, scale := w.Size()
	w.layer.SetContentsScale(float64(scale))
	w.layer.SetDrawableSize(foundation.Size{
		Width:  backingPixels(float64(width), float64(scale)),
		Height: backingPixels(float64(height), float64(scale)),
	})
	if w.handler.OnResize != nil {
		w.handler.OnResize(width, height, scale)
	}
}

func (w *Window) SetTitle(s string) {
	w.native.SetTitle(s)
}

func (w *Window) SetIMECaretRect(rect geom.Rect, active bool) {
	if w.imeRectSet && w.imeActive == active && (!active || w.imeRect == rect) {
		return
	}
	wasActive := w.imeActive
	w.imeRect = rect
	w.imeActive = active
	w.imeRectSet = true
	if w.view.IsNil() || w.native.IsNil() || !foundation.IsMainThread() {
		if !active {
			w.markedLen = 0
			w.markedSelected = appkit.Range{}
		}
		return
	}
	if !active && (wasActive || w.markedLen > 0) {
		w.markedLen = 0
		w.markedSelected = appkit.Range{}
		w.view.InputContext().DiscardMarkedText()
		return
	}
	if active && w.markedLen > 0 {
		w.view.InputContext().InvalidateCharacterCoordinates()
	}
}

func (w *Window) ColorScheme() event.ColorScheme {
	return appearance(w.view.AppearanceName())
}

func (w *Window) input(raw internalevent.RawInput) {
	if w.handler.OnInput != nil {
		w.handler.OnInput(raw)
	}
}

func (w *Window) Wake() {
	if w.closed.Load() || !w.batch.request() {
		return
	}
	defer foundation.LockThreadWithPool()()
	if !w.wakeEvent.IsNil() {
		w.app.PostEvent(w.wakeEvent, false)
		return
	}
	wakeEvent := appkit.NewApplicationDefinedEvent(foundation.Point{})
	w.app.PostEvent(wakeEvent, false)
}

func (w *Window) Close() {
	if w.closed.Swap(true) {
		return
	}
	w.native.Close()
	if !w.running {
		w.dispose()
	}
}

func (w *Window) dispose() {
	delete(windows, w.view.ID())
	w.native.SetDelegate(appkit.View{})
	w.native.Release()
	w.view.Release()
	if !w.wakeEvent.IsNil() {
		foundation.Release(w.wakeEvent.ID())
		w.wakeEvent = appkit.Event{}
	}
	w.native = appkit.Window{}
	w.view = appkit.View{}
	w.layer = mtl.Layer{}
}

func (w *Window) Run(h contract.Handler) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if w.closed.Load() || w.running {
		return errors.New("cocoa: window is closed or running")
	}
	if !foundation.IsMainThread() {
		return errors.New("cocoa: Run requires the main thread")
	}
	w.running = true
	w.handler = h
	defer w.dispose()
	func() {
		defer foundation.NewAutoreleasePool().Drain()
		w.app.FinishLaunching()
		w.native.MakeKeyAndOrderFront()
		w.app.ActivateIgnoringOtherApps(true)
		w.resize()
	}()
	w.Wake()
	for !w.closed.Load() {
		w.iteration()
	}
	return nil
}

func (w *Window) iteration() {
	defer foundation.NewAutoreleasePool().Drain()
	past := foundation.DistantPast()
	until := past
	sleeping := w.batch.beginSleep()
	if sleeping {
		until = foundation.DistantFuture()
	}
	hadEvent := false
	for !w.closed.Load() {
		nativeEvent := w.app.NextEvent(until)
		if sleeping {
			w.batch.endSleep()
			sleeping = false
		}
		if nativeEvent.IsNil() {
			break
		}
		hadEvent = true
		w.app.SendEvent(nativeEvent)
		until = past
	}
	if sleeping {
		w.batch.endSleep()
	}
	if w.closed.Load() {
		return
	}
	if hadEvent {
		w.app.UpdateWindows()
	}
	w.batch.consume()
	if w.handler.OnFrame != nil {
		start := time.Now()
		w.handler.OnFrame()
		if w.batch.pending.Load() {
			time.Sleep(time.Until(start.Add(time.Second / 120)))
		}
	}
}
