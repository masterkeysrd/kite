package main

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

// TestWindowOpacityChipsDriveHostOpacity verifies the Transparency card's
// window opacity chips route through hostActions.SetMainOpacity, update the live
// window state readout, and append to the event log.
func TestWindowOpacityChipsDriveHostOpacity(t *testing.T) {
	store := newCapabilitiesStore()
	var opacities []float32
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{
		Store: store,
		Actions: hostActions{
			SetMainOpacity: func(v float32) { opacities = append(opacities, v) },
		},
	}))

	env.User().Click(env.Screen().GetByID("nav-window"))
	domtest.Expect(t, env.GetNodeByID("window-opacity-readout")).ToHaveExactTextContent("100%")

	for _, tc := range []struct {
		id   string
		want float32
	}{
		{"btn-opacity-75", 0.75},
		{"btn-opacity-50", 0.5},
		{"btn-opacity-100", 1.0},
	} {
		env.User().Click(env.Screen().GetByID(tc.id))
		if len(opacities) == 0 || opacities[len(opacities)-1] != tc.want {
			t.Fatalf(
				"after clicking %s, SetMainOpacity calls = %v, want last %v",
				tc.id,
				opacities,
				tc.want,
			)
		}
		// The host owns opacity in this configuration, so mirror it onto the
		// headless engine the way the native WindowHandle.SetOpacity would.
		env.SetOpacity(tc.want)
		domtest.Expect(t, env.GetNodeByID("window-opacity-readout")).
			ToHaveExactTextContent(fmt.Sprintf("%.0f%%", tc.want*100))
	}
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("MainWindow: opacity -> 75%")
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("MainWindow: opacity -> 50%")
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("MainWindow: opacity -> 100%")
}

// TestWindowOpacityChipsFallBackToEngineOpacity verifies the chips work without
// a host action by falling back to the window handle (gfxtest host), keeping
// the rendered window state readout in sync.
func TestWindowOpacityChipsFallBackToEngineOpacity(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))

	env.User().Click(env.Screen().GetByID("nav-window"))
	env.User().Click(env.Screen().GetByID("btn-opacity-75"))
	if got := env.Opacity(); got != 0.75 {
		t.Fatalf("engine Opacity after clicking 75%% chip = %v, want 0.75", got)
	}
	domtest.Expect(t, env.GetNodeByID("window-opacity-readout")).ToHaveExactTextContent("75%")
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("MainWindow: opacity -> 75%")

	env.User().Click(env.Screen().GetByID("btn-opacity-50"))
	if got := env.Opacity(); got != 0.5 {
		t.Fatalf("engine Opacity after clicking 50%% chip = %v, want 0.5", got)
	}
	domtest.Expect(t, env.GetNodeByID("window-opacity-readout")).ToHaveExactTextContent("50%")

	env.User().Click(env.Screen().GetByID("btn-opacity-100"))
	if got := env.Opacity(); got != 1 {
		t.Fatalf("engine Opacity after clicking 100%% chip = %v, want 1", got)
	}
	domtest.Expect(t, env.GetNodeByID("window-opacity-readout")).ToHaveExactTextContent("100%")
}

// TestReducedTransparencyReadoutAndDeclarativeAdaptation verifies the theme
// status readout surfaces Theme.ReducedTransparency and that the declarative
// style.Q().ReducedTransparency() rules adapt frosted glass cards to crisp
// opaque surfaces when the OS preference flips.
func TestReducedTransparencyReadoutAndDeclarativeAdaptation(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{
			Width:          mainWindowWidth,
			Height:         mainWindowHeight,
			ColorScheme:    gfx.ColorSchemeLight,
			Backdrop:       gfx.BackdropWindow,
			BackdropActive: true,
		},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))

	env.User().Click(env.Screen().GetByID("nav-window"))
	domtest.Expect(t, env.Screen().GetByID("appearance-theme-readout")).
		ToHaveTextContent("RT=false")

	// The same chained rule must be live in the mounted app: with the OS
	// reduce-transparency preference active, the frosted glass card fills
	// collapse toward crisp opaque quads.
	framesBefore := env.FrameCount()
	frostedBefore := countFrostedQuads(env.LastScene())
	if frostedBefore == 0 {
		t.Fatal("expected frosted glass card quads under the active window backdrop")
	}

	env.SetReducedTransparency(true)
	domtest.Expect(t, env.Screen().GetByID("appearance-theme-readout")).ToHaveTextContent("RT=true")
	if !env.ReducedTransparency() {
		t.Fatal("expected env.ReducedTransparency() == true")
	}
	if env.FrameCount() <= framesBefore {
		t.Fatal("expected a re-render frame after SetReducedTransparency(true)")
	}
	if got := countFrostedQuads(env.LastScene()); got >= frostedBefore {
		t.Fatalf(
			"frosted quads after SetReducedTransparency(true) = %d, want fewer than %d",
			got,
			frostedBefore,
		)
	}
	surface := style.ColorFromStd(demoutil.SurfaceBg)
	wantOpaque := backend.Color{
		R: float32(surface.R) / 255,
		G: float32(surface.G) / 255,
		B: float32(surface.B) / 255,
		A: 1,
	}
	opaqueCards := 0
	for _, q := range env.LastScene().Rects {
		if q.Background == wantOpaque {
			opaqueCards++
		}
	}
	if opaqueCards == 0 {
		t.Fatal("expected opaque SurfaceBg card quads after reduced transparency " +
			"adapts the glass cards")
	}

	// The declarative media rule must also resolve correctly in isolation.
	card := cardSurfaceFor(bgOpacityAuto)

	baseCtx := style.MediaContext{
		Viewport:    geom.Size{Width: mainWindowWidth, Height: mainWindowHeight},
		ColorScheme: style.ColorSchemeLight,
		Backdrop:    gfx.BackdropWindow,
	}
	reduceCtx := baseCtx
	reduceCtx.ReducedTransparency = true

	if got := card.EvaluateMediaContext(baseCtx); got.BackgroundOpt().IsSet() &&
		got.BackgroundOpt().Value() == demoutil.SurfaceBg {
		t.Fatal("expected frosted glass card to stay translucent without reduce-transparency")
	}
	if got := card.EvaluateMediaContext(reduceCtx).BackgroundOpt().Value(); got !=
		demoutil.SurfaceBg {
		t.Fatalf("reduced-transparency card background = %+v, want opaque SurfaceBg", got)
	}
}

// countFrostedQuads counts painted quads whose background is a translucent
// white fill (the frosted glass card and chip fills under an active window
// backdrop). Fills with alpha <= 0.1 are subtle tints, not frost.
func countFrostedQuads(scene gfxtest.SceneSnapshot) int {
	n := 0
	for _, q := range scene.Rects {
		if q.Background.R == 1 && q.Background.G == 1 && q.Background.B == 1 &&
			q.Background.A > 0.1 && q.Background.A < 1 {
			n++
		}
	}
	return n
}

// countOpaqueFullViewportQuads counts painted quads that cover the entire
// viewport with a fully opaque background (A == 1.0). Under an explicit
// background-opacity preset with no OS backdrop, demoutil.Showcase must not
// paint an opaque ShellPageStyle quad over the tinted root #page.
func countOpaqueFullViewportQuads(scene gfxtest.SceneSnapshot, viewport geom.Size) int {
	n := 0
	for _, q := range scene.DocumentRects() {
		if q.Background.A != 1 {
			continue
		}
		if q.Bounds.Size.Width >= viewport.Width && q.Bounds.Size.Height >= viewport.Height {
			n++
		}
	}
	return n
}

// TestBackgroundOpacityTransparentShellUnderNoBackdrop verifies that an
// explicit Background Opacity preset with Backdrop None lets the root #page
// tint show through: demoutil.Showcase no longer paints an opaque PageBg /
// DarkPageBg shell over it (the 65% preset keeps the #page quad at A ≈ 0.65,
// and no opaque full-viewport quad covers it).
func TestBackgroundOpacityTransparentShellUnderNoBackdrop(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{
			Width:          mainWindowWidth,
			Height:         mainWindowHeight,
			Backdrop:       gfx.BackdropOpaque,
			BackdropActive: true,
		},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))

	viewport := geom.Size{Width: mainWindowWidth, Height: mainWindowHeight}
	pageQuadAlpha := func(wantA uint8) {
		t.Helper()
		store.log("test: force full repaint")
		env.Flush()
		page := env.GetNodeByID("page")
		if page == nil {
			t.Fatal("missing root #page element")
		}
		c, ok := style.ComputedFor(page)
		if !ok {
			t.Fatal("no computed style for root #page element")
		}
		if gotA := uint8(math.Round(float64(c.Background.A))); gotA != wantA {
			t.Fatalf("root #page background alpha = %d/255, want %d/255", gotA, wantA)
		}
	}

	env.User().Click(env.Screen().GetByID("nav-window"))

	// 0% preset: the fully transparent #page background is culled from painted
	// quads, so no opaque full-viewport quad may cover the window.
	env.User().Click(env.Screen().GetByID("btn-bg-opacity-0"))
	pageQuadAlpha(0)
	if got := countOpaqueFullViewportQuads(env.LastScene(), viewport); got != 0 {
		t.Fatalf("opaque full-viewport quads at 0%% background opacity = %d, want 0 "+
			"(Showcase must not paint an opaque PageBg over #page)", got)
	}

	// 65% preset: the #page quad keeps its tinted A ≈ 0.65 background and no
	// opaque full-viewport ShellPageStyle quad covers it.
	env.User().Click(env.Screen().GetByID("btn-bg-opacity-65"))
	pageQuadAlpha(166)
	if got := countOpaqueFullViewportQuads(env.LastScene(), viewport); got != 0 {
		t.Fatalf("opaque full-viewport quads at 65%% background opacity = %d, want 0 "+
			"(Showcase must not paint an opaque PageBg over #page)", got)
	}
}

// TestBackgroundOpacityChipsKeepTextCrisp verifies the Transparency card's
// background opacity chips implement Ghostty/Alacritty-style background-only opacity:
// clicking a preset tints the root #page quad background alpha (0.65, 0, 1.0)
// while the whole-window engine opacity stays at 1.0 and painted text glyphs
// remain fully opaque — unlike SetOpacity, which fades the entire window.
func TestBackgroundOpacityChipsKeepTextCrisp(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))

	env.User().Click(env.Screen().GetByID("nav-window"))
	domtest.Expect(t, env.GetNodeByID("bg-opacity-readout")).ToHaveExactTextContent("Auto")

	pal := struct{ Page style.Color }{Page: demoutil.PageBg}
	if env.Theme().Scheme == gfx.ColorSchemeDark {
		pal.Page = demoutil.DarkPageBg
	}
	// The page background alpha is verified on the root #page computed style:
	// a fully transparent page background (0%) is culled from painted quads
	// entirely, and click frames may only repaint the touched subtree.
	pageQuadAlpha := func(t *testing.T, wantA uint8, tinted bool) {
		t.Helper()
		store.log("test: force full repaint")
		env.Flush()
		page := env.GetNodeByID("page")
		if page == nil {
			t.Fatal("missing root #page element")
		}
		c, ok := style.ComputedFor(page)
		if !ok {
			t.Fatal("no computed style for root #page element")
		}
		gotA := uint8(math.Round(float64(c.Background.A)))
		if gotA != wantA {
			t.Fatalf("root #page background alpha = %d/255, want %d/255", gotA, wantA)
		}
		if tinted &&
			(c.Background.R != pal.Page.R || c.Background.G != pal.Page.G ||
				c.Background.B != pal.Page.B) {
			t.Fatalf(
				"root #page background = %+v, want the palette page tint %+v",
				c.Background,
				pal.Page,
			)
		}
	}
	expectCrispGlyphs := func(t *testing.T) {
		t.Helper()
		scene := env.LastScene()
		if len(scene.Glyphs) == 0 {
			t.Fatal("expected painted text glyphs in the recorded scene")
		}
		// Platforms without a native menu bar get a Kite-drawn one, whose
		// labels use a translucent chrome colour on purpose. Only the page's
		// own text has to stay crisp.
		var chrome geom.Rect
		if bar := env.GetNodeByID("kite-menubar"); bar != nil {
			chrome, _ = bar.GetBoundingClientRect()
		}
		for _, g := range scene.Glyphs {
			if chrome.Intersect(g.Bounds) == g.Bounds {
				continue
			}
			if g.Color.A != 1 {
				t.Fatalf("glyph color alpha = %v, want 1.0 "+
					"(background-only opacity must keep text crisp)", g.Color.A)
			}
		}
	}

	for _, tc := range []struct {
		id        string
		readout   string
		log       string
		pageAlpha uint8
		tinted    bool
	}{
		{
			"btn-bg-opacity-65", "65% (text crisp)",
			"MainWindow: background opacity -> 65%", 166, true,
		},
		{"btn-bg-opacity-0", "0% (text crisp)", "MainWindow: background opacity -> 0%", 0, true},
		{
			"btn-bg-opacity-100", "100% (text crisp)",
			"MainWindow: background opacity -> 100%", 255, true,
		},
		{"btn-bg-opacity-auto", "Auto", "MainWindow: background opacity -> Auto", 255, false},
	} {
		// The macOS TitleBar hint is appended only on darwin; match the preset
		// label as a prefix so the readout assertion holds on every platform.
		env.User().Click(env.Screen().GetByID(tc.id))
		readoutEl := env.GetNodeByID("bg-opacity-readout")
		if readoutEl == nil {
			t.Fatal("missing bg-opacity-readout element")
		}
		if got := readoutEl.TextContent(); !strings.HasPrefix(got, tc.readout) {
			t.Fatalf("bg-opacity-readout text = %q, want prefix %q", got, tc.readout)
		}
		domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
			ToHaveTextContent(tc.log)

		if got := env.Opacity(); got != 1.0 {
			t.Fatalf("after clicking %s, env.Opacity() = %v, want 1.0 "+
				"(background opacity must not fade the whole window)", tc.id, got)
		}
		pageQuadAlpha(t, tc.pageAlpha, tc.tinted)
		expectCrispGlyphs(t)
	}

	// With an active OS backdrop the Auto preset must return the page to a
	// fully transparent background (the historical backdrop behavior), while
	// explicit presets keep their tint regardless of the backdrop state.
	env.SetBackdropActive(true)
	env.SetBackdrop(gfx.BackdropWindow)
	pageQuadAlpha(t, 0, false)

	env.User().Click(env.Screen().GetByID("btn-bg-opacity-65"))
	pageQuadAlpha(t, 166, true)

	env.User().Click(env.Screen().GetByID("btn-bg-opacity-auto"))
	pageQuadAlpha(t, 0, false)
	expectCrispGlyphs(t)
}
