package kitex_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

type lifecycleScheduler struct {
	kitextest.Scheduler
	ctx  context.Context
	work sync.WaitGroup
}

func (s *lifecycleScheduler) Spawn(task func(context.Context)) bool {
	s.work.Go(func() { task(s.ctx) })
	return true
}

var _ scheduler.Scheduler = (*lifecycleScheduler)(nil)

type scheduledHost struct {
	kitextest.MemoryHost
	scheduler scheduler.Scheduler
}

var _ kitex.Host = (*scheduledHost)(nil)

func (h *scheduledHost) Scheduler() scheduler.Scheduler { return h.scheduler }

func TestUseAsyncEffect_SchedulerStopCancelsAndDrains(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	scheduler := &lifecycleScheduler{ctx: ctx}
	host := &scheduledHost{scheduler: scheduler}
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	t.Cleanup(root.Unmount)
	defer cancel()
	started := make(chan struct{})
	cancelled := make(chan struct{})
	var exited atomic.Bool

	comp := kitex.FC("AsyncStopComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseAsyncEffect(func(ctx context.Context) {
			close(started)
			<-ctx.Done()

			exited.Store(true)
			close(cancelled)
		})
		return testBox()
	})

	root.Render(comp())
	host.Flush()
	scheduler.Flush()

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("expected UseAsyncEffect to start via scheduler.Spawn")
	}

	cancel()
	scheduler.work.Wait()

	select {
	case <-cancelled:
	default:
		t.Fatal("expected scheduler shutdown to cancel UseAsyncEffect context and drain before returning")
	}
	if !exited.Load() {
		t.Fatal("expected UseAsyncEffect goroutine to finish before scheduler shutdown returned")
	}
}
