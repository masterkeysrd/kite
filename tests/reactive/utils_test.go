package reactive_test

import (
	"fmt"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
)

// --- Map ---

func TestMap_Basic(t *testing.T) {
	items := []string{"a", "b", "c"}
	node := kitex.Map(items, func(item string, i int) kitex.Node {
		return kitex.Text(fmt.Sprintf("%d:%s", i, item))
	})
	frag := node
	ok := frag.TagName() == "#fragment"
	if !ok {
		t.Fatalf("expected Fragment, got %T", node)
	}
	nodes := frag.Children()
	if len(nodes) != 3 {
		t.Fatalf("expected 3 nodes, got %d", len(nodes))
	}
	for j, n := range nodes {
		want := fmt.Sprintf("%d:%s", j, items[j])
		if n.Props().(string) != want {
			t.Errorf("nodes[%d]: want %q, got %q", j, want, n.Props().(string))
		}
	}
}

func TestMap_FiltersNil(t *testing.T) {
	items := []int{1, 2, 3, 4}
	node := kitex.Map(items, func(item int, _ int) kitex.Node {
		if item%2 == 0 {
			return nil // skip evens
		}
		return kitex.Text(fmt.Sprintf("%d", item))
	})
	frag := node
	ok := frag.TagName() == "#fragment"
	if !ok {
		t.Fatalf("expected Fragment, got %T", node)
	}
	nodes := frag.Children()
	if len(nodes) != 2 {
		t.Fatalf("expected 2 nodes (odd items only), got %d", len(nodes))
	}
}

func TestMap_EmptySlice(t *testing.T) {
	node := kitex.Map([]string{}, func(s string, _ int) kitex.Node { return kitex.Text(s) })
	frag := node
	ok := frag.TagName() == "#fragment"
	if !ok {
		t.Fatalf("expected Fragment, got %T", node)
	}
	nodes := frag.Children()
	if len(nodes) != 0 {
		t.Fatalf("expected empty slice, got %d nodes", len(nodes))
	}
}

func TestMap_IndexProvided(t *testing.T) {
	capturedIndices := make([]int, 0)
	kitex.Map([]string{"x", "y", "z"}, func(_ string, i int) kitex.Node {
		capturedIndices = append(capturedIndices, i)
		return kitex.Text("x")
	})
	for j, idx := range capturedIndices {
		if idx != j {
			t.Errorf("expected index %d, got %d", j, idx)
		}
	}
}

// --- Nodes ---

func TestNodes_MergesGroups(t *testing.T) {
	g1 := kitex.Fragment(kitex.Text("a"), kitex.Text("b"))
	g2 := kitex.Text("c")
	merged := kitex.Nodes(g1, g2)
	frag := merged
	ok := frag.TagName() == "#fragment"
	if !ok {
		t.Fatalf("expected Fragment, got %T", merged)
	}
	nodes := frag.Children()
	if len(nodes) != 3 {
		t.Fatalf("expected 3 nodes, got %d", len(nodes))
	}
}

func TestNodes_FiltersNil(t *testing.T) {
	g := kitex.Fragment(kitex.Text("a"), nil, kitex.Text("b"), nil)
	merged := kitex.Nodes(g)
	frag := merged
	ok := frag.TagName() == "#fragment"
	if !ok {
		t.Fatalf("expected Fragment, got %T", merged)
	}
	nodes := frag.Children()
	if len(nodes) != 2 {
		t.Fatalf("expected 2 non-nil nodes, got %d", len(nodes))
	}
}

func TestNodes_Empty(t *testing.T) {
	merged := kitex.Nodes()
	if merged == nil {
		t.Fatal("Nodes() should return non-nil Node")
	}
	frag := merged
	ok := frag.TagName() == "#fragment"
	if !ok {
		t.Fatalf("expected Fragment, got %T", merged)
	}
	nodes := frag.Children()
	if len(nodes) != 0 {
		t.Fatalf("expected 0 nodes, got %d", len(nodes))
	}
}

// --- If ---

func TestIf_True(t *testing.T) {
	n := kitex.If(true, func() kitex.Node { return kitex.Text("visible") })
	if n == nil {
		t.Fatal("If(true, fn) should return node")
	}
}

func TestIf_False(t *testing.T) {
	nFalse := kitex.If(false, func() kitex.Node { return kitex.Text("hidden") })
	if nFalse == nil || nFalse.TagName() != "#empty" {
		t.Errorf("If(false, fn) should return an emptyNode, got %v", nFalse)
	}
}

func TestIf_NilNodePassthrough(t *testing.T) {
	// Even if the returned node is nil, the function should still return it.
	n := kitex.If(true, func() kitex.Node { return nil })
	if n != nil {
		t.Fatal("If(true, returns nil) should return nil")
	}
}

// --- IfElse ---

func TestIfElse_True(t *testing.T) {
	n := kitex.IfElse(true, kitex.Text("then"), kitex.Text("else"))
	if n == nil || n.Props().(string) != "then" {
		t.Fatal("IfElse(true,...) should return then-node")
	}
}

func TestIfElse_False(t *testing.T) {
	n := kitex.IfElse(false, kitex.Text("then"), kitex.Text("else"))
	if n == nil || n.Props().(string) != "else" {
		t.Fatal("IfElse(false,...) should return else-node")
	}
}

// --- IfElseFn ---

func TestIfElseFn_LazyEvaluation(t *testing.T) {
	t.Run("true branch only invokes thenFn", func(t *testing.T) {
		thenCalls, elseCalls := 0, 0
		n := kitex.IfElseFn(true,
			func() kitex.Node { thenCalls++; return kitex.Text("then") },
			func() kitex.Node { elseCalls++; return kitex.Text("else") },
		)
		if thenCalls != 1 || elseCalls != 0 {
			t.Fatalf("expected thenCalls=1, elseCalls=0; got %d, %d", thenCalls, elseCalls)
		}
		if n == nil || n.Props().(string) != "then" {
			t.Fatalf("expected 'then' node, got %v", n)
		}
	})

	t.Run("false branch only invokes elseFn", func(t *testing.T) {
		thenCalls, elseCalls := 0, 0
		n := kitex.IfElseFn(false,
			func() kitex.Node { thenCalls++; return kitex.Text("then") },
			func() kitex.Node { elseCalls++; return kitex.Text("else") },
		)
		if thenCalls != 0 || elseCalls != 1 {
			t.Fatalf("expected thenCalls=0, elseCalls=1; got %d, %d", thenCalls, elseCalls)
		}
		if n == nil || n.Props().(string) != "else" {
			t.Fatalf("expected 'else' node, got %v", n)
		}
	})

	t.Run("nil closure or nil return yields Empty", func(t *testing.T) {
		if n := kitex.IfElseFn(true, nil, func() kitex.Node { return kitex.Text("x") }); n == nil || n.TagName() != "#empty" {
			t.Errorf("expected #empty for nil thenFn, got %v", n)
		}
		if n := kitex.IfElseFn(false, func() kitex.Node { return kitex.Text("x") }, nil); n == nil || n.TagName() != "#empty" {
			t.Errorf("expected #empty for nil elseFn, got %v", n)
		}
		if n := kitex.IfElseFn(true, func() kitex.Node { return nil }, nil); n == nil || n.TagName() != "#empty" {
			t.Errorf("expected #empty when closure returns nil, got %v", n)
		}
	})
}

// --- Fragment ---

func TestFragment_Basic(t *testing.T) {
	nodes := kitex.Fragment(kitex.Text("a"), kitex.Text("b"), kitex.Text("c")).Children()
	if len(nodes) != 3 {
		t.Fatalf("expected 3 nodes, got %d", len(nodes))
	}
}

func TestFragment_FiltersNil(t *testing.T) {
	nodes := kitex.Fragment(kitex.Text("a"), nil, kitex.Text("b")).Children()
	if len(nodes) != 3 {
		t.Fatalf("expected 3 nodes, got %d", len(nodes))
	}
}

func TestFragment_Empty(t *testing.T) {
	nodes := kitex.Fragment().Children()
	if len(nodes) != 0 {
		t.Fatalf("expected empty fragment, got %d", len(nodes))
	}
}

// --- Integration: Map + spread into Box ---

func TestMap_SpreadIntoBox(t *testing.T) {
	doc := dom.NewDocument()

	type Row struct {
		Key  string
		Text string
	}
	rows := []Row{
		{Key: "1", Text: "First"},
		{Key: "2", Text: "Second"},
		{Key: "3", Text: "Third"},
	}

	vdom := tui.Box(tui.BoxProps{},
		kitex.Map(rows, func(r Row, _ int) kitex.Node {
			return tui.Span(tui.SpanProps{Key: r.Key}, kitex.Text(r.Text))
		}),
	)

	real := tui.Instantiate(vdom, doc)[0].(dom.Element)
	count := 0
	for child := real.FirstChild(); child != nil; child = child.NextSibling() {
		count++
	}
	if count != 3 {
		t.Fatalf("expected 3 rendered children, got %d", count)
	}
}

func TestIf_SpreadIntoBox(t *testing.T) {
	doc := dom.NewDocument()

	render := func(show bool) dom.Element {
		vdom := tui.Box(tui.BoxProps{},
			kitex.Text("always"),
			kitex.If(show, func() kitex.Node { return kitex.Text("conditional") }),
		)
		return tui.Instantiate(vdom, doc)[0].(dom.Element)
	}

	// With show=true: 2 children
	el := render(true)
	count := 0
	for c := el.FirstChild(); c != nil; c = c.NextSibling() {
		count++
	}
	if count != 2 {
		t.Fatalf("show=true: expected 2 children, got %d", count)
	}
}
