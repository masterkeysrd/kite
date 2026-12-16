package gfx

import (
	"context"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/host"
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

// QuitAction is the app's final decision on a refusable quit.
type QuitAction uint8

const (
	// QuitAllow accepts the request.
	QuitAllow QuitAction = iota
	// QuitRefuse keeps the app running.
	QuitRefuse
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

	// Hooks registered before Run.
	start   func(context.Context) error
	request func() QuitAction
	stop    func()

	// App thread state and cancellation.
	ctx        context.Context
	cancel     context.CancelFunc
	phase      appPhase
	forced     bool
	lastClosed bool

	// Outstanding quit votes and shutdown acknowledgement.
	vote     *quitVote
	decision QuitAction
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

// OnQuitRequested registers the app loop's final vote before Run. Cancellation
// and display loss bypass both window and app votes.
func (a *App) OnQuitRequested(fn func() QuitAction) { a.life.request = fn }

// OnStop registers cleanup before Run. It runs once on the app loop before
// the remaining windows close.
func (a *App) OnStop(fn func()) { a.life.stop = fn }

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
		if w.eng.IsClosed() || !w.listens() {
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
	allow := host.RequestQuit(w.eng)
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
		if l.decision == QuitRefuse {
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
	if l.request == nil {
		a.beginStop()
		return
	}
	l.phase = askingApp
	a.callbacks.post(a.requestAppVote)
}

func (a *App) requestAppVote() {
	answer := a.life.request()
	a.callbacks.checkpoint(func() {
		a.postAppVote(answer)
	})
}

func (a *App) postAppVote(answer QuitAction) {
	a.schedule(func() {
		a.life.decision, a.life.answered = answer, true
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
	if a.life.stop != nil {
		a.life.stop()
	}
	a.callbacks.checkpoint(a.postStopDone)
}

func (a *App) postStopDone() {
	a.schedule(func() {
		a.life.stopDone = true
	})
}
