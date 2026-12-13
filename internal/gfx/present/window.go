package present

import (
	"errors"
	"sync"

	"github.com/masterkeysrd/kite/gfx/backend"
)

type state uint8

const (
	stateHidden state = iota
	stateReady
	stateTokenOut
	stateRecording
	stateDrawing
	stateWaiting
	stateChanging
)

// Change identifies a platform operation that affects buffer ownership.
type Change uint8

const (
	// Show maps a window after its first recording.
	Show Change = iota
	// Hide unmaps the window.
	Hide
	// Role replaces a platform role.
	Role
	// Close releases the window permanently.
	Close
)

// Operation starts a platform change without waiting for its completion.
type Operation interface {
	Apply()
}

type request struct {
	kind Change
	op   Operation
}

type tickSource interface {
	Pause()
	Resume()
}

// Window is the shared surface state embedded in a backend window.
type Window = Swapchain

type lifecycle struct {
	state      state
	generation uint64
	recorded   uint64
	first      bool
	kept       *backend.DisplayList
	pending    []request
	early      *request
	ticked     bool
	repaint    bool
	notShown   int
	ticks      tickSource
	inbox      backend.Inbox
	closing    bool
	finish     Operation
	resize     backend.RawResizeEvent
	resized    chan struct{}
}

// ResizeFrame posts geometry before granting a resize opportunity. A token
// already held by the host remains valid, including the first-frame token.
func (w *Window) ResizeFrame(size backend.RawResizeEvent) <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.resize = size
	w.resized = make(chan struct{})
	w.inbox.Post(&size)
	w.tick()
	return w.resized
}

// EndResize releases the step without changing normal display pacing.
func (w *Window) EndResize(done <-chan struct{}) {
	w.mu.Lock()
	if w.resized == done {
		w.resized = nil
	}
	w.mu.Unlock()
}

func (w *Window) finishResize() {
	if w.resized == nil || w.state != stateDrawing {
		return
	}
	vp, scale := w.pool[w.slot].Viewport()
	if vp.Width != w.resize.Width || vp.Height != w.resize.Height || scale != w.resize.Scale {
		w.ticked = true
		return
	}
	close(w.resized)
	w.resized = nil
}

func (w *Window) sendTokenIfDue() {
	if w.state != stateReady || !w.ticked {
		return
	}
	w.state, w.ticked = stateTokenOut, false
	w.inbox.Post(&backend.RawBeginFrameEvent{Repaint: w.repaint})
	w.repaint = false
	w.ticks.Pause()
}

// Tick records a refresh opportunity, including one during a draw.
func (w *Window) Tick() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.tick()
}

func (w *Window) tick() {
	if w.state == stateReady || w.state == stateDrawing {
		w.ticked = true
		w.sendTokenIfDue()
	}
}

func (w *Window) firstToken() {
	w.state = stateReady
	w.first, w.ticked, w.repaint = true, true, true
	w.sendTokenIfDue()
}

// Request revokes a recording or defers a platform change until presentation.
func (w *Window) Request(kind Change, op Operation) {
	w.mu.Lock()
	if w.closed || w.closing {
		w.mu.Unlock()
		return
	}
	req := request{kind, op}
	if w.first && (kind == Show || kind == Hide) {
		w.early = nil
		if kind == Show {
			w.early = &req
		}
		w.mu.Unlock()
		return
	}
	if kind == Close {
		w.closing = true
		w.early = nil
		w.pending = nil
	}
	w.generation++
	w.ticked, w.repaint = false, true
	w.ticks.Pause()
	switch w.state {
	case stateDrawing, stateWaiting:
		w.state = stateWaiting
		w.pending = append(w.pending, req)
		w.mu.Unlock()
	case stateChanging:
		if kind == Close {
			w.change(req)
			return
		}
		w.pending = append(w.pending, req)
		w.mu.Unlock()
	default:
		w.change(req)
	}
}

func (w *Window) change(req request) {
	w.state = stateChanging
	if req.kind == Close {
		w.closed = true
		w.finish = req.op
		w.r.enqueue(w.teardown)
		w.mu.Unlock()
		return
	}
	w.mu.Unlock()
	if req.op != nil {
		req.op.Apply()
	}
}

func (w *Window) teardown() {
	delete(w.r.chains, w)
	w.closeErr = w.closeSurface()
	if w.finish != nil {
		w.finish.Apply()
	}
}

// Changed completes a platform change with the resulting visibility.
func (w *Window) Changed(result Change) {
	w.mu.Lock()
	if w.state != stateChanging || w.closed {
		w.mu.Unlock()
		return
	}
	if len(w.pending) != 0 {
		w.nextChange()
		return
	}
	defer w.mu.Unlock()
	switch {
	case w.first:
		w.firstToken()
	case result == Hide:
		w.state = stateHidden
	case w.kept != nil:
		list := w.kept
		w.kept = nil
		w.draw(list)
	default:
		w.state, w.ticked, w.repaint = stateReady, true, true
		w.sendTokenIfDue()
	}
}

func (w *Window) nextChange() {
	req := w.pending[0]
	w.pending[0] = request{}
	w.pending = w.pending[1:]
	w.change(req)
}

func (w *Window) draw(list *backend.DisplayList) {
	w.state = stateDrawing
	w.ticks.Resume()
	if !w.r.enqueue(func() { w.renderJob(list) }) {
		w.err = errRendererClosed
		w.busy[w.slot] = false
		w.state = stateHidden
		w.ticks.Pause()
	}
}

// Presented releases the drawn list and starts any waiting platform change.
func (w *Window) Presented(err error) {
	w.mu.Lock()
	if w.state != stateDrawing && w.state != stateWaiting {
		w.mu.Unlock()
		return
	}
	const limit = 3
	switch {
	case err == nil:
		w.notShown = 0
		w.finishResize()
		if w.presented != nil {
			w.presented()
		}
	case errors.Is(err, backend.ErrFrameNotShown):
		w.notShown = min(limit, w.notShown+1)
		w.repaint = true
		w.ticked = w.state == stateDrawing && w.notShown < limit
		if w.notShown == limit {
			w.err = errors.Join(w.err, err)
		}
	default:
		w.err = errors.Join(w.err, err)
	}
	w.busy[w.slot] = false
	if w.state == stateWaiting {
		w.nextChange()
		return
	}
	w.state = stateReady
	w.ticks.Resume()
	w.sendTokenIfDue()
	w.mu.Unlock()
}

type mainQueue struct {
	mu   sync.Mutex
	work []Operation
}

// Dispatch executes the pending native operations on the platform thread.
func (q *mainQueue) Dispatch() {
	q.mu.Lock()
	work := q.work
	q.work = nil
	q.mu.Unlock()
	for _, op := range work {
		op.Apply()
	}
}

func (w *Window) schedule(op Operation) {
	q := &w.r.mainQueue
	q.mu.Lock()
	q.work = append(q.work, op)
	q.mu.Unlock()
}
