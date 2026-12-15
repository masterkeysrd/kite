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

// BenchmarkComponentHooks measures the performance of rendering a component that uses UseState hooks.
func BenchmarkComponentHooks(b *testing.B) {
	host := new(kitextest.MemoryHost)

	myCounter := kitex.FC("Counter", func(props kitex.NoProps) kitex.Node {
		getVal1, setVal1 := kitex.UseState(0)
		getVal2, setVal2 := kitex.UseState("hello")

		if getVal1() == 0 {
			setVal1(1)
		}
		if getVal2() == "hello" {
			setVal2("world")
		}

		return testBox()
	})

	for b.Loop() {
		compNode := myCounter()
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

// buildRichTree creates a component that renders a deeply nested tree with score > 5.
// This simulates a realistic "complex" component that would benefit from memoization.

func buildRichTree(label string) kitex.Node {
	return testBox(testSpan(testProps{}, kitex.Text(label)),
		testBox(kitex.Text("row1-col1"), kitex.Text("row1-col2")),
		testBox(kitex.Text("row2-col1"), kitex.Text("row2-col2")),
	)
}

// BenchmarkMemoizedUpdateChangedProps measures the cost of Update() when props
// differ and the RenderFn must execute. This is the baseline (no memo saving).
func BenchmarkMemoizedUpdateChangedProps(b *testing.B) {
	host := new(kitextest.MemoryHost)

	type RichProps struct{ Label string }

	myComp := kitex.FC("RichComp", func(props RichProps) kitex.Node {
		return buildRichTree(props.Label)
	})

	node1 := myComp.Props(RichProps{Label: "hello"})
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	root.Render(node1)
	host.Flush()

	for i := 0; b.Loop(); i++ {
		// Alternate labels so props always differ, defeating the memo.
		label := "hello"
		if i%2 == 0 {
			label = "world"
		}
		node2 := myComp.Props(RichProps{Label: label})
		root.Render(node2)
		host.Flush()
	}
}

func TestDevToolsSourceLines_FC_And_FCC(t *testing.T) {
	kitex.EnableDevMode = true
	defer func() { kitex.EnableDevMode = false }()

	type P struct{ V string }
	_, _, expectedFCDeclLine, _ := runtime.Caller(0)
	Comp := kitex.FC("LineComp", func(p P) kitex.Node {
		return kitex.Text(p.V)
	})
	_, _, expectedFCCDeclLine, _ := runtime.Caller(0)
	Cont := kitex.FCC("LineCont", func(p P, children ...kitex.Node) kitex.Node {
		return boxWith(testProps{ID: p.V}, children...)
	})

	_, _, expectedCompCallLine, _ := runtime.Caller(0)
	n1 := Comp()
	_, _, expectedCompPropsLine, _ := runtime.Caller(0)
	n2 := Comp.Props(P{V: "hi"})
	_, _, expectedContCallLine, _ := runtime.Caller(0)
	n3 := Cont(kitex.Text("c1"))
	_, _, expectedContPropsLine, _ := runtime.Caller(0)
	n4 := Cont.Props(P{V: "id"}, kitex.Text("c2"))

	cases := []struct {
		name          string
		node          kitex.Node
		checkDeclLine bool
		declLine      int
		instLine      int
	}{
		{"Comp()", n1, true, expectedFCDeclLine + 1, expectedCompCallLine + 1},
		{"Comp.Props()", n2, true, expectedFCDeclLine + 1, expectedCompPropsLine + 1},
		{"Cont()", n3, true, expectedFCCDeclLine + 1, expectedContCallLine + 1},
		{"Cont.Props()", n4, true, expectedFCCDeclLine + 1, expectedContPropsLine + 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := tc.node
			declFile, declLine, instFile, instLine := kitex.SourceOf(st)
			if declFile == "" || instFile == "" {
				t.Fatalf("expected non-empty files, got decl=%q inst=%q", declFile, instFile)
			}
			if tc.checkDeclLine && declLine != tc.declLine {
				t.Errorf("declLine = %d, want %d", declLine, tc.declLine)
			}
			if instLine != tc.instLine {
				t.Errorf("instLine = %d, want %d", instLine, tc.instLine)
			}
		})
	}
}

func TestZeroReflectionKeyExtraction(t *testing.T) {
	type ElementProps struct{ Key string }
	t.Run("Direct Key field", func(t *testing.T) {
		type P struct {
			Pad int
			Key string
		}
		comp := kitex.FC("DirectKey", func(p P) kitex.Node { return kitex.Text(p.Key) })
		if got := comp.Props(P{Pad: 1, Key: "k-direct"}).Key(); got != "k-direct" {
			t.Fatalf("Key() = %q, want %q", got, "k-direct")
		}
	})

	t.Run("Embedded ElementProps Key", func(t *testing.T) {
		type P struct {
			Pad int
			ElementProps
		}
		comp := kitex.FC("EmbeddedKey", func(p P) kitex.Node { return kitex.Text(p.Key) })
		if got := comp.Props(P{Pad: 1, ElementProps: ElementProps{Key: "k-embed"}}).Key(); got != "k-embed" {
			t.Fatalf("Key() = %q, want %q", got, "k-embed")
		}
	})

	t.Run("Nested ElementProps field", func(t *testing.T) {
		type P struct {
			Pad          int
			ElementProps ElementProps
		}
		comp := kitex.FC("NestedKey", func(p P) kitex.Node { return kitex.Text(p.ElementProps.Key) })
		if got := comp.Props(P{Pad: 1, ElementProps: ElementProps{Key: "k-nested"}}).Key(); got != "k-nested" {
			t.Fatalf("Key() = %q, want %q", got, "k-nested")
		}
	})

	t.Run("Pointer struct props", func(t *testing.T) {
		type P struct {
			Key string
		}
		comp := kitex.FC("PtrKey", func(p *P) kitex.Node { return testBox() })
		if got := comp.Props(nil).Key(); got != "" {
			t.Fatalf("nil ptr Key() = %q, want empty", got)
		}
		if got := comp.Props(&P{Key: "k-ptr"}).Key(); got != "k-ptr" {
			t.Fatalf("ptr Key() = %q, want %q", got, "k-ptr")
		}
	})

	t.Run("No Key field", func(t *testing.T) {
		comp := kitex.FC("NoKey", func(_ kitex.NoProps) kitex.Node { return testBox() })
		if got := comp().Key(); got != "" {
			t.Fatalf("NoProps Key() = %q, want empty", got)
		}
	})
}

func BenchmarkFC_NoProps(b *testing.B) {
	kitex.EnableDevMode = false
	comp := kitex.FC("NoPropsComp", func(_ kitex.NoProps) kitex.Node {
		return boxWith(testProps{ID: "box"}, kitex.Text("ok"))
	})

	b.ReportAllocs()
	for b.Loop() {
		_ = comp()
	}
}

func BenchmarkFC_WithProps(b *testing.B) {
	kitex.EnableDevMode = false
	type BenchProps struct {
		Key   string
		Label string
	}
	comp := kitex.FC("PropsComp", func(p BenchProps) kitex.Node {
		return boxWith(testProps{ID: p.Label}, kitex.Text(p.Label))
	})

	p := BenchProps{Key: "k1", Label: "hello"}
	b.ReportAllocs()
	for b.Loop() {
		_ = comp.Props(p)
	}
}

func BenchmarkFCC_WithPropsAndChildren(b *testing.B) {
	kitex.EnableDevMode = false
	type BenchProps struct {
		Key   string
		Title string
	}
	comp := kitex.FCC("ContainerComp", func(p BenchProps, children ...kitex.Node) kitex.Node {
		return boxWith(testProps{ID: p.Title}, children...)
	})

	p := BenchProps{Key: "k1", Title: "title"}
	c1 := kitex.Text("one")
	c2 := kitex.Text("two")
	b.ReportAllocs()
	for b.Loop() {
		_ = comp.Props(p, c1, c2)
	}
}

func sameFunction[F ~func(T), T any](a, b F) bool {
	return *(*unsafe.Pointer)(unsafe.Pointer(&a)) == *(*unsafe.Pointer)(unsafe.Pointer(&b))
}

func TestComplexityTextNode(t *testing.T) {
	n := kitex.Text("hello")
	if got := kitex.InspectComplexityOf(n); got != 1 {
		t.Errorf("textNode.complexity() = %d, want 1", got)
	}
}

// TestComplexityElementNodeLeaf verifies that a leaf element has score 1.
func TestComplexityElementNodeLeaf(t *testing.T) {
	n := testBox()
	ni := n
	if got := kitex.InspectComplexityOf(ni); got != 1 {
		t.Errorf("leaf Box complexity = %d, want 1", got)
	}
}

// TestComplexityElementNodeWithChildren verifies that parent accumulates children scores.
func TestComplexityElementNodeWithChildren(t *testing.T) {
	// Box(1) + Text(1) + Text(1) = 3
	n := testBox(kitex.Text("a"), kitex.Text("b"))
	ni := n
	if got := kitex.InspectComplexityOf(ni); got != 3 {
		t.Errorf("Box with 2 texts: complexity = %d, want 3", got)
	}
}

// TestComplexityNilChildrenIgnored verifies nil children contribute 0 to score.
func TestComplexityNilChildrenIgnored(t *testing.T) {
	// Box(1) + nil + Text(1) = 2
	n := testBox(nil, kitex.Text("x"))
	ni := n
	if got := kitex.InspectComplexityOf(ni); got != 2 {
		t.Errorf("Box with nil + text: complexity = %d, want 2", got)
	}
}

// TestComplexityDeepNesting verifies bottom-up accumulation for deeply nested trees.
func TestComplexityDeepNesting(t *testing.T) {
	// Box(1) + Box(1+Text(1)) + Box(1+Text(1)+Text(1)) = 1+2+3 = 6
	inner1 := testBox(kitex.Text("a"))                  // score=2
	inner2 := testBox(kitex.Text("b"), kitex.Text("c")) // score=3
	outer := testBox(inner1, inner2)                    // score=1+2+3=6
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
		return testBox(
			kitex.Text("1"), kitex.Text("2"), kitex.Text("3"),
			kitex.Text("4"), kitex.Text("5"), kitex.Text("6"),
		)
	})

	node := myComp()
	comp := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer comp.Unmount()
	comp.Render(node)
	host.Flush()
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
		return testBox(kitex.Text("hi")) // score=2
	})

	node := myComp()
	comp := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer comp.Unmount()
	comp.Render(node)
	host.Flush()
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
		return testBox(
			kitex.Text("1"), kitex.Text("2"), kitex.Text("3"),
			kitex.Text("4"), kitex.Text("5"), kitex.Text("6"),
		)
	})

	// Initial render (renderCount = 1)
	node1 := myComp.Props(RichProps{Title: "hello"})
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	root.Render(node1)
	host.Flush()
	if renderCount != 1 {
		t.Fatalf("expected renderCount=1 after Instantiate, got %d", renderCount)
	}

	comp1 := root
	if !comp1.MemoEnabled() {
		t.Fatalf("shouldMemo should be true (score=%d)", comp1.ComplexityScore())
	}

	oldRendered := root.InspectOutput()
	if oldRendered == nil {
		t.Fatal("expected mounted component output")
	}

	// Update with identical props → memoization should kick in, no RenderFn call.
	node2 := myComp.Props(RichProps{Title: "hello"})
	renderAndFlush(root, host, node2)
	if renderCount != 1 {
		t.Errorf("expected renderCount=1 after memo hit, got %d (RenderFn was called unexpectedly)", renderCount)
	}

	if root.InspectOutput() != oldRendered {
		t.Errorf("memoized component should reuse the old rendered node")
	}

	// Update with changed props → RenderFn must be called.
	node3 := myComp.Props(RichProps{Title: "world"})
	renderAndFlush(root, host, node3)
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
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	root.Render(node1)
	host.Flush()

	comp := root
	if comp.MemoEnabled() {
		t.Fatalf("shouldMemo should be false for small trees (score=%d)", comp.ComplexityScore())
	}

	node2 := myComp.Props(P{V: "a"}) // identical props but small tree
	renderAndFlush(root, host, node2)
	if renderCount != 2 {
		t.Errorf("small tree should always re-render, expected renderCount=2, got %d", renderCount)
	}
}

// TestUseMemoNilDepsSliceLength verifies nil and empty slices are not equal (length differs).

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
		return testBox(kitex.Text(props.Label), kitex.Text("2"), kitex.Text("3"), kitex.Text("4"), kitex.Text("5"), kitex.Text("6"))
	})

	node1 := myComp.Props(RichProps{Label: "hello"})
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	root.Render(node1)
	host.Flush()

	// Confirm memoization is active.
	comp := root
	if !comp.MemoEnabled() {
		b.Fatalf("shouldMemo must be true for this benchmark (score=%d)", comp.ComplexityScore())
	}

	for b.Loop() {
		node2 := myComp.Props(RichProps{Label: "hello"}) // identical props
		root.Render(node2)
		host.Flush()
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
		return testBox(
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

func TestSimpleComponents(t *testing.T) {

	t.Run("FC with NoProps", func(t *testing.T) {
		simple := kitex.FC("Simple", func(_ kitex.NoProps) kitex.Node {
			return boxWith(testProps{ID: "simple-box"})
		})
		node := simple()
		realNode := kitextest.Render(t, node).Container.Children[0]
		if realNode.ID() != "simple-box" {
			t.Errorf("expected ID simple-box, got %s", realNode.ID())
		}
	})

	t.Run("FCC with NoProps", func(t *testing.T) {
		simpleWithChildren := kitex.FCC("SimpleChildren", func(_ kitex.NoProps, children ...kitex.Node) kitex.Node {
			return boxWith(testProps{ID: "container"}, children...)
		})
		child := kitex.Text("hello")
		nodeWithChildren := simpleWithChildren(child)
		realContainer := kitextest.Render(t, nodeWithChildren).Container.Children[0]
		if realContainer.ID() != "container" {
			t.Errorf("expected ID container, got %s", realContainer.ID())
		}
		if len(realContainer.Children) == 0 {
			t.Errorf("expected children, but found none")
		}
	})
}

func TestComponentAndContainerAPI(t *testing.T) {

	t.Run("Component zero-props and explicit props", func(t *testing.T) {
		type LabelProps struct {
			Text string
		}
		Label := kitex.FC("Label", func(p LabelProps) kitex.Node {
			if p.Text == "" {
				return kitex.Text("default")
			}
			return kitex.Text(p.Text)
		})

		elZero := kitextest.Render(t, Label()).Container.Children[0]
		if elZero.Value != "default" {
			t.Fatalf("Label() = %q, want %q", elZero.Value, "default")
		}

		elExplicit := kitextest.Render(t, Label.Props(LabelProps{Text: "custom"})).Container.Children[0]
		if elExplicit.Value != "custom" {
			t.Fatalf("Label.Props(...) = %q, want %q", elExplicit.Value, "custom")
		}
	})

	t.Run("Container zero-props and explicit props", func(t *testing.T) {
		type PanelProps struct {
			ID string
		}
		Panel := kitex.FCC("Panel", func(p PanelProps, children ...kitex.Node) kitex.Node {
			id := p.ID
			if id == "" {
				id = "default-panel"
			}
			return boxWith(testProps{ID: id}, children...)
		})

		elZero := kitextest.Render(t, Panel(kitex.Text("a"), kitex.Text("b"))).Container.Children[0]
		if elZero.ID() != "default-panel" || len(elZero.Children) != 2 {
			t.Fatalf("Panel(...) got id=%q children=%d", elZero.ID(), len(elZero.Children))
		}

		elExplicit := kitextest.Render(t, Panel.Props(PanelProps{ID: "custom-panel"}, kitex.Text("x"))).Container.Children[0]
		if elExplicit.ID() != "custom-panel" || len(elExplicit.Children) != 1 {
			t.Fatalf("Panel.Props(...) got id=%q children=%d", elExplicit.ID(), len(elExplicit.Children))
		}
	})

	t.Run("Nil receiver guards", func(t *testing.T) {
		var nilComp kitex.Component[int]
		if n := nilComp.Props(42); n == nil || n.TagName() != "#empty" {
			t.Fatalf("nilComp.Props() = %v, want Empty()", n)
		}

		var nilCont kitex.Container[int]
		if n := nilCont.Props(42, kitex.Text("x")); n == nil || n.TagName() != "#empty" {
			t.Fatalf("nilCont.Props() = %v, want Empty()", n)
		}
	})
}

func TestFCC_PassedChildrenBypassMemoWhenPropsUnchanged(t *testing.T) {
	h := newTestRoot(t)

	type CardProps struct {
		Title string
	}

	renderCount := 0
	Card := kitex.FCC("Card", func(p CardProps, children ...kitex.Node) kitex.Node {
		renderCount++
		// Make subtree score > kitex.InspectMemoThreshold so shouldMemo activates.
		return boxWith(testProps{ID: "card"},
			kitex.Text(p.Title),
			kitex.Text("1"), kitex.Text("2"), kitex.Text("3"), kitex.Text("4"), kitex.Text("5"),
			boxWith(testProps{ID: "body"}, children...),
		)
	})

	h.Render(Card.Props(CardProps{Title: "Header"}, kitex.Text("first")))
	if renderCount != 1 {
		t.Fatalf("expected 1 initial render, got %d", renderCount)
	}
	body := findNode(h.container, "body")
	if body == nil || nodeText(body) != "first" {
		t.Fatalf("expected initial child text 'first'")
	}

	// Props are identical, but PassedChildren changed -> must NOT skip render!
	h.Render(Card.Props(CardProps{Title: "Header"}, kitex.Text("second")))
	if renderCount != 2 {
		t.Fatalf("expected renderCount=2 when PassedChildren exist and props unchanged, got %d", renderCount)
	}
	body = findNode(h.container, "body")
	if body == nil || nodeText(body) != "second" {
		t.Fatalf("expected updated child text 'second', got %q", nodeText(body))
	}
}

func TestBuildDevToolsSnapshot(t *testing.T) {

	kitex.EnableDevMode = true
	defer func() { kitex.EnableDevMode = false }()

	h := newTestRoot(t)

	type MyProps struct {
		Val string
	}

	MyComp := kitex.FC("MyComp", func(props MyProps) kitex.Node {
		state, _ := kitex.UseState(props.Val)
		return boxWith(testProps{ID: "child-box"}, kitex.Text(state()))
	})

	h.Render(MyComp.Props(MyProps{Val: "test-vdom"}))

	var roots []*kitex.VDOMSnapshot
	for _, snapshot := range kitex.BuildDevToolsSnapshot(nil) {
		if snapshot.Name == "MyComp" {
			roots = append(roots, snapshot)
		}
	}

	if len(roots) != 1 {
		t.Fatalf("expected 1 root, got %d", len(roots))
	}

	root := roots[0]
	if root.Name != "MyComp" {
		t.Errorf("expected root name MyComp, got %s", root.Name)
	}

	propsMap, ok := root.Props.(map[string]any)
	if !ok {
		t.Fatalf("expected props to be map[string]any, got %T", root.Props)
	}
	if propsMap["Val"] != "test-vdom" {
		t.Errorf("expected prop Val to be 'test-vdom', got %v", propsMap["Val"])
	}

	if len(root.State) != 1 {
		t.Errorf("expected 1 state hook, got %d", len(root.State))
	} else {
		stateVal := root.State[0]
		if stateVal != "test-vdom" {
			t.Errorf("expected state hook value to be 'test-vdom', got %v", stateVal)
		}
	}

	if len(root.Hooks) != 1 {
		t.Errorf("expected 1 typed hook, got %d", len(root.Hooks))
	} else if root.Hooks[0].Kind != "State" || root.Hooks[0].Index != 0 || root.Hooks[0].Value != "test-vdom" {
		t.Errorf("unexpected hook snapshot: %+v", root.Hooks[0])
	}

	if root.DeclFile == "" {
		t.Errorf("expected DeclFile to be populated")
	}
	if root.DeclLine == 0 {
		t.Errorf("expected DeclLine to be non-zero")
	}
	if root.InstFile == "" {
		t.Errorf("expected InstFile to be populated")
	}
	if root.InstLine == 0 {
		t.Errorf("expected InstLine to be non-zero")
	}

	if len(root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children))
	}

	child := root.Children[0]
	if child.Name != "box" {
		t.Errorf("expected child name box, got %s", child.Name)
	}
	if child.DomID != "child-box" {
		t.Errorf("expected child DomID child-box, got %s", child.DomID)
	}
}

func TestTextNodeFactory(t *testing.T) {
	// Test Text node factory
	textNode := kitex.Text("hello")
	if textNode.TagName() != "#text" {
		t.Errorf("expected tag name #text, got %s", textNode.TagName())
	}
	if textNode.Props().(string) != "hello" {
		t.Errorf("expected content hello, got %v", textNode.Props())
	}
	if len(textNode.Children()) != 0 {
		t.Errorf("expected 0 children for text node, got %d", len(textNode.Children()))
	}

}
