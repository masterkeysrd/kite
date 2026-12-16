package kitex_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

func TestReconciler_Case2InsertBeforeRefOutdated(t *testing.T) {
	root := newTestRoot(t)

	var setCondition func(bool)

	// Inner Component that returns either a Span or a Box based on a condition
	DynamicComp := kitex.FC("DynamicComp", func(props kitex.NoProps) kitex.Node {
		cond, setCond := kitex.UseState(true)
		setCondition = setCond
		if cond() {
			return testSpan(testProps{ID: "child-span"})
		}
		return boxWith(testProps{ID: "child-box"})
	})

	// Initial render:
	// A list: [DynamicComp]
	// DynamicComp renders to a Span.
	root.Render(boxWith(testProps{ID: "parent"}, DynamicComp()))

	parentReal := root.container.First()
	if parentReal.First() == nil || parentReal.First().Tag != "span" {
		t.Fatalf("expected span child initially")
	}

	// Update render:
	// A list: [Span(ID: "new-span"), DynamicComp]
	// In the same pass, setCondition is false, so DynamicComp renders to a Box.
	// Since DynamicComp is at the end of both old and new lists, Case 2 matches:
	// oldEndNode (DynamicComp) == newEndNode (DynamicComp).
	// During Case 2's reconcile:
	// DynamicComp updates from rendering Span to Box. The Span is replaced with a Box (Case 3 inside the nested reconcile).
	// Thus, the old real node (the Span) is unmounted and removed.
	// The new real node is a Box.
	// Then, Case 2 finishes, and we have the remaining new child (new-span) to insert.
	// The reconciler inserts it before the first real node of DynamicComp.
	// If insertBeforeRef was not updated, it would try to insert before the old detached Span, causing a panic.
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("reconciler panicked during insertion before updated end node: %v", r)
		}
	}()

	// We trigger both: set condition to false AND prepend a new span.
	setCondition(false)
	root.Render(boxWith(testProps{ID: "parent"},
		testSpan(testProps{ID: "new-span"}),
		DynamicComp(),
	))

	// Verify the final DOM structure
	var childIDs []string
	for _, child := range parentReal.Children {
		childIDs = append(childIDs, child.NodeID)
	}
	expectedIDs := []string{"new-span", "child-box"}
	if !reflect.DeepEqual(childIDs, expectedIDs) {
		t.Errorf("expected child IDs %v, got %v", expectedIDs, childIDs)
	}
}

func TestReconciler_Case4InsertBeforeRefFallback(t *testing.T) {
	root := newTestRoot(t)

	EmptyComp := kitex.FC("EmptyComp", func(props kitex.NoProps) kitex.Node {
		return nil
	})

	// Initial render: [EmptyComp, EndNode, FixedEnd]
	root.Render(boxWith(testProps{ID: "parent"},
		EmptyComp(),
		testSpan(testProps{ID: "end"}),
		testSpan(testProps{ID: "fixed-end"}),
	))

	parentReal := root.container.First()
	var initialIDs []string
	for _, child := range parentReal.Children {
		initialIDs = append(initialIDs, child.NodeID)
	}
	expectedInit := []string{"end", "fixed-end"}
	if !reflect.DeepEqual(initialIDs, expectedInit) {
		t.Fatalf("expected initial IDs %v, got %v", expectedInit, initialIDs)
	}

	// Reconcile to: [EndNode, NewNode, FixedEnd]
	// This triggers Case 2 for FixedEnd (updating insertBeforeRef to FixedEnd).
	// Then Case 4 for EndNode (oldEndNode == newStartNode).
	// EndNode is moved before EmptyComp (which has no real DOM nodes).
	// It must fall back to insertBeforeRef (FixedEnd).
	// If it doesn't, EndNode is inserted at the end (after FixedEnd).
	root.Render(boxWith(testProps{ID: "parent"},
		testSpan(testProps{ID: "end"}),
		testSpan(testProps{ID: "new-node"}),
		testSpan(testProps{ID: "fixed-end"}),
	))

	var finalIDs []string
	for _, child := range parentReal.Children {
		finalIDs = append(finalIDs, child.NodeID)
	}
	expectedFinal := []string{"end", "new-node", "fixed-end"}
	if !reflect.DeepEqual(finalIDs, expectedFinal) {
		t.Errorf("expected final IDs %v, got %v", expectedFinal, finalIDs)
	}
}

func TestReconciler_Case5InsertBeforeRefFallback(t *testing.T) {
	root := newTestRoot(t)

	EmptyComp := kitex.FC("EmptyComp", func(props kitex.NoProps) kitex.Node {
		return nil
	})

	// Initial render: [EmptyComp, MatchedNode, FixedEnd]
	root.Render(boxWith(testProps{ID: "parent"},
		EmptyComp(),
		testSpan(testProps{ID: "matched", Key: "m"}),
		testSpan(testProps{ID: "fixed-end"}),
	))

	parentReal := root.container.First()
	var initialIDs []string
	for _, child := range parentReal.Children {
		initialIDs = append(initialIDs, child.NodeID)
	}
	t.Logf("Initial DOM IDs: %v", initialIDs)

	// Reconcile to: [MatchedNode, NewNode, FixedEnd]
	root.Render(boxWith(testProps{ID: "parent"},
		testSpan(testProps{ID: "matched", Key: "m"}),
		testSpan(testProps{ID: "new-node"}),
		testSpan(testProps{ID: "fixed-end"}),
	))

	var finalIDs []string
	for _, child := range parentReal.Children {
		finalIDs = append(finalIDs, child.NodeID)
	}
	t.Logf("Final DOM IDs: %v", finalIDs)

	expectedFinal := []string{"matched", "new-node", "fixed-end"}
	if !reflect.DeepEqual(finalIDs, expectedFinal) {
		t.Errorf("expected final IDs %v, got %v", expectedFinal, finalIDs)
	}
}

func collectChildText(parent *kitextest.MemoryNode) string {
	var sb strings.Builder
	for _, child := range parent.Children {
		sb.WriteString(child.Text())
	}
	return sb.String()
}

func TestLateChildInsideFragmentKeepsItsPosition(t *testing.T) {
	root := newTestRoot(t)

	var set func(bool)
	late := kitex.FC("Late", func(_ kitex.NoProps) kitex.Node {
		on, setOn := kitex.UseState(false)
		set = setOn
		if !on() {
			return nil
		}
		return kitex.Text("LATE")
	})

	root.Render(testBox(kitex.Text("FIRST"),
		kitex.Fragment(
			kitex.Fragment(
				late(),
			),
		),
		kitex.Text("LAST"),
	))

	parentEl := root.container.First()
	if got := collectChildText(parentEl); got != "FIRSTLAST" {
		t.Fatalf("initial render: want %q, got %q", "FIRSTLAST", got)
	}

	set(true)

	if got := collectChildText(parentEl); got != "FIRSTLATELAST" {
		t.Fatalf("after late state update inside nested Fragment: want %q, got %q", "FIRSTLATELAST", got)
	}
}

func TestLateChildBetweenEmptySiblingComponentsKeepsItsPosition(t *testing.T) {
	root := newTestRoot(t)

	emptyBefore := kitex.FC("EmptyBefore", func(_ kitex.NoProps) kitex.Node {
		return nil
	})
	emptyAfter := kitex.FC("EmptyAfter", func(_ kitex.NoProps) kitex.Node {
		return nil
	})

	var set1, set2 func(bool)
	late1 := kitex.FC("Late1", func(_ kitex.NoProps) kitex.Node {
		on, setOn := kitex.UseState(false)
		set1 = setOn
		if !on() {
			return nil
		}
		return kitex.Text("LATE1")
	})
	late2 := kitex.FC("Late2", func(_ kitex.NoProps) kitex.Node {
		on, setOn := kitex.UseState(false)
		set2 = setOn
		if !on() {
			return nil
		}
		return kitex.Text("LATE2")
	})

	root.Render(testBox(kitex.Text("FIRST"),
		emptyBefore(),
		late1(),
		emptyAfter(),
		late2(),
		emptyAfter(),
		kitex.Text("LAST"),
	))

	parentEl := root.container.First()
	if got := collectChildText(parentEl); got != "FIRSTLAST" {
		t.Fatalf("initial render: want %q, got %q", "FIRSTLAST", got)
	}

	// Activate late2 first, then late1, verifying late1 anchors before late2 (not after it).
	set2(true)
	if got := collectChildText(parentEl); got != "FIRSTLATE2LAST" {
		t.Fatalf("after late2 activates: want %q, got %q", "FIRSTLATE2LAST", got)
	}

	set1(true)
	if got := collectChildText(parentEl); got != "FIRSTLATE1LATE2LAST" {
		t.Fatalf("after late1 activates before late2: want %q, got %q", "FIRSTLATE1LATE2LAST", got)
	}
}

func TestLateChildInsideProviderAndWrapperUnmountsCleanly(t *testing.T) {
	root := newTestRoot(t)

	ctx := kitex.CreateContext("P:")
	var setLate func(bool)
	late := kitex.FC("Late", func(_ kitex.NoProps) kitex.Node {
		on, setOn := kitex.UseState(false)
		setLate = setOn
		prefix := kitex.UseContext(ctx)
		if !on() {
			return nil
		}
		return kitex.Text(prefix + "LATE")
	})

	wrapper := kitex.FC("Wrapper", func(_ kitex.NoProps) kitex.Node {
		return kitex.Fragment(late())
	})

	var setShowWrapper func(bool)
	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		show, setShow := kitex.UseState(true)
		setShowWrapper = setShow
		if !show() {
			return testBox(kitex.Text("FIRST"), kitex.Text("LAST"))
		}
		return testBox(kitex.Text("FIRST"),
			ctx.Provider("CTX:", wrapper()),
			kitex.Text("LAST"),
		)
	})

	root.Render(app())
	parentEl := root.container.First()
	if got := collectChildText(parentEl); got != "FIRSTLAST" {
		t.Fatalf("initial render: want %q, got %q", "FIRSTLAST", got)
	}

	setLate(true)
	if got := collectChildText(parentEl); got != "FIRSTCTX:LATELAST" {
		t.Fatalf("after late activates: want %q, got %q", "FIRSTCTX:LATELAST", got)
	}

	// Unmounting the wrapper/provider after late mounted on its own must remove late's DOM node.
	setShowWrapper(false)
	if got := collectChildText(parentEl); got != "FIRSTLAST" {
		t.Fatalf("after unmounting wrapper: want %q, got %q", "FIRSTLAST", got)
	}
}

func TestLateChildKeepsItsPosition(t *testing.T) {
	root := newTestRoot(t)

	var set func(bool)
	late := kitex.FC("Late", func(_ kitex.NoProps) kitex.Node {
		on, setOn := kitex.UseState(false)
		set = setOn
		if !on() {
			return nil
		}
		return kitex.Text("LATE")
	})

	root.Render(testBox(
		kitex.Text("FIRST"),
		late(),
		kitex.Text("LAST"),
	))

	parentEl := root.container.First()
	if got := parentEl.Text(); got != "FIRSTLAST" {
		t.Fatalf("initial render: want %q, got %q", "FIRSTLAST", got)
	}

	set(true)

	if got := parentEl.Text(); got != "FIRSTLATELAST" {
		t.Fatalf("after late state update: want %q, got %q", "FIRSTLATELAST", got)
	}

	// Toggle off and back on via its own state to ensure position is retained across cycles.
	set(false)
	if got := parentEl.Text(); got != "FIRSTLAST" {
		t.Fatalf("after hiding late child: want %q, got %q", "FIRSTLAST", got)
	}

	set(true)
	if got := parentEl.Text(); got != "FIRSTLATELAST" {
		t.Fatalf("after re-showing late child: want %q, got %q", "FIRSTLATELAST", got)
	}
}
