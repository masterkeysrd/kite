package gfx

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
)

const (
	framePeriod = time.Second / 120
	idleWait    = 24 * time.Hour
)

// hostInbox is the [backend.Inbox] of one window: a queue the backend posts to
// from OS callbacks and its renderer goroutine, and the host loop empties. It
// merges what can be merged and wakes the loop with a one-slot signal.
type hostInbox struct {
	mu     sync.Mutex
	queue  []backend.RawEvent
	signal chan struct{}
}

var _ backend.Inbox = (*hostInbox)(nil)

func newHostInbox() *hostInbox {
	return &hostInbox{signal: make(chan struct{}, 1)}
}

// Post queues raw, merging it with the last queued event when both are
// consecutive resizes or consecutive plain pointer moves, and wakes the loop.
// It never blocks.
func (in *hostInbox) Post(raw backend.RawEvent) {
	in.mu.Lock()
	if n := len(in.queue); n > 0 && mergeable(in.queue[n-1], raw) {
		in.queue[n-1] = raw
	} else {
		in.queue = append(in.queue, raw)
	}
	in.mu.Unlock()
	in.wake()
}

func (in *hostInbox) wake() {
	select {
	case in.signal <- struct{}{}:
	default:
	}
}

// take returns the queued events and gives the inbox buf, emptied, as its next
// queue, so the two slices swap and nothing is copied.
func (in *hostInbox) take(buf []backend.RawEvent) []backend.RawEvent {
	in.mu.Lock()
	out := in.queue
	in.queue = buf[:0]
	in.mu.Unlock()
	return out
}

// mergeable reports whether next replaces prev: the last of consecutive
// resizes, or of consecutive plain pointer moves, wins. Events of different
// kinds are never reordered.
func mergeable(prev, next backend.RawEvent) bool {
	switch p := prev.(type) {
	case *backend.RawResizeEvent:
		_, ok := next.(*backend.RawResizeEvent)
		return ok
	case *backend.RawMouseEvent:
		n, ok := next.(*backend.RawMouseEvent)
		return ok && p.Move && n.Move && !p.Up && !n.Up &&
			p.Button == n.Button && p.Mod == n.Mod &&
			p.DeltaX == 0 && p.DeltaY == 0 && n.DeltaX == 0 && n.DeltaY == 0
	}
	return false
}

// hostLoopConfig is what a [hostLoop] drives.
type hostLoopConfig struct {
	// handle handles one event of the window.
	handle func(backend.RawEvent)
	// step runs one frame.
	step func() bool
	// wanted reports whether a frame was requested and not yet stepped.
	wanted func() bool
	// presented counts the frames handed to the backend; a step that raises it
	// leaves one frame in flight until the backend reports it done.
	presented func() uint64
	// closed reports that the document closed and step must run to tear the
	// window down.
	closed func() bool
	// period is the shortest time between two frames; zero uses framePeriod.
	period time.Duration
}

// hostLoop is the loop of one window: it drains the inbox, hands each event to
// the document, and steps frames with at most one in flight. Every window,
// popups included, runs one on a goroutine of its own.
type hostLoop struct {
	cfg hostLoopConfig
	in  *hostInbox

	buf      []backend.RawEvent
	inFlight bool
	lastStep time.Time

	stop     chan struct{}
	done     chan struct{}
	stopOnce sync.Once
	started  atomic.Bool
	finished atomic.Bool
}

func newHostLoop(cfg hostLoopConfig) *hostLoop {
	if cfg.period <= 0 {
		cfg.period = framePeriod
	}
	h := &hostLoop{
		cfg:  cfg,
		in:   newHostInbox(),
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}
	return h
}

// Inbox returns the inbox the backend posts the window's events to.
func (h *hostLoop) Inbox() backend.Inbox { return h.in }

// Wake makes the loop run again; the document calls it when it wants a frame.
// It never blocks and is safe from any goroutine.
func (h *hostLoop) Wake() { h.in.wake() }

// Start begins running the loop. Frames and events that arrived before it are
// handled first.
func (h *hostLoop) Start() {
	if !h.started.CompareAndSwap(false, true) {
		return
	}
	go h.run()
}

// Finish ends the loop without waiting for it. The loop itself calls it when
// its window is gone; the work in progress completes.
func (h *hostLoop) Finish() {
	h.stopOnce.Do(func() { close(h.stop) })
	h.finished.Store(true)
}

// Stop ends the loop and waits until its goroutine returned. It must not be
// called from the loop's own goroutine.
func (h *hostLoop) Stop() {
	h.Finish()
	if h.started.Load() {
		<-h.done
	}
}

func (h *hostLoop) run() {
	defer close(h.done)
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	delay := h.process()
	for {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		var tick <-chan time.Time
		if delay > 0 {
			timer.Reset(delay)
			tick = timer.C
		}
		select {
		case <-h.stop:
			return
		case <-h.in.signal:
		case <-tick:
		}
		select {
		case <-h.stop:
			return
		default:
		}
		delay = h.process()
	}
}

// process handles the queued events, then steps a frame when one is wanted,
// none is in flight and the frame period has passed. It returns how long to
// wait before it must run again for a frame, or zero when only an event or a
// wake needs it.
func (h *hostLoop) process() time.Duration {
	evs := h.in.take(h.buf)
	for i, ev := range evs {
		if _, ok := ev.(*backend.RawFrameEvent); ok {
			h.inFlight = false
		}
		h.cfg.handle(ev)
		evs[i] = nil
	}
	h.buf = evs[:0]
	if h.finished.Load() {
		return 0
	}
	if h.cfg.closed() {
		h.cfg.step()
		return 0
	}
	if !h.cfg.wanted() || h.inFlight {
		return 0
	}
	if wait := h.cfg.period - time.Since(h.lastStep); wait > 0 {
		return wait
	}
	before := h.cfg.presented()
	h.lastStep = time.Now()
	h.cfg.step()
	if h.cfg.presented() != before {
		h.inFlight = true
	}
	if h.cfg.wanted() && !h.inFlight {
		return h.cfg.period
	}
	return 0
}

// mainRunner queues fn on the app thread, which owns the native windows, and
// returns without waiting for it.
type mainRunner func(fn func())

// runInline is the mainRunner of code with no app, which has no native window
// to hand work to.
func runInline(fn func()) { fn() }
