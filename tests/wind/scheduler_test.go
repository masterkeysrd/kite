package wind_test

import (
	"context"
	"iter"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/mock"
	"github.com/masterkeysrd/kite/ports/tui/engine"
	"github.com/masterkeysrd/kite/x/wind"
)

type capture[T any] struct {
	mu    sync.Mutex
	value T
}

func (c *capture[T]) set(v T) {
	c.mu.Lock()
	c.value = v
	c.mu.Unlock()
}
func (c *capture[T]) get() T {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.value
}
func waitFor(t *testing.T, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return cond()
}
func TestStream_SchedulerStopCancelsBeforeUnmount(t *testing.T) {
	b := mock.New(80, 24)
	e := engine.New(b, engine.Options{NumWorkers: 2})
	promise.SetScheduler(e.Scheduler())
	defer promise.ClearSchedulerIf(e.Scheduler())

	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	defer tui.Render(nil, container)

	client := wind.NewClient()
	t.Cleanup(client.Close)

	started := make(chan struct{})
	cancelled := make(chan struct{})
	var exited atomic.Bool

	source := func(ctx context.Context, _ string) iter.Seq2[string, error] {
		return func(yield func(string, error) bool) {
			close(started)
			yield("open", nil)
			<-ctx.Done()
			time.Sleep(5 * time.Millisecond)
			exited.Store(true)
			close(cancelled)
		}
	}

	var res capture[wind.StreamResult[string]]
	app := kitex.FC("SchedStopStream", func(_ kitex.NoProps) kitex.Node {
		r := wind.UseStream("sched_stop_stream", wind.Stream[string, string]{Source: source})
		res.set(r)
		return tui.Box(tui.BoxProps{}, kitex.Text(r.Data))
	})

	tui.Render(wind.Provider(wind.ProviderProps{Client: client}, app()), container)

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("expected stream to start via scheduler.Spawn")
	}

	// Drain microtasks until wind.StreamResult reaches open state.
	if !waitFor(t, func() bool {
		e.Frame()
		return res.get().Data == "open" && res.get().Status == "open"
	}) {
		t.Fatalf("expected stream to deliver 'open', got %+v", res.get())
	}

	// Stop the engine scheduler BEFORE unmounting or calling client.Close().
	e.Stop()

	select {
	case <-cancelled:
	default:
		t.Fatal("expected e.Stop() to cancel active stream and wait for goroutine drain")
	}
	if !exited.Load() {
		t.Fatal("expected stream goroutine to finish before e.Stop() returned")
	}
}
