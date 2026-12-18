package kitedrive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/devtools/kdp"
)

const (
	eventCapacity   = 256
	deliveryTimeout = 5 * time.Second
)

var errStreamClosed = errors.New("events stream closed")

// Event preserves the DevTools payload alongside its one-based sequence number.
type Event struct {
	// Seq orders events within one launch.
	Seq uint64 `json:"seq"`
	// Type names the dispatched DOM event.
	Type string `json:"type"`
	// Data contains the type, KDP target handle and event-specific fields.
	Data json.RawMessage `json:"data"`
}

type eventLog struct {
	mu      sync.Mutex
	entries [eventCapacity]Event
	next    uint64
	changed chan struct{}
	err     error
}

func (a *App) subscribe(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	types := []string{
		"keydown", "keyup", "mousedown", "mouseup", "click", "input",
		"compositionstart", "compositionupdate", "compositionend",
	}
	if _, err := a.client.EventsEnable(ctx, kdp.EventsEnableParams{Types: types}); err != nil {
		return err
	}

	a.log.changed = make(chan struct{})
	go a.log.read(a.client.Events())

	return nil
}

// Events returns retained events after since and the cursor for the next read.
func (a *App) Events(since uint64) ([]Event, uint64) {
	l := &a.log
	l.mu.Lock()
	defer l.mu.Unlock()

	n := min(l.next-min(since, l.next), uint64(len(l.entries)))
	out := make([]Event, n)
	for i := range n {
		out[i] = l.entries[(l.next-n+i)%uint64(len(l.entries))]
	}

	return out, l.next
}

// Idle can precede delivery of asynchronous OS input, especially with an IME.
func (a *App) deliver(ctx context.Context, typ string, n int, send func() error) error {
	l := &a.log
	l.mu.Lock()
	since, err := l.next, l.err
	l.mu.Unlock()
	if err != nil {
		return err
	}
	if err := send(); err != nil {
		return err
	}

	timer := time.NewTimer(deliveryTimeout)
	defer timer.Stop()
	for n > 0 {
		l.mu.Lock()
		if l.next-since > uint64(len(l.entries)) {
			l.mu.Unlock()

			return errors.New("event log overflow during delivery")
		}
		for since < l.next {
			if l.entries[since%uint64(len(l.entries))].Type == typ {
				n--
			}
			since++
		}
		changed, err := l.changed, l.err
		l.mu.Unlock()
		if err != nil {
			return err
		}
		if n <= 0 {
			break
		}

		select {
		case <-changed:
		case <-timer.C:
			return fmt.Errorf("%d %s events not delivered within 5s", n, typ)
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	err = a.WaitIdle(ctx, 0)
	if errors.Is(err, net.ErrClosed) {
		return errStreamClosed
	}

	return err
}

func (l *eventLog) read(events <-chan kdp.EventsDispatched) {
	for ev := range events {
		row := ev.Payload
		if row == nil {
			row = make(map[string]any)
		}
		row["type"] = ev.Type
		row["target"] = ev.Target
		data, err := json.Marshal(row)
		if err != nil {
			break
		}

		l.mu.Lock()
		l.entries[l.next%eventCapacity] = Event{Seq: l.next + 1, Type: ev.Type, Data: data}
		l.next++
		close(l.changed)
		l.changed = make(chan struct{})
		l.mu.Unlock()
	}

	l.mu.Lock()
	l.err = errStreamClosed
	close(l.changed)
	l.mu.Unlock()
}
