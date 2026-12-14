package cocoa

import (
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

var _ platform.Presenter = (*Window)(nil)

type presentation struct {
	frame platform.Frame
	done  func(error)
	next  *presentation
}

type presentQueue struct {
	sync.Mutex
	head, tail *presentation
	target     objc.ID
	ready      chan struct{}
	posted     bool
	active     bool
}

var presents = presentQueue{ready: make(chan struct{}, 1)}
var _ platform.ResizePump = (*presentQueue)(nil)

func (q *presentQueue) Pending() <-chan struct{} { return q.ready }

func (q *presentQueue) signal() {
	select {
	case q.ready <- struct{}{}:
	default:
	}
}

var _ platform.PresentWake = (*presentQueue)(nil)

func (q *presentQueue) WakePresent() {
	q.Lock()
	q.signal()
	post := !q.posted && q.target != 0
	q.posted = true
	q.Unlock()
	if post {
		foundation.Send3(q.target, postSelector, uintptr(drainSelector), 0, 0)
	}
}

func (q *presentQueue) PresentNext() { q.tryNext() }

func (q *presentQueue) tryNext() bool {
	if q.active {
		return false
	}
	q.Lock()
	p := q.head
	q.Unlock()
	if p == nil {
		return false
	}
	q.active = true
	mtl.BeginTransaction()
	submitted, err := p.frame.TryPresent(q)
	mtl.CommitTransaction()
	q.active = false
	if !submitted {
		return false
	}
	q.Lock()
	q.head = p.next
	if q.head == nil {
		q.tail = nil
	} else {
		q.signal()
	}
	done := p.done
	*p = presentation{}
	q.Unlock()
	done(err)
	return true
}

var (
	drainSelector = objc.RegisterName("kitePresent:")
	postSelector  = objc.RegisterName("performSelectorOnMainThread:withObject:waitUntilDone:")
)

func registerPresenter() error {
	methods := []objc.MethodDef{{
		Cmd: updateSelector,
		Fn:  updateClocks,
	}, {
		Cmd: commandSelector,
		Fn:  func(objc.ID, objc.SEL, objc.ID) { commands.Drain() },
	}, {
		Cmd: drainSelector,
		Fn:  func(objc.ID, objc.SEL, objc.ID) { drainPresents() },
	}}
	class, err := objc.RegisterClass("KitePresenter", objc.GetClass("NSObject"), nil, nil, methods)
	if err != nil {
		return err
	}
	presents.target = foundation.Send0(objc.ID(class), selNew)
	return nil
}

// Present queues one frame per window. The asynchronous selector runs in
// common run-loop modes, including modal panels and event tracking.
func (w *Window) Present(f platform.Frame, done func(error)) {
	p := &w.presentation
	presents.Lock()
	p.frame, p.done = f, done
	first := presents.tail == nil
	if first {
		presents.head = p
		presents.signal()
	} else {
		presents.tail.next = p
	}
	presents.tail = p
	presents.Unlock()
	if first {
		presents.WakePresent()
	}
}

func drainPresents() {
	presents.drain()
}

func (q *presentQueue) drain() {
	q.Lock()
	q.posted = false
	last := q.tail
	q.Unlock()
	for last != nil {
		q.Lock()
		end := q.head == last
		q.Unlock()
		if !q.tryNext() {
			return
		}
		if end {
			q.Lock()
			more := q.head != nil
			q.Unlock()
			if more {
				q.WakePresent()
			}
			return
		}
	}
}
