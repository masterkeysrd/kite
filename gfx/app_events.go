package gfx

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

const idleWait = 24 * time.Hour

type mainRunner func(fn func())

func runInline(fn func()) { fn() }

var _ backend.Inbox = (*engine.Loop[backend.RawEvent])(nil)
var _ runtime.WindowTarget = (*windowEvents)(nil)

// eventPoller is the part of a backend the app loop drives.
type eventPoller interface {
	// PollEvents pumps the app thread and appends only app events.
	PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent
	// Wake interrupts polling without blocking the calling goroutine.
	Wake()
	// WindowsClosed reports completed native teardown on the app thread.
	WindowsClosed() bool
}

// loop runs the app's event loop on the calling thread until Quit: wait for
// the OS, which posts every window's events to its host loop, handle the app
// events it returns, and run the work the windows scheduled for this thread.
func (a *App) loop(p eventPoller) {
	a.pAppMu.Lock()
	a.poller = p
	a.pAppMu.Unlock()
	defer func() {
		a.pAppMu.Lock()
		a.poller = nil
		a.pAppMu.Unlock()
	}()
	a.callbacks.start()
	var evs []backend.RawEvent
	for {
		a.polling.Store(true)
		if a.observer != nil {
			a.observer.Pump.Rest(func() bool { return !a.hasScheduled() })
		}
		evs = p.PollEvents(a.deadline(), evs[:0])
		if a.observer != nil {
			a.observer.Pump.Busy()
			a.observer.Pump.Task("dispatch app events and scheduled actions")
		}
		a.polling.Store(false)
		a.handleAppEvents(evs)
		clear(evs)
		a.runScheduled()
		a.advance()
		if a.life.phase == closingWindows && a.active.Load() == 0 &&
			!a.hasScheduled() && p.WindowsClosed() {
			return
		}
	}
}

// afterNextPoll queues fn to run on the loop thread right after the next
// PollEvents returns, so the platform's answer to what the caller just asked
// of it is part of the state fn reads. It must be called on the loop thread.
func (a *App) afterNextPoll(fn func()) {
	a.schedMu.Lock()
	a.afterPoll = append(a.afterPoll, fn)
	a.schedMu.Unlock()
}

// deadline is when PollEvents should return if nothing else wakes it: now when
// scheduled work is pending, and a long idle wait otherwise. Frames are not
// the loop's business: each window's host loop paces its own.
func (a *App) deadline() time.Time {
	l := &a.life
	if a.quit.Load() || a.hasScheduled() ||
		l.phase < stopping && (l.forced || l.ctx != nil && l.ctx.Err() != nil) {
		return time.Time{}
	}
	if l.vote != nil {
		return l.vote.until
	}
	return time.Now().Add(idleWait)
}

// handleAppEvents handles the events that belong to no window.
func (a *App) handleAppEvents(evs []backend.RawEvent) {
	for _, ev := range evs {
		switch r := ev.(type) {
		case *backend.RawTraySupportEvent:
			if a.traySupported.Swap(r.Supported) != r.Supported {
				a.callbacks.post(func() { a.emit(event.EventTrayChange) })
			}
		case *backend.BackendError:
			a.setErr(r)
			a.forceStop()
		case *backend.RawDisplayLostEvent:
			a.setErr(&backend.BackendError{Err: errDisplayLost})
			a.life.forced = true
			a.quit.Store(true)
		case *backend.RawQuitRequestEvent:
			a.quit.Store(true)
		}
	}
}

// schedule queues fn to run on the loop thread, where the native windows live.
// It wakes a waiting PollEvents only when the queue was empty and the loop is
// waiting. It is safe from any goroutine.
func (a *App) schedule(fn func()) {
	a.schedMu.Lock()
	first := len(a.scheduled) == 0
	a.scheduled = append(a.scheduled, fn)
	if a.observer != nil {
		a.observer.Pump.Busy()
	}
	a.schedMu.Unlock()
	if first && a.polling.Load() {
		a.wake()
	}
}

func (a *App) hasScheduled() bool {
	a.schedMu.Lock()
	defer a.schedMu.Unlock()
	return len(a.scheduled) > 0 || len(a.afterPoll) > 0
}

// runScheduled snapshots both queues before any action can add more work.
func (a *App) runScheduled() {
	a.schedMu.Lock()
	after, batch := a.afterPoll, a.scheduled
	a.afterPoll, a.scheduled = nil, nil
	a.schedMu.Unlock()
	for _, fn := range after {
		fn()
	}
	for _, fn := range batch {
		fn()
	}
}

func (a *App) wake() {
	a.pAppMu.Lock()
	p := a.poller
	a.pAppMu.Unlock()
	if p != nil {
		p.Wake()
	}
}

// trackWindow records a top-level window or panel the app opened.
func (a *App) trackWindow(id backend.WindowID) {
	a.evMu.Lock()
	if a.openWins == nil {
		a.openWins = make(map[backend.WindowID]struct{})
	}
	a.openWins[id] = struct{}{}
	a.evMu.Unlock()
}

// windowClosed quits the app when window id was the last open window and no
// tray keeps the app alive.
func (a *App) windowClosed(id backend.WindowID) {
	a.evMu.Lock()
	_, tracked := a.openWins[id]
	delete(a.openWins, id)
	last := tracked && len(a.openWins) == 0 && a.trayCount == 0
	a.evMu.Unlock()
	if a.life.vote != nil {
		delete(a.life.vote.waiting, id)
	}
	if last {
		a.life.lastClosed = true
	}
}

// windowEvents binds a native window to one document-loop session.
type windowEvents struct {
	// Native and document bindings.
	app     *App
	s       *surface
	eng     *runtime.Window
	win     backend.Window
	id      backend.WindowID
	onClose func() bool
	main    mainRunner

	// Session lifetime and synchronized input delivery.
	ctx     context.Context
	cancel  context.CancelFunc
	stop    sync.Once
	inputMu sync.Mutex
	input   backend.Inbox

	// Last frame state sent to the backend.
	lastIMERect   geom.Rect
	lastIMEActive bool
	lastCursor    backend.Cursor
}

var _ backend.Inbox = (*windowEvents)(nil)

// Post forwards native events from any goroutine until this binding ends.
func (d *windowEvents) Post(raw backend.RawEvent) {
	if err, ok := raw.(*backend.BackendError); ok {
		d.app.reportFailure(nil, err)
		return
	}
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	if d.input != nil {
		d.input.Post(raw)
	}
}

func (d *windowEvents) disconnect() {
	d.inputMu.Lock()
	d.input = nil
	d.inputMu.Unlock()
}

func (d *windowEvents) handle(raw backend.RawEvent) {
	if d.app != nil && d.s != nil {
		d.observePopupInput(raw)
		if p := d.s.popup; p != nil && p.menu != nil {
			switch raw.(type) {
			case *backend.WindowError, *backend.RawCapsChangeEvent:
			default:
				p.menu.Handle(raw)
				return
			}
		}
	}
	switch r := raw.(type) {
	case *backend.WindowError:
		d.app.reportFailure(d.s.ownerWindow(), r)
		d.closeWindow()
		return
	case *backend.RawCloseRequestEvent:
		d.request()
		return
	case *backend.RawFocusEvent:
		d.s.focused.Store(r.Focused)
		if r.Focused {
			if w := d.s.window; w != nil && d.app != nil && !w.destroyed.Load() {
				d.app.focused.Store(w)
				w.publishMenu()
			}

			break
		}
		if p := d.s.panel; p != nil {
			p.blur()
		}
		if w := d.s.window; w != nil && d.app != nil {
			d.app.focused.CompareAndSwap(w, nil)
		}
	}
	d.syncShell(runtime.DispatchWindow(d.eng, raw))
}

func (d *windowEvents) syncShell(update runtime.WindowUpdate) {
	switch {
	case update.Frame != nil:
		d.s.applyFrame(update)
	case update.CapsChanged:
		d.s.syncAppMenu()
	case update.Focus != runtime.FocusUnchanged:
		focused := update.Focus == runtime.FocusGained
		d.eng.CloseContextMenu()
		d.s.menus().WindowFocusChanged(focused)
		d.refreshState()
	case update.Resize:
		d.refreshState()
	}
}

// refreshState reads the frame state from the native window on the app thread
// and reports the state change on the host loop.
func (d *windowEvents) refreshState() {
	d.main(func() {
		d.s.refreshFrame()
		d.s.notifyHost()
	})
}

func (d *windowEvents) request() {
	if d.onClose == nil || d.onClose() {
		d.closeWindow()
	}
}

func (d *windowEvents) closeWindow() {
	if d.ctx == nil {
		d.eng.Close()
		return
	}
	d.stop.Do(func() {
		runtime.Loop(d.eng).BeginShutdown()
		d.disconnect()
		d.cancel()
	})
}

func (d *windowEvents) stopped() {
	if o := d.app.observer; o != nil {
		runtime.Loop(d.eng).ObserveActivity(nil)
		defer o.Stopped(d.id)
	}
	for _, p := range slices.Backward(d.s.overlays) {
		p.hideOverlay()
		p.app.schedule(p.forget)
	}
	if d.ctx == nil {
		runtime.NotifyClose(d.eng)
	}
	d.disconnect()
	d.app.detachEngine(d.eng)
	if d.ctx != nil && d.s.destroyed.Load() {
		d.eng.Close()
	}
	d.s.menus().CleanupThen(d.scheduleClose)
}

func (d *windowEvents) scheduleClose() {
	d.main(func() { d.app.closePopupChildren(d) })
}

func (d *windowEvents) closeNative() {
	d.win.Close()
	d.app.windowClosed(d.id)
	if d.ctx == nil {
		return
	}
	a := d.app
	a.hosts = slices.DeleteFunc(a.hosts, func(other *windowEvents) bool {
		return other == d
	})
	d.releaseSession()
	a.active.Add(-1)
}

func (d *windowEvents) releaseSession() {
	w := d.s
	if w.window != nil {
		d.app.focused.CompareAndSwap(w.window, nil)
		w.window.showPending.Store(false)
	}
	w.focused.Store(false)
	w.popups.Store(nil)
	w.mu.Lock()
	w.session, w.win = nil, nil
	w.mu.Unlock()
	if w.destroyed.Load() {
		w.host.Close()
	}
}

func (d *windowEvents) frame() {
	eng := d.eng
	if w := d.s.window; w != nil && runtime.Ready(eng) && w.showPending.Swap(false) {
		d.win.Show()
	}
	if p := d.s.panel; p != nil && p.pendingShow && runtime.Ready(eng) {
		p.mapWindow()
	}
	d.s.checkAppMenuSlot()
	if cursor := eng.HoveredCursor(); cursor != d.lastCursor {
		d.lastCursor = cursor
		d.main(func() {
			d.win.SetCursor(cursor)
		})
	}
}

// MapPoint asks the backend for screen coordinates without blocking the host.
func (d *windowEvents) MapPoint(p geom.Point, done func(geom.Point, bool)) {
	d.win.MapPoint(p, done)
}

// SetCanvasColor matches exposed native pixels to the host canvas.
func (d *windowEvents) SetCanvasColor(c backend.Color) {
	d.win.SetCanvasColor(c)
}

// BeginFrame acquires the window's recording surface.
func (d *windowEvents) BeginFrame() backend.Surface {
	return d.win.BeginFrame()
}

// EndFrame submits the recording and publishes the matching IME caret.
func (d *windowEvents) EndFrame() (backend.FrameOutcome, error) {
	outcome, err := d.win.EndFrame()
	if err != nil || outcome == backend.FrameDiscarded {
		return outcome, err
	}
	if d.eng.Caps().Has(backend.CapIME) {
		rect, active := d.eng.IMECaretRect()
		if active != d.lastIMEActive || (active && rect != d.lastIMERect) {
			d.lastIMERect, d.lastIMEActive = rect, active
			d.win.SetIMECaretRect(backend.IMECaret{Rect: rect, Active: active})
		}
	} else {
		d.lastIMEActive = false
	}
	return outcome, nil
}
