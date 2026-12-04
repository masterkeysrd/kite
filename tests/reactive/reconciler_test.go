package reactive_test

import (
	"bytes"
	"fmt"
	"image/color"
	"log/slog"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/mock"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/engine"
	"github.com/masterkeysrd/kite/ports/tui/style"
)

func TestReconcilerMountAndUnmount(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

	// 1. Initial Mount
	rootVNode := tui.Box(tui.BoxProps{ID: "app"},
		tui.Span(tui.SpanProps{ID: "child1"}, kitex.Text("Hello")),
	)
	tui.Render(rootVNode, container)

	if container.FirstChild() == nil {
		t.Fatalf("expected container to have a child after mount")
	}

	appReal := container.FirstChild().(dom.Element)
	if appReal.ID() != "app" {
		t.Errorf("expected mounted element ID to be 'app', got %s", appReal.ID())
	}
	if appReal.FirstChild() == nil {
		t.Fatalf("expected child1 to be mounted")
	}
	child1Real := appReal.FirstChild().(dom.Element)
	if child1Real.ID() != "child1" {
		t.Errorf("expected child1 ID to be 'child1', got %s", child1Real.ID())
	}
	if child1Real.FirstChild().TextContent() != "Hello" {
		t.Errorf("expected text content 'Hello', got %s", child1Real.FirstChild().TextContent())
	}

	// 2. Unmount (Render nil)
	tui.Render(nil, container)
	if container.FirstChild() != nil {
		t.Errorf("expected container to be empty after unmount")
	}
}

func TestReconcilerTagMismatchReplacement(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	// Mount a Box
	tui.Render(tui.Box(tui.BoxProps{ID: "node1"}), container)
	node1 := container.FirstChild().(dom.Element)
	if node1.TagName() != "box" {
		t.Errorf("expected box, got %s", node1.TagName())
	}

	// Reconcile into a Span
	tui.Render(tui.Span(tui.SpanProps{ID: "node2"}), container)
	node2 := container.FirstChild().(dom.Element)
	if node2.TagName() != "span" {
		t.Errorf("expected span, got %s", node2.TagName())
	}
	if node2.ID() != "node2" {
		t.Errorf("expected replaced node ID to be 'node2'")
	}
}

func TestReconcilerStateUpdateDirtyReRender(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setCounter func(int)

	CounterComponent := kitex.FC("CounterComponent", func(props kitex.NoProps) kitex.Node {
		getVal, setVal := kitex.UseState(0)
		setCounter = setVal
		return tui.Span(tui.SpanProps{ID: "count-span"},
			kitex.Text(fmt.Sprintf("Count: %d", getVal())),
		)
	})

	// Initial render
	tui.Render(CounterComponent(), container)

	compNode := container.FirstChild() // The ComponentNode's real DOM node (which is the Span)
	spanReal := compNode.(dom.Element)
	if spanReal.FirstChild().TextContent() != "Count: 0" {
		t.Errorf("expected 'Count: 0', got %s", spanReal.FirstChild().TextContent())
	}

	// Trigger state update
	setCounter(5)

	// Since state update is reactive (it schedules reconciliation in OnComponentDirty),
	// it should have updated the DOM automatically!
	if spanReal.FirstChild().TextContent() != "Count: 5" {
		t.Errorf("expected reactive update to 'Count: 5', got %s", spanReal.FirstChild().TextContent())
	}
}

func TestReconcilerKeyedListReordering(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	// Render list: A, B, C with keys
	tui.Render(tui.Box(tui.BoxProps{},
		tui.Span(tui.SpanProps{Key: "A", ID: "id-a"}, kitex.Text("A")),
		tui.Span(tui.SpanProps{Key: "B", ID: "id-b"}, kitex.Text("B")),
		tui.Span(tui.SpanProps{Key: "C", ID: "id-c"}, kitex.Text("C")),
	), container)

	appReal := container.FirstChild().(dom.Element)
	var firstChildList []dom.Node
	for child := range appReal.ChildNodes() {
		firstChildList = append(firstChildList, child)
	}

	if len(firstChildList) != 3 {
		t.Fatalf("expected 3 children, got %d", len(firstChildList))
	}
	realA := firstChildList[0].(dom.Element)
	realB := firstChildList[1].(dom.Element)
	realC := firstChildList[2].(dom.Element)

	if realA.ID() != "id-a" || realB.ID() != "id-b" || realC.ID() != "id-c" {
		t.Errorf("initial list IDs mismatch")
	}

	// Reorder list: C, A, B
	tui.Render(tui.Box(tui.BoxProps{},
		tui.Span(tui.SpanProps{Key: "C", ID: "id-c"}, kitex.Text("C")),
		tui.Span(tui.SpanProps{Key: "A", ID: "id-a"}, kitex.Text("A")),
		tui.Span(tui.SpanProps{Key: "B", ID: "id-b"}, kitex.Text("B")),
	), container)

	var secondChildList []dom.Node
	for child := range appReal.ChildNodes() {
		secondChildList = append(secondChildList, child)
	}

	if len(secondChildList) != 3 {
		t.Fatalf("expected 3 children, got %d", len(secondChildList))
	}

	// Verify order
	if secondChildList[0].(dom.Element).ID() != "id-c" ||
		secondChildList[1].(dom.Element).ID() != "id-a" ||
		secondChildList[2].(dom.Element).ID() != "id-b" {
		t.Errorf("list was not reordered correctly")
	}

	// CRITICAL: Verify that the DOM elements themselves were moved, not recreated!
	if secondChildList[0] != realC {
		t.Errorf("element C was recreated instead of moved")
	}
	if secondChildList[1] != realA {
		t.Errorf("element A was recreated instead of moved")
	}
	if secondChildList[2] != realB {
		t.Errorf("element B was recreated instead of moved")
	}
}

// TestReconcilerKeyedListReverse is a regression test for the stale-snapshot
// bug in the double-ended reconciler: Cases 3 & 4 called InsertBefore but
// did not update oldRealChildren, causing subsequent index lookups to point
// at the wrong DOM nodes. Full reversal [A,B,C] → [C,B,A] exercises both
// cases in the same pass and is the minimal repro.
func TestReconcilerKeyedListReverse(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	tui.Render(tui.Box(tui.BoxProps{},
		tui.Span(tui.SpanProps{Key: "A", ID: "id-a"}, kitex.Text("A")),
		tui.Span(tui.SpanProps{Key: "B", ID: "id-b"}, kitex.Text("B")),
		tui.Span(tui.SpanProps{Key: "C", ID: "id-c"}, kitex.Text("C")),
	), container)

	appReal := container.FirstChild().(dom.Element)
	var before []dom.Node
	for child := range appReal.ChildNodes() {
		before = append(before, child)
	}
	realA, realB, realC := before[0], before[1], before[2]

	// Reverse: [C, B, A]
	tui.Render(tui.Box(tui.BoxProps{},
		tui.Span(tui.SpanProps{Key: "C", ID: "id-c"}, kitex.Text("C")),
		tui.Span(tui.SpanProps{Key: "B", ID: "id-b"}, kitex.Text("B")),
		tui.Span(tui.SpanProps{Key: "A", ID: "id-a"}, kitex.Text("A")),
	), container)

	var after []dom.Node
	for child := range appReal.ChildNodes() {
		after = append(after, child)
	}

	if len(after) != 3 {
		t.Fatalf("expected 3 children after reverse, got %d", len(after))
	}

	wantOrder := []string{"id-c", "id-b", "id-a"}
	for i, n := range after {
		if got := n.(dom.Element).ID(); got != wantOrder[i] {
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

func TestReconcilerComponentListReverse(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	type ItemProps struct {
		Key string
		ID  string
	}
	ItemComp := kitex.FC("ItemComp", func(props ItemProps) kitex.Node {
		return tui.Span(tui.SpanProps{ID: "id-" + props.ID}, kitex.Text(props.ID))
	})

	// Render [A, B, C]
	tui.Render(tui.Box(tui.BoxProps{},
		ItemComp.Props(ItemProps{Key: "A", ID: "a"}),
		ItemComp.Props(ItemProps{Key: "B", ID: "b"}),
		ItemComp.Props(ItemProps{Key: "C", ID: "c"}),
	), container)

	appReal := container.FirstChild().(dom.Element)
	var before []dom.Node
	for child := range appReal.ChildNodes() {
		before = append(before, child)
	}
	realA, realB, realC := before[0], before[1], before[2]

	// Reverse: [C, B, A]
	tui.Render(tui.Box(tui.BoxProps{},
		ItemComp.Props(ItemProps{Key: "C", ID: "c"}),
		ItemComp.Props(ItemProps{Key: "B", ID: "b"}),
		ItemComp.Props(ItemProps{Key: "A", ID: "a"}),
	), container)

	var after []dom.Node
	for child := range appReal.ChildNodes() {
		after = append(after, child)
	}

	if len(after) != 3 {
		t.Fatalf("expected 3 children after reverse, got %d", len(after))
	}

	wantOrder := []string{"id-c", "id-b", "id-a"}
	for i, n := range after {
		if got := n.(dom.Element).ID(); got != wantOrder[i] {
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

func TestReconcilerInsertionsAndDeletions(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	// Render: A, B
	tui.Render(tui.Box(tui.BoxProps{},
		tui.Span(tui.SpanProps{Key: "A", ID: "id-a"}, kitex.Text("A")),
		tui.Span(tui.SpanProps{Key: "B", ID: "id-b"}, kitex.Text("B")),
	), container)

	appReal := container.FirstChild().(dom.Element)

	// Render: A, C, B (Insertion in middle)
	tui.Render(tui.Box(tui.BoxProps{},
		tui.Span(tui.SpanProps{Key: "A", ID: "id-a"}, kitex.Text("A")),
		tui.Span(tui.SpanProps{Key: "C", ID: "id-c"}, kitex.Text("C")),
		tui.Span(tui.SpanProps{Key: "B", ID: "id-b"}, kitex.Text("B")),
	), container)

	var list1 []dom.Node
	for child := range appReal.ChildNodes() {
		list1 = append(list1, child)
	}
	if len(list1) != 3 {
		t.Fatalf("expected 3 children, got %d", len(list1))
	}
	if list1[1].(dom.Element).ID() != "id-c" {
		t.Errorf("expected child at index 1 to be C, got %s", list1[1].(dom.Element).ID())
	}

	// Render: C, B (Deletion of A)
	tui.Render(tui.Box(tui.BoxProps{},
		tui.Span(tui.SpanProps{Key: "C", ID: "id-c"}, kitex.Text("C")),
		tui.Span(tui.SpanProps{Key: "B", ID: "id-b"}, kitex.Text("B")),
	), container)

	var list2 []dom.Node
	for child := range appReal.ChildNodes() {
		list2 = append(list2, child)
	}
	if len(list2) != 2 {
		t.Fatalf("expected 2 children, got %d", len(list2))
	}
	if list2[0].(dom.Element).ID() != "id-c" || list2[1].(dom.Element).ID() != "id-b" {
		t.Errorf("unexpected elements after deletion")
	}
}

func TestReconcilerStateUpdateListReverse(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	type ItemData struct {
		Key string
		ID  string
	}
	type ItemProps struct {
		Key string
		ID  string
	}
	ItemComp := kitex.FC("ItemComp", func(props ItemProps) kitex.Node {
		return tui.Span(tui.SpanProps{ID: "id-" + props.ID}, kitex.Text(props.ID))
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
		return tui.Box(tui.BoxProps{}, kitex.Map(getItems(), renderItem))
	})

	tui.Render(AppComp(), container)

	appReal := container.FirstChild().(dom.Element)
	var before []dom.Node
	for child := range appReal.ChildNodes() {
		before = append(before, child)
	}
	realA, realB, realC := before[0], before[1], before[2]

	// Reverse
	setItems([]ItemData{
		{Key: "3", ID: "c"},
		{Key: "2", ID: "b"},
		{Key: "1", ID: "a"},
	})

	var after []dom.Node
	for child := range appReal.ChildNodes() {
		after = append(after, child)
	}

	if len(after) != 3 {
		t.Fatalf("expected 3 children after reverse, got %d", len(after))
	}

	wantOrder := []string{"id-c", "id-b", "id-a"}
	for i, n := range after {
		if got := n.(dom.Element).ID(); got != wantOrder[i] {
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
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setCondition func(bool)

	Comp := kitex.FC("ConditionalComp", func(props kitex.NoProps) kitex.Node {
		cond, setCond := kitex.UseState(true)
		setCondition = setCond

		return tui.Box(tui.BoxProps{ID: "parent"},
			tui.Span(tui.SpanProps{ID: "always-here"}),
			kitex.If(cond(), func() kitex.Node { return tui.Span(tui.SpanProps{ID: "conditional-span"}) }),
			tui.Span(tui.SpanProps{ID: "also-always-here"}),
		)
	})

	// 1. Initial Render (conditional is true)
	tui.Render(Comp(), container)

	parent := container.FirstChild().(dom.Element)
	if parent.FirstChild() == nil {
		t.Fatalf("expected parent to have children")
	}

	// Should have always-here, conditional-span, and also-always-here
	childCount := 0
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		childCount++
	}
	if childCount != 3 {
		t.Errorf("expected 3 children initially, got %d", childCount)
	}

	// 2. Toggle condition to false (conditional-span unmounts, leaves nil child in new children)
	setCondition(false)

	childCount = 0
	var childIDs []string
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		childCount++
		childIDs = append(childIDs, child.(dom.Element).ID())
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
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		childCount++
		childIDs = append(childIDs, child.(dom.Element).ID())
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
	doc := dom.NewDocument()

	for b.Loop() {
		container := tui.Instantiate(tui.Box(tui.BoxProps{}), doc)[0].(dom.Element)
		root := tui.Box(tui.BoxProps{ID: "app"},
			tui.Span(tui.SpanProps{ID: "s1"}, kitex.Text("text 1")),
			tui.Span(tui.SpanProps{ID: "s2"}, kitex.Text("text 2")),
			tui.Span(tui.SpanProps{ID: "s3"}, kitex.Text("text 3")),
			tui.Span(tui.SpanProps{ID: "s4"}, kitex.Text("text 4")),
			tui.Span(tui.SpanProps{ID: "s5"}, kitex.Text("text 5")),
		)
		tui.Render(root, container)
		tui.Render(nil, container)
	}
}

// BenchmarkReconcilerNonKeyedUpdate measures list update performance when NO keys are used.
func BenchmarkReconcilerNonKeyedUpdate(b *testing.B) {
	kitex.EnableDevMode = false
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Box(tui.BoxProps{}), doc)[0].(dom.Element)

	// Pre-create some lists
	listA := make([]kitex.Node, 100)
	for i := range 100 {
		listA[i] = tui.Span(tui.SpanProps{ID: fmt.Sprintf("id-%d", i)}, kitex.Text(fmt.Sprintf("Item %d", i)))
	}
	rootA := tui.Box(tui.BoxProps{}, listA...)

	listB := make([]kitex.Node, 100)
	for i := range 100 {
		idx := 99 - i
		listB[i] = tui.Span(tui.SpanProps{ID: fmt.Sprintf("id-%d", idx)}, kitex.Text(fmt.Sprintf("Item %d-updated", idx)))
	}
	rootB := tui.Box(tui.BoxProps{}, listB...)

	for b.Loop() {
		tui.Render(rootA, container)
		tui.Render(rootB, container)
	}
}

// BenchmarkReconcilerKeyedUpdate measures list update and reordering performance when keys ARE used.
func BenchmarkReconcilerKeyedUpdate(b *testing.B) {
	kitex.EnableDevMode = false
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Box(tui.BoxProps{}), doc)[0].(dom.Element)

	listA := make([]kitex.Node, 100)
	for i := range 100 {
		key := fmt.Sprintf("key-%d", i)
		listA[i] = tui.Span(tui.SpanProps{Key: key, ID: fmt.Sprintf("id-%d", i)}, kitex.Text(fmt.Sprintf("Item %d", i)))
	}
	rootA := tui.Box(tui.BoxProps{}, listA...)

	listB := make([]kitex.Node, 100)
	for i := range 100 {
		idx := 99 - i
		key := fmt.Sprintf("key-%d", idx)
		listB[i] = tui.Span(tui.SpanProps{Key: key, ID: fmt.Sprintf("id-%d", idx)}, kitex.Text(fmt.Sprintf("Item %d-updated", idx)))
	}
	rootB := tui.Box(tui.BoxProps{}, listB...)

	for b.Loop() {
		tui.Render(rootA, container)
		tui.Render(rootB, container)
	}
}

// BenchmarkReconcilerKeyedShuffled measures list update performance when keys are shuffled, forcing Case 5 lookup.
func BenchmarkReconcilerKeyedShuffled(b *testing.B) {
	kitex.EnableDevMode = false
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Box(tui.BoxProps{}), doc)[0].(dom.Element)

	listA := make([]kitex.Node, 100)
	for i := range 100 {
		key := fmt.Sprintf("key-%d", i)
		listA[i] = tui.Span(tui.SpanProps{Key: key, ID: fmt.Sprintf("id-%d", i)}, kitex.Text(fmt.Sprintf("Item %d", i)))
	}
	rootA := tui.Box(tui.BoxProps{}, listA...)

	listB := make([]kitex.Node, 100)
	for i := range 100 {
		idx := (i * 17) % 100
		key := fmt.Sprintf("key-%d", idx)
		listB[i] = tui.Span(tui.SpanProps{Key: key, ID: fmt.Sprintf("id-%d", idx)}, kitex.Text(fmt.Sprintf("Item %d-updated", idx)))
	}
	rootB := tui.Box(tui.BoxProps{}, listB...)

	b.ResetTimer()
	for b.Loop() {
		tui.Render(rootA, container)
		tui.Render(rootB, container)
	}
}

func TestFragmentComponentReconciliation(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	type MyFragmentCompProps struct {
		Items []string
	}

	MyFragmentComp := kitex.FC("MyFragmentComp", func(props MyFragmentCompProps) kitex.Node {
		var nodes []kitex.Node
		for _, item := range props.Items {
			nodes = append(nodes, tui.Span(tui.SpanProps{ID: item}, kitex.Text(item)))
		}
		return kitex.Fragment(nodes...)
	})

	// 1. Mount: A, B
	tui.Render(MyFragmentComp.Props(MyFragmentCompProps{Items: []string{"A", "B"}}), container)

	var childIDs []string
	for child := range container.ChildNodes() {
		if el, ok := child.(dom.Element); ok {
			childIDs = append(childIDs, el.ID())
		}
	}
	expectedIDs1 := []string{"A", "B"}
	if !reflect.DeepEqual(childIDs, expectedIDs1) {
		t.Fatalf("expected mounted children %v, got %v", expectedIDs1, childIDs)
	}

	// 2. Update: B, C, D (reordering, adding, removing)
	tui.Render(MyFragmentComp.Props(MyFragmentCompProps{Items: []string{"B", "C", "D"}}), container)

	childIDs = nil
	for child := range container.ChildNodes() {
		if el, ok := child.(dom.Element); ok {
			childIDs = append(childIDs, el.ID())
		}
	}
	expectedIDs2 := []string{"B", "C", "D"}
	if !reflect.DeepEqual(childIDs, expectedIDs2) {
		t.Fatalf("expected updated children %v, got %v", expectedIDs2, childIDs)
	}

	// 3. Unmount
	tui.Render(nil, container)
	if container.FirstChild() != nil {
		t.Errorf("expected container to be empty after unmount, but has child %v", container.FirstChild())
	}
}

func TestReconciler_UnmountAlreadyDetachedNode(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

	// Mount a Box with two children
	tui.Render(tui.Box(tui.BoxProps{ID: "app"},
		tui.Span(tui.SpanProps{ID: "child1"}, kitex.Text("Hello")),
		tui.Span(tui.SpanProps{ID: "child2"}, kitex.Text("World")),
	), container)

	appReal := container.FirstChild().(dom.Element)
	child1Real := appReal.FirstChild()

	// Manually remove child1 from appReal outside of kitex (direct DOM manipulation)
	appReal.RemoveChild(child1Real)

	// Now render with child1 removed in VDOM
	// This will trigger unmounting of child1 in reconciler. Since child1 is already detached,
	// it should NOT panic.
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("reconciler panicked when unmounting already detached node: %v", r)
		}
	}()

	tui.Render(tui.Box(tui.BoxProps{ID: "app"},
		tui.Span(tui.SpanProps{ID: "child2"}, kitex.Text("World")),
	), container)
}

func TestReconciler_ComponentNilRenderUnmount(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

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
		return tui.Span(tui.SpanProps{ID: "child"})
	})

	var setShowParentComp func(bool)

	ParentComp := kitex.FC("ParentComp", func(props kitex.NoProps) kitex.Node {
		show, setShow := kitex.UseState(true)
		setShowParentComp = setShow
		if !show() {
			return tui.Box(tui.BoxProps{ID: "empty-box"})
		}
		return tui.Box(tui.BoxProps{ID: "app"}, InnerComp())
	})

	// 1. Initial Render
	tui.Render(ParentComp(), container)

	appReal := container.FirstChild().(dom.Element)
	if appReal.FirstChild() == nil {
		t.Fatalf("expected child to be mounted initially")
	}

	// 2. Make InnerComp render nil
	setRenderNil(true)

	if appReal.FirstChild() != nil {
		t.Fatalf("expected child to be unmounted when InnerComp renders nil")
	}

	// 3. Unmount the entire branch containing InnerComp
	setShowParentComp(false)

	// Verify that the tree updated
	boxReal := container.FirstChild().(dom.Element)
	if boxReal.ID() != "empty-box" {
		t.Fatalf("expected empty-box, got %s", boxReal.ID())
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
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setCondition func(bool)

	// Inner Component that returns either a Span or a Box based on a condition
	DynamicComp := kitex.FC("DynamicComp", func(props kitex.NoProps) kitex.Node {
		cond, setCond := kitex.UseState(true)
		setCondition = setCond
		if cond() {
			return tui.Span(tui.SpanProps{ID: "child-span"})
		}
		return tui.Box(tui.BoxProps{ID: "child-box"})
	})

	// Initial render:
	// A list: [DynamicComp]
	// DynamicComp renders to a Span.
	tui.Render(tui.Box(tui.BoxProps{ID: "parent"}, DynamicComp()), container)

	parentReal := container.FirstChild().(dom.Element)
	if parentReal.FirstChild() == nil || parentReal.FirstChild().(dom.Element).TagName() != "span" {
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
	tui.Render(tui.Box(tui.BoxProps{ID: "parent"},
		tui.Span(tui.SpanProps{ID: "new-span"}),
		DynamicComp(),
	), container)

	// Verify the final DOM structure
	var childIDs []string
	for child := parentReal.FirstChild(); child != nil; child = child.NextSibling() {
		childIDs = append(childIDs, child.(dom.Element).ID())
	}
	expectedIDs := []string{"new-span", "child-box"}
	if !reflect.DeepEqual(childIDs, expectedIDs) {
		t.Errorf("expected child IDs %v, got %v", expectedIDs, childIDs)
	}
}

func TestReconciler_Case4InsertBeforeRefFallback(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	EmptyComp := kitex.FC("EmptyComp", func(props kitex.NoProps) kitex.Node {
		return nil
	})

	// Initial render: [EmptyComp, EndNode, FixedEnd]
	tui.Render(tui.Box(tui.BoxProps{ID: "parent"},
		EmptyComp(),
		tui.Span(tui.SpanProps{ID: "end"}),
		tui.Span(tui.SpanProps{ID: "fixed-end"}),
	), container)

	parentReal := container.FirstChild().(dom.Element)
	var initialIDs []string
	for child := parentReal.FirstChild(); child != nil; child = child.NextSibling() {
		initialIDs = append(initialIDs, child.(dom.Element).ID())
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
	tui.Render(tui.Box(tui.BoxProps{ID: "parent"},
		tui.Span(tui.SpanProps{ID: "end"}),
		tui.Span(tui.SpanProps{ID: "new-node"}),
		tui.Span(tui.SpanProps{ID: "fixed-end"}),
	), container)

	var finalIDs []string
	for child := parentReal.FirstChild(); child != nil; child = child.NextSibling() {
		finalIDs = append(finalIDs, child.(dom.Element).ID())
	}
	expectedFinal := []string{"end", "new-node", "fixed-end"}
	if !reflect.DeepEqual(finalIDs, expectedFinal) {
		t.Errorf("expected final IDs %v, got %v", expectedFinal, finalIDs)
	}
}

func TestReconciler_Case5InsertBeforeRefFallback(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	EmptyComp := kitex.FC("EmptyComp", func(props kitex.NoProps) kitex.Node {
		return nil
	})

	// Initial render: [EmptyComp, MatchedNode, FixedEnd]
	tui.Render(tui.Box(tui.BoxProps{ID: "parent"},
		EmptyComp(),
		tui.Span(tui.SpanProps{ID: "matched", Key: "m"}),
		tui.Span(tui.SpanProps{ID: "fixed-end"}),
	), container)

	parentReal := container.FirstChild().(dom.Element)
	var initialIDs []string
	for child := parentReal.FirstChild(); child != nil; child = child.NextSibling() {
		initialIDs = append(initialIDs, child.(dom.Element).ID())
	}
	t.Logf("Initial DOM IDs: %v", initialIDs)

	// Reconcile to: [MatchedNode, NewNode, FixedEnd]
	tui.Render(tui.Box(tui.BoxProps{ID: "parent"},
		tui.Span(tui.SpanProps{ID: "matched", Key: "m"}),
		tui.Span(tui.SpanProps{ID: "new-node"}),
		tui.Span(tui.SpanProps{ID: "fixed-end"}),
	), container)

	var finalIDs []string
	for child := parentReal.FirstChild(); child != nil; child = child.NextSibling() {
		finalIDs = append(finalIDs, child.(dom.Element).ID())
	}
	t.Logf("Final DOM IDs: %v", finalIDs)

	expectedFinal := []string{"matched", "new-node", "fixed-end"}
	if !reflect.DeepEqual(finalIDs, expectedFinal) {
		t.Errorf("expected final IDs %v, got %v", expectedFinal, finalIDs)
	}
}

func TestReconcilerTagMismatchOrder(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

	// Frame 1: Box
	tui.Render(tui.Box(tui.BoxProps{ID: "target-box"}), container)
	parentReal := container
	if parentReal.FirstChild() == nil || parentReal.FirstChild().(dom.Element).TagName() != "box" {
		t.Fatalf("expected box child initially")
	}

	// Frame 2: Span (tag mismatch). Replaces Box in place.
	tui.Render(tui.Span(tui.SpanProps{ID: "target-span"}), container)
	if parentReal.FirstChild() == nil || parentReal.FirstChild().(dom.Element).TagName() != "span" {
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

	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

	// Test 1: Fragment returned by component with keyless child elements
	KeylessComp := kitex.FC("KeylessComp", func(props kitex.NoProps) kitex.Node {
		return kitex.Fragment(
			tui.Span(tui.SpanProps{ID: "child1"}),
			tui.Span(tui.SpanProps{ID: "child2"}),
		)
	})

	tui.Render(KeylessComp(), container)
	if !strings.Contains(buf.String(), "Component returned a fragment containing child nodes without explicit keys") {
		t.Errorf("expected warning for keyless fragment siblings, got log: %s", buf.String())
	}
	buf.Reset()

	// Test 2: Tag mismatch replacement on keyless root nodes
	tui.Render(tui.Span(tui.SpanProps{ID: "keyless-span"}), container)
	buf.Reset()
	tui.Render(tui.Box(tui.BoxProps{ID: "keyless-box"}), container)
	if !strings.Contains(buf.String(), "Keyless type mismatch replacement detected") {
		t.Errorf("expected warning for keyless type mismatch replacement, got log: %s", buf.String())
	}
	buf.Reset()

	// Test 3: Keyless node shifting in dynamic list reconciliation
	// We set up a list where keyless nodes shift.
	// Frame 1: [Span1, Box1, Span2]
	tui.Render(tui.Box(tui.BoxProps{ID: "list-parent"},
		tui.Span(tui.SpanProps{ID: "s1"}),
		tui.Box(tui.BoxProps{ID: "b1"}),
		tui.Span(tui.SpanProps{ID: "s2"}),
	), container)
	buf.Reset()

	// Frame 2: [Box2, Span1, Box1, Box3] - this forces Box1 to shift
	tui.Render(tui.Box(tui.BoxProps{ID: "list-parent"},
		tui.Box(tui.BoxProps{ID: "b2"}),
		tui.Span(tui.SpanProps{ID: "s1"}),
		tui.Box(tui.BoxProps{ID: "b1"}),
		tui.Box(tui.BoxProps{ID: "b3"}),
	), container)

	if !strings.Contains(buf.String(), "Keyless node shifting detected") {
		t.Errorf("expected warning for keyless node shifting, got log: %s", buf.String())
	}
}

func TestReconcilerDirtyBufferSharing(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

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
		return tui.Span(tui.SpanProps{ID: fmt.Sprintf("e-%d", state())})
	})

	CompD := kitex.FC("CompD", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(0)
		setD = set
		runCountD++
		return tui.Span(tui.SpanProps{ID: fmt.Sprintf("d-%d", state())})
	})

	CompC := kitex.FC("CompC", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(0)
		setC = set
		runCountC++
		return tui.Span(tui.SpanProps{ID: fmt.Sprintf("c-%d", state())})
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
		return tui.Span(tui.SpanProps{ID: fmt.Sprintf("b-%d", state())})
	})

	CompA := kitex.FC("CompA", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(0)
		setA = set
		runCountA++
		return tui.Span(tui.SpanProps{ID: fmt.Sprintf("a-%d", state())})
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
		return tui.Box(tui.BoxProps{},
			CompB(),
			CompA(),
			CompD(),
			CompC(),
			CompE(),
		)
	})

	tui.Render(Root(), container)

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

func TestReconciler_ComponentStyleUpdate(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setStyleFn func(style.Style)

	StyleComp := kitex.FC("StyleComp", func(props kitex.NoProps) kitex.Node {
		getStyle, setStyle := kitex.UseState(style.S())
		setStyleFn = setStyle
		return tui.Span(tui.SpanProps{ID: "target", Style: getStyle()})
	})

	tui.Render(StyleComp(), container)

	spanReal := container.FirstChild().(element.Element)
	if spanReal.ID() != "target" {
		t.Fatalf("expected span with ID 'target'")
	}

	red := color.RGBA{R: 255, G: 0, B: 0, A: 255}
	setStyleFn(style.S().Foreground(red))

	// Verify that the style on the DOM element was updated!
	var baseComputed style.Computed
	applied := spanReal.RawStyle().Apply(baseComputed)
	if applied.Foreground != red {
		t.Errorf("expected Foreground to be updated to red, got %v", applied.Foreground)
	}
}

func TestReconciler_ComponentEventListenerUpdate(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setValFn func(int)
	var calledWithVal int

	ClickComp := kitex.FC("ClickComp", func(props kitex.NoProps) kitex.Node {
		getVal, setVal := kitex.UseState(10)
		setValFn = setVal
		return tui.Button(tui.ButtonProps{
			OnClick: func(e *event.MouseEvent) {
				calledWithVal = getVal()
			},
		})
	})

	tui.Render(ClickComp(), container)

	btnReal := container.FirstChild().(*element.ButtonElement)

	// Trigger click on btnReal
	btnReal.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 10 {
		t.Errorf("expected calledWithVal to be 10, got %d", calledWithVal)
	}

	setValFn(20)

	// Trigger click on btnReal again
	btnReal.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 20 {
		t.Errorf("expected calledWithVal to be updated to 20, got %d (closure was not updated)", calledWithVal)
	}

}

func TestReconciler_ComponentNestedEventListenerUpdate(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setValFn func(int)
	var calledWithVal int

	InnerComp := kitex.FC("InnerComp", func(props struct{ OnClick func(*event.MouseEvent) }) kitex.Node {
		return tui.Button(tui.ButtonProps{
			OnClick: props.OnClick,
		})
	})

	ClickComp := kitex.FC("ClickComp", func(props kitex.NoProps) kitex.Node {
		getVal, setVal := kitex.UseState(10)
		setValFn = setVal
		return kitex.Fragment(
			InnerComp.Props(struct{ OnClick func(*event.MouseEvent) }{
				OnClick: func(e *event.MouseEvent) {
					calledWithVal = getVal()
				},
			}),
		)
	})

	tui.Render(ClickComp(), container)

	btnReal := container.FirstChild().(*element.ButtonElement)

	// Trigger click on btnReal
	btnReal.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 10 {
		t.Errorf("expected calledWithVal to be 10, got %d", calledWithVal)
	}

	setValFn(20)

	// Trigger click on btnReal again
	btnReal.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 20 {
		t.Errorf("expected calledWithVal to be updated to 20, got %d (closure was not updated)", calledWithVal)
	}

}

func TestReconciler_ComponentStaleClosureValue(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setValFn func(int)
	var calledWithVal int

	ClickComp := kitex.FC("ClickComp", func(props kitex.NoProps) kitex.Node {
		getVal, setVal := kitex.UseState(10)
		setValFn = setVal
		val := getVal() // calls getter during render
		return tui.Button(tui.ButtonProps{
			OnClick: func(e *event.MouseEvent) {
				calledWithVal = val // captures the value, not the getter!
			},
		})
	})

	tui.Render(ClickComp(), container)

	btnReal := container.FirstChild().(*element.ButtonElement)

	// Trigger click on btnReal
	btnReal.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 10 {
		t.Errorf("expected calledWithVal to be 10, got %d", calledWithVal)
	}

	setValFn(20)

	// Trigger click on btnReal again
	btnReal.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 20 {
		t.Errorf("expected calledWithVal to be updated to 20, got %d (closure was not updated)", calledWithVal)
	}

	tui.ClearAllSubscriptions(btnReal)
}

func TestReconcilerConditionalEndItem(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

	// Frame 1: cond is false, only span-1 is present
	tui.Render(tui.Box(tui.BoxProps{},
		tui.Span(tui.SpanProps{ID: "span-1"}),
		kitex.If(false, func() kitex.Node { return tui.Span(tui.SpanProps{ID: "span-cond"}) }),
	), container)

	// Verify initial state
	realParent := container.FirstChild().(dom.Element)
	var ids []string
	for child := realParent.FirstChild(); child != nil; child = child.NextSibling() {
		ids = append(ids, child.(dom.Element).ID())
	}
	if len(ids) != 1 || ids[0] != "span-1" {
		t.Fatalf("expected initial children [span-1], got %v", ids)
	}

	// Frame 2: cond is true, new span-new is added before the conditional end item
	tui.Render(tui.Box(tui.BoxProps{},
		tui.Span(tui.SpanProps{ID: "span-1"}),
		tui.Span(tui.SpanProps{ID: "span-new"}),
		kitex.If(true, func() kitex.Node { return tui.Span(tui.SpanProps{ID: "span-cond"}) }),
	), container)

	// Verify final state order
	ids = ids[:0]
	for child := realParent.FirstChild(); child != nil; child = child.NextSibling() {
		ids = append(ids, child.(dom.Element).ID())
	}
	expected := []string{"span-1", "span-new", "span-cond"}
	if !slices.Equal(ids, expected) {
		t.Errorf("expected children order %v, got %v", expected, ids)
	}
}

func TestReconcilerFragmentConditionalEndItem(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

	// Frame 1: Fragment has span-1, cond is false
	tui.Render(tui.Box(tui.BoxProps{},
		kitex.Fragment(
			tui.Span(tui.SpanProps{ID: "span-1"}),
		),
		kitex.If(false, func() kitex.Node { return tui.Span(tui.SpanProps{ID: "span-cond"}) }),
	), container)

	realParent := container.FirstChild().(dom.Element)
	var ids []string
	for child := realParent.FirstChild(); child != nil; child = child.NextSibling() {
		ids = append(ids, child.(dom.Element).ID())
	}
	if len(ids) != 1 || ids[0] != "span-1" {
		t.Fatalf("expected initial children [span-1], got %v", ids)
	}

	// Frame 2: Fragment appends span-new, cond becomes true
	tui.Render(tui.Box(tui.BoxProps{},
		kitex.Fragment(
			tui.Span(tui.SpanProps{ID: "span-1"}),
			tui.Span(tui.SpanProps{ID: "span-new"}),
		),
		kitex.If(true, func() kitex.Node { return tui.Span(tui.SpanProps{ID: "span-cond"}) }),
	), container)

	ids = ids[:0]
	for child := realParent.FirstChild(); child != nil; child = child.NextSibling() {
		ids = append(ids, child.(dom.Element).ID())
	}
	expected := []string{"span-1", "span-new", "span-cond"}
	if !slices.Equal(ids, expected) {
		t.Errorf("expected children order %v, got %v", expected, ids)
	}
}

func TestReconcilerKeyMismatchReplacement(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

	// Frame 1: Box with Key "A"
	tui.Render(tui.Box(tui.BoxProps{Key: "A", ID: "box-a"}), container)
	parentReal := container
	if parentReal.FirstChild() == nil || parentReal.FirstChild().(dom.Element).ID() != "box-a" {
		t.Fatalf("expected box-a initially")
	}
	oldReal := parentReal.FirstChild()

	// Frame 2: Box with Key "B" (key mismatch). Replaces Box A in place.
	tui.Render(tui.Box(tui.BoxProps{Key: "B", ID: "box-b"}), container)
	if parentReal.FirstChild() == nil || parentReal.FirstChild().(dom.Element).ID() != "box-b" {
		t.Fatalf("expected box-b after key mismatch replacement")
	}
	newReal := parentReal.FirstChild()
	if oldReal == newReal {
		t.Fatalf("expected DOM element to be destroyed and replaced, but it was patched in place")
	}
}

func TestReconcilerStaleParentRefsPropagation(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

	var setStep func(int)

	// Child component that swaps root keys based on step
	Child := kitex.FC("Child", func(props kitex.NoProps) kitex.Node {
		step, set := kitex.UseState(1)
		setStep = set

		if step() == 1 {
			return tui.Box(tui.BoxProps{Key: "A", ID: "child-a"})
		}
		return tui.Box(tui.BoxProps{Key: "B", ID: "child-b"})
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
		return tui.Box(tui.BoxProps{ID: "other-screen"})
	})

	// 1. Initial Render: renders App -> Parent -> Child -> Box(Key "A", ID "child-a")
	tui.Render(App(), container)
	if container.FirstChild() == nil || container.FirstChild().(dom.Element).ID() != "child-a" {
		t.Fatalf("expected child-a initially, got %v", container.FirstChild())
	}
	oldReal := container.FirstChild()

	// 2. Trigger Child state change: swaps key from "A" to "B"
	setStep(2)
	// Flush updates
	testScheduler.flushMacrotasks()

	if container.FirstChild() == nil || container.FirstChild().(dom.Element).ID() != "child-b" {
		t.Fatalf("expected child-b after update, got %v", container.FirstChild())
	}
	newReal := container.FirstChild()
	if oldReal == newReal {
		t.Fatalf("expected child DOM node to be replaced")
	}

	// 3. Trigger App state change: transitions from "parent" to "other-screen"
	setScreen("other")
	// Flush updates
	testScheduler.flushMacrotasks()

	// Verify that the container has transitioned and the child-b DOM element is removed
	if container.FirstChild() == nil || container.FirstChild().(dom.Element).ID() != "other-screen" {
		t.Fatalf("expected other-screen after route transition, got %v", container.FirstChild())
	}
	// Verify child-b was removed (no sibling left)
	if container.FirstChild().NextSibling() != nil {
		t.Fatalf("zombie element left in DOM after transition: %v", container.FirstChild().NextSibling())
	}
}

func collectChildText(parent dom.Element) string {
	var sb strings.Builder
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		sb.WriteString(child.TextContent())
	}
	return sb.String()
}

func TestLateChildKeepsItsPosition(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

	var set func(bool)
	late := kitex.FC("Late", func(_ kitex.NoProps) kitex.Node {
		on, setOn := kitex.UseState(false)
		set = setOn
		if !on() {
			return nil
		}
		return kitex.Text("LATE")
	})

	tui.Render(tui.Box(tui.BoxProps{
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn),
	},
		kitex.Text("FIRST"),
		late(),
		kitex.Text("LAST"),
	), container)

	parentEl := container.FirstChild().(dom.Element)
	if got := collectChildText(parentEl); got != "FIRSTLAST" {
		t.Fatalf("initial render: want %q, got %q", "FIRSTLAST", got)
	}

	set(true)

	if got := collectChildText(parentEl); got != "FIRSTLATELAST" {
		t.Fatalf("after late state update: want %q, got %q", "FIRSTLATELAST", got)
	}

	// Toggle off and back on via its own state to ensure position is retained across cycles.
	set(false)
	if got := collectChildText(parentEl); got != "FIRSTLAST" {
		t.Fatalf("after hiding late child: want %q, got %q", "FIRSTLAST", got)
	}

	set(true)
	if got := collectChildText(parentEl); got != "FIRSTLATELAST" {
		t.Fatalf("after re-showing late child: want %q, got %q", "FIRSTLATELAST", got)
	}
}

func TestLateChildInsideFragmentKeepsItsPosition(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

	var set func(bool)
	late := kitex.FC("Late", func(_ kitex.NoProps) kitex.Node {
		on, setOn := kitex.UseState(false)
		set = setOn
		if !on() {
			return nil
		}
		return kitex.Text("LATE")
	})

	tui.Render(tui.Box(tui.BoxProps{},
		kitex.Text("FIRST"),
		kitex.Fragment(
			kitex.Fragment(
				late(),
			),
		),
		kitex.Text("LAST"),
	), container)

	parentEl := container.FirstChild().(dom.Element)
	if got := collectChildText(parentEl); got != "FIRSTLAST" {
		t.Fatalf("initial render: want %q, got %q", "FIRSTLAST", got)
	}

	set(true)

	if got := collectChildText(parentEl); got != "FIRSTLATELAST" {
		t.Fatalf("after late state update inside nested Fragment: want %q, got %q", "FIRSTLATELAST", got)
	}
}

func TestLateChildBetweenEmptySiblingComponentsKeepsItsPosition(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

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

	tui.Render(tui.Box(tui.BoxProps{},
		kitex.Text("FIRST"),
		emptyBefore(),
		late1(),
		emptyAfter(),
		late2(),
		emptyAfter(),
		kitex.Text("LAST"),
	), container)

	parentEl := container.FirstChild().(dom.Element)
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
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)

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
			return tui.Box(tui.BoxProps{}, kitex.Text("FIRST"), kitex.Text("LAST"))
		}
		return tui.Box(tui.BoxProps{},
			kitex.Text("FIRST"),
			ctx.Provider("CTX:", wrapper()),
			kitex.Text("LAST"),
		)
	})

	tui.Render(app(), container)
	parentEl := container.FirstChild().(dom.Element)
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
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer tui.Render(nil, container)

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

		return tui.Box(tui.BoxProps{}, kitex.Text(strconv.Itoa(val())))
	})

	tui.Render(comp(), container)
	if renderCount != 1 {
		t.Fatalf("expected 1 render on mount, got %d", renderCount)
	}

	// External state change drives the flush during which the component
	// re-flags itself.
	setVal(1)

	if renderCount < 3 {
		t.Fatalf("expected the flag raised during the flush render to trigger another pass, got %d render(s)", renderCount)
	}

	box := container.FirstChild().(dom.Element)
	if got := collectChildText(box); got != "7" {
		t.Errorf("expected the value flagged during render to reach the DOM, got %q", got)
	}
}

func TestReconciler_AutoUnmountOnEngineStop(t *testing.T) {
	prevSched := kitex.CurrentScheduler()
	defer kitex.SetScheduler(prevSched)

	b := mock.New(80, 24)
	eng := engine.New(b, engine.Options{})
	doc := eng.Document()

	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "test-container"}), doc)[0].(dom.Element)
	doc.AppendChild(container)

	cleanedUp := false
	comp := kitex.FC("LifecycleComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseLayoutEffectCleanup(func() func() {
			return func() {
				cleanedUp = true
			}
		})
		return tui.Box(tui.BoxProps{}, kitex.Text("running"))
	})

	tui.Render(comp(), container)

	if container.FirstChild() == nil {
		t.Fatal("expected component to be mounted")
	}

	// Verify it is registered in activeRoots
	if !hasComponent("LifecycleComp") {
		t.Fatal("expected container to be in activeRoots")
	}

	// Stop engine -> must trigger auto-unmount of Kitex tree
	eng.Stop()

	if !cleanedUp {
		t.Errorf("expected effect cleanup to run on engine stop")
	}
	if hasComponent("LifecycleComp") {
		t.Errorf("expected container to be removed from activeRoots on engine stop")
	}
	if container.FirstChild() != nil {
		t.Errorf("expected DOM nodes to be unmounted from container on engine stop")
	}
}

func TestReconciler_AutoUnmount_AsyncEffectCleanup(t *testing.T) {
	prevSched := kitex.CurrentScheduler()
	defer kitex.SetScheduler(prevSched)

	b := mock.New(80, 24)
	eng := engine.New(b, engine.Options{})
	doc := eng.Document()

	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	doc.AppendChild(container)

	cleanedUp := false
	comp := kitex.FC("AsyncComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() {
				cleanedUp = true
			}
		})
		return tui.Box(tui.BoxProps{}, kitex.Text("async"))
	})

	tui.Render(comp(), container)
	eng.Frame() // Flushes macrotasks, running effect setup

	eng.Stop()

	if !cleanedUp {
		t.Errorf("expected async effect cleanup to run on engine stop")
	}
}

func TestUnmount_Helper(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	tui.Render(tui.Box(tui.BoxProps{}, kitex.Text("content")), container)
	if container.FirstChild() == nil {
		t.Fatal("expected mounted child")
	}

	tui.Unmount(container)
	if container.FirstChild() != nil {
		t.Errorf("expected container to be empty after Unmount")
	}
}

func collectElementSummary(parent dom.Element) []string {
	var out []string
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		if el, ok := child.(dom.Element); ok {
			out = append(out, el.TagName()+":"+el.ID()+":"+el.TextContent())
		} else {
			out = append(out, "#text::"+child.TextContent())
		}
	}
	return out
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
				tui.Span(tui.SpanProps{ID: p.ID + "-1"}, kitex.Text(p.Label)),
				tui.Span(tui.SpanProps{ID: p.ID + "-2"}, kitex.Text("!")),
			)
		}
		if p.WithSep {
			return tui.Box(tui.BoxProps{ID: p.ID + "-box"},
				tui.Span(tui.SpanProps{}, kitex.Text(p.Label)),
				tui.Span(tui.SpanProps{}, kitex.Text(" · ")),
			)
		}
		return tui.Span(tui.SpanProps{ID: p.ID + "-span"}, kitex.Text(p.Label))
	})

	UsageSegment := kitex.FC("UsageSegment", func(p modeProps) kitex.Node {
		if p.WithSep {
			return tui.Box(tui.BoxProps{ID: p.ID + "-box"},
				tui.Span(tui.SpanProps{}, kitex.Text(p.Label)),
				tui.Span(tui.SpanProps{}, kitex.Text(" · ")),
			)
		}
		return tui.Span(tui.SpanProps{ID: p.ID + "-span"}, kitex.Text(p.Label))
	})

	HintSegment := kitex.FC("HintSegment", func(_ kitex.NoProps) kitex.Node {
		return tui.Span(tui.SpanProps{ID: "hint"}, kitex.Text("hint"))
	})

	SpacerSegment := kitex.FC("SpacerSegment", func(_ kitex.NoProps) kitex.Node {
		return tui.Box(tui.BoxProps{ID: "spacer"}, kitex.Text(" "))
	})

	ModelSegment := kitex.FC("ModelSegment", func(_ kitex.NoProps) kitex.Node {
		return tui.Span(tui.SpanProps{ID: "model"}, kitex.Text("model"))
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
				tui.Span(tui.SpanProps{Key: "other", ID: "other"}, kitex.Text("other")),
			},
			after: []kitex.Node{
				tui.Span(tui.SpanProps{Key: "other", ID: "other"}, kitex.Text("other")),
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
				tui.Span(tui.SpanProps{Key: "other", ID: "other"}, kitex.Text("other")),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: true}),
			},
			after: []kitex.Node{
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: false}),
				tui.Span(tui.SpanProps{Key: "other", ID: "other"}, kitex.Text("other")),
			},
			wantDOM: []string{
				"span:mode-span:auto",
				"span:other:other",
			},
		},
		{
			name: "Case5_KeyedMiddleMove_BoxToSpan",
			before: []kitex.Node{
				tui.Span(tui.SpanProps{Key: "a", ID: "a"}, kitex.Text("A")),
				tui.Span(tui.SpanProps{Key: "b", ID: "b"}, kitex.Text("B")),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: true}),
				tui.Span(tui.SpanProps{Key: "c", ID: "c"}, kitex.Text("C")),
			},
			after: []kitex.Node{
				tui.Span(tui.SpanProps{Key: "a", ID: "a"}, kitex.Text("A")),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: false}),
				tui.Span(tui.SpanProps{Key: "b", ID: "b"}, kitex.Text("B")),
				tui.Span(tui.SpanProps{Key: "c", ID: "c"}, kitex.Text("C")),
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
				tui.Span(tui.SpanProps{Key: "other", ID: "other"}, kitex.Text("other")),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: true}),
			},
			after: []kitex.Node{
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", Hide: true}),
				tui.Span(tui.SpanProps{Key: "other", ID: "other"}, kitex.Text("other")),
			},
			wantDOM: []string{
				"span:other:other",
			},
		},
		{
			name: "MovedComponent_BoxToFragment",
			before: []kitex.Node{
				tui.Span(tui.SpanProps{Key: "other", ID: "other"}, kitex.Text("other")),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: true}),
			},
			after: []kitex.Node{
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", Multi: true}),
				tui.Span(tui.SpanProps{Key: "other", ID: "other"}, kitex.Text("other")),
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
				tui.Span(tui.SpanProps{Key: "a", ID: "a"}, kitex.Text("A")),
				kitex.Empty(),
				ModeSegment.Props(modeProps{Key: "mode", ID: "mode", Label: "auto", WithSep: true}),
			},
			after: []kitex.Node{
				kitex.Empty(),
				tui.Span(tui.SpanProps{Key: "a", ID: "a"}, kitex.Text("A")),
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
				doc := dom.NewDocument()
				container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)
				doc.AppendChild(container)
				defer tui.Unmount(container)

				wrap := func(children []kitex.Node) kitex.Node {
					if flatMode {
						return tui.Box(tui.BoxProps{ID: "row"}, ctx.Provider("dark", children...))
					}
					return tui.Box(tui.BoxProps{ID: "row"}, children...)
				}

				tui.Render(wrap(tc.before), container)
				rowEl := container.FirstChild().(dom.Element)
				oldBox := doc.GetElementByID("mode-box")
				if oldBox == nil {
					t.Fatalf("expected mode-box to be mounted in initial state")
				}

				tui.Render(wrap(tc.after), container)

				got := collectElementSummary(rowEl)
				if !slices.Equal(got, tc.wantDOM) {
					t.Fatalf("DOM children mismatch:\n got: %v\nwant: %v", got, tc.wantDOM)
				}
				if oldBox.Parent() != nil || oldBox.IsConnected() {
					t.Errorf("expected replaced mode-box DOM node to remain detached, got parent=%v connected=%v", oldBox.Parent(), oldBox.IsConnected())
				}
				if doc.GetElementByID("mode-box") != nil {
					t.Errorf("expected mode-box ID to be unregistered from document")
				}
			})
		}
	}
}

func TestReconciler_CustomElementSetStyleAndSetHidden(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{ID: "container"}), doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer tui.Unmount(container)

	tui.Render(tui.Box(tui.BoxProps{
		ID:     "b",
		Style:  style.S().Padding(2),
		Hidden: true,
	}), container)

	el := doc.GetElementByID("b").(element.Element)
	if !el.IsHidden() || el.RawStyle().PaddingOpt().Value() != style.Edges(2) {
		t.Fatalf("unexpected initial style/hidden: hidden=%v padding=%v", el.IsHidden(), el.RawStyle().PaddingOpt())
	}

	tui.Render(tui.Box(tui.BoxProps{
		ID:     "b",
		Style:  style.S().Padding(4),
		Hidden: false,
	}), container)

	if el.IsHidden() || el.RawStyle().PaddingOpt().Value() != style.Edges(4) {
		t.Fatalf("unexpected updated style/hidden: hidden=%v padding=%v", el.IsHidden(), el.RawStyle().PaddingOpt())
	}
}
