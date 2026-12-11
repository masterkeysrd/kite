package gfx

import (
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
)

const (
	framePeriod = time.Second / 120
	idleWait    = 24 * time.Hour
)

// eventPoller is the part of a backend the app loop drives.
type eventPoller interface {
	PollEvents(until time.Time, buf []backend.Event) []backend.Event
	Wake()
}

// windowRoute is how the loop reaches one window: its event handler and its
// frame step.
type windowRoute struct {
	id    backend.WindowID
	event func(backend.RawEvent)
	frame func() bool
}

// loop runs the app's event loop on the calling thread until Quit: wait for
// the OS, route the events to their windows, run the scheduled actions and
// step the frames.
func (a *App) loop(p eventPoller) {
	a.pAppMu.Lock()
	a.poller = p
	a.pAppMu.Unlock()
	defer func() {
		a.pAppMu.Lock()
		a.poller = nil
		a.pAppMu.Unlock()
	}()
	var evs []backend.Event
	a.wantFrame = true
	for !a.quit.Load() {
		a.polling.Store(true)
		until := a.deadline()
		evs = p.PollEvents(until, evs[:0])
		a.polling.Store(false)
		a.route(coalesceEvents(evs))
		a.runAfterPoll()
		a.runScheduled()
		a.stepFrames()
		a.runScheduled()
	}
}

// afterNextPoll queues fn to run on the loop thread right after the events of
// the next PollEvents are routed, so the platform's answer to what the caller
// just asked of it is part of the state fn reads. It must be called on the
// loop thread.
func (a *App) afterNextPoll(fn func()) {
	a.schedMu.Lock()
	a.afterPoll = append(a.afterPoll, fn)
	a.schedMu.Unlock()
}

func (a *App) runAfterPoll() {
	a.schedMu.Lock()
	batch := a.afterPoll
	a.afterPoll = nil
	a.schedMu.Unlock()
	for _, fn := range batch {
		fn()
	}
}

// deliverModal handles events immediately while an OS modal loop keeps
// PollEvents from returning, so the windows keep drawing.
func (a *App) deliverModal(evs []backend.Event) {
	a.route(coalesceEvents(evs))
	a.runScheduled()
	a.stepFrames()
}

// deadline is when PollEvents should return if nothing else wakes it: now
// when work is pending, the next frame while an engine still wants one, and a
// long idle wait otherwise.
func (a *App) deadline() time.Time {
	if a.quit.Load() || a.hasScheduled() {
		return time.Time{}
	}
	if a.wantFrame {
		return a.lastStep.Add(framePeriod)
	}
	return time.Now().Add(idleWait)
}

// route hands each event to its window by ID. Events of a window the app does
// not track, such as one that already closed, are dropped.
func (a *App) route(evs []backend.Event) {
	for _, ev := range evs {
		a.dispatch(ev)
	}
}

func (a *App) dispatch(ev backend.Event) {
	if ev.Window == 0 {
		switch r := ev.Raw.(type) {
		case *backend.RawTraySupportEvent:
			a.traySupported.Store(r.Supported)
		case *backend.RawQuitRequestEvent, *backend.RawDisplayLostEvent:
			a.Quit()
		}
		return
	}
	a.evMu.Lock()
	var fn func(backend.RawEvent)
	for _, r := range a.routes {
		if r.id == ev.Window {
			fn = r.event
			break
		}
	}
	a.evMu.Unlock()
	if fn != nil {
		fn(ev.Raw)
	}
}

// stepFrames steps every window's engine once and records whether any wants
// another frame right away.
func (a *App) stepFrames() {
	a.evMu.Lock()
	a.stepping = append(a.stepping[:0], a.routes...)
	a.evMu.Unlock()
	want := false
	for _, r := range a.stepping {
		if r.frame != nil && r.frame() {
			want = true
		}
	}
	clear(a.stepping)
	a.wantFrame = want
	a.lastStep = time.Now()
}

// schedule queues fn to run on the loop thread. It wakes a waiting
// PollEvents only when the queue was empty and the loop is waiting.
func (a *App) schedule(fn func()) {
	a.schedMu.Lock()
	first := len(a.scheduled) == 0
	a.scheduled = append(a.scheduled, fn)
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

// runScheduled runs the queued actions, including those they queue.
func (a *App) runScheduled() {
	for {
		a.schedMu.Lock()
		batch := a.scheduled
		a.scheduled = nil
		a.schedMu.Unlock()
		if len(batch) == 0 {
			return
		}
		for _, fn := range batch {
			fn()
		}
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

// handle makes route pass the events of window id to event and lets
// stepFrames call frame, which reports whether the window wants another frame
// right away.
func (a *App) handle(id backend.WindowID, event func(backend.RawEvent), frame func() bool) {
	a.evMu.Lock()
	defer a.evMu.Unlock()
	for _, r := range a.routes {
		if r.id == id {
			r.event, r.frame = event, frame
			return
		}
	}
	a.routes = append(a.routes, &windowRoute{id: id, event: event, frame: frame})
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

// windowClosed stops routing window id and quits the app when it was the last
// open window and no tray keeps the app alive.
func (a *App) windowClosed(id backend.WindowID) {
	a.forget(id)
	a.evMu.Lock()
	_, tracked := a.openWins[id]
	delete(a.openWins, id)
	last := tracked && len(a.openWins) == 0 && a.trayCount == 0
	a.evMu.Unlock()
	if last {
		a.schedule(a.Quit)
	}
}

// forget stops the app from routing the events of window id.
func (a *App) forget(id backend.WindowID) {
	a.evMu.Lock()
	defer a.evMu.Unlock()
	for i, r := range a.routes {
		if r.id == id {
			a.routes = append(a.routes[:i], a.routes[i+1:]...)
			return
		}
	}
}

// coalesceEvents merges consecutive resizes and pointer moves of one window,
// keeping the last. Events of different kinds are never reordered.
func coalesceEvents(evs []backend.Event) []backend.Event {
	out := evs[:0]
	for _, ev := range evs {
		if n := len(out); n > 0 && coalesces(out[n-1], ev) {
			out[n-1] = ev
			continue
		}
		out = append(out, ev)
	}
	clear(evs[len(out):])
	return out
}

func coalesces(prev, next backend.Event) bool {
	if prev.Window != next.Window {
		return false
	}
	switch p := prev.Raw.(type) {
	case *backend.RawResizeEvent:
		_, ok := next.Raw.(*backend.RawResizeEvent)
		return ok
	case *backend.RawMouseEvent:
		n, ok := next.Raw.(*backend.RawMouseEvent)
		return ok && p.Move && n.Move && !p.Up && !n.Up &&
			p.Button == n.Button && p.Mod == n.Mod &&
			p.DeltaX == 0 && p.DeltaY == 0 && n.DeltaX == 0 && n.DeltaY == 0
	}
	return false
}

// windowEvents turns the backend events of one window into engine calls.
type windowEvents struct {
	app     *App
	s       *surface
	eng     *Engine
	win     backend.Window
	onClose func() bool

	ime           backend.IMECaretSetter
	lastIMERect   geom.Rect
	lastIMEActive bool
}

func (d *windowEvents) handle(raw backend.RawEvent) {
	switch r := raw.(type) {
	case *backend.RawFrameEvent:
	case *backend.RawResizeEvent:
		d.s.refreshFrame()
		d.eng.Resize(r.Width, r.Height, r.Scale)
		engine.RefreshWindowControls(d.eng)
		d.s.notify()
	case *backend.RawWindowStateEvent:
		d.s.refreshFrame()
		d.s.notify()
	case *backend.RawVisibilityEvent:
		d.eng.SetVisible(r.Visible)
	case *backend.RawCloseRequestEvent:
		if d.onClose == nil || d.onClose() {
			d.closeWindow()
		}
	case *backend.RawCapsChangeEvent:
		d.eng.PostMacro(func() {
			refreshAppMenuHost(d.win, d.eng, d.s.menuWiring())
		})
	case *backend.RawFocusInEvent:
		d.eng.HandleBackendInput(raw)
		d.focusChanged(true)
	case *backend.RawFocusOutEvent:
		d.eng.HandleBackendInput(raw)
		d.focusChanged(false)
	default:
		d.eng.HandleBackendInput(raw)
	}
}

func (d *windowEvents) focusChanged(focused bool) {
	eng := d.eng
	d.s.focused.Store(focused)
	engine.SetWindowFocused(eng, focused)
	d.s.refreshFrame()
	d.s.notify()
	popup := d.app.popupHost()
	if focused {
		if popup != nil {
			popup.CloseIfParent(eng)
		}
		eng.CloseContextMenu()
		return
	}
	eng.CloseContextMenu()
	if popup != nil {
		popup.CloseNonActivatingIfParent(eng)
	}
}

// closeWindow closes the native window and its engine and tells the app, which
// quits when it was the last window and no tray is open.
func (d *windowEvents) closeWindow() {
	d.win.Close()
	d.eng.Close()
	d.app.windowClosed(d.win.ID())
}

func (d *windowEvents) frame() bool {
	eng := d.eng
	if eng.IsClosed() {
		d.closeWindow()
		return false
	}
	eng.StepFrame()
	d.s.checkAppMenuSlot()
	if err := eng.Err(); err != nil {
		d.app.setErr(err)
		d.app.Quit()
		return false
	}
	d.win.SetCursor(eng.HoveredCursor())
	if d.ime != nil {
		rect, active := eng.IMECaretRect()
		if active != d.lastIMEActive || (active && rect != d.lastIMERect) {
			d.lastIMERect, d.lastIMEActive = rect, active
			d.ime.SetIMECaretRect(rect, active)
		}
	}
	return eng.FrameRequested()
}
