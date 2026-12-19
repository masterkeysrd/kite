package gfx

import (
	"context"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

// QuitPolicy selects the response to closing the last window without a tray.
type QuitPolicy uint8

const (
	// QuitAuto follows the backend's convention.
	QuitAuto QuitPolicy = iota
	// QuitAfterLastWindow requests a quit when the last window closes.
	QuitAfterLastWindow
	// QuitExplicitly leaves the app running without windows.
	QuitExplicitly
)

type appPhase uint8

const (
	running appPhase = iota
	askingWindows
	askingApp
	stopping
	closingWindows
)

type lifecycle struct {
	start func(context.Context) error

	// App thread state and cancellation.
	ctx        context.Context
	cancel     context.CancelFunc
	phase      appPhase
	forced     bool
	lastClosed bool

	// Outstanding quit votes and shutdown acknowledgement.
	vote     *quitVote
	refused  bool
	answered bool
	stopDone bool
}

type quitVote struct {
	until   time.Time
	waiting map[backend.WindowID]struct{}
	refused bool
}

// OnStart registers the startup hook before Run. The app loop starts it
// on its own goroutine. It may await; use Update for app state. Its context
// ends at Stop. An error ends Run.
func (a *App) OnStart(fn func(context.Context) error) { a.life.start = fn }

// OnStop is shorthand for AddEventListener(event.EventStop, ...).
func (a *App) OnStop(fn func()) {
	a.AddEventListener(event.EventStop, func(event.Event) { fn() })
}

// OnQuitRequested is shorthand for AddEventListener(event.EventQuitRequest, ...).
// Call PreventDefault to cancel the application's final quit vote.
func (a *App) OnQuitRequested(fn event.Listener) {
	a.AddEventListener(event.EventQuitRequest, fn)
}

func (a *App) quitTimeout() time.Duration {
	if d := a.cfg.QuitDeadline; d > 0 {
		return d
	}
	if d := a.traits().QuitDeadline; d > 0 {
		return d
	}
	return backend.DefaultQuitDeadline
}

func (a *App) quitAfterLast() bool {
	return a.cfg.QuitPolicy == QuitAfterLastWindow ||
		a.cfg.QuitPolicy == QuitAuto && !a.traits().StayAfterLastWindow
}

func (a *App) askWindows() {
	v := &quitVote{
		until:   time.Now().Add(a.quitTimeout()),
		waiting: make(map[backend.WindowID]struct{}),
	}
	a.life.phase = askingWindows
	a.life.vote = v
	for _, w := range a.hosts {
		if w.eng.IsClosed() {
			continue
		}
		v.waiting[w.id] = struct{}{}
		w.eng.PostMacro(func() {
			a.requestWindowVote(w, v)
		})
	}
}

func (a *App) requestWindowVote(w *windowEvents, v *quitVote) {
	if !time.Now().Before(v.until) {
		return
	}
	allow := runtime.RequestQuit(w.eng)
	answered := time.Now()
	a.schedule(func() {
		if a.life.vote == v && answered.Before(v.until) {
			delete(v.waiting, w.id)
			v.refused = v.refused || !allow
		}
	})
}

func (a *App) advance() {
	l := &a.life
	requested := a.quit.Swap(false) || l.lastClosed && a.quitAfterLast()
	l.lastClosed = false
	if l.phase >= stopping {
		a.closeStoppedWindows()
		return
	}
	if l.forced || l.ctx != nil && l.ctx.Err() != nil {
		a.beginStop()
		return
	}
	if l.phase == running && requested {
		a.askWindows()
	}
	if l.phase == askingWindows {
		a.finishWindowVote()
		return
	}
	if l.phase == askingApp && l.answered {
		l.answered = false
		if l.refused {
			l.phase = running
			return
		}
		a.beginStop()
	}
}

func (a *App) closeStoppedWindows() {
	if a.life.phase != stopping || !a.life.stopDone {
		return
	}
	a.life.phase = closingWindows
	for _, w := range a.hosts {
		if w.s == nil || w.s.popup == nil {
			w.closeWindow()
		}
	}
}

func (a *App) finishWindowVote() {
	l := &a.life
	v := l.vote
	if v.refused {
		l.phase, l.vote = running, nil
		return
	}
	if len(v.waiting) != 0 && time.Now().Before(v.until) {
		return
	}
	l.vote = nil
	l.phase = askingApp
	a.callbacks.post(a.requestAppVote)
}

func (a *App) requestAppVote() {
	if a.life.ctx != nil && a.life.ctx.Err() != nil {
		return
	}

	refused := a.emit(event.EventQuitRequest).DefaultPrevented()
	a.schedule(func() {
		a.life.refused, a.life.answered = refused, true
	})
}

func (a *App) beginStop() {
	a.accepting.Store(false)
	a.mu.Lock()
	pending := a.opening
	a.opening = nil
	a.mu.Unlock()
	for request := range pending {
		request.reject()
	}
	l := &a.life
	l.phase, l.vote = stopping, nil
	if l.cancel != nil {
		l.cancel()
	}
	a.callbacks.finish(a.runStopHook)
}

func (a *App) runStopHook() {
	a.emit(event.EventStop)
	a.callbacks.checkpoint(a.postStopDone)
}

func (a *App) postStopDone() {
	a.schedule(func() {
		a.life.stopDone = true
	})
}
