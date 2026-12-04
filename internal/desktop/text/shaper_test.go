package text

import (
	"bytes"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/desktop/style"
	"github.com/masterkeysrd/kite/internal/desktop"
	"github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

func TestFontSelection(t *testing.T) {
	registry := NewFontRegistry()
	for _, tc := range []struct {
		family string
		alias  string
		weight style.FontWeight
		italic bool
	}{
		{
			family: "sans-serif",
			alias:  "Go",
			weight: style.FontWeightNormal,
			italic: false,
		},
		{
			family: "sans-serif",
			alias:  "Go Regular",
			weight: style.FontWeightBold,
			italic: true,
		},
		{
			family: "sans-serif",
			alias:  "unknown family",
			weight: style.FontWeightMedium,
			italic: false,
		},
		{
			family: "monospace",
			alias:  "Go Mono",
			weight: style.FontWeightNormal,
			italic: false,
		},
	} {
		t.Run(tc.alias, func(t *testing.T) {
			want, _ := registry.ResolveFace(tc.family, tc.weight, tc.italic)
			got, _ := registry.ResolveFace(tc.alias, tc.weight, tc.italic)
			if got != want || got == 0 {
				t.Fatalf("font ID = %d; want %d", got, want)
			}
		})
	}
	shaper := NewShaper(registry)
	regular := shaper.ShapeGlyphs("Wi", nil)
	boldStyle := style.S().
		FontWeight(style.FontWeightBold).
		Apply(style.DefaultStyle())
	bold := shaper.ShapeGlyphs("Wi", &boldStyle)
	if len(regular.Glyphs) != 2 || len(bold.Glyphs) != 2 {
		t.Fatal("expected two glyphs per face")
	}
	if regular.Glyphs[0].Advance <= regular.Glyphs[1].Advance {
		t.Error("W should advance farther than i")
	}
	if regular.Glyphs[1].FontID == bold.Glyphs[1].FontID ||
		regular.Glyphs[1].Advance == bold.Glyphs[1].Advance {
		t.Error("bold i must use distinct font metrics")
	}
}

func TestClustersRetainSourceBytes(t *testing.T) {
	shaper := NewShaper(nil)
	for _, source := range []string{
		"café 東京\r\nz",
		"\n\r\n",
		"Latin אבג العربية",
		"e\u0301",
	} {
		t.Run(source, func(t *testing.T) {
			run := shaper.ShapeRun(source, nil)
			var joined strings.Builder
			for _, cl := range run.Clusters {
				joined.Write(cl.Bytes)
				switch string(cl.Bytes) {
				case "東", "京":
					if cl.BreakClass != layout.BreakAnywhere {
						t.Errorf("%s: missing CJK break", cl.Bytes)
					}
				case "\r":
					t.Error("split CRLF")
				case "\r\n", "\n":
					if cl.Advance != 0 ||
						cl.BreakClass != layout.BreakMandatory {
						t.Errorf("bad mandatory break: %+v", cl)
					}
				}
			}
			if joined.String() != source {
				t.Fatalf(
					"clusters reconstruct %q; want %q",
					joined.String(),
					source,
				)
			}
			if run.Ascent <= 0 ||
				run.Descent <= 0 ||
				run.LineHeight < run.Ascent+run.Descent {
				t.Fatalf("invalid metrics: %+v", run)
			}
		})
	}
}

func TestMixedFontBaselinesAcrossLines(t *testing.T) {
	shaper := NewShaper(nil)
	box := render.NewBox(nil, nil)
	addText := func(source string, size float32, family string) layout.Unit {
		n := dom.NewTextNode(nil, source, nil)
		ro := render.NewText(n, n)
		c := style.S().
			FontFamily(family).
			FontSize(size).
			WhiteSpace(style.WhiteSpacePre).
			Display(style.DisplayInline).
			Apply(style.DefaultStyle())
		ro.SetComputed(&c)
		ro.SetLayoutStyle(desktop.LayoutStyle(&c))
		box.InsertChild(ro, nil)
		run := shaper.ShapeRun(source, ro)
		return run.Ascent + (run.LineHeight-run.Ascent-run.Descent)/2
	}
	small := addText("a", 12, "Go Mono")
	large := addText("b\nc", 24, "Go")
	items := layout.NewInlineItemsBuilder(shaper, box).Build(box)
	breaker := layout.AcquireLineBreaker(
		items,
		desktop.PxToUnit(500),
		layout.TextAlignLeft,
		layout.AlignStart,
		layout.TextOverflowClip,
	)
	defer layout.ReleaseLineBreaker(breaker)
	metrics := desktop.DefaultLayoutMetrics()
	ctx := &layout.Context{
		Shaper:  shaper,
		Metrics: &metrics,
	}
	line, ok := breaker.NextLine(ctx)
	if !ok {
		t.Fatal("missing first line")
	}
	frag := line.ToFragment()
	if len(frag.Children) < 2 {
		t.Fatalf("first line has %d runs", len(frag.Children))
	}
	smallBaseline := frag.Children[0].Offset.Y + small
	largeBaseline := frag.Children[1].Offset.Y + large
	if smallBaseline != largeBaseline {
		t.Errorf("baselines differ: small=%d, large=%d", smallBaseline, largeBaseline)
	}
	if _, ok := breaker.NextLine(ctx); !ok {
		t.Fatal("missing line after mandatory break")
	}
}

func TestMidpointAndScrolledHitTesting(t *testing.T) {
	shaper := NewShaper(nil)
	run := shaper.ShapeRun("Wi", nil)
	if len(run.Clusters) != 2 {
		t.Fatal("expected W and i clusters")
	}
	wide := run.Clusters[0].Advance
	leaf := &layout.Fragment{
		Text: run.Clusters,
		Size: layout.Sz(wide+run.Clusters[1].Advance, run.LineHeight),
	}
	tester := HitTester{}
	for _, tc := range []struct {
		name   string
		x      layout.Unit
		offset int
	}{
		{
			name:   "left half",
			x:      wide/2 - 1,
			offset: 0,
		},
		{
			name:   "midpoint",
			x:      wide / 2,
			offset: 1,
		},
		{
			name:   "right half",
			x:      wide - 1,
			offset: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tester.OffsetAtPoint(leaf, layout.Pt(tc.x, 0))
			if got != tc.offset {
				t.Errorf("offset = %d; want %d", got, tc.offset)
			}
		})
	}
	x, y, ok := tester.PositionForOffset(leaf, 1)
	if !ok || x != wide || y != 0 {
		t.Fatalf("caret after W = (%d,%d,%t)", x, y, ok)
	}
	el := dom.NewElement(nil, "scroll", nil)
	box := render.NewBox(el, el)
	box.SetLayoutStyle(layout.Style{
		OverflowX: layout.OverflowScroll,
	})
	root := &layout.Fragment{
		Node: box,
		Size: layout.Sz(wide/4, run.LineHeight),
		Children: []layout.FragmentLink{
			{Fragment: leaf},
		},
	}
	el.ScrollTo(desktop.UnitToPx(wide/2), 0)
	if got := tester.OffsetAtPoint(root, layout.Pt(0, 0)); got != 1 {
		t.Fatalf("scrolled midpoint = %d; want 1", got)
	}
}

func TestRasterizeAtDeviceScale(t *testing.T) {
	registry := NewFontRegistry()
	id, face := registry.ResolveFace("Go", style.FontWeightNormal, false)
	glyph, ok := face.NominalGlyph('W')
	if !ok {
		t.Fatal("missing W in fallback font")
	}
	var lastWidth int
	for _, scale := range []float32{1, 2} {
		bitmap, ok := RasterizeGlyph(registry, id, uint16(glyph), 14*scale, 0)
		if !ok ||
			bitmap.IsColor ||
			bitmap.Width <= lastWidth ||
			bitmap.Height <= 0 ||
			len(bitmap.Pixels) != bitmap.Width*bitmap.Height {
			t.Fatalf(
				"invalid bitmap dimensions at %gx: %dx%d",
				scale,
				bitmap.Width,
				bitmap.Height,
			)
		}
		if len(bytes.Trim(bitmap.Pixels, "\x00")) == 0 {
			t.Fatalf("no coverage at %gx", scale)
		}
		lastWidth = bitmap.Width
	}
}

func TestFractionalFontSizeAndExplicitLineHeight(t *testing.T) {
	shaper := NewShaper(nil)
	var last float32
	for _, size := range []float32{14, 14.5, 15} {
		c := style.S().
			FontSize(size).
			LineHeight(22.5).
			Apply(style.DefaultStyle())
		line := shaper.ShapeGlyphs("W", &c)
		if len(line.Glyphs) != 1 {
			t.Fatal("expected one W glyph")
		}
		if line.Glyphs[0].Advance <= last || line.LineHeightPx != 22.5 {
			t.Fatalf("unexpected metrics at %gpx: %+v", size, line)
		}
		last = line.Glyphs[0].Advance
	}
}

func TestConcurrentShapingAndEviction(t *testing.T) {
	shaper := NewShaper(nil)
	var workers sync.WaitGroup
	for worker := range 4 {
		workers.Go(func() {
			for i := range 100 {
				text := strconv.Itoa(worker*100 + i)
				run := shaper.ShapeRun(text, nil)
				line := shaper.ShapeGlyphs(text, nil)
				if len(run.Clusters) != len(text) ||
					len(line.Glyphs) != len(text) {
					t.Errorf("inconsistent shaping of %q", text)
					return
				}
			}
		})
	}
	workers.Wait()
	if got := len(shaper.cache); got != len(shaper.keys) {
		t.Errorf("cache contains %d entries; want %d", got, len(shaper.keys))
	}
}

func TestGlyphPhaseGutterAndBaseline(t *testing.T) {
	registry := NewFontRegistry()
	id, face := registry.ResolveFace("sans-serif", style.FontWeightNormal, false)
	for _, letter := range "Ap" {
		glyph, ok := face.NominalGlyph(letter)
		if !ok {
			t.Fatalf("missing %q", letter)
		}
		var previous []byte
		for _, phase := range []float32{0, 0.5} {
			bitmap, ok := RasterizeGlyph(registry, id, uint16(glyph), 32, phase)
			if !ok || len(bitmap.Pixels) == 0 {
				t.Fatalf("no bitmap for %q", letter)
			}
			if bytes.Equal(previous, bitmap.Pixels) {
				t.Fatalf("coverage of %q did not change at phase %g", letter, phase)
			}
			previous = bitmap.Pixels
			var above, below bool
			for index, alpha := range bitmap.Pixels {
				if alpha == 0 {
					continue
				}
				x, y := index%bitmap.Width, index/bitmap.Width
				if x == 0 || y == 0 || x == bitmap.Width-1 || y == bitmap.Height-1 {
					t.Fatalf("ink in %q gutter at (%d, %d)", letter, x, y)
				}
				if y < int(bitmap.BearingY) {
					above = true
				} else {
					below = true
				}
			}
			if !above || below != (letter == 'p') {
				t.Fatalf("%q ink above=%t below=%t", letter, above, below)
			}
		}
	}
}

func TestSystemFontWeights(t *testing.T) {
	registry := NewSystemFontRegistry()
	shaper := NewShaper(registry)
	regular := registry.resolve("sans-serif", style.FontWeightNormal, false)
	if runtime.GOOS == "darwin" {
		if _, err := os.Stat("/System/Library/Fonts/SFNS.ttf"); err == nil && regular.weights == nil {
			t.Fatal("installed variable system font was not selected")
		}
	}
	var lastCoverage int
	for _, weight := range []style.FontWeight{style.FontWeightNormal, style.FontWeightMedium, style.FontWeightBold} {
		computed := style.S().FontWeight(weight).FontSize(24).Apply(style.DefaultStyle())
		line := shaper.ShapeGlyphs("Station overview 08 / 08", &computed)
		coverage := 0
		for _, glyph := range line.Glyphs {
			bitmap, ok := RasterizeGlyph(registry, glyph.FontID, glyph.GlyphID, 24, 0)
			if !ok || glyph.GlyphID == 0 {
				t.Fatalf("invalid glyph at weight %d: %+v", weight, glyph)
			}
			for _, alpha := range bitmap.Pixels {
				coverage += int(alpha)
			}
		}
		if coverage == 0 || regular.weights != nil && coverage <= lastCoverage {
			t.Fatalf("weight %d coverage = %d; previous = %d", weight, coverage, lastCoverage)
		}
		lastCoverage = coverage
	}
}

func BenchmarkRasterizeGlyph(b *testing.B) {
	registry := NewFontRegistry()
	id, face := registry.ResolveFace("sans-serif", style.FontWeightBold, false)
	glyph, ok := face.NominalGlyph('g')
	if !ok {
		b.Fatal("missing g")
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, ok := RasterizeGlyph(registry, id, uint16(glyph), 28, 0.5); !ok {
			b.Fatal("rasterization failed")
		}
	}
}

func BenchmarkCachedShaping(b *testing.B) {
	shaper := NewShaper(nil)
	const source = "Repeated proportional text: 東京"
	shaper.ShapeRun(source, nil)
	b.ReportAllocs()
	for b.Loop() {
		shaper.ShapeRun(source, nil)
		shaper.ShapeGlyphs(source, nil)
	}
}
