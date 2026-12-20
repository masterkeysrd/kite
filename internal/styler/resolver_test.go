package styler_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
)

func TestResolveTreeReusesRootAndElementStyles(t *testing.T) {
	spec := styler.Spec[int, int]{
		Root:          10,
		Inherit:       func(parent *int) int { return *parent },
		ResolveNode:   func(_ render.Object, _ dom.Node, base int) int { return base + 1 },
		ProjectLayout: func(*int) layout.Style { return layout.Style{} },
		AffectsLayout: func(old, next *int) bool { return *old != *next },
		AffectsPaint:  func(old, next *int) bool { return *old != *next },
	}
	resolver := styler.NewResolver(spec)
	view := render.NewRenderView()
	doc := internaldom.NewDocument()
	node := doc.CreateElement("child")
	child := render.NewBox(node, nil)
	view.InsertChild(child, nil)
	resolver.ResolveTree(view, nil, true)
	root, ok := view.Computed().(*int)
	if !ok || *root != 10 {
		t.Fatalf("root style = %v, want 10", view.Computed())
	}
	computed, ok := child.Computed().(*int)
	if !ok || *computed != 11 {
		t.Fatalf("child style = %v, want 11", child.Computed())
	}
	allocations := testing.AllocsPerRun(100, func() { resolver.ResolveTree(view, nil, true) })
	if allocations != 0 || view.Computed() != root || child.Computed() != computed {
		t.Fatalf("cache hit replaced a style or allocated: %v allocs", allocations)
	}
}

func newColorResolver() *styler.Resolver[string, string] {
	return styler.NewResolver(styler.Spec[string, string]{
		Inherit: func(parent *string) string { return *parent },
		ResolveNode: func(_ render.Object, node dom.Node, base string) string {
			if value, ok := node.(dom.Element).Attribute("color"); ok {
				return value
			}
			return base
		},
		ProjectLayout: func(*string) layout.Style { return layout.Style{} },
		AffectsLayout: func(_, _ *string) bool { return false },
		AffectsPaint:  func(old, next *string) bool { return *old != *next },
	})
}

func colorBox(doc dom.Document, color string) render.Object {
	node := doc.CreateElement("box")
	if color != "" {
		node.SetAttribute("color", color)
	}
	return render.NewBox(node, nil)
}

func requireColor(t *testing.T, box render.Object, want string) {
	t.Helper()
	got, ok := box.Computed().(*string)
	if !ok || got == nil {
		t.Fatalf("missing computed color: %v", box.Computed())
	}
	if *got != want {
		t.Fatalf("computed color = %q, want %q", *got, want)
	}
}

func TestResolver_FullTreeWalk(t *testing.T) {
	r := newColorResolver()
	doc := internaldom.NewDocument()
	parent, child, leaf := colorBox(doc, "red"), colorBox(doc, ""), colorBox(doc, "")
	parent.InsertChild(child, nil)
	child.InsertChild(leaf, nil)
	r.ResolveTree(parent, nil, false)
	requireColor(t, parent, "red")
	requireColor(t, child, "red")
	requireColor(t, leaf, "red")
}

func TestResolver_DynamicStyleUpdate(t *testing.T) {
	r := newColorResolver()
	doc := internaldom.NewDocument()
	parent, child := colorBox(doc, "blue"), colorBox(doc, "")
	parent.InsertChild(child, nil)
	r.ResolveTree(parent, nil, false)
	requireColor(t, parent, "blue")
	requireColor(t, child, "blue")

	parent.LogicalNode().(dom.Element).SetAttribute("color", "red")
	parent.MarkDirty(render.DirtyStyle)
	r.ResolveTree(parent, nil, false)
	requireColor(t, parent, "red")
	requireColor(t, child, "red")
}

func TestResolver_ChildStyleUpdate(t *testing.T) {
	r := newColorResolver()
	doc := internaldom.NewDocument()
	parent, child, sibling := colorBox(doc, "blue"), colorBox(doc, ""), colorBox(doc, "")
	parent.InsertChild(child, nil)
	parent.InsertChild(sibling, nil)
	r.ResolveTree(parent, nil, false)
	requireColor(t, parent, "blue")
	requireColor(t, child, "blue")
	requireColor(t, sibling, "blue")
	oldParent, oldSibling := parent.Computed(), sibling.Computed()

	child.LogicalNode().(dom.Element).SetAttribute("color", "green")
	child.MarkDirty(render.DirtyStyle)
	r.ResolveTree(parent, nil, false)
	requireColor(t, child, "green")
	requireColor(t, parent, "blue")
	requireColor(t, sibling, "blue")
	if parent.Computed() != oldParent || sibling.Computed() != oldSibling {
		t.Fatal("child style update replaced clean parent or sibling style")
	}
}

func benchmarkWarmCache(b *testing.B) {
	r := newColorResolver()
	box := colorBox(internaldom.NewDocument(), "")
	box.ClearDirty(render.DirtyStyle)
	parent := "blue"
	cached := r.Resolve(box, &parent)
	b.ReportAllocs()
	for b.Loop() {
		if r.Resolve(box, &parent) != cached {
			b.Fatal("clean node missed warm cache")
		}
	}
}

func BenchmarkResolver_WarmCache_ZeroAlloc(b *testing.B) {
	benchmarkWarmCache(b)
}

func BenchmarkResolver_MapVsSwitch(b *testing.B) {
	b.Run("MapLookup", benchmarkWarmCache)
}

func buildTree(doc dom.Document, parent render.Object, depth, width int) {
	if depth == 0 {
		return
	}
	for range width {
		child := colorBox(doc, "")
		parent.InsertChild(child, nil)
		buildTree(doc, child, depth-1, width)
	}
}

func findLeaf(root render.Object) render.Object {
	for root.FirstChild() != nil {
		root = root.FirstChild()
	}
	return root
}

func BenchmarkResolver_LargeTree_PartialDirty(b *testing.B) {
	r := newColorResolver()
	doc := internaldom.NewDocument()
	root := colorBox(doc, "blue")
	buildTree(doc, root, 3, 10)
	r.ResolveTree(root, nil, false)
	b.ReportAllocs()
	for b.Loop() {
		findLeaf(root).MarkDirty(render.DirtyStyle)
		r.ResolveTree(root, nil, false)
	}
}

// A paint-only change must refresh the interaction fields of the layout style
// through ProjectInteraction without a full projection or layout invalidation.
func TestResolveTreePaintOnlyChangeProjectsInteraction(t *testing.T) {
	full := 0
	spec := styler.Spec[string, string]{
		Inherit: func(parent *string) string { return *parent },
		ResolveNode: func(_ render.Object, node dom.Node, base string) string {
			if value, ok := node.(dom.Element).Attribute("color"); ok {
				return value
			}

			return base
		},
		ProjectLayout: func(*string) layout.Style {
			full++

			return layout.Style{}
		},
		ProjectInteraction: func(c *string, ls *layout.Style) {
			if *c == "hidden" {
				ls.Visibility = layout.VisibilityHidden
			} else {
				ls.Visibility = layout.VisibilityVisible
			}
		},
		AffectsLayout: func(_, _ *string) bool { return false },
		AffectsPaint:  func(old, next *string) bool { return *old != *next },
	}
	r := styler.NewResolver(spec)
	doc := internaldom.NewDocument()
	box := colorBox(doc, "visible")
	r.ResolveTree(box, nil, false)
	box.ClearDirty(render.DirtyLayout | render.DirtyPaint)
	fullBefore := full

	box.LogicalNode().(dom.Element).SetAttribute("color", "hidden")
	box.MarkDirty(render.DirtyStyle)
	r.ResolveTree(box, nil, false)

	if got := box.LayoutStyle().Visibility; got != layout.VisibilityHidden {
		t.Errorf("layout visibility = %v, want hidden", got)
	}
	if full != fullBefore {
		t.Error("paint-only change ran the full layout projection")
	}
	if box.Flags()&render.DirtyLayout != 0 {
		t.Error("paint-only change must not mark layout dirty")
	}
	if box.Flags()&render.DirtyPaint == 0 {
		t.Error("paint-only change must mark paint dirty")
	}
}

func BenchmarkResolver_PaintOnlyInteraction(b *testing.B) {
	flip := 0
	spec := styler.Spec[int, int]{
		Inherit: func(parent *int) int { return *parent },
		ResolveNode: func(_ render.Object, _ dom.Node, base int) int {
			flip++

			return base + flip%2
		},
		ProjectLayout: func(*int) layout.Style { return layout.Style{} },
		ProjectInteraction: func(c *int, ls *layout.Style) {
			ls.UserSelect = layout.UserSelect(*c & 3)
		},
		AffectsLayout: func(_, _ *int) bool { return false },
		AffectsPaint:  func(old, next *int) bool { return *old != *next },
	}
	r := styler.NewResolver(spec)
	box := render.NewBox(internaldom.NewDocument().CreateElement("box"), nil)
	r.ResolveTree(box, nil, false)

	b.ReportAllocs()
	for b.Loop() {
		box.MarkDirty(render.DirtyStyle)
		r.ResolveTree(box, nil, false)
	}
}
