package vdom_test

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/scheduler"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/gfx/vdom"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

// switchableLoop lets a test put the document's loop to sleep. Under
// kitestrict, an idle loop rejects every DOM access, as a window does while
// it waits for work.
type switchableLoop struct{ idle atomic.Bool }

func (l *switchableLoop) AssertInTask() {
	if l.idle.Load() {
		panic("kite: DOM access while the document loop is idle")
	}
}

func (*switchableLoop) InvokeListener(fn event.Listener, e event.Event) { fn(e) }

type fakeWindow struct{ loop kitextest.Scheduler }

func (w *fakeWindow) Scheduler() scheduler.Scheduler { return &w.loop }

func (*fakeWindow) IsClosed() bool { return false }

// Setters may run on another window's loop, so Schedule must reach this
// window's queue without reading its DOM.
func TestHostScheduleWithoutDOMAccess(t *testing.T) {
	tests := []struct {
		name string
		idle bool
	}{
		{name: "loop in task", idle: false},
		{name: "loop idle", idle: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loop := new(switchableLoop)
			doc := internaldom.NewDocument()
			doc.Callbacks = loop
			win := new(fakeWindow)
			doc.SetHost(win)
			host := vdom.NewHost(internaldom.NewElement(doc, "div", nil))

			loop.idle.Store(tt.idle)
			ran := false
			if err := catch(func() { host.Schedule(func() { ran = true }) }); err != nil {
				t.Fatalf("Schedule panicked: %v", err)
			}
			if ran {
				t.Fatal("Schedule ran the task inline instead of queueing it")
			}
			win.loop.Flush()
			if !ran {
				t.Fatal("Schedule did not queue the task on the window")
			}
		})
	}
}

func catch(fn func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	fn()
	return nil
}
