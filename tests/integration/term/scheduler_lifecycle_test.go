package term_test

import (
	"context"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/ui"
)

func TestRender_UnmountDoesNotClobberNewerEngineScheduler(t *testing.T) {
	var first, second scheduler.Scheduler

	b1 := headless.New(80, 24)
	e1 := term.New(b1, term.WithOptions(term.Options{NumWorkers: 2}))
	c1 := element.NewBox(e1.Document())
	e1.Mount(c1)
	mountedc1 := ui.CreateRoot(c1)
	defer mountedc1.Unmount()
	mountedc1.Render(probe(&first))
	e1.Frame()

	if first != e1.Scheduler() {
		t.Fatal("expected internalScheduler to be e1's scheduler after mounting on e1")
	}

	b2 := headless.New(80, 24)
	e2 := term.New(b2, term.WithOptions(term.Options{NumWorkers: 2}))
	defer e2.Stop()
	c2 := element.NewBox(e2.Document())
	e2.Mount(c2)
	mountedc2 := ui.CreateRoot(c2)
	defer mountedc2.Unmount()
	mountedc2.Render(probe(&second))
	e2.Frame()

	if second != e2.Scheduler() || second.IsStopped() {
		t.Fatal("expected internalScheduler to be e2's scheduler after mounting on e2")
	}

	// Unmounting and stopping e1 must not overwrite or clear e2's scheduler.
	mountedc1.Unmount()
	if second != e2.Scheduler() || second.IsStopped() {
		t.Fatal("Unmount(c1) clobbered e2's internalScheduler")
	}

	e1.Stop()
	if second != e2.Scheduler() || second.IsStopped() {
		t.Fatal("e1.Stop() clobbered e2's internalScheduler")
	}

	// Promises must still run cleanly (not pointed at e1's stopped scheduler).
	for i := range 24 {
		p := promise.New(scheduler.WithScheduler(t.Context(), second), func(ctx context.Context) (int, error) {
			return i, nil
		})
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		got, err := p.Await(ctx)
		cancel()
		if err != nil || got != i {
			t.Fatalf("promise %d failed after e1 stopped: (%d, %v)", i, got, err)
		}
	}

	e2.Stop()
	if !second.IsStopped() {
		t.Fatal("second scheduler still running")
	}
}

func TestCreateRoot_ClearsInternalSchedulerOnEngineStop(t *testing.T) {

	b := headless.New(80, 24)
	e := term.New(b, term.WithOptions(term.Options{NumWorkers: 2}))
	host := element.Box()
	e.Mount(element.Box(host))

	root := ui.CreateRoot(host)
	var embedded scheduler.Scheduler
	root.Render(probe(&embedded))
	e.Frame()

	if embedded != e.Scheduler() {
		t.Fatal("expected CreateRoot.Render to bind internalScheduler to engine scheduler")
	}

	// Unmount while the engine is still running, then stop the engine later.
	root.Unmount()
	e.Stop()

	if !embedded.IsStopped() {
		t.Fatal("embedded loop still running")
	}
}

func probe(out *scheduler.Scheduler) kitex.Node {
	render := kitex.FC("SchedulerProbe", func(kitex.NoProps) kitex.Node {
		*out = kitex.UseHost().Scheduler()
		return kitex.Text("probe")
	})
	return render()
}
