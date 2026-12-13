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

func (q *presentQueue) PresentNext() {
	q.Lock()
	p := q.head
	q.Unlock()
	if p == nil {
		return
	}
	var err error
	if f, ok := p.frame.(interface{ TryPresent() (bool, error) }); ok {
		var submitted bool
		submitted, err = f.TryPresent()
		if !submitted {
			return
		}
	} else {
		err = p.frame.Present()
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
		foundation.Send3(presents.target, postSelector, uintptr(drainSelector), 0, 0)
	}
}

func drainPresents() {
	presents.drain()
}

func (q *presentQueue) drain() {
	q.Lock()
	batch := q.head
	q.head, q.tail = nil, nil
	q.Unlock()
	for batch != nil {
		p := batch
		batch = p.next
		f, done := p.frame, p.done
		*p = presentation{}
		mtl.BeginTransaction()
		err := f.Present()
		mtl.CommitTransaction()
		done(err)
	}
}
