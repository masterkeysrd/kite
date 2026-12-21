package render

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
)

type mockTarget struct{ internaldom.Target }

// probeFragment returns the cached probe fragment, or nil when the layout
// caches were never allocated.
func (b *BaseRender) probeFragment() *layout.Fragment {
	if b.caches == nil {
		return nil
	}
	return b.caches.probeFrag
}

func TestTextRenderObject(t *testing.T) {
	target := &mockTarget{}
	text := NewText(nil, target)

	if text.LayoutStyle().Display != layout.DisplayInline {
		t.Errorf("expected DisplayInline, got %v", text.LayoutStyle().Display)
	}

	if text.LayoutChildren() == nil {
		t.Error("expected LayoutChildren iterator to be non-nil")
	}

	// Verify it has no children
	count := 0
	for range text.LayoutChildren() {
		count++
	}
	if count != 0 {
		t.Errorf("expected 0 layout children, got %d", count)
	}
}

func TestBaseRender_MarkDirty_Bubbles(t *testing.T) {
	parent := NewBlock(nil, nil)
	child := NewBlock(nil, nil)
	parent.InsertChild(child, nil)

	// Reset parent flags
	parent.ClearDirtyRecursive(DirtyLayout | DirtyStyle | DirtyPaint | ChildNeedsLayout | ChildNeedsStyle | ChildNeedsPaint)

	if parent.Flags() != Clean {
		t.Errorf("expected parent flags to be Clean, got %v", parent.Flags())
	}

	// 1. Style bubbling
	child.MarkDirty(DirtyStyle)
	if parent.Flags()&ChildNeedsStyle == 0 {
		t.Error("parent did not get ChildNeedsStyle after child DirtyStyle")
	}

	// 2. Layout bubbling
	child.MarkDirty(DirtyLayout)
	if parent.Flags()&ChildNeedsLayout == 0 {
		t.Error("parent did not get ChildNeedsLayout after child DirtyLayout")
	}

	// 3. Paint bubbling
	child.MarkDirty(DirtyPaint)
	if parent.Flags()&ChildNeedsPaint == 0 {
		t.Error("parent did not get ChildNeedsPaint after child DirtyPaint")
	}
}

func TestBaseRender_CachedLayout_Invalidation(t *testing.T) {
	parent := NewBlock(nil, nil)
	child := NewBlock(nil, nil)
	parent.InsertChild(child, nil)

	space := layout.ConstraintSpace{AvailableSize: layout.Sz(100, 100)}
	frag := &layout.Fragment{Size: layout.Sz(100, 100)}

	parent.SetCachedLayout(space, frag)
	parent.ClearDirtyRecursive(DirtyLayout | ChildNeedsLayout)

	if parent.CachedLayout(space) != frag {
		t.Fatal("expected cached fragment to be returned")
	}

	// Invalidation by self dirty
	parent.MarkDirty(DirtyLayout)
	if parent.CachedLayout(space) != nil {
		t.Error("expected cache to be invalidated by DirtyLayout")
	}

	// Restore and invalidate by child dirty
	parent.SetCachedLayout(space, frag)
	parent.ClearDirtyRecursive(DirtyLayout | ChildNeedsLayout)
	child.MarkDirty(DirtyLayout)

	if parent.CachedLayout(space) != nil {
		t.Error("expected cache to be invalidated by ChildNeedsLayout")
	}
}

func TestIntrinsicProbeFinalFallback(t *testing.T) {
	metrics := layout.LayoutMetrics{ScrollbarHeight: 1}
	other := layout.LayoutMetrics{ScrollbarHeight: 2}
	size := layout.Sz(20, layout.InfiniteBlockSize)
	space := layout.ConstraintSpace{AvailableSize: size, ContainingSpace: size, ContainerSpace: size}
	for _, tc := range []struct {
		name        string
		probe       *layout.LayoutMetrics
		final       layout.LayoutMetrics
		dirty       DirtyFlag
		changeSpace bool
		want        layout.Unit
	}{
		{name: "empty probe", final: metrics, want: 7},
		{name: "wrong probe metrics", probe: &other, final: metrics, want: 7},
		{name: "probe takes priority", probe: &metrics, final: metrics, want: 9},
		{name: "dirty node", final: metrics, dirty: DirtyLayout},
		{name: "dirty subtree", final: metrics, dirty: ChildNeedsLayout},
		{name: "wrong final metrics", final: other},
		{name: "wrong final constraints", final: metrics, changeSpace: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			node := NewBlock(nil, nil)
			finalSpace := space
			finalSpace.IsFixedInlineSize = tc.changeSpace
			final := &layout.Fragment{Node: node, Metrics: tc.final, Size: layout.Sz(20, 7)}
			node.SetCachedLayout(finalSpace, final)
			node.ClearDirtyRecursive(node.Flags())
			node.MarkDirty(tc.dirty)
			var probe *layout.Fragment
			if tc.probe != nil {
				probe = &layout.Fragment{Node: node, Metrics: *tc.probe, Size: layout.Sz(20, 9)}
				node.SetCachedProbe(space, probe)
			}
			flags := node.Flags()
			if got := layout.IntrinsicBlockSize(&layout.Context{Metrics: &metrics}, node, size.Width); got != tc.want {
				t.Errorf("height = %d, want %d", got, tc.want)
			}
			if node.Fragment() != final || node.cachedSpace != finalSpace || node.Flags() != flags {
				t.Error("probe changed final geometry or dirty flags")
			}
			if tc.want != 0 && node.probeFragment() != probe {
				t.Error("cache hit replaced the probe entry")
			}
		})
	}
}

func BenchmarkIntrinsicProbeFinalFallback(b *testing.B) {
	node := NewBlock(nil, nil)
	size := layout.Sz(20, layout.InfiniteBlockSize)
	space := layout.ConstraintSpace{AvailableSize: size, ContainerSpace: size, ContainingSpace: size}
	ctx := &layout.Context{}
	LayoutSubtree(ctx, node, space)
	for b.Loop() {
		node.ensureCaches().blockSizeValid = false
		layout.IntrinsicBlockSize(ctx, node, size.Width)
	}
}

func TestIntrinsicProbeAndFinalLayout(t *testing.T) {
	ctx := &layout.Context{Metrics: &layout.LayoutMetrics{ScrollbarHeight: 1}}
	root, stable, changed := NewBlock(nil, nil), NewBlock(nil, nil), NewBlock(nil, nil)
	stable.SetLayoutStyle(layout.Style{Display: layout.DisplayBlock, Height: layout.Length(3)})
	changed.SetLayoutStyle(*stable.LayoutStyle())
	root.InsertChild(stable, nil)
	root.InsertChild(changed, nil)
	root.layoutStyle.ReserveScrollbarX = true
	probe := func(w, want layout.Unit) {
		t.Helper()
		if got := layout.IntrinsicBlockSize(ctx, root, w); got != want {
			t.Fatalf("intrinsic height at width %d = %d, want %d", w, got, want)
		}
	}
	flags := root.Flags()
	probe(20, 7)
	if root.Fragment() != nil || stable.Fragment() != nil || root.Flags() != flags || !stable.IsDirtyLayout() {
		t.Fatal("initial measurement published geometry or changed dirty flags")
	}
	stableProbe := stable.probeFragment()
	space := layout.ConstraintSpace{AvailableSize: layout.Sz(40, 5), IsFixedInlineSize: true, IsFixedBlockSize: true}
	final := LayoutSubtree(ctx, root, space)
	stableFinal := stable.Fragment()
	root.ClearDirtyRecursive(DirtyLayout | DirtyPaint)
	changed.SetLayoutStyle(layout.Style{Display: layout.DisplayBlock, Height: layout.Length(6)})
	flags = root.Flags()
	probe(20, 10)
	if root.Flags() != flags || !changed.IsDirtyLayout() || stable.IsDirtyPaint() || root.Fragment() != final || stable.Fragment() != stableFinal {
		t.Fatal("measurement changed committed state")
	}
	if stableProbe == nil || stable.probeFragment() != stableProbe {
		t.Fatal("clean sibling was rebuilt during measurement")
	}
	updated := LayoutSubtree(ctx, root, space)
	if updated == final || stable.Fragment() != stableFinal || updated.Children[0].Fragment != stableFinal {
		t.Fatal("final pass failed to reuse the unchanged sibling")
	}
	if bounds, ok := layout.AbsoluteBounds(updated, changed); !ok || bounds.Origin.Y != 3 || bounds.Size.Height != 6 {
		t.Fatalf("updated bounds = %+v, found = %v", bounds, ok)
	}
	if _, y := root.MaxScroll(); y != 5 {
		t.Fatalf("committed scroll extent = %d, want 5", y)
	}
	ctx.Metrics.ScrollbarHeight = 2
	probe(20, 11)
	if stable.probeFragment() == stableProbe || root.Fragment() != updated {
		t.Fatal("metric change failed to refresh probe independently")
	}
	old := stable.probeFragment()
	probe(21, 11)
	if stable.probeFragment() == old {
		t.Fatal("probe reused a sibling with different constraints")
	}
	root.RemoveChild(changed)
	probe(21, 5)
}

func TestRenderView_SetViewportSize_DirtyFlags(t *testing.T) {
	view := NewRenderView()
	view.ClearDirtyRecursive(DirtyLayout | DirtyPaint)

	view.SetViewportSize(geom.Size{Width: 100, Height: 100})

	if view.Flags()&DirtyLayout == 0 {
		t.Error("expected DirtyLayout after SetViewportSize")
	}
	if view.Flags()&DirtyPaint == 0 {
		t.Error("expected DirtyPaint after SetViewportSize")
	}
}

func TestRenderView_DragGhostIsPaintOnly(t *testing.T) {
	view := NewRenderView()
	ghost := NewText(nil, &mockTarget{})
	view.ClearDirtyRecursive(DirtyLayout | DirtyPaint)

	if _, _, _, ok := view.DragGhost(); ok {
		t.Fatal("fresh view has a drag ghost")
	}

	origin := layout.Pt(64, 128)
	view.SetDragGhost(ghost, origin, 0.65)

	got, gotOrigin, opacity, ok := view.DragGhost()
	if !ok || got != Object(ghost) || gotOrigin != origin || opacity != 0.65 {
		t.Fatalf("DragGhost = %v, %v, %v, %v", got, gotOrigin, opacity, ok)
	}

	if view.Flags()&DirtyPaint == 0 {
		t.Error("setting the ghost must mark DirtyPaint")
	}

	if view.Flags()&DirtyLayout != 0 {
		t.Error("setting the ghost must not mark DirtyLayout")
	}

	if len(view.Overlays()) != 0 {
		t.Error("the ghost must not join the overlay list")
	}
}

func TestRenderView_DragGhostUnchangedStaysClean(t *testing.T) {
	view := NewRenderView()
	ghost := NewText(nil, &mockTarget{})
	view.SetDragGhost(ghost, layout.Pt(1, 2), 0.65)
	view.ClearDirtyRecursive(DirtyLayout | DirtyPaint)

	view.SetDragGhost(ghost, layout.Pt(1, 2), 0.65)

	if view.Flags()&DirtyPaint != 0 {
		t.Error("an identical ghost must not repaint")
	}

	view.SetDragGhost(ghost, layout.Pt(3, 2), 0.65)

	if view.Flags()&DirtyPaint == 0 {
		t.Error("a moved ghost must repaint")
	}

	view.ClearDirtyRecursive(DirtyPaint)
	view.ClearDragGhost()

	if _, _, _, ok := view.DragGhost(); ok {
		t.Error("ghost survived ClearDragGhost")
	}

	if view.Flags()&DirtyPaint == 0 {
		t.Error("clearing the ghost must repaint")
	}

	view.ClearDirtyRecursive(DirtyPaint)
	view.ClearDragGhost()

	if view.Flags()&DirtyPaint != 0 {
		t.Error("clearing an absent ghost must stay clean")
	}
}
