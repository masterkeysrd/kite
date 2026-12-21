package vdom_test

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/scheduler"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
	"github.com/masterkeysrd/kite/internal/vdom"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

// switchableLoop rejects DOM access during idle waits under kitestrict.
type switchableLoop struct {
	idle   atomic.Bool
	closed atomic.Bool
	queue  kitextest.Scheduler
	hooks  []func()
}

var _ internaldom.Loop = (*switchableLoop)(nil)

func (l *switchableLoop) AssertInTask() {
	if l.idle.Load() {
		panic("kite: DOM access while the document loop is idle")
	}
}

func (*switchableLoop) InvokeListener(fn event.Listener, e event.Event) { fn(e) }
func (*switchableLoop) Invoke(fn func())                                { fn() }
func (l *switchableLoop) Scheduler() scheduler.Scheduler                { return &l.queue }
func (l *switchableLoop) IsClosed() bool                                { return l.closed.Load() }

func (l *switchableLoop) OnStop(fn func()) {
	if l.IsClosed() {
		fn()
		return
	}
	l.hooks = append(l.hooks, fn)
}

func TestHostScheduleWithoutDOMAccess(t *testing.T) {
	for _, tt := range []struct {
		name  string
		idle  bool
		adopt bool
	}{
		{name: "gfx/in task"},
		{name: "gfx/idle", idle: true},
		{name: "terminal/in task", adopt: true},
		{name: "terminal/idle", adopt: true, idle: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			loop := new(switchableLoop)
			doc := internaldom.NewDocument()
			fixture := domtest.NewStandaloneHost(doc, loop, loop)
			internaldom.BindHost(doc, fixture)
			container := doc.Body()
			if tt.adopt {
				container = internaldom.NewDocument().CreateElement("box")
			}
			host := vdom.NewHost(container, vdom.Config{})
			if tt.adopt {
				if host.Scheduler() != nil || host.IsClosed() {
					t.Fatal("standalone document has a loop")
				}
				doc.Body().AppendChild(container)
			}
			loop.idle.Store(tt.idle)
			ran := false
			if err := catch(func() { host.Schedule(func() { ran = true }) }); err != nil {
				t.Fatalf("Schedule panicked: %v", err)
			}
			if ran {
				t.Fatal("Schedule ran the task inline instead of queueing it")
			}
			loop.queue.Flush()
			if !ran {
				t.Fatal("Schedule did not queue the task on the document loop")
			}
			loop.closed.Store(true)
			if err := catch(func() {
				if internaldom.LoopFor(doc) != loop || !host.IsClosed() {
					t.Error("missing closed loop")
				}
			}); err != nil {
				t.Errorf("loop access panicked: %v", err)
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
