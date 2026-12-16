package kitex_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

func TestInertRoot(t *testing.T) {
	for _, root := range []*kitex.Root{nil, kitex.CreateRoot(nil, nil)} {
		root.Render(kitex.Text("ignored"))
		root.Unmount()

		if root.Container() != nil {
			t.Fatal("inert root returned a container")
		}
	}
}

func TestRootUnmountDuringLayoutEffect(t *testing.T) {
	root := newTestRoot(t)
	var cleanups int

	app := kitex.FC("StopOnMount", func(_ kitex.NoProps) kitex.Node {
		kitex.UseLayoutEffectCleanup(func() func() {
			root.Unmount()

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

func TestConcurrentUnmountWaitsForReconciliation(t *testing.T) {
	root := newTestRoot(t)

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
		root.Unmount()
	}()

	select {
	case <-stopDone:
		t.Fatal("Root.Unmount returned before concurrent reconciliation finished")
	case <-time.After(25 * time.Millisecond):
	}

	close(releaseRender)

	select {
	case <-stopDone:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for Root.Unmount after reconciliation finished")
	}

	if len(root.container.Children) != 0 {
		t.Fatal("Root.Unmount returned while Kitex tree was still mounted")
	}
	if got := cleanups.Load(); got != 1 {
		t.Fatalf("cleanups after Root.Unmount = %d, want 1", got)
	}

	select {
	case <-renderDone:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for concurrent Render goroutine to exit")
	}
}

func TestRootRetainsContainer(t *testing.T) {
	h := new(kitextest.MemoryHost)
	container, layout := new(kitextest.MemoryNode), new(kitextest.MemoryNode)
	h.AppendChild(layout, container)
	h.AppendChild(layout, h.NewText("retained sibling"))

	root := kitex.CreateRoot(h, container)
	t.Cleanup(root.Unmount)
	render := func(node kitex.Node) {
		root.Render(node)
		h.Flush()
	}
	render(kitex.Text("first"))
	if got := container.Text(); got != "first" {
		t.Fatalf("initial text = %q", got)
	}

	render(kitex.Text("second"))
	if got := container.Text(); got != "second" {
		t.Fatalf("updated text = %q", got)
	}

	render(nil)
	if len(container.Children) != 0 {
		t.Fatal("Render(nil) left a child in the container")
	}

	render(kitex.Text("third"))
	if got := container.Text(); got != "third" {
		t.Fatalf("text after remount = %q", got)
	}
	root.Unmount()
	root.Render(kitex.Text("ignored"))

	if len(container.Children) != 0 {
		t.Fatal("Render resurrected an unmounted tree")
	}
	if layout.First() != container {
		t.Fatal("Unmount detached the retained container")
	}
	if got := layout.Text(); got != "retained sibling" {
		t.Fatalf("layout after unmount = %q", got)
	}
}
