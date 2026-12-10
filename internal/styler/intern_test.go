package styler_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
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
	doc := dom.NewDocument()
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
	doc := dom.NewDocument()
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
	doc := dom.NewDocument()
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
