package layout_test

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/layout"
)

func acquireRowBuilder[G any](acquire func(G, layout.Unit, layout.Unit) *layout.FlexLineBuilder) *layout.FlexLineBuilder {
	var row G
	return acquire(row, 1, 0)
}

func BenchmarkFlexLineBuilder_WrappedRows(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		builder := acquireRowBuilder(layout.AcquireFlexLineBuilder)
		for i := range 40 {
			builder.AddItem(nil, 4, 0, 0, 1, 1, i%3)
		}
		builder.SortItems()
		builder.ComputeLines(18, true)
		for i := range builder.Lines() {
			builder.ResolveFlexibleLengths(i, 18)
		}
		layout.ReleaseFlexLineBuilder(builder)
	}
}

func TestFlexLineBuilder_ResolveFlexibleLengths_Grow(t *testing.T) {
	var builder layout.FlexLineBuilder

	// Add 3 items with flex-grow: 1
	for range 3 {
		builder.AddItem(&mockNode{}, 10, 0, 0, 1, 0, 0)
	}

	builder.ComputeLines(60, false)
	builder.ResolveFlexibleLengths(0, 60)

	lines := builder.Lines()
	if len(lines) != 1 {
		t.Fatalf("expected 1 line, got %d", len(lines))
	}

	for i, item := range lines[0].Items {
		if item.MainSize != 20 {
			t.Errorf("item %d: expected MainSize 20, got %d", i, item.MainSize)
		}
	}
}

func TestFlexLineBuilder_FreezeAndRestart(t *testing.T) {
	var builder layout.FlexLineBuilder

	// Item 1: flex-grow: 1, max-width: 15
	builder.AddItem(&mockNode{}, 10, 0, 15, 1, 0, 0)
	// Item 2: flex-grow: 1
	builder.AddItem(&mockNode{}, 10, 0, 0, 1, 0, 0)

	// Total available: 40. Total hypothetical: 20. Free space: 20.
	// Both want to grow by 10.
	// Item 1 hits max 15. It freezes.
	// Remaining free space for Item 2: 40 - 15 - 10 = 15.
	// Item 2 grows by 15 to reach 25.

	builder.ComputeLines(40, false)
	builder.ResolveFlexibleLengths(0, 40)

	items := builder.Lines()[0].Items
	if items[0].MainSize != 15 {
		t.Errorf("item 0: expected MainSize 15, got %d", items[0].MainSize)
	}
	if items[1].MainSize != 25 {
		t.Errorf("item 1: expected MainSize 25, got %d", items[1].MainSize)
	}
}

func TestProportionalShare(t *testing.T) {
	const base = 1 << 27
	for _, tc := range []struct {
		name                            string
		space, want                     layout.Unit
		baseSize                        layout.Unit
		grow, firstShrink, secondShrink int
	}{
		{"growing an odd number of quanta", 15, 7, 0, 1, 0, 0},
		{"wide shrink weight", -base, -base / 4, base, 0, 1 << 17, 3 << 17},
		{"shrinking near the probe limit", -base, -base / 2, base, 0, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var builder layout.FlexLineBuilder
			builder.AddItem(nil, tc.baseSize, 0, 0, tc.grow, tc.firstShrink, 0)
			builder.AddItem(nil, tc.baseSize, 0, 0, tc.grow, tc.secondShrink, 0)
			available := 2*tc.baseSize + tc.space
			builder.ComputeLines(available, false)
			builder.ResolveFlexibleLengths(0, available)
			if got := builder.Lines()[0].Items[0].MainSize - tc.baseSize; got != tc.want {
				t.Errorf("share = %d; want %d", got, tc.want)
			}
		})
	}
}

func TestFlexShrinkWithWideWeights(t *testing.T) {
	const base = 1 << 24
	var builder layout.FlexLineBuilder
	builder.AddItem(nil, base, 0, 0, 0, 256, 0)
	builder.AddItem(nil, base, 0, 0, 0, 768, 0)
	builder.ComputeLines(base, false)
	builder.ResolveFlexibleLengths(0, base)
	items := builder.Lines()[0].Items
	first, second := items[0].MainSize, items[1].MainSize
	if first != 3*base/4 || second != base/4 {
		t.Fatalf("resolved sizes = (%d, %d); want (%d, %d)", first, second, 3*base/4, base/4)
	}
}
