package engine

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/scheduler"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
	"github.com/masterkeysrd/kite/internal/trace"
)

type delegatedPort struct {
	dirty  bool
	events []string
}

var _ FrameRunner = (*delegatedPort)(nil)

func (p *delegatedPort) NeedsFrame() bool { return p.dirty }

func (p *delegatedPort) Render(*trace.Tracer) error {
	p.events = append(p.events, "commit")
	p.dirty = false
	return nil
}

type taskQueue struct{ macro, micro func() }

var _ TaskQueue = (*taskQueue)(nil)

func (q *taskQueue) QueueMacrotask(fn func()) { q.macro = fn }
func (q *taskQueue) HasPendingTasks() bool    { return q.macro != nil || q.micro != nil }

func (q *taskQueue) drainMacrotasks(_ int, loop taskInvoker) {
	if q.macro != nil {
		fn := q.macro
		q.macro = nil
		loop.Invoke(fn)
	}
}

func (q *taskQueue) drainMicrotasks(loop taskInvoker) {
	for q.micro != nil {
		fn := q.micro
		q.micro = nil
		loop.Invoke(fn)
	}
}

type frameClock struct {
	now     time.Time
	advance func()
}

var _ FrameTime = frameClock{}

var _ FramePreparation = frameClock{}

func (frameClock) BeforeFrame() {}
func (c frameClock) Advance() {
	if c.advance != nil {
		c.advance()
	}
}

type testFrames struct {
	requested func() bool
	after     func()
}

var _ FrameDriver = testFrames{}

func (f testFrames) FrameState() FrameState {
	return FrameState{Requested: f.requested != nil && f.requested()}
}
func (testFrames) Repaint()              {}
func (testFrames) Tracer() *trace.Tracer { return nil }
func (f testFrames) AfterFrame() {
	if f.after != nil {
		f.after()
	}
}

type testInput[R any] struct {
	dispatch func(R)
	release  func(R)
}

var _ InputHandler[int] = testInput[int]{}

func (testInput[R]) Classify(R) InputKey              { return InputKey{} }
func (testInput[R]) Coalesce(_ InputKey, group []R) R { return group[len(group)-1] }
func (i testInput[R]) Dispatch(raw R)                 { i.dispatch(raw) }
func (i testInput[R]) Release(raw R) {
	if i.release != nil {
		i.release(raw)
	}
}

func (c frameClock) Now() time.Time { return c.now }

func TestFrameDuringAwait(t *testing.T) {
	port := &delegatedPort{dirty: true}
	clock := RealClock()
	queue := NewScheduler(1, clock, 0, nil)
	loop := Loop[any]{
		MacroTaskBudget: 1,
		Runner:          port,
		Scheduler:       queue,
		Clock:           frameClock{},
		Driver:          testFrames{},
	}
	ctx := scheduler.WithScheduler(t.Context(), queue)
	p, finish := promise.Deferred[int](ctx)
	defer queue.Stop(time.Second)
	started := make(chan struct{})
	result := promise.Go(ctx, func(worker context.Context) error {
		close(started)
		if n, err := p.Await(worker); err != nil || n != 42 {
			t.Errorf("Await = %d, %v", n, err)
		}
		return nil
	})
	result.Finally(func() { port.events = append(port.events, "complete") })
	<-started
	queue.QueueMacrotask(func() { port.events = append(port.events, "task") })
	if err := loop.Frame(nil); err != nil {
		t.Fatal(err)
	}
	finish(42, nil)
	queue.Wait()
	if _, err := result.Await(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(port.events, []string{"task", "commit"}) {
		t.Fatalf("before checkpoint: %v", port.events)
	}
	loop.Checkpoint()
	if !slices.Equal(port.events, []string{"task", "commit", "complete"}) {
		t.Fatalf("after checkpoint: %v", port.events)
	}
}

func TestDocumentTaskScope(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		doc := internaldom.NewDocument()
		done := make(chan struct{})
		loop := Loop[int]{
			Inbox:     NewInbox(func(int) InputKey { return InputKey{} }),
			Runner:    &delegatedPort{},
			Scheduler: &Scheduler{},
			Clock:     frameClock{},
			Driver:    testFrames{},
		}
		loop.SetDone(done)
		fixture := domtest.NewStandaloneHost(doc, nil, &loop)
		internaldom.BindHost(doc, fixture)
		body := doc.Body()
		target := fixture.NewEventTarget()
		controller := fixture.NewAbortController()
		sub := target.AddEventListener("probe", func(event.Event) {})
		checkIdle := func(phase string) {
			t.Helper()
			var want any
			if checkTasks {
				want = "kite: DOM access while the document loop is idle"
			}
			for _, tc := range []struct {
				name string
				call func()
			}{
				{"document", func() { doc.Body() }},
				{"node", func() { body.FirstChild() }},
				{"element", func() { body.SetID("idle") }},
				{name: "register", call: func() { target.AddEventListener("probe", nil) }},
				{name: "cancel", call: sub.Cancel},
				{name: "abort", call: func() { controller.Abort() }},
				{name: "dispatch", call: func() {
					target.DispatchEvent(event.New("test", event.Init{}))
				}},
			} {
				result := make(chan any, 1)
				go func() {
					defer func() { result <- recover() }()
					tc.call()
				}()
				if got := <-result; got != want {
					t.Errorf("%s/%s: got %v, want %v", phase, tc.name, got, want)
				}
			}
		}
		go func() {
			if err := loop.Run(t.Context()); err != nil {
				t.Error(err)
			}
		}()
		synctest.Wait()
		checkIdle("waiting")
		loop.PostMacro(func() {
			doc.Body().SetID("running")
			close(done)
		})
		<-done
		synctest.Wait()
		checkIdle("stopped")
		loop.RunLifecycle(func() { doc.Body().SetID("cleanup") })
		checkIdle("after cleanup")
	})
}

func TestLoopWritableCallbacks(t *testing.T) {
	for _, name := range []string{"event", "timer", "post", "microtask", "animation"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				queue := &Scheduler{}
				loop := &Loop[int]{
					Inbox:     NewInbox(func(int) InputKey { return InputKey{} }),
					Scheduler: queue,
					Runner:    &delegatedPort{},
					Clock:     frameClock{},
					Driver:    testFrames{},
				}
				doc := internaldom.NewDocument()
				fixture := domtest.NewStandaloneHost(doc, nil, loop)
				internaldom.BindHost(doc, fixture)
				body := doc.Body()
				body.SetID("setup")
				called := false
				mutate := func() {
					if doc.Body().ID() != "setup" {
						t.Error("setup ID not preserved")
					}
					body.SetID(name)
					called = doc.GetElementByID(name) == body
				}
				body.AddEventListener(event.EventClick, func(event.Event) { mutate() })
				loop.Handler = testInput[int]{dispatch: func(int) {
					ev := event.New(event.EventClick, event.Init{Bubbles: true})
					internaldom.Dispatch(doc, ev, []event.EventTarget{body})
				}}
				loop.taskScope.leave()
				switch name {
				case "event":
					loop.Post(1)
				case "timer":
					queue.SetTimeout(mutate, 0)
					synctest.Wait()
				case "post":
					loop.PostMacro(mutate)
				case "microtask":
					queue.QueueMicrotask(mutate)
				case "animation":
					loop.RequestAnimationFrame(func(time.Time) { mutate() })
				}
				if _, err := loop.turn(); err != nil || !called {
					t.Errorf("mutation completed = %v, turn error = %v", called, err)
				}
			})
		})
	}
}

func TestLoopPostMacroBeforeRun(t *testing.T) {
	for _, count := range []int{1, 1000} {
		done := make(chan struct{})
		var got []int
		loop := Loop[int]{
			Inbox:     NewInbox(func(int) InputKey { return InputKey{} }),
			Runner:    &delegatedPort{},
			Scheduler: &Scheduler{},
			Clock:     frameClock{},
			Driver:    testFrames{},
			Handler:   testInput[int]{dispatch: func(i int) { got = append(got, i) }},
		}
		loop.SetDone(done)
		for i := range count {
			loop.PostMacro(func() { got = append(got, count+i) })
			loop.Post(i)
		}
		loop.PostMacro(func() { close(done) })
		if err := loop.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		if len(got) != 2*count {
			t.Fatalf("got %d tasks, want %d", len(got), 2*count)
		}
		for i, v := range got {
			if v != i {
				t.Fatalf("task %d = %d", i, v)
			}
		}
	}
}

func TestLoopBufferedInput(t *testing.T) {
	for _, count := range []int{1, 3, 500} {
		input := make(chan int, 2*count)
		for i := range count {
			input <- i
			input <- -i - 1
		}
		close(input)
		var discrete, samples []int
		loop := Loop[int]{
			Inbox: NewInbox(func(raw int) InputKey {
				if raw < 0 {
					return InputKey{Kind: Motion}
				}
				return InputKey{}
			}),
			Input:     input,
			Scheduler: &Scheduler{},
			Runner:    &delegatedPort{},
			Clock:     frameClock{},
			Driver:    testFrames{},
		}
		loop.Handler = testInput[int]{dispatch: func(raw int) {
			if raw < 0 {
				samples = append(samples, loop.Coalesced()...)
			} else {
				discrete = append(discrete, raw)
			}
		}}
		if err := loop.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		if len(discrete) != count || len(samples) != count {
			t.Fatalf("got %d discrete and %d samples, want %d each", len(discrete), len(samples), count)
		}
		for i := range count {
			if discrete[i] != i || samples[i] != -i-1 {
				t.Fatalf("index %d: discrete %d, sample %d", i, discrete[i], samples[i])
			}
		}
	}
}

func TestLoopMouseButtonOrder(t *testing.T) {
	classify := func(raw string) InputKey {
		switch raw {
		case "down", "up":
			return InputKey{Kind: ButtonChange}
		case "drag1", "drag2":
			return InputKey{Kind: Motion, Button: event.ButtonLeft}
		case "key":
			return InputKey{}
		}

		return InputKey{Kind: Motion}
	}

	for _, mode := range []string{"single", "batch"} {
		t.Run(mode, func(t *testing.T) {
			var got, released []string
			loop := Loop[string]{
				Inbox:     NewInbox(classify),
				Scheduler: &Scheduler{},
				Runner:    &delegatedPort{},
				Driver:    testFrames{},
				Clock:     frameClock{},
				Handler: testInput[string]{
					dispatch: func(raw string) { got = append(got, raw) },
					release:  func(raw string) { released = append(released, raw) },
				},
			}

			batch := []string{"key", "hover", "down", "drag1", "drag2", "up", "move"}
			if mode == "batch" {
				loop.PostBatch(batch)
			} else {
				for _, raw := range batch {
					loop.Post(raw)
				}
			}

			for range 3 {
				if _, err := loop.turn(); err != nil {
					t.Fatal(err)
				}
			}

			want := []string{"key", "hover", "down", "drag2", "up", "move"}
			if !slices.Equal(got, want) || !slices.Equal(released, batch) {
				t.Fatalf("dispatch %v, release %v; want %v, %v", got, released, want, batch)
			}
		})
	}
}

func TestLoopTurnOrder(t *testing.T) {
	for _, kind := range []string{"motion", "resize"} {
		t.Run(kind, func(t *testing.T) {
			port := &delegatedPort{}
			queue := &Scheduler{}
			record := func(s string) { port.events = append(port.events, s) }
			loop := Loop[string]{
				Inbox: NewInbox(func(raw string) InputKey {
					switch raw {
					case "motion":
						return InputKey{Kind: Motion}
					case "resize":
						return InputKey{Kind: Resize}
					}
					return InputKey{}
				}),
				Scheduler:   queue,
				Runner:      port,
				Clock:       frameClock{},
				Preparation: frameClock{advance: func() { record("advance") }},
				Driver:      testFrames{after: func() { record("after") }},
				Handler: testInput[string]{dispatch: func(raw string) {
					record(raw)
					if raw == "key" {
						queue.QueueMicrotask(func() { record("micro") })
					}
				}},
			}
			loop.PostMacro(func() { record("macro") })
			loop.Post(kind)
			loop.Post("key")
			loop.Post(kind)
			loop.QueueScroll(func() { record("scroll") })
			loop.RequestAnimationFrame(func(time.Time) {
				record("raf")
				loop.RequestAnimationFrame(func(time.Time) { record("next") })
			})
			for i, want := range [][]string{
				{"key", "micro", kind, "scroll", "advance", "raf", "commit", "after"},
				{"macro", "advance", "next", "commit", "after"},
				nil,
			} {
				port.events = nil
				if _, err := loop.turn(); err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(port.events, want) {
					t.Fatalf("turn %d: got %v, want %v", i, port.events, want)
				}
			}
		})
	}
}

func TestLoopMicrotaskSnapshotOrder(t *testing.T) {
	for _, count := range []int{1, 16, 1000} {
		queue := &Scheduler{}
		loop := Loop[int]{Scheduler: queue}
		var got []int
		queue.QueueMacrotask(func() {
			for i := range count {
				queue.QueueMicrotask(func() {
					got = append(got, i)
					queue.QueueMicrotask(func() { got = append(got, count+i) })
				})
			}
		})
		queue.QueueMacrotask(func() { got = append(got, 2*count) })
		queue.drainMacrotasks(2, &loop)
		if len(got) != 2*count+1 || queue.HasPendingTasks() {
			t.Fatalf("got %d callbacks, pending %v", len(got), queue.HasPendingTasks())
		}
		for i, v := range got {
			if i != v {
				t.Fatalf("callback %d: got %d", i, v)
			}
		}
	}
}

func TestLoopCheckpointReentry(t *testing.T) {
	for _, count := range []int{1, 3} {
		queue := &Scheduler{}
		loop := &Loop[any]{Scheduler: queue}
		var got []string
		queue.QueueMicrotask(func() {
			if loop.depth != 1 || !loop.checking {
				t.Errorf("microtask depth %d, checking %v", loop.depth, loop.checking)
			}
			got = append(got, "start")
			queue.QueueMicrotask(func() { got = append(got, "queued") })
			for range count {
				loop.Checkpoint()
			}
			got = append(got, "end")
		})
		loop.Checkpoint()
		want := []string{"start", "end", "queued"}
		if !slices.Equal(got, want) || loop.depth != 0 || loop.checking {
			t.Fatalf("got %v, depth %d, checking %v", got, loop.depth, loop.checking)
		}
	}
}

func TestLoopListenerCheckpoint(t *testing.T) {
	for _, tc := range []struct {
		name  string
		first int
	}{
		{"same target", 1},
		{"parent capture then target", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			queue := &Scheduler{}
			loop := &Loop[any]{Scheduler: queue}
			doc := internaldom.NewDocument()
			fixture := domtest.NewStandaloneHost(doc, nil, loop)
			internaldom.BindHost(doc, fixture)
			parent := internaldom.NewElement(doc, "parent", nil)
			target := internaldom.NewElement(doc, "target", nil)
			parent.AppendChild(target)
			path := []event.EventTarget{parent, target}
			var got []string
			first := func(event.Event) {
				got = append(got, "first")
				queue.QueueMicrotask(func() {
					got = append(got, "micro")
					queue.QueueMicrotask(func() { got = append(got, "nested") })
				})
			}
			path[tc.first].AddEventListener(event.EventClick, first, event.Capture())
			path[1].AddEventListener(event.EventClick, func(event.Event) {
				got = append(got, "second")
			})
			loop.Inbox = NewInbox(func(any) InputKey { return InputKey{} })
			loop.Handler = testInput[any]{dispatch: func(any) {
				ev := event.New(event.EventClick, event.Init{Bubbles: true})
				internaldom.Dispatch(doc, ev, path)
			}}
			loop.Post(event.EventClick)
			loop.task()
			want := []string{"first", "micro", "nested", "second"}
			if !slices.Equal(got, want) {
				t.Fatalf("order = %v, want %v", got, want)
			}
		})
	}
}

func TestFrameLoopDrivesDelegatedPort(t *testing.T) {
	port := &delegatedPort{}
	queue := &taskQueue{}
	clock := frameClock{now: time.Unix(10, 0)}
	requested := false
	loop := Loop[any]{
		Runner:    port,
		Scheduler: queue,
		Clock:     clock,
		Driver: testFrames{
			requested: func() bool { return requested },
			after: func() {
				port.events = append(port.events, "after")
				requested = false
			},
		},
	}
	queue.macro = func() {
		port.events = append(port.events, "macro")
		queue.micro = func() {
			port.events = append(port.events, "micro")
			port.dirty = true
		}
	}
	checkFrame := func(want []string) {
		t.Helper()
		port.events = nil
		if err := loop.Frame(nil); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(port.events, want) {
			t.Fatalf("frame events = %v, want %v", port.events, want)
		}
	}
	checkFrame([]string{"macro", "micro", "commit", "after"})
	checkFrame(nil)
	loop.RequestAnimationFrame(func(now time.Time) {
		if now != clock.now {
			t.Errorf("RAF time = %v, want %v", now, clock.now)
		}
		port.events = append(port.events, "raf")
	})
	checkFrame([]string{"raf", "commit", "after"})
	requested = true
	checkFrame([]string{"commit", "after"})
	checkFrame(nil)
}

type benchRunner struct{ dirty bool }

func (r *benchRunner) NeedsFrame() bool { return r.dirty }
func (r *benchRunner) Render(*trace.Tracer) error {
	r.dirty = false
	return nil
}

type benchFrames struct{}

var _ FrameDriver = benchFrames{}

func (benchFrames) FrameState() FrameState { return FrameState{} }
func (benchFrames) Repaint()               {}
func (benchFrames) AfterFrame()            {}
func (benchFrames) Tracer() *trace.Tracer  { return nil }

type benchScheduler struct{}

var _ TaskQueue = benchScheduler{}

func (benchScheduler) QueueMacrotask(func()) {}
func (benchScheduler) HasPendingTasks() bool { return false }

func (benchScheduler) drainMacrotasks(int, taskInvoker) {}
func (benchScheduler) drainMicrotasks(taskInvoker)      {}

func BenchmarkLoopNativeDispatchThreeListeners(b *testing.B) {
	doc := internaldom.NewDocument()
	loop := &Loop[any]{Scheduler: &Scheduler{}}
	fixture := domtest.NewStandaloneHost(doc, nil, loop)
	internaldom.BindHost(doc, fixture)
	parent := internaldom.NewElement(doc, "parent", nil)
	target := internaldom.NewElement(doc, "target", nil)
	parent.AppendChild(target)
	path := []event.EventTarget{parent, target}
	calls := 0
	listener := func(event.Event) { calls++ }
	parent.AddEventListener(event.EventClick, listener, event.Capture())
	target.AddEventListener(event.EventClick, listener)
	parent.AddEventListener(event.EventClick, listener)
	e := event.New(event.EventClick, event.Init{Bubbles: true})
	internaldom.Dispatch(doc, e, path)
	calls = 0
	b.ReportAllocs()
	for b.Loop() {
		internaldom.Dispatch(doc, e, path)
	}
	if calls != 3*b.N {
		b.Fatalf("got %d listener calls, want %d", calls, 3*b.N)
	}
}

func BenchmarkFrameLoop_Idle(b *testing.B) {
	loop := Loop[any]{
		Runner:    &benchRunner{},
		Scheduler: benchScheduler{},
		Clock:     frameClock{now: time.Unix(10, 0)},
		Driver:    benchFrames{},
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = loop.Frame(nil)
	}
}

func BenchmarkFrameLoop_DirtyCommit(b *testing.B) {
	runner := &benchRunner{}
	loop := Loop[any]{
		Runner:    runner,
		Scheduler: benchScheduler{},
		Clock:     frameClock{now: time.Unix(10, 0)},
		Driver:    benchFrames{},
	}
	b.ReportAllocs()
	for b.Loop() {
		runner.dirty = true
		_ = loop.Frame(nil)
	}
}

func BenchmarkFrameLoop_RAF(b *testing.B) {
	loop := Loop[any]{
		Runner:    &benchRunner{},
		Scheduler: benchScheduler{},
		Clock:     frameClock{now: time.Unix(10, 0)},
		Driver:    benchFrames{},
	}
	var ticks int
	cb := func(time.Time) { ticks++ }
	b.ReportAllocs()
	for b.Loop() {
		loop.RequestAnimationFrame(cb)
		_ = loop.Frame(nil)
	}
	_ = ticks
}

func TestLoopAnimationCancellation(t *testing.T) {
	for _, cancelled := range []int{0, 1} {
		loop := Loop[any]{Clock: frameClock{}, Scheduler: &Scheduler{}}
		var got []int
		for i := range 2 {
			cancel := loop.RequestAnimationFrame(func(time.Time) { got = append(got, i) })
			if i == cancelled {
				cancel()
			}
		}
		if !loop.HasPendingRAF() {
			t.Fatal("live callback was hidden by cancellation")
		}
		loop.runAnimationFrames(nil)
		if !slices.Equal(got, []int{1 - cancelled}) || loop.HasPendingRAF() {
			t.Fatalf("cancelled %d, got %v", cancelled, got)
		}
	}
}

func TestFrameLoopReleasesCancelledCallbacks(t *testing.T) {
	var loop Loop[any]
	cancel := loop.RequestAnimationFrame(func(time.Time) {})
	cancelled := loop.rafCallbacks[0]
	cancel()
	if cancelled.fn.Load() != nil || cancelled.callback != nil {
		t.Fatal("cancel retained the animation callback")
	}
	loop.RequestAnimationFrame(func(time.Time) {})
	pending := loop.rafCallbacks[1]
	loop.ClearRAF()
	if pending.fn.Load() != nil || loop.HasPendingRAF() {
		t.Fatal("clearing the queue retained a callback")
	}
}
