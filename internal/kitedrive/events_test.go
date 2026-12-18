package kitedrive

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/term/termtest"
)

type idleTarget struct {
	inspector.Target
	calls int
}

var _ inspector.Target = (*idleTarget)(nil)

// Repaint counts idle requests on the test document loop.
func (target *idleTarget) Repaint() {
	target.calls++
	target.Target.Repaint()
}

func TestEvents(t *testing.T) {
	a := &App{desktop: &desktop{}}
	a.log.changed = make(chan struct{})
	const row = `{"input":"日本","target":7,"type":"input"}`
	const total = 260
	stream := make(chan kdp.EventsDispatched, total)
	for i := range total {
		stream <- kdp.EventsDispatched{
			Seq:     uint64(i + 1),
			Type:    "input",
			Target:  7,
			Payload: map[string]any{"input": "日本"},
		}
	}
	close(stream)
	a.log.read(stream)

	for _, tc := range []struct {
		since uint64
		count int
	}{
		{since: 0, count: 256},
		{since: 4, count: 256},
		{since: 259, count: 1},
		{since: 260, count: 0},
		{since: 261, count: 0},
	} {
		got, next := a.Events(tc.since)
		if next != total || len(got) != tc.count {
			t.Fatalf("since %d: got %d events, next %d", tc.since, len(got), next)
		}
		for i, e := range got {
			want := total + 1 - uint64(tc.count-i)
			if e.Seq != want || e.Type != "input" || string(e.Data) != row {
				t.Fatalf("since %d: event %d: %+v", tc.since, i, e)
			}
		}
	}

	err := a.deliver(t.Context(), "keydown", 1, func() error {
		t.Error("sent after stream closed")

		return nil
	})
	if err == nil || err.Error() != "events stream closed" {
		t.Errorf("expected stream error, got %v", err)
	}
}

func TestDelivery(t *testing.T) {
	env := termtest.New(t, termtest.Config{})
	target := &idleTarget{Target: env.Engine}
	insp, err := devtools.Install(target, devtools.Options{ServerAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	list, err := kdp.List(t.Context(), "http://"+insp.ServerAddr())
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	client, err := kdp.Dial(t.Context(), list[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	for _, tc := range []struct {
		typ   string
		count int
		want  error
		calls int
	}{
		{typ: "keydown", count: 1, calls: 1},
		{typ: "keydown", count: 2, want: context.Canceled},
		{typ: "keyup", count: 1, calls: 1},
		{typ: "mouseup", count: 1, want: context.Canceled},
	} {
		target.calls = 0
		a := &App{desktop: &desktop{client: client}}
		l := &a.log
		l.changed = make(chan struct{})
		l.entries[0], l.next = Event{Seq: 1, Type: tc.typ}, 1
		ctx, cancel := context.WithCancel(t.Context())
		send := func() error {
			l.entries[1] = Event{Seq: 2, Type: "keydown"}
			l.entries[2] = Event{Seq: 3, Type: "keyup"}
			l.next = 3
			if tc.want != nil {
				cancel()
			}

			return nil
		}

		finished := make(chan error, 1)
		go func() {
			finished <- a.deliver(ctx, tc.typ, tc.count, send)
		}()
		for len(finished) == 0 {
			env.Flush()
			runtime.Gosched()
		}
		cancel()
		if err := <-finished; !errors.Is(err, tc.want) || target.calls != tc.calls {
			t.Errorf("%+v: err %v, idle calls %d", tc, err, target.calls)
		}
	}
}

func TestDeliveryLimits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &App{desktop: &desktop{}}
		a.log.changed = make(chan struct{})
		start := time.Now()
		err := a.deliver(t.Context(), "mouseup", 1, func() error { return nil })
		if err == nil || time.Since(start) != 5*time.Second {
			t.Fatalf("delivery timeout: %v after %s", err, time.Since(start))
		}

		err = a.deliver(t.Context(), "mouseup", 1, func() error {
			a.log.next += eventCapacity + 1

			return nil
		})
		if err == nil || err.Error() != "event log overflow during delivery" {
			t.Fatalf("overflow: %v", err)
		}
	})
}
