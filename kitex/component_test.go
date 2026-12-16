package kitex_test

import (
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

type TestProps struct {
	Label string
}

type TestChildrenProps struct {
	Title string
}

func TestFCAndFCCConstruction(t *testing.T) {
	// Test FC
	myComp := kitex.FC("myComponent", func(props TestProps) kitex.Node {
		return boxWith(testProps{
			ID: props.Label,
		})
	})

	node := myComp.Props(TestProps{Label: "hello"})
	compNode, ok := node.(*kitex.ComponentNode[TestProps])
	if !ok {
		t.Fatalf("expected *ComponentNode[TestProps], got %T", node)
	}

	if compNode.TagName() != "myComponent" {
		t.Errorf("expected tag name myComponent, got %s", compNode.TagName())
	}
	if compNode.PropsVal.Label != "hello" {
		t.Errorf("expected Label hello, got %s", compNode.PropsVal.Label)
	}

	// Test FCC
	myCompWithChildren := kitex.FCC("myChildrenComponent", func(props TestChildrenProps, children ...kitex.Node) kitex.Node {
		return boxWith(testProps{
			ID: props.Title,
		}, children...)
	})

	child1 := kitex.Text("child1")
	child2 := kitex.Text("child2")
	nodeWithChildren := myCompWithChildren.Props(TestChildrenProps{Title: "layout"}, child1, child2)

	compNodeWithChildren, ok := nodeWithChildren.(*kitex.ComponentNode[TestChildrenProps])
	if !ok {
		t.Fatalf("expected *ComponentNode[TestChildrenProps], got %T", nodeWithChildren)
	}

	if compNodeWithChildren.PropsVal.Title != "layout" {
		t.Errorf("expected Title layout, got %s", compNodeWithChildren.PropsVal.Title)
	}
	children := compNodeWithChildren.PassedChildren
	if len(children) != 2 {
		t.Errorf("expected 2 passed children, got %d", len(children))
	}
	if children[0] != child1 || children[1] != child2 {
		t.Errorf("passed children do not match original children")
	}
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
