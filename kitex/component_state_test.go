package kitex_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

func TestDestroy_RunsAllCleanups(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.Loop = scheduler

	cleanup1Called := false
	cleanup2Called := false

	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() { cleanup1Called = true }
		})

		kitex.UseLayoutEffectCleanup(func() func() {
			return func() { cleanup2Called = true }
		})

		return testBox()
	})

	root.Render(comp())
	scheduler.Flush()

	root.Render(nil) // Destroy/unmount

	if !cleanup1Called {
		t.Error("expected UseEffectCleanup cleanup to run")
	}
	if !cleanup2Called {
		t.Error("expected UseLayoutEffectCleanup cleanup to run")
	}
}

func TestDestroy_RecursiveChildren(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.Loop = scheduler

	childCleanupCalled := false
	childComp := kitex.FC("ChildComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() { childCleanupCalled = true }
		})
		return testBox()
	})

	parentComp := kitex.FC("ParentComp", func(_ kitex.NoProps) kitex.Node {
		return testBox(childComp())
	})

	root.Render(parentComp())
	scheduler.Flush()

	root.Render(nil) // Destroy/unmount

	if !childCleanupCalled {
		t.Error("expected nested child component cleanup to run on unmount")
	}
}

func BenchmarkDestroy(b *testing.B) {
	host := new(kitextest.MemoryHost)
	scheduler := host

	var buildTree func(depth int) kitex.Node
	buildTree = func(depth int) kitex.Node {
		if depth <= 0 {
			return testBox()
		}
		c := kitex.FC("Child", func(_ kitex.NoProps) kitex.Node {
			kitex.UseEffectCleanup(func() func() {
				return func() {}
			})
			return testBox(buildTree(depth - 1))
		})
		return c()
	}

	for b.Loop() {
		root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
		root.Render(buildTree(5))
		host.Flush()
		scheduler.Flush()
		root.Render(nil) // Destroy
		host.Flush()
	}
}

func BenchmarkComponentInstantiation(b *testing.B) {
	kitex.EnableDevMode = false
	host := new(kitextest.MemoryHost)

	type MyButtonProps struct {
		Label string
	}

	myButton := kitex.FC("MyButton", func(props MyButtonProps) kitex.Node {
		return testBox(kitex.Text(props.Label))
	})

	for b.Loop() {
		compNode := myButton.Props(MyButtonProps{Label: "click me"})
		root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
		root.Render(compNode)
		host.Flush()
		root.Unmount()
	}
}

// BenchmarkComponentUpdate measures the performance of calling Update on a component with hooks.
func BenchmarkComponentUpdate(b *testing.B) {
	host := new(kitextest.MemoryHost)

	myCounter := kitex.FC("Counter", func(props kitex.NoProps) kitex.Node {
		getVal, setVal := kitex.UseState(0)
		if getVal() < 100 {
			setVal(getVal() + 1)
		}
		return testBox()
	})

	// Initial render
	node1 := myCounter()
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	root.Render(node1)
	host.Flush()

	for b.Loop() {
		node2 := myCounter()
		root.Render(node2)
		host.Flush()
	}
}

func TestReconcilerKeylessWarnings(t *testing.T) {
	kitex.EnableDevMode = true
	defer func() { kitex.EnableDevMode = false }()

	var buf bytes.Buffer
	handler := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})
	logger := slog.New(handler)

	oldLogger := log.Logger()
	log.SetLogger(logger)
	defer log.SetLogger(oldLogger)

	root := newTestRoot(t)

	// Test 1: Fragment returned by component with keyless child elements
	KeylessComp := kitex.FC("KeylessComp", func(props kitex.NoProps) kitex.Node {
		return kitex.Fragment(
			testSpan(testProps{ID: "child1"}),
			testSpan(testProps{ID: "child2"}),
		)
	})

	root.Render(KeylessComp())
	if !strings.Contains(buf.String(), "Component returned a fragment containing child nodes without explicit keys") {
		t.Errorf("expected warning for keyless fragment siblings, got log: %s", buf.String())
	}
	buf.Reset()

	// Test 2: Tag mismatch replacement on keyless root nodes
	root.Render(testSpan(testProps{ID: "keyless-span"}))
	buf.Reset()
	root.Render(boxWith(testProps{ID: "keyless-box"}))
	if !strings.Contains(buf.String(), "Keyless type mismatch replacement detected") {
		t.Errorf("expected warning for keyless type mismatch replacement, got log: %s", buf.String())
	}
	buf.Reset()

	// Test 3: Keyless node shifting in dynamic list reconciliation
	// We set up a list where keyless nodes shift.
	// Frame 1: [Span1, Box1, Span2]
	root.Render(boxWith(testProps{ID: "list-parent"},
		testSpan(testProps{ID: "s1"}),
		boxWith(testProps{ID: "b1"}),
		testSpan(testProps{ID: "s2"}),
	))
	buf.Reset()

	// Frame 2: [Box2, Span1, Box1, Box3] - this forces Box1 to shift
	root.Render(boxWith(testProps{ID: "list-parent"},
		boxWith(testProps{ID: "b2"}),
		testSpan(testProps{ID: "s1"}),
		boxWith(testProps{ID: "b1"}),
		boxWith(testProps{ID: "b3"}),
	))

	if !strings.Contains(buf.String(), "Keyless node shifting detected") {
		t.Errorf("expected warning for keyless node shifting, got log: %s", buf.String())
	}
}
