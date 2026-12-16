package kitex_test

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

type testProps struct{ Key, ID string }

func testElement(tag string) func(testProps, ...kitex.Node) kitex.Node {
	return kitex.NewHostElement(tag,
		func(kitex.Host) kitex.HostNode { return &kitextest.MemoryNode{Tag: tag} },
		func(n kitex.HostNode, _, p *testProps) { n.(*kitextest.MemoryNode).NodeID = p.ID },
	)
}

var boxWith = testElement("box")
var testSpan = testElement("span")

type recordingHost struct {
	kitextest.MemoryHost
	ops []string
}

var _ kitex.Host = (*recordingHost)(nil)

func (h *recordingHost) AppendChild(p, n kitex.HostNode) {
	h.ops = append(h.ops, "append")
	h.MemoryHost.AppendChild(p, n)
}

func (h *recordingHost) InsertBefore(p, n, before kitex.HostNode) {
	h.ops = append(h.ops, "insert")
	h.MemoryHost.InsertBefore(p, n, before)
}

func (h *recordingHost) RemoveChild(p, n kitex.HostNode) {
	h.ops = append(h.ops, "remove")
	h.MemoryHost.RemoveChild(p, n)
}

func (h *recordingHost) SetText(n kitex.HostNode, text string) {
	h.ops = append(h.ops, "text:"+text)
	h.MemoryHost.SetText(n, text)
}

func (h *recordingHost) treeBuilder(t *testing.T, mode string) func(string) kitex.Node {
	box := kitex.NewHostElement("record",
		func(kitex.Host) kitex.HostNode { return new(kitextest.MemoryNode) },
		func(_ kitex.HostNode, _, p *testProps) { h.ops = append(h.ops, "props:"+p.ID) },
	)
	last := kitex.FC("Last", func(value string) kitex.Node {
		if len(h.ops) != 0 {
			t.Errorf("host changed before render finished: %v", h.ops)
		}
		if value == "new" && mode != "success" {
			panic("failed")
		}
		return nil
	})

	return func(value string) kitex.Node {
		n := box(testProps{ID: value},
			kitex.Text(value),
			box(testProps{Key: value}),
			last.Props(value),
		)
		if mode != "boundary" {
			return n
		}
		return kitex.ErrorBoundary(kitex.ErrorBoundaryProps{
			Fallback: func(_ any, _ func()) kitex.Node {
				if len(h.ops) != 0 {
					t.Errorf("failed subtree mutated host: %v", h.ops)
				}
				return kitex.Text("fallback")
			},
		}, n)
	}
}

func TestRenderMutationIsolation(t *testing.T) {
	for _, mode := range []string{"success", "boundary", "uncaught"} {
		t.Run(mode, func(t *testing.T) {
			h := new(recordingHost)
			container := new(kitextest.MemoryNode)
			root := kitex.CreateRoot(h, container)
			defer root.Unmount()

			tree := h.treeBuilder(t, mode)
			root.Render(tree("old"))
			h.Flush()
			old := container.First()
			h.ops = nil
			root.Render(tree("new"))
			var caught any
			func() {
				defer func() { caught = recover() }()
				h.Flush()
			}()
			if mode == "uncaught" {
				if caught != "failed" || len(h.ops) != 0 || container.First() != old ||
					container.Text() != "old" {
					t.Errorf("panic=%v host=%q ops=%v", caught, container.Text(), h.ops)
				}
				h.ops = nil
				root.Render(tree("retry"))
				h.Flush()
				if container.First() == old || container.Text() != "retry" {
					t.Errorf("not a clean remount: %q", container.Text())
				}
				return
			}
			want := "new"
			if mode == "boundary" {
				want = "fallback"
				if !slices.Equal(h.ops, []string{"remove", "append"}) {
					t.Errorf("unexpected fallback commit: %v", h.ops)
				}
			}
			if caught != nil || container.Text() != want {
				t.Errorf("panic=%v output=%q want %q", caught, container.Text(), want)
			}
		})
	}
}

func TestReconcilerMountAndUnmount(t *testing.T) {
	root := newTestRoot(t)

	// 1. Initial Mount
	rootVNode := boxWith(testProps{ID: "app"},
		testSpan(testProps{ID: "child1"}, kitex.Text("Hello")),
	)
	root.Render(rootVNode)

	if root.container.First() == nil {
		t.Fatalf("expected container to have a child after mount")
	}

	appReal := root.container.First()
	if appReal.NodeID != "app" {
		t.Errorf("expected mounted element ID to be 'app', got %s", appReal.NodeID)
	}
	if appReal.First() == nil {
		t.Fatalf("expected child1 to be mounted")
	}
	child1Real := appReal.First()
	if child1Real.NodeID != "child1" {
		t.Errorf("expected child1 ID to be 'child1', got %s", child1Real.NodeID)
	}
	if child1Real.First().Value != "Hello" {
		t.Errorf("expected text content 'Hello', got %s", child1Real.First().Value)
	}

	// 2. Unmount (Render nil)
	root.Render(nil)
	if root.container.First() != nil {
		t.Errorf("expected container to be empty after unmount")
	}
}

func TestReconcilerTagMismatchReplacement(t *testing.T) {
	root := newTestRoot(t)

	// Mount a Box
	root.Render(boxWith(testProps{ID: "node1"}))
	node1 := root.container.First()
	if node1.Tag != "box" {
		t.Errorf("expected box, got %s", node1.Tag)
	}

	// Reconcile into a Span
	root.Render(testSpan(testProps{ID: "node2"}))
	node2 := root.container.First()
	if node2.Tag != "span" {
		t.Errorf("expected span, got %s", node2.Tag)
	}
	if node2.NodeID != "node2" {
		t.Errorf("expected replaced node ID to be 'node2'")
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
			parent := root.container.First()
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

	appReal := root.container.First()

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

	appReal := root.container.First()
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

	parent := root.container.First()
	if parent.First() == nil {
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
	if root.container.First() != nil {
		t.Errorf("expected container to be empty after unmount, but has child %v", root.container.First())
	}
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

	appReal := root.container.First()
	if appReal.First() == nil {
		t.Fatalf("expected child to be mounted initially")
	}

	// 2. Make InnerComp render nil
	setRenderNil(true)

	if appReal.First() != nil {
		t.Fatalf("expected child to be unmounted when InnerComp renders nil")
	}

	// 3. Unmount the entire branch containing InnerComp
	setShowParentComp(false)

	// Verify that the tree updated
	boxReal := root.container.First()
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

func TestReconcilerTagMismatchOrder(t *testing.T) {
	root := newTestRoot(t)

	// Frame 1: Box
	root.Render(boxWith(testProps{ID: "target-box"}))
	parentReal := root.container
	if parentReal.First() == nil || parentReal.First().Tag != "box" {
		t.Fatalf("expected box child initially")
	}

	// Frame 2: Span (tag mismatch). Replaces Box in place.
	root.Render(testSpan(testProps{ID: "target-span"}))
	if parentReal.First() == nil || parentReal.First().Tag != "span" {
		t.Fatalf("expected span child after tag mismatch replacement")
	}
}

func TestReconcilerConditionalEndItem(t *testing.T) {
	root := newTestRoot(t)

	// Frame 1: cond is false, only span-1 is present
	root.Render(testBox(testSpan(testProps{ID: "span-1"}),
		kitex.If(false, func() kitex.Node { return testSpan(testProps{ID: "span-cond"}) }),
	))

	// Verify initial state
	realParent := root.container.First()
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

	realParent := root.container.First()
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
	if parentReal.First() == nil || parentReal.First().NodeID != "box-a" {
		t.Fatalf("expected box-a initially")
	}
	oldReal := parentReal.First()

	// Frame 2: Box with Key "B" (key mismatch). Replaces Box A in place.
	root.Render(boxWith(testProps{Key: "B", ID: "box-b"}))
	if parentReal.First() == nil || parentReal.First().NodeID != "box-b" {
		t.Fatalf("expected box-b after key mismatch replacement")
	}
	newReal := parentReal.First()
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
	if root.container.First() == nil || root.container.First().NodeID != "child-a" {
		t.Fatalf("expected child-a initially, got %v", root.container.First())
	}
	oldReal := root.container.First()

	// 2. Trigger Child state change: swaps key from "A" to "B"
	setStep(2)
	if root.container.First() == nil || root.container.First().NodeID != "child-b" {
		t.Fatalf("expected child-b after update, got %v", root.container.First())
	}
	newReal := root.container.First()
	if oldReal == newReal {
		t.Fatalf("expected child DOM node to be replaced")
	}

	// 3. Trigger App state change: transitions from "parent" to "other-screen"
	setScreen("other")
	// Verify that the container has transitioned and the child-b DOM element is removed
	if root.container.First() == nil || root.container.First().NodeID != "other-screen" {
		t.Fatalf("expected other-screen after route transition, got %v", root.container.First())
	}
	// Verify child-b was removed (no sibling left)
	if len(root.container.Children) > 1 {
		t.Fatalf("zombie element left in DOM after transition: %v", root.container.Children[1])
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
				rowEl := root.container.First()
				oldBox := root.container.Find("mode-box")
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
				if root.container.Find("mode-box") != nil {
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
		out = append(out, tag+":"+c.ID()+":"+c.Text())
	}
	return out
}
