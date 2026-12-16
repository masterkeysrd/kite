package lessons

import (
	"math"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

func TestGfxGuidePackageCard(t *testing.T) {
	fonts := gfx.NewFontRegistry()
	if err := registerPackageSymbols(fonts); err != nil {
		t.Fatal(err)
	}
	_, face := fonts.ResolveFace(packageSymbolFamily, style.FontWeightNormal, false)
	for _, r := range "★✓" {
		if glyph, ok := face.NominalGlyph(r); !ok || glyph == 0 {
			t.Fatalf("missing package action glyph %U", r)
		}
	}
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{
			Width:  520,
			Height: 300,
			Fonts:  fonts,
		},
	})
	uitest.Mount(t, env, packageCard())

	card := gfxGuideLessonBounds(t, env, "package-card")
	star := gfxGuideLessonBounds(t, env, "package-star")
	install := gfxGuideLessonBounds(t, env, "package-install")
	if star.Intersect(card) != star || install.Intersect(card) != install || star.Overlaps(install) {
		t.Fatalf("expected two separate buttons inside the card: card=%v star=%v install=%v", card, star, install)
	}

	assertLabels := func(star, install string) {
		t.Helper()
		domtest.Expect(t, env.GetNodeByID("package-star")).ToHaveTextContent(star)
		domtest.Expect(t, env.GetNodeByID("package-install")).ToHaveTextContent(install)
	}
	assertLabels("★ 128", "Install")
	gfxGuideLessonClick(t, env, "package-star")
	assertLabels("★ 129", "Install")
	gfxGuideLessonClick(t, env, "package-install")
	assertLabels("★ 129", "✓ Installed")
	env.Play("<Enter>")
	assertLabels("★ 129", "Install")
	gfxGuideLessonClick(t, env, "package-star")
	assertLabels("★ 128", "Install")
}

func TestNarrowLessonToolbars(t *testing.T) {
	const width, height = 272, 364
	viewport := geom.Rect{Size: geom.Size{Width: width, Height: height}}
	for _, tc := range []struct {
		name string
		ids  []string
	}{
		{"grid", []string{"grid-compact", "grid-split", "grid-wide"}},
		{"services", []string{"service-filter-all", "service-filter-healthy",
			"service-filter-degraded", "service-refresh", "service-summary"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Offscreen: offscreen.Config{Width: width, Height: height},
			})
			if tc.name == "grid" {
				env.Window.Body().AppendChild(gridLayout())
				env.Flush()
			} else {
				env.Window.Body().AppendChild(serviceTable())
				env.Flush()
			}
			for _, id := range tc.ids {
				el := env.GetNodeByID(id)
				domtest.Expect(t, el).ToHaveID(id)
				r, ok := el.GetBoundingClientRect()
				if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 || r.Intersect(viewport) != r {
					t.Errorf("%s outside narrow preview: %v", id, r)
				}
			}
		})
	}
}

func TestGfxGuideGridPresets(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 520, Height: 300},
	})
	clock := &gfxGuideGridClock{Window: env.Window}
	env.Window.Document().SetHost(clock)
	env.Window.Body().AppendChild(gridLayout())
	env.Flush()

	cpuFraction := func() float64 {
		t.Helper()
		cpu := gfxGuideLessonBounds(t, env, "grid-cpu")
		memory := gfxGuideLessonBounds(t, env, "grid-memory")
		grid := gfxGuideLessonBounds(t, env, "metrics-grid")
		gap := memory.Origin.X - (cpu.Origin.X + cpu.Size.Width)
		if cpu.Origin.Y != memory.Origin.Y || gap != 12 || cpu.Size.Width+gap+memory.Size.Width != grid.Size.Width {
			t.Fatalf("tiles should fill separate tracks with a 12px gap: cpu=%v memory=%v grid=%v", cpu, memory, grid)
		}
		return float64(cpu.Size.Width / (cpu.Size.Width + memory.Size.Width))
	}
	assertFraction := func(got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.01 {
			t.Errorf("CPU track share = %.3f, want %.3f", got, want)
		}
	}
	assertActive := func(want string) {
		t.Helper()
		for _, id := range []string{"grid-compact", "grid-split", "grid-wide"} {
			gfxGuideLessonBounds(t, env, id)
			computed, ok := style.ComputedFor(env.GetNodeByID(id))
			selected := computed.Background == gridLayoutActiveButton.BackgroundOpt().Value()
			if !ok || selected != (id == want) {
				t.Errorf("button %s: selected=%t, want %t", id, selected, id == want)
			}
		}
	}
	advance := func(dt time.Duration) {
		clock.elapsed += dt
		env.Flush()
	}

	assertActive("grid-split")
	split := cpuFraction()
	if math.Abs(split-0.50) > 0.05 {
		t.Errorf("split should give the tiles similar widths; CPU share = %.3f", split)
	}

	gfxGuideLessonClick(t, env, "grid-compact")
	assertActive("grid-compact")
	assertFraction(cpuFraction(), split)
	advance(gridLayoutDuration / 2)
	towardCompact := cpuFraction()

	gfxGuideLessonClick(t, env, "grid-wide")
	assertActive("grid-wide")
	assertFraction(cpuFraction(), towardCompact)
	advance(gridLayoutDuration / 2)
	towardWide := cpuFraction()
	advance(gridLayoutDuration / 2)
	wide := cpuFraction()
	if wide < 0.60 {
		t.Errorf("wide should make CPU the larger tile; CPU share = %.3f", wide)
	}
	assertFraction(towardWide, (towardCompact+wide)/2)

	gfxGuideLessonClick(t, env, "grid-compact")
	advance(gridLayoutDuration)
	compact := cpuFraction()
	if compact > 0.40 {
		t.Errorf("compact should make CPU the smaller tile; CPU share = %.3f", compact)
	}
	assertFraction(towardCompact, (split+compact)/2)

	gfxGuideLessonClick(t, env, "grid-split")
	advance(gridLayoutDuration)
	assertActive("grid-split")
	assertFraction(cpuFraction(), split)
}

type gfxGuideGridClock struct {
	*offscreen.Window
	elapsed time.Duration
}

func (c *gfxGuideGridClock) RequestAnimationFrame(frame func(time.Time)) func() {
	return c.Window.RequestAnimationFrame(func(time.Time) {
		frame(time.Unix(0, int64(c.elapsed)))
	})
}

func gfxGuideLessonBounds(t *testing.T, env *gfxtest.Environment, id string) geom.Rect {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r, ok := el.GetBoundingClientRect()
	viewport := geom.Rect{Size: geom.Size{Width: 520, Height: 300}}
	if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 || r.Intersect(viewport) != r {
		t.Fatalf("element %q must be visible inside the 520×300 viewport: %v", id, r)
	}
	return r
}

func gfxGuideLessonClick(t *testing.T, env *gfxtest.Environment, id string) {
	t.Helper()
	r := gfxGuideLessonBounds(t, env, id)
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
}
