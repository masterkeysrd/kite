package kitedrive

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const eventTypes = "keydown,keyup,mousedown,mouseup,click,input," +
	"compositionstart,compositionupdate,compositionend"

// Event preserves the DevTools payload alongside its one-based sequence number.
type Event struct {
	// Seq orders events within one launch.
	Seq uint64 `json:"seq"`
	// Type names the dispatched DOM event.
	Type string `json:"type"`
	// Data contains the original JSON, including the target and event-specific fields.
	Data json.RawMessage `json:"data"`
}

type eventLog struct {
	mu      sync.Mutex
	entries [256]Event
	next    uint64
	changed chan struct{}
	err     error
}

func (a *App) subscribe(startup context.Context) error {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	stop := context.AfterFunc(startup, cancel)
	defer stop()
	endpoint := a.base + "events?types=" + eventTypes
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()

		return fmt.Errorf("events: %s", resp.Status)
	}
	if !stop() {
		resp.Body.Close()

		return startup.Err()
	}
	a.log.changed = make(chan struct{})
	go a.log.read(resp.Body)

	return nil
}

func (l *eventLog) read(body io.ReadCloser) {
	defer body.Close()
	lines := bufio.NewScanner(body)
	lines.Buffer(nil, 4<<20)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok {
			continue
		}
		var header struct{ Type string }
		if json.Unmarshal([]byte(data), &header) != nil {
			continue
		}
		l.mu.Lock()
		l.entries[l.next%uint64(len(l.entries))] = Event{l.next + 1, header.Type, []byte(data)}
		l.next++
		close(l.changed)
		l.changed = make(chan struct{})
		l.mu.Unlock()
	}
	l.mu.Lock()
	l.err = errors.Join(errors.New("events stream closed"), lines.Err())
	close(l.changed)
	l.mu.Unlock()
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
	timer := time.NewTimer(5 * time.Second)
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

	return a.WaitIdle(ctx, 0)
}
