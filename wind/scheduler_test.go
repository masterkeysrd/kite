package wind

import (
	"context"
	"iter"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

type hostScheduler struct {
	host    *kitextest.MemoryHost
	ctx     context.Context
	cancel  context.CancelFunc
	workers sync.WaitGroup
}

var _ promise.Scheduler = (*hostScheduler)(nil)

func (s *hostScheduler) RunBackground(job func(context.Context)) {
	s.Spawn(job)
}

func (s *hostScheduler) Spawn(job func(context.Context)) {
	s.workers.Go(func() {
		job(s.ctx)
	})
}

func (s *hostScheduler) QueueMicrotask(fn func()) {
	s.host.Schedule(fn)
}

func (s *hostScheduler) QueueMacrotask(fn func()) {
	s.host.Schedule(fn)
}

func (s *hostScheduler) stop() {
	s.cancel()
	s.workers.Wait()
}

func TestSchedulerStopDrainsStreamBeforeUnmount(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	host := new(kitextest.MemoryHost)
	scheduler := &hostScheduler{host: host, ctx: ctx, cancel: cancel}
	promise.SetScheduler(scheduler)
	defer promise.ClearSchedulerIf(scheduler)
	defer scheduler.stop()

	client := NewClient()
	defer client.Close()
	root := kitex.CreateHostRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()

	resolveQuery := func(context.Context, string) (string, error) {
		return "resolved", nil
	}
	streamExited := make(chan struct{})
	streamSource := func(ctx context.Context, _ string) iter.Seq2[string, error] {
		return func(yield func(string, error) bool) {
			defer close(streamExited)
			if yield("open", nil) {
				<-ctx.Done()
			}
		}
	}

	var query Result[string]
	var stream StreamResult[string]
	view := kitex.FC("ScheduledHooks", func(kitex.NoProps) kitex.Node {
		query = Use("query", resolveQuery)
		stream = UseStream("stream", Stream[string, string]{Source: streamSource})
		return kitex.Empty()
	})
	root.Render(Provider(ProviderProps{Client: client}, view()))

	ready := waitFor(t, func() bool {
		host.Flush()
		return query.Data == "resolved" && stream.Data == "open" && stream.Status == "open"
	})
	if !ready {
		t.Fatalf("expected resolved query and open stream, got query=%+v stream=%+v", query, stream)
	}

	scheduler.stop()
	select {
	case <-streamExited:
	default:
		t.Fatal("scheduler stopped before stream exited")
	}
}
