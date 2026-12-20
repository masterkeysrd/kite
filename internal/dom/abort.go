package dom

import (
	"slices"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
)

// Realm provides a host's factories without exposing its loop to callers.
type Realm struct {
	verify   func()
	state    func() DispatchState
	schedule func(time.Duration, func())
}

type standalone struct {
	Target
	state func() DispatchState
}

type abortController struct{ signal abortSignal }

type abortSignal struct {
	standalone
	reason atomic.Pointer[abortReason]
	hooks  []*abortHook
}

type abortReason struct{ err error }
type abortHook struct{ run func() }

var _ dom.EventTarget = (*standalone)(nil)
var _ dom.AbortController = (*abortController)(nil)
var _ dom.AbortSignal = (*abortSignal)(nil)

// NewRealm binds factories to the host's access check, dispatch state and
// clock. The host must deliver scheduled callbacks on its own loop.
func NewRealm(
	verify func(),
	state func() DispatchState,
	schedule func(time.Duration, func()),
) Realm {
	return Realm{verify: verify, state: state, schedule: schedule}
}

// HostRealm follows the host's registration check across window sessions.
func HostRealm(
	host ListenerStorage,
	state func() DispatchState,
	schedule func(time.Duration, func()),
) Realm {
	t := host.listenerStorage()

	return NewRealm(func() { t.verify() }, state, schedule)
}

func (r Realm) target() standalone {
	r.verify()

	return standalone{Target: Target{verify: r.verify}, state: r.state}
}

// NewEventTarget creates a host-bound target without ancestors.
func (r Realm) NewEventTarget() dom.EventTarget {
	t := r.target()

	return &t
}

// NewAbortController creates a fresh controller and signal on the host loop.
func (r Realm) NewAbortController() dom.AbortController {
	return &abortController{signal: abortSignal{standalone: r.target()}}
}

// AbortedSignal creates an already aborted signal without firing an event.
func (r Realm) AbortedSignal(reason ...error) dom.AbortSignal {
	s := &abortSignal{standalone: r.target()}
	s.reason.Store(reasonOrAbort(reason))

	return s
}

// TimeoutSignal schedules an abort task on the host's clock.
func (r Realm) TimeoutSignal(d time.Duration) dom.AbortSignal {
	c := r.NewAbortController()
	r.schedule(d, func() { c.Abort(dom.TimeoutError) })

	return c.Signal()
}

// AnySignal adopts the first already-aborted reason or the first future one.
func (r Realm) AnySignal(signals ...dom.AbortSignal) dom.AbortSignal {
	for _, parent := range signals {
		if parent != nil && parent.Aborted() {
			return r.AbortedSignal(parent.Reason())
		}
	}

	c := r.NewAbortController()
	for _, parent := range signals {
		if parent == nil {
			continue
		}
		detach := onAbort(parent, func() { c.Abort(parent.Reason()) })
		if detach == nil {
			c.Abort(parent.Reason())

			break
		}
		onAbort(c.Signal(), detach)
	}

	return c.Signal()
}

// DispatchEvent delivers an author event with the host's callback scope.
func (t *standalone) DispatchEvent(e dom.Event) bool {
	t.verify()

	return DispatchLocal(t.state(), e, t)
}

// Signal returns the controller's single signal.
func (c *abortController) Signal() dom.AbortSignal { return &c.signal }

// Abort runs ordered cleanup before firing one trusted notification.
func (c *abortController) Abort(reason ...error) {
	s := &c.signal
	s.verify()
	if s.Aborted() {
		return
	}
	s.reason.Store(reasonOrAbort(reason))
	hooks := s.hooks
	s.hooks = nil
	for _, hook := range hooks {
		hook.run()
	}

	e := NewEvent("abort", EventInit{})
	FireLocal(s.state(), &e, s)
}

// DispatchEvent preserves the signal's identity without changing its reason.
func (s *abortSignal) DispatchEvent(e dom.Event) bool {
	s.verify()

	return DispatchLocal(s.state(), e, s)
}

// Aborted reports whether the signal has acquired a reason.
func (s *abortSignal) Aborted() bool { return s.reason.Load() != nil }

// Reason returns the first abort reason or nil before abort.
func (s *abortSignal) Reason() error {
	if reason := s.reason.Load(); reason != nil {
		return reason.err
	}

	return nil
}

// ThrowIfAborted returns the abort reason without panicking.
func (s *abortSignal) ThrowIfAborted() error { return s.Reason() }

func reasonOrAbort(reason []error) *abortReason {
	if len(reason) > 0 && reason[0] != nil {
		return &abortReason{err: reason[0]}
	}

	return &abortReason{err: dom.AbortError}
}

func onAbort(signal dom.AbortSignal, fn func()) func() {
	if signal.Aborted() {
		return nil
	}
	s, ok := signal.(*abortSignal)
	if !ok {
		sub := signal.AddEventListener("abort", func(dom.Event) {
			if signal.Aborted() {
				fn()
			}
		}, dom.Capture())

		return sub.Cancel
	}
	s.verify()
	hook := &abortHook{run: fn}
	s.hooks = append(s.hooks, hook)

	return func() {
		if i := slices.Index(s.hooks, hook); i >= 0 {
			s.hooks = slices.Delete(s.hooks, i, i+1)
		}
	}
}
