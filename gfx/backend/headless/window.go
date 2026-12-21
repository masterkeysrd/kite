package headless

import (
	"slices"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

type native struct{ *Window }

func (a *desktop) enqueue(job func()) {
	if a.cfg.Driver.app != nil {
		job = a.loops.wrap("platform command", job)
	}
	a.mu.Lock()
	a.jobs = append(a.jobs, job)
	a.mu.Unlock()
	a.Wake()
}
func (a *desktop) drain() {
	a.mu.Lock()
	jobs := a.jobs
	a.jobs = nil
	a.mu.Unlock()
	for _, job := range jobs {
		job()
	}
}
func (w *native) Facts() platform.Facts {
	width, height, scale := w.Size()
	pos, known := w.Position()
	caps := w.Capabilities()

	return platform.Facts{
		ID:            w.id,
		Width:         width,
		Height:        height,
		Scale:         scale,
		Position:      pos,
		PositionKnown: known,
		Caps:          caps,
		Theme:         w.Theme(),
		Visible:       w.Visible(),
		Display:       fakeDisplay,
		DisplayKnown:  caps.Has(backend.CapDisplay),
		AppMenu:       caps.Has(backend.CapAppMenu),
	}
}
func (w *native) NativeSurface() handle.Surface              { return nil }
func (w *native) Ticks() platform.TickSource                 { return &w.ticks }
func (w *native) Present(f platform.Frame, done func(error)) { done(f.Present()) }
func (w *native) Sync(done func())                           { w.enqueue(done) }
func (w *native) PublishCaps(caps backend.Caps, done func()) {
	w.enqueue(func() {
		w.caps.Store(uint64(caps))
		w.appMenuHost.Store(caps.Has(backend.CapAppMenu))
		done()
	})
}
func (w *native) Show(done func()) {
	w.enqueue(func() {
		w.show()
		done()
	})
}
func (w *native) Hide(done func()) {
	w.enqueue(func() {
		w.mu.Lock()
		w.visible = false
		w.mu.Unlock()
		w.emit(&backend.RawVisibilityEvent{})
		done()
	})
}
func (w *Window) stop() {
	if !w.closed.Swap(true) {
		w.ticks.Stop()
		w.app.cancelOutbound(w)
		if w.app.cfg.Driver.app != nil {
			w.app.mu.Lock()
			w.app.closed = append(w.app.closed, w)
			w.app.mu.Unlock()
		}
	}
}
func (w *native) Close(done func()) { w.enqueue(func() { w.stop(); done() }) }
func (w *native) ShowAnchored(a platform.Anchor, done func()) {
	w.enqueue(func() {
		if a.Known {
			w.mu.Lock()
			w.anchors++
			w.anchor, w.hasAnchor = a.Rect, true
			w.mu.Unlock()
		}
		w.show()
		done()
	})
}
func (w *native) MapPoint(p geom.Point, done func(geom.Point, bool)) {
	w.enqueue(func() {
		pos, _ := w.Position()
		p.X += pos.X
		p.Y += pos.Y
		done(p, w.Capabilities().Has(backend.CapScreenCoords))
	})
}
func (w *native) ShowAtScreen(p geom.Point, done func(bool)) {
	w.enqueue(func() {
		ok := w.Capabilities().Has(backend.CapScreenCoords)
		if ok {
			w.Window.SetPosition(p.X, p.Y)
			w.show()
		}
		done(ok)
	})
}
func (w *native) SetPosition(x, y float32) { w.enqueue(func() { w.Window.SetPosition(x, y) }) }
func (w *native) SetContentSize(x, y float32) {
	w.enqueue(func() { w.Window.SetContentSize(x, y) })
}
func (w *native) SetSizeLimits(x, y, a, b float32) {
	w.enqueue(func() { w.Window.SetSizeLimits(x, y, a, b) })
}

// SetIMECaretRect records the candidate anchor on the polling thread.
func (w *native) SetIMECaretRect(c backend.IMECaret) {
	w.enqueue(func() {
		if !w.closed.Load() && w.Capabilities().Has(backend.CapIME) {
			w.mu.Lock()
			w.caret = c
			w.mu.Unlock()
		}
	})
}

// IMECaret returns the last candidate anchor from any goroutine.
func (w *Window) IMECaret() backend.IMECaret {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.caret
}

func (w *native) SetCanvasColor(backend.Color)              {}
func (w *native) SetCursor(backend.Cursor)                  {}
func (w *native) SetColorSchemePreference(theme.Preference) {}
func (w *native) SetControlRegions([]backend.ControlRegion) {}
func (w *native) StartResize(backend.ResizeEdge)            {}
func (w *native) SetBackdrop(b theme.Backdrop, done func(bool)) {
	w.enqueue(func() {
		done(b != theme.BackdropOpaque && w.Capabilities().Has(backend.CapBackdrop))
	})
}
func (w *native) SetTransparency(t float32, done func(bool)) {
	w.enqueue(func() {
		ok := w.Capabilities().Has(backend.CapOpacity)
		if ok {
			w.mu.Lock()
			w.transparency = t
			w.mu.Unlock()
		}
		done(ok)
	})
}
func (w *native) SetTitleBarStyle(_ backend.TitleBarStyle, done func(bool)) {
	w.enqueue(func() { done(w.Capabilities().Has(backend.CapTitleBar)) })
}
func (w *native) ShowWindowMenu(_ geom.Point, done func(bool)) {
	w.enqueue(func() { done(w.Capabilities().Has(backend.CapWindowMenu)) })
}
func (w *native) Display(action platform.Action, done func(bool)) {
	switch action {
	case platform.Maximize:
		w.Maximize(done)
	case platform.Minimize:
		w.Minimize(done)
	case platform.Restore:
		w.Restore(done)
	case platform.EnterFullscreen, platform.LeaveFullscreen:
		w.SetFullscreen(action == platform.EnterFullscreen, done)
	default:
		w.enqueue(func() { done(false) })
	}
}
func (w *native) Do(action platform.Action) {
	w.enqueue(func() {
		switch action {
		case platform.Center:
			w.Center()
		case platform.Pin, platform.Unpin:
			w.mu.Lock()
			w.pinned = action == platform.Pin
			w.mu.Unlock()
		case platform.AllowResize, platform.PreventResize:
			w.SetResizable(action == platform.AllowResize)
		case platform.Float, platform.Unfloat:
			w.SetAlwaysOnTop(action == platform.Float)
		case platform.Focus:
			w.Focus()
		case platform.Attention:
			w.RequestAttention()
		}
	})
}

// NativeMenu is the native selection pending on a simulated window.
type NativeMenu struct {
	// Data is the menu model at opening time.
	Data menu.Menu
	// Origin is the requested client point.
	Origin geom.Point
	done   func(bool)
}

// ContextMenu returns the outstanding native menu from any goroutine.
func (w *Window) ContextMenu() *NativeMenu { w.mu.Lock(); defer w.mu.Unlock(); return w.native }

// Select queues a simulated selection, reporting stale menu sessions to done on the pump.
func (w *Window) Select(n *NativeMenu, action func(), done func(bool)) {
	w.enqueue(func() {
		if n != nil {
			w.mu.Lock()
			if w.native != n {
				w.mu.Unlock()
				done(false)

				return
			}
			w.native = nil
			w.mu.Unlock()
		}
		if action != nil {
			action()
		}
		if n != nil {
			n.done(true)
		}
		done(true)
	})
}

// ParentID returns the native parent, or zero for independent surfaces.
func (w *Window) ParentID() backend.WindowID {
	if w.opts.Parent == nil {
		return 0
	}

	return w.opts.Parent.ID()
}

// NextFrame returns a signal closed after the next GPURecord draw. Tests can
// wait on it even when the simulated OS is holding the app thread.
func (w *Window) NextFrame() <-chan struct{} {
	w.framesMu.Lock()
	defer w.framesMu.Unlock()
	if w.nextFrame == nil {
		w.nextFrame = make(chan struct{})
	}

	return w.nextFrame
}

// HoldPump simulates a modal OS callback. The returned channel closes on
// entry; close release on the test goroutine to allow polling to resume.
func (d Driver) HoldPump(release <-chan struct{}) <-chan struct{} {
	entered := make(chan struct{})
	d.app.enqueue(func() {
		close(entered)
		<-release
	})

	return entered
}

// LastList returns the latest immutable GPURecord copy from any goroutine,
// or nil before the first draw or when Config.KeepLast is false.
func (w *Window) LastList() *backend.DisplayList {
	w.framesMu.Lock()
	defer w.framesMu.Unlock()
	if w.frames == nil {
		return nil
	}
	l, _ := w.frames.LastList()

	return l
}

// Inject posts an OS event to the window inbox from any goroutine.
func (w *Window) Inject(raw backend.RawEvent) { w.emit(raw) }

// SetCaps publishes changed features before notifying the document loop.
func (w *Window) SetCaps(c backend.Caps) {
	w.caps.Store(uint64(c))
	w.appMenuHost.Store(c.Has(backend.CapAppMenu))
	w.emit(&backend.RawCapsChangeEvent{Caps: w.Capabilities()})
}

// Composition sends one IME transition to a window owned by this driver.
func (d Driver) Composition(w *Window, raw backend.RawCompositionEvent) {
	if w != nil && w.app == d.app {
		raw.Clauses = slices.Clone(raw.Clauses)
		w.Inject(&raw)
	}
}

// Inject posts an application event, including display loss, for the next poll.
func (d Driver) Inject(raw backend.RawEvent) {
	a := d.app
	a.enqueue(func() {
		a.loops.mu.Lock()
		pump := a.loops.tasks["app pump"]
		a.loops.mu.Unlock()
		pump.Busy()
		a.events = append(a.events, raw)
	})
}

// Tick offers one refresh to every interested surface without changing time.
func (d Driver) Tick() {
	d.app.mu.Lock()
	windows := d.app.windows
	d.app.mu.Unlock()

	for _, w := range windows {
		w.ticks.Fire()
	}
}

// Now returns the configured clock sample from any goroutine.
func (d Driver) Now() time.Time {
	a := d.app
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.now.IsZero() {
		return time.Now()
	}

	return a.now
}

// Advance moves a manual clock forward without generating a display refresh.
func (d Driver) Advance(delta time.Duration) {
	a := d.app
	a.mu.Lock()
	if delta > 0 && !a.now.IsZero() {
		a.now = a.now.Add(delta)
	}
	a.mu.Unlock()
	a.Wake()
}
