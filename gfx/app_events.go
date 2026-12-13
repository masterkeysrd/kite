package gfx

import (
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/gfx/host"
)

const idleWait = 24 * time.Hour

type mainRunner func(fn func())

func runInline(fn func()) { fn() }

var _ backend.Inbox = (*engine.Loop[backend.RawEvent])(nil)
var _ engine.Target[backend.Surface] = (*windowEvents)(nil)

// eventPoller is the part of a backend the app loop drives.
type eventPoller interface {
	PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent
	Wake()
}

func windowsClosed(p eventPoller) bool {
	closing, ok := p.(interface{ WindowsClosed() bool })
	return !ok || closing.WindowsClosed()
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
	var evs []backend.RawEvent
	stopping := false
	for {
		if a.quit.Load() && !stopping {
			stopping = true
			for _, w := range a.hosts {
				w.eng.Close()
			}
		}
		if stopping && a.active.Load() == 0 {
			a.runScheduled()
			if a.active.Load() == 0 && windowsClosed(p) {
				return
			}
		}
		a.polling.Store(true)
		until := a.deadline()
		if stopping && !a.hasScheduled() {
			until = time.Now().Add(idleWait)
		}
		evs = p.PollEvents(until, evs[:0])
		a.polling.Store(false)
		a.handleAppEvents(evs)
		clear(evs)
		a.runAfterPoll()
		a.runScheduled()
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

func (a *App) runAfterPoll() {
	a.schedMu.Lock()
	batch := a.afterPoll
	a.afterPoll = nil
	a.schedMu.Unlock()
	for _, fn := range batch {
		fn()
	}
}

// deadline is when PollEvents should return if nothing else wakes it: now when
// scheduled work is pending, and a long idle wait otherwise. Frames are not
// the loop's business: each window's host loop paces its own.
func (a *App) deadline() time.Time {
	if a.quit.Load() || a.hasScheduled() {
		return time.Time{}
	}
	return time.Now().Add(idleWait)
}

// handleAppEvents handles the events that belong to no window.
func (a *App) handleAppEvents(evs []backend.RawEvent) {
	for _, ev := range evs {
		switch r := ev.(type) {
		case *backend.RawTraySupportEvent:
			a.traySupported.Store(r.Supported)
		case *backend.RawQuitRequestEvent, *backend.RawDisplayLostEvent:
			a.Quit()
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
	if last {
		a.schedule(a.Quit)
	}
}

// windowEvents turns the backend events of one window into engine calls. Its
// methods run on the window's host loop, so the engine is only touched there;
// whatever needs the native window goes to the app thread.
type windowEvents struct {
	app     *App
	s       *surface
	eng     *Engine
	win     backend.Window
	id      backend.WindowID
	onClose func() bool
	main    mainRunner

	ime           backend.IMECaretSetter
	lastIMERect   geom.Rect
	lastIMEActive bool
	lastCursor    backend.Cursor
}

func (d *windowEvents) handle(raw backend.RawEvent) {
	if _, closing := raw.(*backend.RawCloseRequestEvent); closing {
		if d.onClose == nil || d.onClose() {
			d.closeWindow()
		}
		return
	}
	d.syncShell(host.DispatchWindow(d.eng, raw))
}

func (d *windowEvents) syncShell(update host.WindowUpdate) {
	switch {
	case update.Frame != nil:
		d.s.applyFrame(update)
	case update.CapsChanged:
		d.refreshAppMenu()
	case update.Focus != host.FocusUnchanged:
		focused := update.Focus == host.FocusGained
		d.s.focused.Store(focused)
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
		d.eng.PostMacro(d.s.notify)
	})
}

// refreshAppMenu asks the native window, on the app thread, whether the OS can
// host its application menu now, and applies the answer on the host loop.
func (d *windowEvents) refreshAppMenu() {
	wiring := d.s.menuWiring()
	d.main(func() {
		target, ok := d.win.(backend.AppMenuHoster)
		if !ok {
			return
		}
		hosted := target.HasAppMenuHost()
		d.eng.PostMacro(func() { applyAppMenuHost(d.eng, hosted, wiring) })
	})
}

// closeWindow closes the window's menus and popup windows, then the engine, on
// the host loop, ends the loop, and hands the native window to the app thread,
// which closes it after its popups and quits the app when it was the last
// window and no tray is open.
func (d *windowEvents) closeWindow() {
	d.eng.Close()
}

func (d *windowEvents) stopped() {
	d.app.detachEngine(d.eng)
	d.s.menus().CleanupThen(func() {
		d.main(func() {
			d.win.Close()
			d.app.windowClosed(d.id)
		})
	})
}

func (d *windowEvents) frame() {
	eng := d.eng
	d.s.checkAppMenuSlot()
	if cursor := eng.HoveredCursor(); cursor != d.lastCursor {
		d.lastCursor = cursor
		d.main(func() { d.win.SetCursor(cursor) })
	}
}

// SetCanvasColor matches exposed native pixels to the host canvas.
func (d *windowEvents) SetCanvasColor(c backend.Color) {
	if surface, ok := d.win.(interface{ SetFrameCanvas(backend.Color) }); ok {
		surface.SetFrameCanvas(c)
	}
	if win, ok := d.win.(interface{ SetCanvasColor(backend.Color) }); ok {
		d.main(func() { win.SetCanvasColor(c) })
	}
}

// BeginFrame acquires the window's recording surface.
func (d *windowEvents) BeginFrame() backend.Surface {
	return d.win.BeginFrame()
}

// EndFrame submits the recording and publishes the matching IME caret.
func (d *windowEvents) EndFrame() error {
	if err := d.win.EndFrame(); err != nil {
		return err
	}
	if d.ime != nil {
		rect, active := d.eng.IMECaretRect()
		if active != d.lastIMEActive || (active && rect != d.lastIMERect) {
			d.lastIMERect, d.lastIMEActive = rect, active
			d.main(func() { d.ime.SetIMECaretRect(rect, active) })
		}
	}
	return nil
}
