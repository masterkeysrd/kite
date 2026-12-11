package styler_test

import (
	"image/color"
	"testing"
	"unique"

	gfxstyle "github.com/masterkeysrd/kite/gfx/style"
	termstyle "github.com/masterkeysrd/kite/term/style"
)

// The intern benchmarks compare the two candidate strategies on the real
// computed types: a resolver-owned map[C]*C table (kept) against
// unique.Make(c). Reading a value back through a unique.Handle copies the
// whole struct, whereas the map hands out a shared pointer.

func termValue(i int) termstyle.Computed {
	c := termstyle.DefaultStyle()
	c.Foreground = color.RGBA{R: uint8(i), G: uint8(i >> 8), B: 7, A: 255}
	return c
}

func gfxValue(i int) gfxstyle.Computed {
	c := gfxstyle.DefaultStyle()
	c.Color = gfxstyle.RGBA(uint8(i), uint8(i>>8), 7, 255)
	return c
}

func benchInternHit[C comparable](b *testing.B, v C) {
	b.Run("map", func(b *testing.B) {
		table := map[C]*C{v: &v}
		b.ReportAllocs()
		for b.Loop() {
			if table[v] == nil {
				b.Fatal("miss")
			}
		}
	})
	b.Run("unique", func(b *testing.B) {
		keep := unique.Make(v)
		b.ReportAllocs()
		for b.Loop() {
			if unique.Make(v) != keep {
				b.Fatal("miss")
			}
		}
	})
}

func benchInternRead[C comparable](b *testing.B, v C, sink func(*C)) {
	b.Run("map_pointer", func(b *testing.B) {
		p := &v
		b.ReportAllocs()
		for b.Loop() {
			sink(p)
		}
	})
	b.Run("unique_value", func(b *testing.B) {
		h := unique.Make(v)
		b.ReportAllocs()
		for b.Loop() {
			val := h.Value()
			sink(&val)
		}
	})
}

func benchInternChurn[C comparable](b *testing.B, mk func(int) C) {
	b.Run("map_compact", func(b *testing.B) {
		const slack = 64
		table := make(map[C]*C)
		live := mk(0)
		table[live] = &live
		b.ReportAllocs()
		i := 0
		for b.Loop() {
			i++
			v := mk(i)
			if len(table) >= 2*1+slack {
				table = map[C]*C{live: &live}
			}
			p := new(C)
			*p = v
			table[v] = p
			live = v
		}
	})
	b.Run("unique", func(b *testing.B) {
		b.ReportAllocs()
		i := 0
		var h unique.Handle[C]
		for b.Loop() {
			i++
			h = unique.Make(mk(i))
		}
		_ = h
	})
}

func BenchmarkResolver_SharedStyles(b *testing.B) {
	const nodes, variants = 5000, 4
	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		parent, _ := newSharedStyleTree(nodes, variants)
		r := newVariantResolver()
		b.StartTimer()
		r.ResolveTree(parent, nil, false)
	}
}

func BenchmarkIntern_Term_Hit(b *testing.B) { benchInternHit(b, termValue(1)) }

func BenchmarkIntern_Gfx_Hit(b *testing.B) { benchInternHit(b, gfxValue(1)) }

var sinkTerm, sinkGfx uint8

func BenchmarkIntern_Term_Read(b *testing.B) {
	benchInternRead(b, termValue(1), func(c *termstyle.Computed) { sinkTerm = uint8(c.Opacity) })
}

func BenchmarkIntern_Gfx_Read(b *testing.B) {
	benchInternRead(b, gfxValue(1), func(c *gfxstyle.Computed) { sinkGfx = uint8(c.Opacity) })
}

func BenchmarkIntern_Term_Churn(b *testing.B) { benchInternChurn(b, termValue) }

func BenchmarkIntern_Gfx_Churn(b *testing.B) { benchInternChurn(b, gfxValue) }
