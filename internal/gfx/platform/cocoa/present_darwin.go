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

var presents struct {
	sync.Mutex
	head, tail *presentation
	target     objc.ID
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
	presents.Lock()
	batch := presents.head
	presents.head, presents.tail = nil, nil
	presents.Unlock()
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
