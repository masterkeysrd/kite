package styler_test

import (
	"image/color"
	"runtime"
	"strconv"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
	termstyle "github.com/masterkeysrd/kite/term/style"
)

func computedString(t *testing.T, ro render.Object) *string {
	t.Helper()
	got, ok := ro.Computed().(*string)
	if !ok || got == nil {
		t.Fatalf("missing computed value: %v", ro.Computed())
	}
	return got
}

func TestResolver_InternsEqualSiblings(t *testing.T) {
	r := newColorResolver()
	doc := internaldom.NewDocument()
	parent := colorBox(doc, "blue")
	a, b := colorBox(doc, ""), colorBox(doc, "")
	parent.InsertChild(a, nil)
	parent.InsertChild(b, nil)
	r.ResolveTree(parent, nil, false)

	if computedString(t, a) != computedString(t, b) {
		t.Fatal("equal siblings must share one computed pointer")
	}
	if computedString(t, a) != computedString(t, parent) {
		t.Fatal("children equal to their parent must share its computed pointer")
	}
	if got := r.InternedCount(); got != 1 {
		t.Fatalf("InternedCount = %d, want 1", got)
	}

	shared := computedString(t, b)
	a.LogicalNode().(dom.Element).SetAttribute("color", "green")
	a.MarkDirty(render.DirtyStyle)
	r.ResolveTree(parent, nil, false)

	if got := computedString(t, a); *got != "green" || got == shared {
		t.Fatalf("changed sibling = %q (shared=%v), want a new green value", *got, got == shared)
	}
	if computedString(t, b) != shared || *shared != "blue" {
		t.Fatal("changing one sibling must leave the other untouched")
	}
}

func TestResolver_ParentChangeReresolvesChildren(t *testing.T) {
	resolved := 0
	r := styler.NewResolver(styler.Spec[string, string]{
		Inherit: func(parent *string) string { return *parent },
		ResolveNode: func(_ render.Object, node dom.Node, base string) string {
			resolved++
			if value, ok := node.(dom.Element).Attribute("color"); ok {
				return value
			}
			return base
		},
		ProjectLayout: func(*string) layout.Style { return layout.Style{} },
		AffectsLayout: func(_, _ *string) bool { return false },
		AffectsPaint:  func(old, next *string) bool { return *old != *next },
	})
	doc := internaldom.NewDocument()
	parent, child := colorBox(doc, "blue"), colorBox(doc, "")
	parent.InsertChild(child, nil)
	r.ResolveTree(parent, nil, false)
	childBefore := computedString(t, child)

	parent.MarkDirty(render.DirtyStyle)
	resolved = 0
	r.ResolveTree(parent, nil, false)
	if resolved != 1 || computedString(t, child) != childBefore {
		t.Fatalf("unchanged parent value re-resolved %d nodes, want only the parent", resolved)
	}

	parent.LogicalNode().(dom.Element).SetAttribute("color", "red")
	parent.MarkDirty(render.DirtyStyle)
	resolved = 0
	r.ResolveTree(parent, nil, false)
	if got := computedString(t, child); *got != "red" || resolved != 2 {
		t.Fatalf("child = %q after %d resolves, want red after 2", *got, resolved)
	}
}

func newSharedStyleTree(nodes, variants int) (*render.Box, []render.Object) {
	doc := internaldom.NewDocument()
	parent := render.NewBox(doc.CreateElement("parent", nil), nil)
	children := make([]render.Object, nodes)
	for i := range children {
		node := doc.CreateElement("box", nil)
		node.SetAttribute("variant", strconv.Itoa(i%variants))
		children[i] = render.NewBox(node, nil)
		parent.InsertChild(children[i], nil)
	}
	return parent, children
}

func newVariantResolver() *styler.Resolver[termstyle.Style, termstyle.Computed] {
	return styler.NewResolver(styler.Spec[termstyle.Style, termstyle.Computed]{
		Defaults: termstyle.DefaultStyle(),
		Root:     termstyle.DefaultStyle(),
		Inherit:  func(parent *termstyle.Computed) termstyle.Computed { return *parent },
		ResolveNode: func(
			_ render.Object,
			node dom.Node,
			base termstyle.Computed,
		) termstyle.Computed {
			if v, ok := node.(dom.Element).Attribute("variant"); ok {
				n, _ := strconv.Atoi(v)
				base.Foreground = color.RGBA{R: uint8(n), G: 7, B: 7, A: 255}
			}
			return base
		},
		ProjectLayout: func(*termstyle.Computed) layout.Style { return layout.Style{} },
		AffectsLayout: func(_, _ *termstyle.Computed) bool { return false },
		AffectsPaint:  func(old, next *termstyle.Computed) bool { return *old != *next },
	})
}

func TestResolver_SharedStylesHeapBudget(t *testing.T) {
	const (
		nodes    = 5000
		variants = 4
		budget   = 80 // bytes per node; ~15% above the measured value
	)
	parent, children := newSharedStyleTree(nodes, variants)
	r := newVariantResolver()
	before := retainedHeap()

	r.ResolveTree(parent, nil, false)
	perNode := (int64(retainedHeap()) - int64(before)) / nodes
	runtime.KeepAlive(parent)

	if got := r.InternedCount(); got != variants+1 {
		t.Fatalf("InternedCount = %d, want %d distinct values", got, variants+1)
	}
	distinct := make(map[any]struct{})
	for _, c := range children {
		distinct[c.Computed()] = struct{}{}
	}
	if len(distinct) != variants {
		t.Fatalf("nodes hold %d distinct computed pointers, want %d", len(distinct), variants)
	}
	t.Logf("resolver heap: %d bytes/node (budget %d)", perNode, budget)
	if perNode > budget {
		t.Errorf("resolver heap = %d bytes/node, exceeds budget %d", perNode, budget)
	}
}

func retainedHeap() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

func TestResolver_InternTableStaysBoundedUnderChurn(t *testing.T) {
	frame := 0
	r := styler.NewResolver(styler.Spec[int, int]{
		Inherit: func(parent *int) int { return *parent },
		ResolveNode: func(_ render.Object, node dom.Node, base int) int {
			if _, ok := node.(dom.Element).Attribute("animated"); ok {
				return frame
			}
			return base
		},
		ProjectLayout: func(*int) layout.Style { return layout.Style{} },
		AffectsLayout: func(_, _ *int) bool { return false },
		AffectsPaint:  func(old, next *int) bool { return *old != *next },
	})
	doc := internaldom.NewDocument()
	parent := render.NewBox(doc.CreateElement("parent", nil), nil)
	animatedNode := doc.CreateElement("animated", nil)
	animatedNode.SetAttribute("animated", "yes")
	animated := render.NewBox(animatedNode, nil)
	idle := render.NewBox(doc.CreateElement("idle", nil), nil)
	parent.InsertChild(animated, nil)
	parent.InsertChild(idle, nil)
	r.ResolveTree(parent, nil, false)
	idleValue := idle.Computed()

	for frame = 1; frame <= 1000; frame++ {
		animated.MarkDirty(render.DirtyStyle)
		r.ResolveTree(parent, nil, false)
		if got := r.InternedCount(); got > 200 {
			t.Fatalf("frame %d: intern table holds %d values, want a small bound", frame, got)
		}
	}
	if got, ok := animated.Computed().(*int); !ok || *got != 1000 {
		t.Fatalf("animated value = %d, want 1000", *got)
	}
	if idle.Computed() != idleValue {
		t.Fatal("animation replaced the idle sibling's computed pointer")
	}
}
