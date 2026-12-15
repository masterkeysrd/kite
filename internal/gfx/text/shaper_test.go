package text

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/go-text/typesetting/font"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"golang.org/x/image/font/gofont/gobold"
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

func TestRegisteredMonospacePrecedesBuiltin(t *testing.T) {
	registry := NewFontRegistry()
	id, err := registry.RegisterTTF("monospace", style.FontWeightBold, false, gobold.TTF)
	if err != nil {
		t.Fatal(err)
	}
	if got := registry.resolve("monospace", style.FontWeightNormal, false).id; got != id {
		t.Fatalf("regular selected font %d instead of registered font %d", got, id)
	}
}

// TestShapingOwnership checks complete shapes across wrapper reuse and cache eviction.
func TestShapingOwnership(t *testing.T) {
	registry := NewFontRegistry()
	fallback := makeMappedTTF(t, gobold.TTF, map[rune]uint16{'東': 36, '京': 37})
	id, err := registry.RegisterFallbackTTF(fallback)
	if err != nil {
		t.Fatal(err)
	}
	shaper := NewShaper(registry)
	for _, tc := range []struct{ source, checksum string }{
		{"office ffi", "3f75d9b9e1bc0437785726ca2c2d8c65315d8115985c079788f1ef1f361b1709"},
		{"e\u0301a\u0323", "60c357fa032f3a4cbea116b4abd64e89bc3975ab9ea69e1d3099b8ea8d1da794"},
		{"東京漢字", "8de52e974e522f22db514b48a00a2edd9dc191bcb7ff82f9074641b385bb79b0"},
		{"👩‍💻🏳️‍🌈", "c24a169a6a0a5d48d06e060fcb3b2d3562092937cd38ff25b54166b1261ba3a4"},
		{"אבג abc مرحبا", "61334c796fb203251f310d03e0f383073f6d08fbd5763c084524d28f41954914"},
		{"A 東京 B", "44f63e987acbd4a5506cbeeb126891496e0f93f04a535631a065b725d9c3b0a3"},
		{
			"first\r\n東京\n\nאבג last",
			"8f03e7c49d86e7aeac313f36fc52be22b6a4de33b6269121629e6dc06335a95b",
		},
		{"x\xffy", "1950d245de1eb8207a71f41fd49728614b01d60ee2a2353e23705b370dc594a4"},
	} {
		source := tc.source
		t.Run(source, func(t *testing.T) {
			digest := sha256.New()
			encoder := json.NewEncoder(digest)
			want := NewShaper(registry).shape(source, nil)
			got := shaper.shape(source, nil)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("reused shaper differs from fresh shaper for %q", source)
			}
			for _, cluster := range got.run.Clusters {
				if cap(cluster.Bytes) != len(cluster.Bytes) {
					t.Errorf("uncapped cluster %q", cluster.Bytes)
				}
			}
			hasFallback := slices.ContainsFunc(got.line.Glyphs, func(g PositionedGlyph) bool {
				return g.FontID == id
			})
			if source == "A 東京 B" && !hasFallback {
				t.Fatal("missing fallback glyphs")
			}
			for i := range len(shaper.keys) + 1 {
				shaper.ShapeRun(strconv.Itoa(i)+" אבג 東京 "+source, nil)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatal("retained shape changed after reuse")
			}
			if err := encoder.Encode(got.run.Clusters); err != nil {
				t.Fatal(err)
			}
			if err := encoder.Encode(got.line.Glyphs); err != nil {
				t.Fatal(err)
			}
			if sum := fmt.Sprintf("%x", digest.Sum(nil)); sum != tc.checksum {
				t.Errorf("clusters and glyphs: got %s, want %s", sum, tc.checksum)
			}
		})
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
		ro.SetLayoutStyle(gfx.LayoutStyle(&c))
		box.InsertChild(ro, nil)
		run := shaper.ShapeRun(source, ro)
		return run.Ascent + (run.LineHeight-run.Ascent-run.Descent)/2
	}
	small := addText("a", 12, "Go Mono")
	large := addText("b\nc", 24, "Go")
	items := layout.NewInlineItemsBuilder(shaper, box).Build(box)
	breaker := layout.AcquireLineBreaker(
		items,
		gfx.PxToUnit(500),
		layout.TextAlignLeft,
		layout.AlignStart,
		layout.TextOverflowClip,
	)
	defer layout.ReleaseLineBreaker(breaker)
	metrics := gfx.DefaultLayoutMetrics()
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
	el.ScrollTo(gfx.UnitToPx(wide/2), 0)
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
		bitmap, ok := RasterizeGlyph(registry, id, uint16(glyph), 14*scale, 14, 0)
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

func TestBaselineIncludesHalfLeading(t *testing.T) {
	shaper := NewShaper(nil)
	natural := style.DefaultStyle()
	tall := style.S().LineHeight(40).Apply(style.DefaultStyle())
	short := style.S().LineHeight(1).Apply(style.DefaultStyle())
	base := shaper.ShapeGlyphs("W", &natural)
	got := shaper.ShapeGlyphs("W", &tall)
	if got.FontAscentPx != base.FontAscentPx || got.DescentPx != base.DescentPx {
		t.Fatalf("font metrics changed with line height: %+v vs %+v", got, base)
	}
	wantLeading := (40 - got.FontAscentPx - got.DescentPx) / 2
	if d := got.AscentPx - got.FontAscentPx - wantLeading; d < -0.02 || d > 0.02 {
		t.Errorf("baseline %g lacks half-leading %g over ascent %g", got.AscentPx, wantLeading, got.FontAscentPx)
	}
	if line := shaper.ShapeGlyphs("W", &short); line.AscentPx != line.FontAscentPx {
		t.Errorf("a line height below the font height must not shift the baseline: %+v", line)
	}
}

func TestFragmentShapeUsesFinalizedTextAndSurvivesEviction(t *testing.T) {
	shaper := NewShaper(nil)
	parent := render.NewBox(nil, nil)
	computed := style.S().FontSize(23).FontWeight(style.FontWeightBold).LineHeight(32).Apply(style.DefaultStyle())
	parent.SetComputed(&computed)
	n := dom.NewTextNode(nil, "untrimmed source outside the fragment", nil)
	leaf := render.NewText(n, n)
	defaults := style.DefaultStyle()
	leaf.SetComputed(&defaults)
	parent.InsertChild(leaf, nil)
	clusters := []layout.ShapedCluster{
		{Bytes: []byte("\roff")}, {Bytes: []byte("\r\n")}, {Bytes: []byte("ice ")},
		{Bytes: []byte("אבג")}, {Bytes: []byte("…\n")},
	}
	const final = "office אבג…"
	want := NewShaper(nil).ShapeGlyphs(final, &computed)
	line, ok := shaper.ShapeFragment(clusters, parent).(*ShapedLine)
	if !ok || line == nil {
		t.Fatal("missing fragment line")
	}
	if shaper.ShapeFragment(clusters, parent) != line || shaper.ShapeRun(final, leaf).TextShape != line {
		t.Fatal("whole run and identical fragments must share the cached line")
	}
	for i := range len(shaper.keys) {
		shaper.ShapeRun(strconv.Itoa(i), nil)
	}
	if shaper.ShapeFragment(clusters, parent) == line {
		t.Fatal("expected cache eviction")
	}
	if line.AscentPx != want.AscentPx || line.DescentPx != want.DescentPx || line.LineHeightPx != want.LineHeightPx || !slices.Equal(line.Glyphs, want.Glyphs) {
		t.Fatalf("retained line = %+v; want %+v", line, want)
	}
}

func TestFragmentOmitsCollapsedSpacesButKeepsCombiningMarks(t *testing.T) {
	shaper := NewShaper(nil)
	clusters := []layout.ShapedCluster{
		{Bytes: []byte("A"), Advance: 1}, {Bytes: []byte(" "), Advance: 1},
		{Bytes: []byte(" ")}, {Bytes: []byte("\t")},
		{Bytes: []byte("e"), Advance: 1}, {Bytes: []byte("\u0301")}, {Bytes: []byte("z"), Advance: 1},
	}
	line, ok := shaper.ShapeFragment(clusters, nil).(*ShapedLine)
	want := shaper.ShapeGlyphs("A e\u0301z", nil)
	if !ok || line == nil || !slices.Equal(line.Glyphs, want.Glyphs) {
		t.Fatalf("fragment shape = %+v; want positioned glyphs %+v", line, want.Glyphs)
	}
}

func TestFragmentRestartsAfterMandatoryBreak(t *testing.T) {
	shaper := NewShaper(nil)
	for _, separator := range []string{"\r", "\n", "\r\n", "\f", "\u0085", "\u2028", "\u2029"} {
		run := shaper.ShapeRun("a"+separator+"b", nil)
		if run.TextShape != nil || len(run.Clusters) != 3 {
			t.Fatalf("unexpected reusable shape or cluster count for %q", separator)
		}
		if got := shaper.ShapeFragment(run.Clusters[2:], nil); got != shaper.ShapeRun("b", nil).TextShape {
			t.Fatalf("second paragraph after %q did not shape at line origin", separator)
		}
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
			bitmap, ok := RasterizeGlyph(registry, id, uint16(glyph), 32, 32, phase)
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

func TestNativeOpticalSizes(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("checks AppKit font discovery")
	}
	sans, mono := systemFontPaths()
	t.Logf("native font paths: sans-serif=%v monospace=%v", sans, mono)
	registry := NewSystemFontRegistry()
	shaper := NewShaper(registry)
	for family, sample := range map[string]string{"sans-serif": "Station overview", "monospace": "08 / 08 24 ms"} {
		record := registry.resolve(family, style.FontWeightNormal, false)
		if len(registry.families[family]) == 0 || slices.Contains(registry.builtins[family], record) {
			t.Fatalf("no native %s font selected", family)
		}
		for _, size := range []float32{12, 26} {
			computed := style.S().FontFamily(family).FontSize(size).Apply(style.DefaultStyle())
			expected := font.NewFace(record.font)
			expected.SetVariations([]font.Variation{{Tag: weightTag, Value: float32(record.weight)}, {Tag: opticalSizeTag, Value: size}})
			for word := range strings.FieldsSeq(sample) {
				line := shaper.ShapeGlyphs(word, &computed)
				if len(line.Glyphs) == 0 {
					t.Fatalf("no glyphs for %q", word)
				}
				for _, glyph := range line.Glyphs {
					bitmap, ok := RasterizeGlyph(registry, glyph.FontID, glyph.GlyphID, size*2, size, 0)
					if !ok || glyph.GlyphID == 0 || len(bytes.Trim(bitmap.Pixels, "\x00")) == 0 {
						t.Fatalf("missing ink for %q at %g: %+v", word, size, glyph)
					}
				}
			}
			coords := expected.Coords()
			if !slices.Equal(coords, shaper.faces[record.id].Coords()) {
				t.Fatalf("%s shaping did not use logical size %g at 2x", family, size)
			}
			if len(coords) > 0 && record.hintedFont() != nil {
				t.Fatalf("%s used static TrueType hints on a variable face", family)
			}
			if record.native == nil {
				if record.rasterFace == nil {
					if len(coords) != 0 || record.hintedFont() == nil {
						t.Fatalf("%s missing its raster face at size %g", family, size)
					}
				} else if !slices.Equal(coords, record.rasterFace.Coords()) {
					t.Fatalf("%s rasterization did not use logical size %g at 2x", family, size)
				}
			}
		}
	}
}

func TestSystemFontWeights(t *testing.T) {
	registry := NewSystemFontRegistry()
	shaper := NewShaper(registry)
	regular := registry.resolve("sans-serif", style.FontWeightNormal, false)
	var lastCoverage int
	for _, weight := range []style.FontWeight{style.FontWeightNormal, style.FontWeightMedium, style.FontWeightBold} {
		computed := style.S().FontWeight(weight).FontSize(24).Apply(style.DefaultStyle())
		line := shaper.ShapeGlyphs("Station overview 08 / 08", &computed)
		coverage := 0
		for _, glyph := range line.Glyphs {
			bitmap, ok := RasterizeGlyph(registry, glyph.FontID, glyph.GlyphID, 24, 24, 0)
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
		if _, ok := RasterizeGlyph(registry, id, uint16(glyph), 28, 14, 0.5); !ok {
			b.Fatal("rasterization failed")
		}
	}
}

// BenchmarkUniqueShortShaping measures cache misses without string formatting.
func BenchmarkUniqueShortShaping(b *testing.B) {
	shaper := NewShaper(nil)
	shaper.ShapeRun("Warm up", nil)
	sources := make([]string, b.N)
	for i := range sources {
		sources[i] = "Updated Title #1 (run " + strconv.Itoa(i) + ")"
	}
	b.ReportAllocs()
	b.ResetTimer()
	for _, source := range sources {
		shaper.ShapeRun(source, nil)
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
