package kitex_test

import (
	"reflect"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

func TestComplexityTextNode(t *testing.T) {
	n := kitex.Text("hello")
	if got := kitex.InspectComplexityOf(n); got != 1 {
		t.Errorf("textNode.complexity() = %d, want 1", got)
	}
}

// TestComplexityElementNodeLeaf verifies that a leaf element has score 1.
func TestComplexityElementNodeLeaf(t *testing.T) {
	n := kitextest.Group(kitextest.Props{})
	ni := n
	if got := kitex.InspectComplexityOf(ni); got != 1 {
		t.Errorf("leaf Box complexity = %d, want 1", got)
	}
}

// TestComplexityElementNodeWithChildren verifies that parent accumulates children scores.
func TestComplexityElementNodeWithChildren(t *testing.T) {
	// Box(1) + Text(1) + Text(1) = 3
	n := kitextest.Group(kitextest.Props{}, kitex.Text("a"), kitex.Text("b"))
	ni := n
	if got := kitex.InspectComplexityOf(ni); got != 3 {
		t.Errorf("Box with 2 texts: complexity = %d, want 3", got)
	}
}

// TestComplexityNilChildrenIgnored verifies nil children contribute 0 to score.
func TestComplexityNilChildrenIgnored(t *testing.T) {
	// Box(1) + nil + Text(1) = 2
	n := kitextest.Group(kitextest.Props{}, nil, kitex.Text("x"))
	ni := n
	if got := kitex.InspectComplexityOf(ni); got != 2 {
		t.Errorf("Box with nil + text: complexity = %d, want 2", got)
	}
}

// TestComplexityDeepNesting verifies bottom-up accumulation for deeply nested trees.
func TestComplexityDeepNesting(t *testing.T) {
	// Box(1) + Box(1+Text(1)) + Box(1+Text(1)+Text(1)) = 1+2+3 = 6
	inner1 := kitextest.Group(kitextest.Props{}, kitex.Text("a"))                  // score=2
	inner2 := kitextest.Group(kitextest.Props{}, kitex.Text("b"), kitex.Text("c")) // score=3
	outer := kitextest.Group(kitextest.Props{}, inner1, inner2)                    // score=1+2+3=6
	ni := outer
	if got := kitex.InspectComplexityOf(ni); got != 6 {
		t.Errorf("nested Box complexity = %d, want 6", got)
	}
}

// TestComponentNodeComplexityAfterInstantiate verifies that ComponentNode.complexity()
// reflects the rendered subtree after Instantiate.
func TestComponentNodeComplexityAfterInstantiate(t *testing.T) {
	host := new(kitextest.MemoryHost)

	// Render 6 text nodes → complexity = Box(1) + 6*Text(1) = 7
	myComp := kitex.FC("richComp", func(props kitex.NoProps) kitex.Node {
		return kitextest.Group(kitextest.Props{},
			kitex.Text("1"), kitex.Text("2"), kitex.Text("3"),
			kitex.Text("4"), kitex.Text("5"), kitex.Text("6"),
		)
	})

	node := myComp()
	_ = kitex.Instantiate(host, node)

	comp := node.(*kitex.ComponentNode[struct{}])
	if comp.ComplexityScore() != 7 {
		t.Errorf("complexityScore = %d, want 7", comp.ComplexityScore())
	}
	if !comp.MemoEnabled() {
		t.Errorf("shouldMemo should be true when complexityScore=%d > threshold=%d",
			comp.ComplexityScore(), kitex.InspectMemoThreshold)
	}
}

// TestComponentNodeComplexityBelowThreshold verifies shouldMemo is false for small trees.
func TestComponentNodeComplexityBelowThreshold(t *testing.T) {
	host := new(kitextest.MemoryHost)

	myComp := kitex.FC("smallComp", func(props kitex.NoProps) kitex.Node {
		return kitextest.Group(kitextest.Props{}, kitex.Text("hi")) // score=2
	})

	node := myComp()
	_ = kitex.Instantiate(host, node)

	comp := node.(*kitex.ComponentNode[struct{}])
	if comp.ComplexityScore() != 2 {
		t.Errorf("complexityScore = %d, want 2", comp.ComplexityScore())
	}
	if comp.MemoEnabled() {
		t.Errorf("shouldMemo should be false when complexityScore=%d <= threshold=%d",
			comp.ComplexityScore(), kitex.InspectMemoThreshold)
	}
}

// TestDeepEqualPropsMaxDepth verifies that the function returns false when depth=0.
func TestDeepEqualPropsMaxDepth(t *testing.T) {
	type P struct{ V int }
	p := P{V: 1}
	if kitex.InspectDeepEqual(p, p, 0) {
		t.Errorf("kitex.InspectDeepEqual at maxDepth=0 should return false")
	}
}

// TestDeepEqualPropsMaxDepthNested verifies that deeply nested structs beyond the
// maxDepth limit return false conservatively.
func TestDeepEqualPropsMaxDepthNested(t *testing.T) {
	type Inner struct{ X int }
	type Mid struct{ I Inner }
	type Outer struct{ M Mid }

	a := Outer{M: Mid{I: Inner{X: 42}}}
	b := Outer{M: Mid{I: Inner{X: 42}}}

	// maxDepth=1: descends into Outer but cannot fully compare Inner → false.
	if kitex.InspectDeepEqual(a, b, 1) {
		t.Errorf("kitex.InspectDeepEqual with maxDepth=1 should return false for deeply nested equal structs")
	}
	// maxDepth=3: can fully compare → true.
	if !kitex.InspectDeepEqual(a, b, 3) {
		t.Errorf("kitex.InspectDeepEqual with maxDepth=3 should return true for equal nested structs")
	}
}

// TestDeepEqualPropsSimpleEqual verifies basic scalar equality.
func TestDeepEqualPropsSimpleEqual(t *testing.T) {
	type P struct {
		A string
		B int
		C bool
	}
	p := P{A: "hello", B: 42, C: true}
	if !kitex.InspectDeepEqual(p, p, 3) {
		t.Errorf("identical scalar structs should be equal")
	}
}

// TestDeepEqualPropsSimpleNotEqual verifies basic scalar inequality.
func TestDeepEqualPropsSimpleNotEqual(t *testing.T) {
	type P struct{ V string }
	if kitex.InspectDeepEqual(P{V: "a"}, P{V: "b"}, 3) {
		t.Errorf("different scalar structs should not be equal")
	}
}

// TestDeepEqualPropsNilBothNil verifies nil == nil.
func TestDeepEqualPropsNilBothNil(t *testing.T) {
	if !kitex.InspectDeepEqual(nil, nil, 3) {
		t.Errorf("nil == nil should be true")
	}
}

// TestDeepEqualPropsOneNil verifies nil != non-nil.
func TestDeepEqualPropsOneNil(t *testing.T) {
	if kitex.InspectDeepEqual(nil, struct{}{}, 3) {
		t.Errorf("nil should not equal non-nil")
	}
}

// TestDeepEqualPropsFuncField verifies that func fields are compared by pointer.
func TestDeepEqualPropsFuncField(t *testing.T) {
	fn := func() {}
	type P struct{ Fn func() }
	// Same function pointer → equal.
	if !kitex.InspectDeepEqual(P{Fn: fn}, P{Fn: fn}, 3) {
		t.Errorf("same func pointer should be equal")
	}
	// Different function pointers → not equal.
	fn2 := func() {}
	if kitex.InspectDeepEqual(P{Fn: fn}, P{Fn: fn2}, 3) {
		t.Errorf("different func pointers should not be equal")
	}
	// Nil func == nil func → equal.
	if !kitex.InspectDeepEqual(P{Fn: nil}, P{Fn: nil}, 3) {
		t.Errorf("both nil funcs should be equal")
	}
}

// TestDeepEqualPropsSlice verifies slice comparison.
func TestDeepEqualPropsSlice(t *testing.T) {
	type P struct{ Items []int }
	if !kitex.InspectDeepEqual(P{Items: []int{1, 2, 3}}, P{Items: []int{1, 2, 3}}, 3) {
		t.Errorf("equal int slices should be equal")
	}
	if kitex.InspectDeepEqual(P{Items: []int{1, 2}}, P{Items: []int{1, 3}}, 3) {
		t.Errorf("different int slices should not be equal")
	}
	if kitex.InspectDeepEqual(P{Items: nil}, P{Items: []int{}}, 3) {
		t.Errorf("nil slice != empty slice")
	}
}

// TestDeepEqualPropsUsesValueEquality verifies that equalValue comparison works correctly.
func TestDeepEqualPropsUsesValueEquality(t *testing.T) {
	type P struct{ Style equalValue }

	// 1. Empty styles are equal
	if !kitex.InspectDeepEqual(P{Style: equalValue{}}, P{Style: equalValue{}}, 3) {
		t.Errorf("empty styles should be equal")
	}

	// 2. Different foreground colors are not equal
	s1 := equalValue{}.withValue(1)
	s2 := equalValue{}.withValue(2)
	if kitex.InspectDeepEqual(P{Style: s1}, P{Style: s2}, 3) {
		t.Errorf("styles with different foreground colors should not be equal")
	}

	// 3. Same foreground colors are equal
	s3 := equalValue{}.withValue(1)
	if !kitex.InspectDeepEqual(P{Style: s1}, P{Style: s3}, 3) {
		t.Errorf("styles with same foreground colors should be equal")
	}
}

type customEquatableProps struct {
	Value int
	Name  string
}

func (p customEquatableProps) Equal(other any) bool {
	o, ok := other.(customEquatableProps)
	return ok && p.Value == o.Value && p.Name == o.Name
}

func TestDeepEqualPropsEquatable(t *testing.T) {
	p1 := customEquatableProps{Value: 10, Name: "A"}
	p2 := customEquatableProps{Value: 10, Name: "A"}
	p3 := customEquatableProps{Value: 20, Name: "A"}
	p4 := customEquatableProps{Value: 10, Name: "B"}

	if !kitex.InspectDeepEqual(p1, p2, 3) {
		t.Errorf("expected p1 and p2 to be equal")
	}
	if kitex.InspectDeepEqual(p1, p3, 3) {
		t.Errorf("expected p1 and p3 to not be equal")
	}
	if kitex.InspectDeepEqual(p1, p4, 3) {
		t.Errorf("expected p1 and p4 to not be equal")
	}
}

func TestDeepEqualPropsPrivateState(t *testing.T) {
	type props struct{ state int }
	if kitex.InspectDeepEqual(props{1}, props{2}, 1) {
		t.Fatal("different private state compared equal")
	}
}

// TestMemoSkipsRenderOnEqualProps verifies that Update() skips RenderFn when
// shouldMemo is true and props are equal.
func TestMemoSkipsRenderOnEqualProps(t *testing.T) {
	host := new(kitextest.MemoryHost)
	renderCount := 0

	type RichProps struct {
		Title string
	}

	myComp := kitex.FC("RichComp", func(props RichProps) kitex.Node {
		renderCount++
		// Build a subtree with score > 5 so shouldMemo activates.
		return kitextest.Group(kitextest.Props{},
			kitex.Text("1"), kitex.Text("2"), kitex.Text("3"),
			kitex.Text("4"), kitex.Text("5"), kitex.Text("6"),
		)
	})

	// Initial render (renderCount = 1)
	node1 := myComp.Props(RichProps{Title: "hello"})
	realNode := kitex.Instantiate(host, node1)
	if renderCount != 1 {
		t.Fatalf("expected renderCount=1 after Instantiate, got %d", renderCount)
	}

	comp1 := node1.(*kitex.ComponentNode[RichProps])
	if !comp1.MemoEnabled() {
		t.Fatalf("shouldMemo should be true (score=%d)", comp1.ComplexityScore())
	}

	oldRendered := comp1.Rendered()

	// Update with identical props → memoization should kick in, no RenderFn call.
	node2 := myComp.Props(RichProps{Title: "hello"})
	kitex.Update(node2, realNode, node1)
	if renderCount != 1 {
		t.Errorf("expected renderCount=1 after memo hit, got %d (RenderFn was called unexpectedly)", renderCount)
	}

	comp2 := node2.(*kitex.ComponentNode[RichProps])
	if comp2.Rendered() != oldRendered {
		t.Errorf("memoized component should reuse the old rendered node")
	}

	// Update with changed props → RenderFn must be called.
	node3 := myComp.Props(RichProps{Title: "world"})
	kitex.Update(node3, realNode, node2)
	if renderCount != 2 {
		t.Errorf("expected renderCount=2 after prop change, got %d", renderCount)
	}
}

// TestMemoDoesNotActivateForSmallTree verifies that small trees always re-render.
func TestMemoDoesNotActivateForSmallTree(t *testing.T) {
	host := new(kitextest.MemoryHost)
	renderCount := 0

	type P struct{ V string }

	myComp := kitex.FC("SmallComp", func(props P) kitex.Node {
		renderCount++
		return kitex.Text(props.V) // score=1, below threshold
	})

	node1 := myComp.Props(P{V: "a"})
	realNode := kitex.Instantiate(host, node1)

	comp := node1.(*kitex.ComponentNode[P])
	if comp.MemoEnabled() {
		t.Fatalf("shouldMemo should be false for small trees (score=%d)", comp.ComplexityScore())
	}

	node2 := myComp.Props(P{V: "a"}) // identical props but small tree
	kitex.Update(node2, realNode, node1)
	if renderCount != 2 {
		t.Errorf("small tree should always re-render, expected renderCount=2, got %d", renderCount)
	}
}

// TestUseMemoNilDepsSliceLength verifies nil and empty slices are not equal (length differs).
func TestUseMemoNilVsEmptyDeps(t *testing.T) {
	// nil and []any{} have different lengths (0 == 0), so they are equal by kitex.InspectDepsEqual.
	if !kitex.InspectDepsEqual(nil, []any{}) {
		t.Errorf("nil and empty slice should be equal by kitex.InspectDepsEqual (both length 0)")
	}
}

// BenchmarkMemoizedUpdateIdenticalProps measures the cost of Update() when
// memoization fires — i.e., shouldMemo=true and props are deeply equal.
// In this path the RenderFn is skipped entirely; only a kitex.InspectDeepEqual reflection
// walk is performed.
//
// Performance delta vs BenchmarkMemoizedUpdateChangedProps (below) documents the
// savings that automatic memoization delivers on complex subtrees.
func BenchmarkMemoizedUpdateIdenticalProps(b *testing.B) {
	host := new(kitextest.MemoryHost)

	type RichProps struct{ Label string }

	myComp := kitex.FC("RichComp", func(props RichProps) kitex.Node {
		return kitextest.Group(kitextest.Props{}, kitex.Text(props.Label), kitex.Text("2"), kitex.Text("3"), kitex.Text("4"), kitex.Text("5"), kitex.Text("6"))
	})

	node1 := myComp.Props(RichProps{Label: "hello"})
	realNode := kitex.Instantiate(host, node1)

	// Confirm memoization is active.
	comp := node1.(*kitex.ComponentNode[RichProps])
	if !comp.MemoEnabled() {
		b.Fatalf("shouldMemo must be true for this benchmark (score=%d)", comp.ComplexityScore())
	}

	for b.Loop() {
		node2 := myComp.Props(RichProps{Label: "hello"}) // identical props
		kitex.Update(node2, realNode, node1)
		node1 = node2
	}
}

func TestTextf(t *testing.T) {
	kitex.EnableDevMode = true
	defer func() { kitex.EnableDevMode = false }()

	n := kitex.Textf("count=%d name=%s", 42, "kite")
	if n.Props() != "count=42 name=kite" {
		t.Fatalf("Textf Props() = %q, want %q", n.Props(), "count=42 name=kite")
	}
	{
		st := n
		declFile, declLine, _, _ := kitex.InspectSourceOf(st)
		if declFile == "" || declLine == 0 {
			t.Errorf("expected Textf DevMode source tracking to populate declFile/declLine")
		}
	}
}

func TestIsSafelyComparable_AndMemoSafety(t *testing.T) {
	type SafeNested struct {
		A int
		B [2]string
	}
	type SafeProps struct {
		N SafeNested
		S string
	}
	type InterfaceFieldProps struct {
		Data any
	}
	type NestedInterfaceProps struct {
		Inner struct {
			Items [1]any
		}
	}
	type StyleFieldProps struct {
		Style equalValue
	}
	type NonComparableProps struct {
		Items []int
	}

	if !kitex.InspectComparable(reflect.TypeFor[kitex.NoProps]()) {
		t.Error("expected NoProps to be safely comparable")
	}
	if !kitex.InspectComparable(reflect.TypeFor[SafeProps]()) {
		t.Error("expected SafeProps to be safely comparable")
	}
	if kitex.InspectComparable(reflect.TypeFor[InterfaceFieldProps]()) {
		t.Error("expected struct with interface field NOT to be safely comparable")
	}
	if kitex.InspectComparable(reflect.TypeFor[NestedInterfaceProps]()) {
		t.Error("expected struct with nested array of interface NOT to be safely comparable")
	}
	if kitex.InspectComparable(reflect.TypeFor[StyleFieldProps]()) {
		t.Error("expected struct with equalValue field NOT to be safely comparable")
	}
	if kitex.InspectComparable(reflect.TypeFor[NonComparableProps]()) {
		t.Error("expected struct with slice field NOT to be safely comparable")
	}
	if kitex.InspectComparable(reflect.TypeFor[customEquatableProps]()) {
		t.Error("expected EquatableProps implementor NOT to bypass Equal()")
	}

	// Verify an interface holding an uncomparable slice never panics during memoized Update.
	root := kitextest.NewImmediateRoot()
	comp := kitex.FC("IfaceMemo", func(p InterfaceFieldProps) kitex.Node {
		return kitextest.Group(kitextest.Props{},
			kitex.Text("1"), kitex.Text("2"), kitex.Text("3"),
			kitex.Text("4"), kitex.Text("5"), kitex.Text("6"),
		)
	})

	root.Render(comp.Props(InterfaceFieldProps{Data: []int{1, 2}}))
	root.Render(comp.Props(InterfaceFieldProps{Data: []int{1, 2}}))
}

//go:noinline
func registerEphemeralComponent(t *testing.T) uintptr {
	t.Helper()
	local := kitex.FC("Ephemeral", func(_ kitex.NoProps) kitex.Node {
		return kitex.Text("tmp")
	})
	regKey := *(*uintptr)(unsafe.Pointer(&local))
	if _, ok := kitex.InspectComponents.Load(regKey); !ok {
		t.Fatalf("expected componentRegistry to contain key %#x while local is live", regKey)
	}
	runtime.KeepAlive(local)
	return regKey
}

func TestComponentRegistry_GCCleanup(t *testing.T) {
	regKey := registerEphemeralComponent(t)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		runtime.GC()
		runtime.Gosched()
		if _, ok := kitex.InspectComponents.Load(regKey); !ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("expected componentRegistry entry %#x to be cleaned up after GC", regKey)
}

type equalValue struct{ value int }

func (v equalValue) withValue(i int) equalValue { v.value = i; return v }
func (v equalValue) EqualValue(other any) bool  { w, ok := other.(equalValue); return ok && v == w }
