package reactive_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/mock"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/ports/tui/tuitest"
)

func TestCreateRootLifecycle(t *testing.T) {
	b := mock.New(80, 24)
	app := tui.New(b)
	env := tuitest.New(t, 80, 24, tuitest.WithEngine(app), tuitest.WithBackend(b))
	root := tui.CreateRoot(app)

	initial := kitex.FC("Initial", func(_ kitex.NoProps) kitex.Node {
		return kitex.Text("initial tree")
	})
	root.Render(initial())
	env.Flush()

	tuitest.ExpectScreen(t, env).ToContainText("initial tree")
	rect, ok := root.Container().(dom.Element).GetBoundingClientRect()
	if !ok {
		t.Fatal("root container has no layout rectangle")
	}
	if rect.Size != (geom.Size{Width: 80, Height: 24}) {
		t.Fatalf("default container size = %v, want 80 × 24", rect.Size)
	}

	var effectCleanups, layoutCleanups int
	updated := kitex.FC("Updated", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() {
				effectCleanups++
			}
		})

		kitex.UseLayoutEffectCleanup(func() func() {
			return func() {
				layoutCleanups++
			}
		})

		return kitex.Text("updated tree")
	})
	root.Render(updated())
	env.Flush()

	tuitest.ExpectScreen(t, env).ToContainText("updated tree").ToNotContainText("initial tree")
	app.Stop()
	if root.Container().(dom.Element).FirstChild() != nil {
		t.Fatal("stopping the engine left the tree mounted")
	}

	root.Unmount()
	if effectCleanups != 1 {
		t.Errorf("effect cleanups = %d, want 1", effectCleanups)
	}
	if layoutCleanups != 1 {
		t.Errorf("layout cleanups = %d, want 1", layoutCleanups)
	}
}

func TestCreateRootContainerStyle(t *testing.T) {
	env := tuitest.New(t, 80, 24)
	s := style.S().Width(style.Cells(32)).Height(style.Cells(6))
	root := tui.CreateRoot(env.Engine, tui.WithContainerStyle(s))
	env.Flush()

	rect, ok := root.Container().(dom.Element).GetBoundingClientRect()
	if !ok {
		t.Fatal("styled root container has no layout rectangle")
	}
	if rect.Size != (geom.Size{Width: 32, Height: 6}) {
		t.Errorf("styled container size = %v, want 32 × 6", rect.Size)
	}
}

func TestCreateRootIn(t *testing.T) {
	env := tuitest.New(t, 80, 24)
	host := element.Box()
	layout := element.Box(host, element.Box("retained sibling"))
	env.Mount(layout)

	root := tui.CreateRootIn(host)
	t.Cleanup(root.Unmount)
	root.Render(kitex.Text("first"))
	tuitest.Expect(t, host).ToHaveTextContent("first")

	root.Render(kitex.Text("second"))
	tuitest.Expect(t, host).ToHaveTextContent("second")

	root.Render(nil)
	if host.FirstChild() != nil {
		t.Fatal("Render(nil) left a child in the container")
	}

	root.Render(kitex.Text("third"))
	tuitest.Expect(t, host).ToHaveTextContent("third")
	root.Unmount()
	root.Render(kitex.Text("ignored"))

	if host.FirstChild() != nil {
		t.Fatal("Render resurrected an unmounted tree")
	}
	if layout.FirstChild() != host {
		t.Fatal("Unmount detached the retained container")
	}
	tuitest.Expect(t, layout).ToHaveTextContent("retained sibling")
}

func TestRootStopDuringLayoutEffect(t *testing.T) {
	env := tuitest.New(t, 80, 24)
	root := tui.CreateRoot(env.Engine)
	var cleanups int

	app := kitex.FC("StopOnMount", func(_ kitex.NoProps) kitex.Node {
		kitex.UseLayoutEffectCleanup(func() func() {
			env.Engine.Stop()

			return func() {
				cleanups++
			}
		})

		return kitex.Text("stopping")
	})
	root.Render(app())

	if cleanups != 1 {
		t.Errorf("cleanup after reentrant stop ran %d times, want 1", cleanups)
	}
}

func TestConcurrentStopWaitsForReconciliation(t *testing.T) {
	env := tuitest.New(t, 80, 24)
	root := tui.CreateRoot(env.Engine)

	inRender := make(chan struct{})
	releaseRender := make(chan struct{})
	var cleanups atomic.Int32
	var blockNext atomic.Bool

	app := kitex.FC("BlockingRender", func(_ kitex.NoProps) kitex.Node {
		kitex.UseLayoutEffectCleanup(func() func() {
			return func() {
				cleanups.Add(1)
			}
		})

		if blockNext.CompareAndSwap(true, false) {
			close(inRender)
			<-releaseRender
		}

		return kitex.Text("mounted")
	})

	root.Render(app())
	env.Flush()

	blockNext.Store(true)
	renderDone := make(chan struct{})
	go func() {
		defer close(renderDone)
		root.Render(app())
	}()

	select {
	case <-inRender:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for reconciliation to start")
	}

	stopDone := make(chan struct{})
	go func() {
		defer close(stopDone)
		env.Engine.Stop()
	}()

	select {
	case <-stopDone:
		t.Fatal("Engine.Stop returned before concurrent reconciliation finished")
	case <-time.After(25 * time.Millisecond):
	}

	close(releaseRender)

	select {
	case <-stopDone:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for Engine.Stop after reconciliation finished")
	}

	if root.Container().(dom.Element).FirstChild() != nil {
		t.Fatal("Engine.Stop returned while Kitex tree was still mounted")
	}
	if got := cleanups.Load(); got != 1 {
		t.Fatalf("cleanups after Engine.Stop = %d, want 1", got)
	}

	select {
	case <-renderDone:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for concurrent Render goroutine to exit")
	}
}

func TestInertRoot(t *testing.T) {
	for _, root := range []*kitex.Root{nil, tui.CreateRootIn(nil)} {
		root.Render(kitex.Text("ignored"))
		root.Unmount()

		if root.Container() != nil {
			t.Fatal("inert root returned a container")
		}
	}
}
