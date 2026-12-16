package vdom_test

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/internal/term/vdom"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

// switchableLoop lets a test put the document's loop to sleep. Under
// kitestrict, an idle loop rejects every DOM access, as the terminal does
// while it waits for work.
type switchableLoop struct{ idle atomic.Bool }

func (l *switchableLoop) AssertInTask() {
	if l.idle.Load() {
		panic("kite: DOM access while the document loop is idle")
	}
}

func (*switchableLoop) InvokeListener(fn event.Listener, e event.Event) { fn(e) }

// fakeTerminal implements only what the host reads; the embedded interface
// stays nil so any other call fails loudly.
type fakeTerminal struct {
	terminal.Terminal
	loop kitextest.Scheduler
}

func (t *fakeTerminal) Scheduler() terminal.Scheduler { return &t.loop }

func (*fakeTerminal) IsClosed() bool { return false }

// Setters may run on another engine's loop, so Schedule must reach this
// terminal's queue without reading its DOM.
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
			term := new(fakeTerminal)
			terminal.SetOnDocument(doc, term)
			host := vdom.NewHost(internaldom.NewElement(doc, "div", nil))

			loop.idle.Store(tt.idle)
			ran := false
			if err := catch(func() { host.Schedule(func() { ran = true }) }); err != nil {
				t.Fatalf("Schedule panicked: %v", err)
			}
			if ran {
				t.Fatal("Schedule ran the task inline instead of queueing it")
			}
			term.loop.Flush()
			if !ran {
				t.Fatal("Schedule did not queue the task on the terminal")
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
