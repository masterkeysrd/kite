package kitex_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

func TestReconcilerMountAndUnmount(t *testing.T) {
	root := newTestRoot(t)

	// 1. Initial Mount
	rootVNode := boxWith(testProps{ID: "app"},
		testSpan(testProps{ID: "child1"}, kitex.Text("Hello")),
	)
	root.Render(rootVNode)

	if first(root.container) == nil {
		t.Fatalf("expected container to have a child after mount")
	}

	appReal := first(root.container)
	if appReal.NodeID != "app" {
		t.Errorf("expected mounted element ID to be 'app', got %s", appReal.NodeID)
	}
	if first(appReal) == nil {
		t.Fatalf("expected child1 to be mounted")
	}
	child1Real := first(appReal)
	if child1Real.NodeID != "child1" {
		t.Errorf("expected child1 ID to be 'child1', got %s", child1Real.NodeID)
	}
	if first(child1Real).Value != "Hello" {
		t.Errorf("expected text content 'Hello', got %s", first(child1Real).Value)
	}

	// 2. Unmount (Render nil)
	root.Render(nil)
	if first(root.container) != nil {
		t.Errorf("expected container to be empty after unmount")
	}
}

func TestReconcilerTagMismatchReplacement(t *testing.T) {
	root := newTestRoot(t)

	// Mount a Box
	root.Render(boxWith(testProps{ID: "node1"}))
	node1 := first(root.container)
	if node1.Tag != "box" {
		t.Errorf("expected box, got %s", node1.Tag)
	}

	// Reconcile into a Span
	root.Render(testSpan(testProps{ID: "node2"}))
	node2 := first(root.container)
	if node2.Tag != "span" {
		t.Errorf("expected span, got %s", node2.Tag)
	}
	if node2.NodeID != "node2" {
		t.Errorf("expected replaced node ID to be 'node2'")
	}
}

func TestReconcilerStateUpdateDirtyReRender(t *testing.T) {
	root := newTestRoot(t)

	var setCounter func(int)

	CounterComponent := kitex.FC("CounterComponent", func(props kitex.NoProps) kitex.Node {
		getVal, setVal := kitex.UseState(0)
		setCounter = setVal
		return testSpan(testProps{ID: "count-span"},
			kitex.Text(fmt.Sprintf("Count: %d", getVal())),
		)
	})

	// Initial render
	root.Render(CounterComponent())

	spanReal := first(root.container)
	if first(spanReal).Value != "Count: 0" {
		t.Errorf("expected 'Count: 0', got %s", first(spanReal).Value)
	}

	// Trigger state update
	setCounter(5)

	// Since state update is reactive (it schedules reconciliation in OnComponentDirty),
	// it should have updated the DOM automatically!
	if first(spanReal).Value != "Count: 5" {
		t.Errorf("expected reactive update to 'Count: 5', got %s", first(spanReal).Value)
	}
}

func TestKeyedReorderingPreservesHostNodes(t *testing.T) {
	item := kitex.FC("Item", func(p testProps) kitex.Node { return testSpan(p, kitex.Text(p.ID)) })
	for _, tc := range []struct {
		name, order string
		component   bool
	}{
		{"rotate elements", "cab", false},
		{"reverse elements", "cba", false},
		{"reverse components", "cba", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newTestRoot(t)
			render := func(order string) {
				var children []kitex.Node
				for _, key := range order {
					p := testProps{Key: string(key), ID: string(key)}
					if tc.component {
						children = append(children, item.Props(p))
					} else {
						children = append(children, testSpan(p, kitex.Text(p.ID)))
					}
				}
				root.Render(testBox(children...))
			}
			render("abc")
			parent := first(root.container)
			if parent == nil || len(parent.Children) != 3 {
				t.Fatal("initial list must contain three children")
			}
			before := make(map[string]*kitextest.MemoryNode)
			for i, child := range parent.Children {
				if want := string("abc"[i]); child.ID() != want {
					t.Fatalf("initial child %d ID = %q, want %q", i, child.ID(), want)
				}
				before[child.ID()] = child
			}
			render(tc.order)
			if len(parent.Children) != len(tc.order) {
				t.Fatalf("got %d children after reorder, want %d", len(parent.Children), len(tc.order))
			}
			for i, key := range tc.order {
				if got := parent.Children[i]; got != before[string(key)] || got.ID() != string(key) {
					t.Errorf("child %d = %q (%p), want original %c (%p)", i, got.ID(), got, key, before[string(key)])
				}
			}
		})
	}
}

func TestReconcilerInsertionsAndDeletions(t *testing.T) {
	root := newTestRoot(t)

	// Render: A, B
	root.Render(testBox(testSpan(testProps{Key: "A", ID: "id-a"}, kitex.Text("A")),
		testSpan(testProps{Key: "B", ID: "id-b"}, kitex.Text("B")),
	))

	appReal := first(root.container)

	// Render: A, C, B (Insertion in middle)
	root.Render(testBox(testSpan(testProps{Key: "A", ID: "id-a"}, kitex.Text("A")),
		testSpan(testProps{Key: "C", ID: "id-c"}, kitex.Text("C")),
		testSpan(testProps{Key: "B", ID: "id-b"}, kitex.Text("B")),
	))

	list1 := slices.Clone(appReal.Children)
	if len(list1) != 3 {
		t.Fatalf("expected 3 children, got %d", len(list1))
	}
	if list1[1].NodeID != "id-c" {
		t.Errorf("expected child at index 1 to be C, got %s", list1[1].NodeID)
	}

	// Render: C, B (Deletion of A)
	root.Render(testBox(testSpan(testProps{Key: "C", ID: "id-c"}, kitex.Text("C")),
		testSpan(testProps{Key: "B", ID: "id-b"}, kitex.Text("B")),
	))

	list2 := slices.Clone(appReal.Children)
	if len(list2) != 2 {
		t.Fatalf("expected 2 children, got %d", len(list2))
	}
	if list2[0].NodeID != "id-c" || list2[1].NodeID != "id-b" {
		t.Errorf("unexpected elements after deletion")
	}
}

func TestReconcilerStateUpdateListReverse(t *testing.T) {
	root := newTestRoot(t)

	type ItemData struct {
		Key string
		ID  string
	}
	type ItemProps struct {
		Key string
		ID  string
	}
	ItemComp := kitex.FC("ItemComp", func(props ItemProps) kitex.Node {
		return testSpan(testProps{ID: "id-" + props.ID}, kitex.Text(props.ID))
	})

	var setItems func([]ItemData)

	AppComp := kitex.FC("AppComp", func(props kitex.NoProps) kitex.Node {
		getItems, setIt := kitex.UseState([]ItemData{
			{Key: "1", ID: "a"},
			{Key: "2", ID: "b"},
			{Key: "3", ID: "c"},
		})
		setItems = setIt
		renderItem := func(item ItemData, _ int) kitex.Node {
			return ItemComp.Props(ItemProps(item))
		}
		return testBox(kitex.Map(getItems(), renderItem))
	})

	root.Render(AppComp())

	appReal := first(root.container)
	before := slices.Clone(appReal.Children)
	realA, realB, realC := before[0], before[1], before[2]

	// Reverse
	setItems([]ItemData{
		{Key: "3", ID: "c"},
		{Key: "2", ID: "b"},
		{Key: "1", ID: "a"},
	})

	after := slices.Clone(appReal.Children)

	if len(after) != 3 {
		t.Fatalf("expected 3 children after reverse, got %d", len(after))
	}

	wantOrder := []string{"id-c", "id-b", "id-a"}
	for i, n := range after {
		if got := n.NodeID; got != wantOrder[i] {
			t.Errorf("position %d: want %s, got %s", i, wantOrder[i], got)
		}
	}

	// Verify identity: nodes must be moved, not recreated.
	if after[0] != realC {
		t.Error("element C was recreated instead of moved")
	}
	if after[1] != realB {
		t.Error("element B was recreated instead of moved")
	}
	if after[2] != realA {
		t.Error("element A was recreated instead of moved")
	}
}

func TestReconcilerConditionalNilChildren(t *testing.T) {
	root := newTestRoot(t)

	var setCondition func(bool)

	Comp := kitex.FC("ConditionalComp", func(props kitex.NoProps) kitex.Node {
		cond, setCond := kitex.UseState(true)
		setCondition = setCond

		return boxWith(testProps{ID: "parent"},
			testSpan(testProps{ID: "always-here"}),
			kitex.If(cond(), func() kitex.Node { return testSpan(testProps{ID: "conditional-span"}) }),
			testSpan(testProps{ID: "also-always-here"}),
		)
	})

	// 1. Initial Render (conditional is true)
	root.Render(Comp())

	parent := first(root.container)
	if first(parent) == nil {
		t.Fatalf("expected parent to have children")
	}

	// Should have always-here, conditional-span, and also-always-here
	childCount := len(parent.Children)
	if childCount != 3 {
		t.Errorf("expected 3 children initially, got %d", childCount)
	}

	// 2. Toggle condition to false (conditional-span unmounts, leaves nil child in new children)
	setCondition(false)

	childCount = 0
	var childIDs []string
	for _, child := range parent.Children {
		childCount++
		childIDs = append(childIDs, child.NodeID)
	}
	if childCount != 2 {
		t.Errorf("expected 2 children after condition false, got %d", childCount)
	}
	expectedIDs := []string{"always-here", "also-always-here"}
	if !reflect.DeepEqual(childIDs, expectedIDs) {
		t.Errorf("expected remaining children %v, got %v", expectedIDs, childIDs)
	}

	// 3. Toggle back to true (conditional-span remounts)
	setCondition(true)

	childCount = 0
	childIDs = nil
	for _, child := range parent.Children {
		childCount++
		childIDs = append(childIDs, child.NodeID)
	}
	if childCount != 3 {
		t.Errorf("expected 3 children after condition true, got %d", childCount)
	}
	expectedIDs2 := []string{"always-here", "conditional-span", "also-always-here"}
	if !reflect.DeepEqual(childIDs, expectedIDs2) {
		t.Errorf("expected children %v, got %v", expectedIDs2, childIDs)
	}
}

// BenchmarkReconcilerMount measures the cost of mounting a medium-sized VDOM tree.
func BenchmarkReconcilerMount(b *testing.B) {
	kitex.EnableDevMode = false
	host := new(kitextest.MemoryHost)

	for b.Loop() {
		root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
		tree := boxWith(testProps{ID: "app"},
			testSpan(testProps{ID: "s1"}, kitex.Text("text 1")),
			testSpan(testProps{ID: "s2"}, kitex.Text("text 2")),
			testSpan(testProps{ID: "s3"}, kitex.Text("text 3")),
			testSpan(testProps{ID: "s4"}, kitex.Text("text 4")),
			testSpan(testProps{ID: "s5"}, kitex.Text("text 5")),
		)
		root.Render(tree)
		host.Flush()
		root.Render(nil)
		host.Flush()
	}
}

// BenchmarkReconcilerNonKeyedUpdate measures list update performance when NO keys are used.
func BenchmarkReconcilerNonKeyedUpdate(b *testing.B) {
	kitex.EnableDevMode = false
	root := newTestRoot(b)

	// Pre-create some lists
	listA := make([]kitex.Node, 100)
	for i := range 100 {
		listA[i] = testSpan(testProps{ID: fmt.Sprintf("id-%d", i)}, kitex.Text(fmt.Sprintf("Item %d", i)))
	}
	rootA := testBox(listA...)

	listB := make([]kitex.Node, 100)
	for i := range 100 {
		idx := 99 - i
		listB[i] = testSpan(testProps{ID: fmt.Sprintf("id-%d", idx)}, kitex.Text(fmt.Sprintf("Item %d-updated", idx)))
	}
	rootB := testBox(listB...)

	for b.Loop() {
		root.Render(rootA)
		root.Render(rootB)
	}
}

// BenchmarkReconcilerKeyedUpdate measures list update and reordering performance when keys ARE used.
func BenchmarkReconcilerKeyedUpdate(b *testing.B) {
	kitex.EnableDevMode = false
	root := newTestRoot(b)

	listA := make([]kitex.Node, 100)
	for i := range 100 {
		key := fmt.Sprintf("key-%d", i)
		listA[i] = testSpan(testProps{Key: key, ID: fmt.Sprintf("id-%d", i)}, kitex.Text(fmt.Sprintf("Item %d", i)))
	}
	rootA := testBox(listA...)

	listB := make([]kitex.Node, 100)
	for i := range 100 {
		idx := 99 - i
		key := fmt.Sprintf("key-%d", idx)
		listB[i] = testSpan(testProps{Key: key, ID: fmt.Sprintf("id-%d", idx)}, kitex.Text(fmt.Sprintf("Item %d-updated", idx)))
	}
	rootB := testBox(listB...)

	for b.Loop() {
		root.Render(rootA)
		root.Render(rootB)
	}
}

// BenchmarkReconcilerKeyedShuffled measures list update performance when keys are shuffled, forcing Case 5 lookup.
func BenchmarkReconcilerKeyedShuffled(b *testing.B) {
	kitex.EnableDevMode = false
	root := newTestRoot(b)

	listA := make([]kitex.Node, 100)
	for i := range 100 {
		key := fmt.Sprintf("key-%d", i)
		listA[i] = testSpan(testProps{Key: key, ID: fmt.Sprintf("id-%d", i)}, kitex.Text(fmt.Sprintf("Item %d", i)))
	}
	rootA := testBox(listA...)

	listB := make([]kitex.Node, 100)
	for i := range 100 {
		idx := (i * 17) % 100
		key := fmt.Sprintf("key-%d", idx)
		listB[i] = testSpan(testProps{Key: key, ID: fmt.Sprintf("id-%d", idx)}, kitex.Text(fmt.Sprintf("Item %d-updated", idx)))
	}
	rootB := testBox(listB...)

	b.ResetTimer()
	for b.Loop() {
		root.Render(rootA)
		root.Render(rootB)
	}
}

func TestFragmentComponentReconciliation(t *testing.T) {
	root := newTestRoot(t)

	type MyFragmentCompProps struct {
		Items []string
	}

	MyFragmentComp := kitex.FC("MyFragmentComp", func(props MyFragmentCompProps) kitex.Node {
		var nodes []kitex.Node
		for _, item := range props.Items {
			nodes = append(nodes, testSpan(testProps{ID: item}, kitex.Text(item)))
		}
		return kitex.Fragment(nodes...)
	})

	// 1. Mount: A, B
	root.Render(MyFragmentComp.Props(MyFragmentCompProps{Items: []string{"A", "B"}}))

	var childIDs []string
	for _, child := range root.container.Children {
		if el := child; el.Tag != "" {
			childIDs = append(childIDs, el.NodeID)
		}
	}
	expectedIDs1 := []string{"A", "B"}
	if !reflect.DeepEqual(childIDs, expectedIDs1) {
		t.Fatalf("expected mounted children %v, got %v", expectedIDs1, childIDs)
	}

	// 2. Update: B, C, D (reordering, adding, removing)
	root.Render(MyFragmentComp.Props(MyFragmentCompProps{Items: []string{"B", "C", "D"}}))

	childIDs = nil
	for _, child := range root.container.Children {
		if el := child; el.Tag != "" {
			childIDs = append(childIDs, el.NodeID)
		}
	}
	expectedIDs2 := []string{"B", "C", "D"}
	if !reflect.DeepEqual(childIDs, expectedIDs2) {
		t.Fatalf("expected updated children %v, got %v", expectedIDs2, childIDs)
	}

	// 3. Unmount
	root.Render(nil)
	if first(root.container) != nil {
		t.Errorf("expected container to be empty after unmount, but has child %v", first(root.container))
	}
}

func TestReconciler_UnmountAlreadyDetachedNode(t *testing.T) {
	root := newTestRoot(t)

	// Mount a Box with two children
	root.Render(boxWith(testProps{ID: "app"},
		testSpan(testProps{ID: "child1"}, kitex.Text("Hello")),
		testSpan(testProps{ID: "child2"}, kitex.Text("World")),
	))

	appReal := first(root.container)
	child1Real := first(appReal)

	// Manually remove child1 from appReal outside of kitex (direct DOM manipulation)
	root.host.RemoveChild(appReal, child1Real)

	// Now render with child1 removed in VDOM
	// This will trigger unmounting of child1 in reconciler. Since child1 is already detached,
	// it should NOT panic.
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("reconciler panicked when unmounting already detached node: %v", r)
		}
	}()

	root.Render(boxWith(testProps{ID: "app"},
		testSpan(testProps{ID: "child2"}, kitex.Text("World")),
	))
}

func TestReconciler_ComponentNilRenderUnmount(t *testing.T) {
	root := newTestRoot(t)

	var setRenderNil func(bool)
	var triggerStateUpdate func()

	InnerComp := kitex.FC("InnerComp", func(props kitex.NoProps) kitex.Node {
		renderNil, setRN := kitex.UseState(false)
		setRenderNil = setRN

		// A dummy state update function to simulate async event on this component
		_, setDummy := kitex.UseState(0)
		triggerStateUpdate = func() {
			setDummy(1)
		}

		if renderNil() {
			return nil
		}
		return testSpan(testProps{ID: "child"})
	})

	var setShowParentComp func(bool)

	ParentComp := kitex.FC("ParentComp", func(props kitex.NoProps) kitex.Node {
		show, setShow := kitex.UseState(true)
		setShowParentComp = setShow
		if !show() {
			return boxWith(testProps{ID: "empty-box"})
		}
		return boxWith(testProps{ID: "app"}, InnerComp())
	})

	// 1. Initial Render
	root.Render(ParentComp())

	appReal := first(root.container)
	if first(appReal) == nil {
		t.Fatalf("expected child to be mounted initially")
	}

	// 2. Make InnerComp render nil
	setRenderNil(true)

	if first(appReal) != nil {
		t.Fatalf("expected child to be unmounted when InnerComp renders nil")
	}

	// 3. Unmount the entire branch containing InnerComp
	setShowParentComp(false)

	// Verify that the tree updated
	boxReal := first(root.container)
	if boxReal.NodeID != "empty-box" {
		t.Fatalf("expected empty-box, got %s", boxReal.NodeID)
	}

	// 4. Trigger state update on the now-unmounted InnerComp.
	// Since destroyNode was called, InnerComp's componentRef has been cleared
	// and its parent DOM is cleared (so OnComponentDirty returns early or has no effect).
	// But even if processDirtyLoop runs, it should not panic.
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("reconciler panicked after state update on unmounted nil-rendering component: %v", r)
		}
	}()

	triggerStateUpdate()
}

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

	parentReal := first(root.container)
	if first(parentReal) == nil || first(parentReal).Tag != "span" {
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

	parentReal := first(root.container)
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

	parentReal := first(root.container)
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

func TestReconcilerTagMismatchOrder(t *testing.T) {
	root := newTestRoot(t)

	// Frame 1: Box
	root.Render(boxWith(testProps{ID: "target-box"}))
	parentReal := root.container
	if first(parentReal) == nil || first(parentReal).Tag != "box" {
		t.Fatalf("expected box child initially")
	}

	// Frame 2: Span (tag mismatch). Replaces Box in place.
	root.Render(testSpan(testProps{ID: "target-span"}))
	if first(parentReal) == nil || first(parentReal).Tag != "span" {
		t.Fatalf("expected span child after tag mismatch replacement")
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

func TestReconcilerDirtyBufferSharing(t *testing.T) {
	root := newTestRoot(t)

	var runCountA int
	var runCountB int
	var runCountC int
	var runCountD int
	var runCountE int

	var setA func(int)
	var setB func(int)
	var setC func(int)
	var setD func(int)
	var setE func(int)

	CompE := kitex.FC("CompE", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(0)
		setE = set
		runCountE++
		return testSpan(testProps{ID: fmt.Sprintf("e-%d", state())})
	})

	CompD := kitex.FC("CompD", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(0)
		setD = set
		runCountD++
		return testSpan(testProps{ID: fmt.Sprintf("d-%d", state())})
	})

	CompC := kitex.FC("CompC", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(0)
		setC = set
		runCountC++
		return testSpan(testProps{ID: fmt.Sprintf("c-%d", state())})
	})

	CompB := kitex.FC("CompB", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(0)
		setB = set
		runCountB++
		if state() > 0 {
			// Trigger two state updates to overwrite index 1 (CompA)
			setC(1)
			setE(1)
		}
		return testSpan(testProps{ID: fmt.Sprintf("b-%d", state())})
	})

	CompA := kitex.FC("CompA", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(0)
		setA = set
		runCountA++
		return testSpan(testProps{ID: fmt.Sprintf("a-%d", state())})
	})

	// Root triggers queueing
	var setTrigger func(bool)

	Root := kitex.FC("Root", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(false)
		setTrigger = set
		kitex.UseLayoutEffect(func() {
			if state() {
				// Queue B, A, D
				setB(1)
				setA(1)
				setD(1)
			}
		}, state())
		return testBox(CompB(),
			CompA(),
			CompD(),
			CompC(),
			CompE(),
		)
	})

	root.Render(Root())

	// Reset counters
	runCountA = 0
	runCountB = 0
	runCountC = 0
	runCountD = 0
	runCountE = 0

	// Trigger layout effect to queue B, A, D
	setTrigger(true)

	// Kick off the dirty loop
	setB(2)

	if runCountA == 0 {
		t.Errorf("CompA was skipped during dirty component processing (likely due to dirty queue buffer sharing corruption)!")
	}
	if runCountB == 0 {
		t.Errorf("CompB was not processed!")
	}
	if runCountD == 0 {
		t.Errorf("CompD was not processed!")
	}
}

func TestReconcilerConditionalEndItem(t *testing.T) {
	root := newTestRoot(t)

	// Frame 1: cond is false, only span-1 is present
	root.Render(testBox(testSpan(testProps{ID: "span-1"}),
		kitex.If(false, func() kitex.Node { return testSpan(testProps{ID: "span-cond"}) }),
	))

	// Verify initial state
	realParent := first(root.container)
	var ids []string
	for _, child := range realParent.Children {
		ids = append(ids, child.NodeID)
	}
	if len(ids) != 1 || ids[0] != "span-1" {
		t.Fatalf("expected initial children [span-1], got %v", ids)
	}

	// Frame 2: cond is true, new span-new is added before the conditional end item
	root.Render(testBox(testSpan(testProps{ID: "span-1"}),
		testSpan(testProps{ID: "span-new"}),
		kitex.If(true, func() kitex.Node { return testSpan(testProps{ID: "span-cond"}) }),
	))

	// Verify final state order
	ids = ids[:0]
	for _, child := range realParent.Children {
		ids = append(ids, child.NodeID)
	}
	expected := []string{"span-1", "span-new", "span-cond"}
	if !slices.Equal(ids, expected) {
		t.Errorf("expected children order %v, got %v", expected, ids)
	}
}

func TestReconcilerFragmentConditionalEndItem(t *testing.T) {
	root := newTestRoot(t)

	// Frame 1: Fragment has span-1, cond is false
	root.Render(testBox(kitex.Fragment(
		testSpan(testProps{ID: "span-1"}),
	),
		kitex.If(false, func() kitex.Node { return testSpan(testProps{ID: "span-cond"}) }),
	))

	realParent := first(root.container)
	var ids []string
	for _, child := range realParent.Children {
		ids = append(ids, child.NodeID)
	}
	if len(ids) != 1 || ids[0] != "span-1" {
		t.Fatalf("expected initial children [span-1], got %v", ids)
	}

	// Frame 2: Fragment appends span-new, cond becomes true
	root.Render(testBox(kitex.Fragment(
		testSpan(testProps{ID: "span-1"}),
		testSpan(testProps{ID: "span-new"}),
	),
		kitex.If(true, func() kitex.Node { return testSpan(testProps{ID: "span-cond"}) }),
	))

	ids = ids[:0]
	for _, child := range realParent.Children {
		ids = append(ids, child.NodeID)
	}
	expected := []string{"span-1", "span-new", "span-cond"}
	if !slices.Equal(ids, expected) {
		t.Errorf("expected children order %v, got %v", expected, ids)
	}
}

func TestReconcilerKeyMismatchReplacement(t *testing.T) {
	root := newTestRoot(t)

	// Frame 1: Box with Key "A"
	root.Render(boxWith(testProps{Key: "A", ID: "box-a"}))
	parentReal := root.container
	if first(parentReal) == nil || first(parentReal).NodeID != "box-a" {
		t.Fatalf("expected box-a initially")
	}
	oldReal := first(parentReal)

	// Frame 2: Box with Key "B" (key mismatch). Replaces Box A in place.
	root.Render(boxWith(testProps{Key: "B", ID: "box-b"}))
	if first(parentReal) == nil || first(parentReal).NodeID != "box-b" {
		t.Fatalf("expected box-b after key mismatch replacement")
	}
	newReal := first(parentReal)
	if oldReal == newReal {
		t.Fatalf("expected DOM element to be destroyed and replaced, but it was patched in place")
	}
}

func TestReconcilerStaleParentRefsPropagation(t *testing.T) {
	root := newTestRoot(t)

	var setStep func(int)

	// Child component that swaps root keys based on step
	Child := kitex.FC("Child", func(props kitex.NoProps) kitex.Node {
		step, set := kitex.UseState(1)
		setStep = set

		if step() == 1 {
			return boxWith(testProps{Key: "A", ID: "child-a"})
		}
		return boxWith(testProps{Key: "B", ID: "child-b"})
	})

	// Parent component that wraps the child component directly
	Parent := kitex.FC("Parent", func(props kitex.NoProps) kitex.Node {
		return Child()
	})

	// Main test app
	var setScreen func(string)
	App := kitex.FC("App", func(props kitex.NoProps) kitex.Node {
		screen, set := kitex.UseState("parent")
		setScreen = set

		if screen() == "parent" {
			return Parent()
		}
		return boxWith(testProps{ID: "other-screen"})
	})

	// 1. Initial Render: renders App -> Parent -> Child -> Box(Key "A", ID "child-a")
	root.Render(App())
	if first(root.container) == nil || first(root.container).NodeID != "child-a" {
		t.Fatalf("expected child-a initially, got %v", first(root.container))
	}
	oldReal := first(root.container)

	// 2. Trigger Child state change: swaps key from "A" to "B"
	setStep(2)
	if first(root.container) == nil || first(root.container).NodeID != "child-b" {
		t.Fatalf("expected child-b after update, got %v", first(root.container))
	}
	newReal := first(root.container)
	if oldReal == newReal {
		t.Fatalf("expected child DOM node to be replaced")
	}

	// 3. Trigger App state change: transitions from "parent" to "other-screen"
	setScreen("other")
	// Verify that the container has transitioned and the child-b DOM element is removed
	if first(root.container) == nil || first(root.container).NodeID != "other-screen" {
		t.Fatalf("expected other-screen after route transition, got %v", first(root.container))
	}
	// Verify child-b was removed (no sibling left)
	if len(root.container.Children) > 1 {
		t.Fatalf("zombie element left in DOM after transition: %v", root.container.Children[1])
	}
}

func collectChildText(parent *kitextest.MemoryNode) string {
	var sb strings.Builder
	for _, child := range parent.Children {
		sb.WriteString(nodeText(child))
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

	parentEl := first(root.container)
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

	parentEl := first(root.container)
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
	parentEl := first(root.container)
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

// A component flagged dirty while it is being rendered must still be re-rendered.
//
// This reproduces the interleaving a worker goroutine produces: a state change
// starts a flush, the flush swaps the component out of the dirty queue and
// renders it, and a second state change lands while that render is running. The
// dirty flag used to be cleared after ReRender, which erased the second flag;
// the re-queued component was then skipped as clean and the update was dropped
// silently.

func TestDirtyDuringRenderIsNotLost(t *testing.T) {
	root := newTestRoot(t)

	renderCount := 0
	var setVal func(int)

	comp := kitex.FC("FlagDuringRender", func(_ kitex.NoProps) kitex.Node {
		val, setter := kitex.UseState(0)
		setVal = setter
		renderCount++

		// Re-flag exactly once, from inside a flush-driven render.
		if val() == 1 {
			setter(7)
		}

		return testBox(kitex.Text(strconv.Itoa(val())))
	})

	root.Render(comp())
	if renderCount != 1 {
		t.Fatalf("expected 1 render on mount, got %d", renderCount)
	}

	// External state change drives the flush during which the component
	// re-flags itself.
	setVal(1)

	if renderCount < 3 {
		t.Fatalf("expected the flag raised during the flush render to trigger another pass, got %d render(s)", renderCount)
	}

	box := first(root.container)
	if got := collectChildText(box); got != "7" {
		t.Errorf("expected the value flagged during render to reach the DOM, got %q", got)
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

	parentEl := first(root.container)
	if got := nodeText(parentEl); got != "FIRSTLAST" {
		t.Fatalf("initial render: want %q, got %q", "FIRSTLAST", got)
	}

	set(true)

	if got := nodeText(parentEl); got != "FIRSTLATELAST" {
		t.Fatalf("after late state update: want %q, got %q", "FIRSTLATELAST", got)
	}

	// Toggle off and back on via its own state to ensure position is retained across cycles.
	set(false)
	if got := nodeText(parentEl); got != "FIRSTLAST" {
		t.Fatalf("after hiding late child: want %q, got %q", "FIRSTLAST", got)
	}

	set(true)
	if got := nodeText(parentEl); got != "FIRSTLATELAST" {
		t.Fatalf("after re-showing late child: want %q, got %q", "FIRSTLATELAST", got)
	}
}

func TestReconciler_MovedComponentRootTypeChange(t *testing.T) {
	type modeProps struct {
		Key     string
		ID      string
		Label   string
		WithSep bool
		Hide    bool
		Multi   bool
	}

	ModeSegment := kitex.FC("ModeSegment", func(p modeProps) kitex.Node {
		if p.Hide {
			return nil
		}
		if p.Multi {
			return kitex.Fragment(
				testSpan(testProps{ID: p.ID + "-1"}, kitex.Text(p.Label)),
				testSpan(testProps{ID: p.ID + "-2"}, kitex.Text("!")),
			)
		}
		if p.WithSep {
			return boxWith(testProps{ID: p.ID + "-box"},
				testSpan(testProps{}, kitex.Text(p.Label)),
				testSpan(testProps{}, kitex.Text(" · ")),
			)
		}
		return testSpan(testProps{ID: p.ID + "-span"}, kitex.Text(p.Label))
	})

	UsageSegment := kitex.FC("UsageSegment", func(p modeProps) kitex.Node {
		if p.WithSep {
			return boxWith(testProps{ID: p.ID + "-box"},
				testSpan(testProps{}, kitex.Text(p.Label)),
				testSpan(testProps{}, kitex.Text(" · ")),
			)
		}
		return testSpan(testProps{ID: p.ID + "-span"}, kitex.Text(p.Label))
	})

	HintSegment := kitex.FC("HintSegment", func(_ kitex.NoProps) kitex.Node {
		return testSpan(testProps{ID: "hint"}, kitex.Text("hint"))
	})

	SpacerSegment := kitex.FC("SpacerSegment", func(_ kitex.NoProps) kitex.Node {
		return boxWith(testProps{ID: "spacer"}, kitex.Text(" "))
	})

	ModelSegment := kitex.FC("ModelSegment", func(_ kitex.NoProps) kitex.Node {
		return testSpan(testProps{ID: "model"}, kitex.Text("model"))
	})

	ctx := kitex.CreateContext("theme")

	tests := []struct {
		name    string
		before  []kitex.Node
		after   []kitex.Node
		wantDOM []string
	}{
		{
			name: "Case3_OldStartToNewEnd_BoxToSpan",
			before: []kitex.Node{
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: true}),
				testSpan(testProps{Key: "other", ID: "other"}, kitex.Text("other")),
			},
			after: []kitex.Node{
				testSpan(testProps{Key: "other", ID: "other"}, kitex.Text("other")),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: false}),
			},
			wantDOM: []string{
				"span:other:other",
				"span:mode-span:auto",
			},
		},
		{
			name: "Case4_OldEndToNewStart_BoxToSpan",
			before: []kitex.Node{
				testSpan(testProps{Key: "other", ID: "other"}, kitex.Text("other")),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: true}),
			},
			after: []kitex.Node{
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: false}),
				testSpan(testProps{Key: "other", ID: "other"}, kitex.Text("other")),
			},
			wantDOM: []string{
				"span:mode-span:auto",
				"span:other:other",
			},
		},
		{
			name: "Case5_KeyedMiddleMove_BoxToSpan",
			before: []kitex.Node{
				testSpan(testProps{Key: "a", ID: "a"}, kitex.Text("A")),
				testSpan(testProps{Key: "b", ID: "b"}, kitex.Text("B")),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: true}),
				testSpan(testProps{Key: "c", ID: "c"}, kitex.Text("C")),
			},
			after: []kitex.Node{
				testSpan(testProps{Key: "a", ID: "a"}, kitex.Text("A")),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: false}),
				testSpan(testProps{Key: "b", ID: "b"}, kitex.Text("B")),
				testSpan(testProps{Key: "c", ID: "c"}, kitex.Text("C")),
			},
			wantDOM: []string{
				"span:a:A",
				"span:mode-span:auto",
				"span:b:B",
				"span:c:C",
			},
		},
		{
			name: "Case5_KeylessShift_TaskSmithStatusLine",
			before: []kitex.Node{
				HintSegment(),
				SpacerSegment(),
				ModeSegment.Props(modeProps{ID: "mode", Label: "auto", WithSep: true}),
				UsageSegment.Props(modeProps{ID: "usage", Label: "Usage", WithSep: true}),
				ModelSegment(),
			},
			after: []kitex.Node{
				ModeSegment.Props(modeProps{ID: "mode", Label: "auto", WithSep: false}),
				SpacerSegment(),
				UsageSegment.Props(modeProps{ID: "usage", Label: "Usage", WithSep: false}),
				ModelSegment(),
			},
			wantDOM: []string{
				"span:mode-span:auto",
				"box:spacer: ",
				"span:usage-span:Usage",
				"span:model:model",
			},
		},
		{
			name: "MovedComponent_BoxToNil",
			before: []kitex.Node{
				testSpan(testProps{Key: "other", ID: "other"}, kitex.Text("other")),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: true}),
			},
			after: []kitex.Node{
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", Hide: true}),
				testSpan(testProps{Key: "other", ID: "other"}, kitex.Text("other")),
			},
			wantDOM: []string{
				"span:other:other",
			},
		},
		{
			name: "MovedComponent_BoxToFragment",
			before: []kitex.Node{
				testSpan(testProps{Key: "other", ID: "other"}, kitex.Text("other")),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: true}),
			},
			after: []kitex.Node{
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", Multi: true}),
				testSpan(testProps{Key: "other", ID: "other"}, kitex.Text("other")),
			},
			wantDOM: []string{
				"span:mode-1:auto",
				"span:mode-2:!",
				"span:other:other",
			},
		},
		{
			name: "Case2RootChange_WithCase3MoveAcrossEmptyEnd",
			before: []kitex.Node{
				testSpan(testProps{Key: "a", ID: "a"}, kitex.Text("A")),
				kitex.Empty(),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: true}),
			},
			after: []kitex.Node{
				kitex.Empty(),
				testSpan(testProps{Key: "a", ID: "a"}, kitex.Text("A")),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: false}),
			},
			wantDOM: []string{
				"span:a:A",
				"span:mode-span:auto",
			},
		},
	}

	for _, flatMode := range []bool{false, true} {
		modeName := "standard"
		if flatMode {
			modeName = "flat_with_provider"
		}
		for _, tc := range tests {
			t.Run(modeName+"/"+tc.name, func(t *testing.T) {
				root := newTestRoot(t)

				wrap := func(children []kitex.Node) kitex.Node {
					if flatMode {
						return boxWith(testProps{ID: "row"}, ctx.Provider("dark", children...))
					}
					return boxWith(testProps{ID: "row"}, children...)
				}

				root.Render(wrap(tc.before))
				rowEl := first(root.container)
				oldBox := findNode(root.container, "mode-box")
				if oldBox == nil {
					t.Fatalf("expected mode-box to be mounted in initial state")
				}

				root.Render(wrap(tc.after))

				got := collectElementSummary(rowEl)
				if !slices.Equal(got, tc.wantDOM) {
					t.Fatalf("DOM children mismatch:\n got: %v\nwant: %v", got, tc.wantDOM)
				}
				if oldBox.Parent != nil {
					t.Errorf("expected replaced mode-box DOM node to remain detached, got parent=%v", oldBox.Parent)
				}
				if findNode(root.container, "mode-box") != nil {
					t.Errorf("expected mode-box ID to be unregistered from document")
				}
			})
		}
	}
}

func collectElementSummary(parent *kitextest.MemoryNode) []string {
	var out []string
	for _, c := range parent.Children {
		tag := c.Tag
		if tag == "" {
			tag = "#text"
		}
		out = append(out, tag+":"+c.ID()+":"+nodeText(c))
	}
	return out
}
