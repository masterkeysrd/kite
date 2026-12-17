package core_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/website/wasm/gfx/core"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

var stylingDemoPairs = []elementDemoPair{
	{
		name:       "doc-styling",
		reactive:   func() kitex.Node { return core.SaveButtonDemo() },
		imperative: func() dom.Element { return core.NewSaveButtonDemo() },
	},
	{
		name:       "doc-styling-when",
		reactive:   func() kitex.Node { return core.ConditionalStyleDemo() },
		imperative: func() dom.Element { return core.NewConditionalStyleDemo() },
	},
	{
		name:       "doc-styling-decoration",
		reactive:   func() kitex.Node { return core.DecorationCardsDemo() },
		imperative: func() dom.Element { return core.NewDecorationCardsDemo() },
	},
	{
		name:       "doc-styling-animation",
		reactive:   func() kitex.Node { return core.DeclarativeAnimationDemo() },
		imperative: func() dom.Element { return core.NewDeclarativeAnimationDemo() },
	},
	{
		name:       "doc-styling-scheme",
		reactive:   func() kitex.Node { return core.ColorSchemePanelDemo() },
		imperative: func() dom.Element { return core.NewColorSchemePanelDemo() },
	},
}

func findStylingPair(name string) elementDemoPair {
	for _, p := range stylingDemoPairs {
		if p.name == name {
			return p
		}
	}
	panic("unknown styling demo pair: " + name)
}

func computedStyleOf(t *testing.T, el dom.Element) style.Computed {
	t.Helper()
	cs, ok := style.ComputedFor(el)
	if !ok {
		t.Fatalf("missing computed style for %v", el.TagName())
	}
	return cs
}

func TestStylingDemosMountAndRenderBothVariants(t *testing.T) {
	registered := demo.List()

	for _, pair := range stylingDemoPairs {
		if !slices.Contains(registered, pair.name) {
			t.Fatalf("missing registered demo %q in %v", pair.name, registered)
		}
		spec, ok := demo.Lookup(pair.name)
		if !ok {
			t.Fatalf("demo %q not found", pair.name)
		}
		if spec.Width < 200 || spec.Width > 460 || spec.Height < 60 || spec.Height > 340 {
			t.Fatalf("demo %q size (%v, %v) outside expected bounds",
				pair.name, spec.Width, spec.Height)
		}

		t.Run(pair.name+"/registered", func(t *testing.T) {
			assertRendersScene(t, spec.Width, spec.Height, func(eng *offscreen.Window) {
				demo.Mount(spec, eng)
			})
		})

		t.Run(pair.name+"/reactive", func(t *testing.T) {
			assertRendersScene(t, spec.Width, spec.Height, func(eng *offscreen.Window) {
				ui.CreateRoot(eng.Document().Body()).Render(
					ui.Box.Style(demo.Default.Container, pair.reactive()),
				)
			})
		})

		t.Run(pair.name+"/imperative", func(t *testing.T) {
			assertRendersScene(t, spec.Width, spec.Height, func(eng *offscreen.Window) {
				eng.Body().AppendChild(element.Box(demo.Default.Container, pair.imperative()))
			})
		})
	}
}

func TestStylingDemosInteractions(t *testing.T) {
	mountBoth(t, "save-button", findStylingPair("doc-styling"), func(t *testing.T, env *gfxtest.Environment) {
		status := findByText(t, env, "Saved 0 times")
		save := findButton(t, env, "Save")
		toggle := findButton(t, env, "Disable")

		env.User().Click(save)
		domtest.Expect(t, status).ToHaveExactTextContent("Saved 1 times")

		env.User().Click(toggle)
		domtest.Expect(t, toggle).ToHaveExactTextContent("Enable")
		if got := computedStyleOf(t, save).Opacity; got != 0.45 {
			t.Fatalf("disabled Save opacity = %v, want 0.45", got)
		}
		if env.User().TryClick(save) == nil {
			t.Fatal("disabled save accepted")
		}
		domtest.Expect(t, status).ToHaveExactTextContent("Saved 1 times")

		env.User().Click(toggle)
		domtest.Expect(t, toggle).ToHaveExactTextContent("Disable")
		env.User().Click(save)
		domtest.Expect(t, status).ToHaveExactTextContent("Saved 2 times")
	})

	mountBoth(t, "conditional-merge", findStylingPair("doc-styling-when"), func(t *testing.T, env *gfxtest.Environment) {
		badge := findByText(t, env, "Build passing")
		toggle := findButton(t, env, "Toggle failure")

		passingBg := computedStyleOf(t, badge).Background
		if passingBg != style.Hex("#e6f6f2") {
			t.Fatalf("passing badge background = %+v, want #e6f6f2", passingBg)
		}

		env.User().Click(toggle)
		domtest.Expect(t, badge).ToHaveExactTextContent("Build failed")
		failedStyle := computedStyleOf(t, badge)
		if failedStyle.Background != style.Hex("#fef3c7") {
			t.Fatalf("failed badge background = %+v, want #fef3c7", failedStyle.Background)
		}
		if failedStyle.Padding.Left != 12 {
			t.Fatalf("merged badge lost base horizontal padding: got %v, want 12", failedStyle.Padding.Left)
		}

		env.User().Click(toggle)
		domtest.Expect(t, badge).ToHaveExactTextContent("Build passing")
		if got := computedStyleOf(t, badge).Background; got != passingBg {
			t.Fatalf("restored badge background = %+v, want %+v", got, passingBg)
		}
	})

	mountBoth(t, "decoration-cards", findStylingPair("doc-styling-decoration"), func(t *testing.T, env *gfxtest.Environment) {
		spec, _ := demo.Lookup("doc-styling-decoration")
		shadow := findByText(t, env, "Shadow")
		outline := findByText(t, env, "Outline")
		opacity := findByText(t, env, "Opacity")
		lifted := findByText(t, env, "Lifted")

		shadowCS := computedStyleOf(t, shadow)
		if shadowCS.Border.Radius.TopLeft != 10 || shadowCS.BoxShadow.Blur != 12 {
			t.Fatalf("unexpected Shadow card style: radius=%v blur=%v",
				shadowCS.Border.Radius.TopLeft, shadowCS.BoxShadow.Blur)
		}

		outlineCS := computedStyleOf(t, outline)
		if outlineCS.Outline.Width != 2 || outlineCS.Outline.Offset != 2 {
			t.Fatalf("unexpected Outline card style: %+v", outlineCS.Outline)
		}

		opacityCS := computedStyleOf(t, opacity)
		if opacityCS.Opacity != 0.55 {
			t.Fatalf("Opacity card opacity = %v, want 0.55", opacityCS.Opacity)
		}

		liftedCS := computedStyleOf(t, lifted)
		if liftedCS.Transform.TranslateY != style.Px(-4) {
			t.Fatalf("Lifted card TranslateY = %+v, want -4px", liftedCS.Transform.TranslateY)
		}

		rLifted := boundsOf(t, lifted)
		if rLifted.Origin.X+rLifted.Size.Width > spec.Width {
			t.Fatalf("Lifted card overflows viewport width %v: %+v", spec.Width, rLifted)
		}
	})

	mountBoth(t, "declarative-animation", findStylingPair("doc-styling-animation"), func(t *testing.T, env *gfxtest.Environment) {
		bar := env.GetNodeByID("sweep-bar")
		if bar == nil {
			t.Fatal("missing #sweep-bar")
		}
		toggle := findButton(t, env, "Pause")
		status := findByText(t, env, "Running (paint-only)")

		if computedStyleOf(t, bar).Animation == nil {
			t.Fatal("expected active declarative animation on initial render")
		}

		env.User().Click(toggle)
		domtest.Expect(t, toggle).ToHaveExactTextContent("Resume")
		domtest.Expect(t, status).ToHaveExactTextContent("Paused")
		if computedStyleOf(t, bar).Animation != nil {
			t.Fatal("expected nil animation while paused")
		}

		env.User().Click(toggle)
		domtest.Expect(t, toggle).ToHaveExactTextContent("Pause")
		domtest.Expect(t, status).ToHaveExactTextContent("Running (paint-only)")
		if computedStyleOf(t, bar).Animation == nil {
			t.Fatal("expected active declarative animation after resume")
		}
	})

	mountBoth(t, "color-scheme", findStylingPair("doc-styling-scheme"), func(t *testing.T, env *gfxtest.Environment) {
		card := env.GetNodeByID("scheme-card")
		if card == nil {
			t.Fatal("missing #scheme-card")
		}
		darkBtn := findButton(t, env, "Dark")
		lightBtn := findButton(t, env, "Light")
		title := findByText(t, env, "Light surface")

		if got := computedStyleOf(t, card).Background; got != style.White {
			t.Fatalf("initial card background = %+v, want white", got)
		}

		env.User().Click(darkBtn)
		domtest.Expect(t, title).ToHaveExactTextContent("Dark surface")
		if got := computedStyleOf(t, card).Background; got != style.Hex("#16262d") {
			t.Fatalf("dark card background = %+v, want #16262d", got)
		}

		env.User().Click(lightBtn)
		domtest.Expect(t, title).ToHaveExactTextContent("Light surface")
		if got := computedStyleOf(t, card).Background; got != style.White {
			t.Fatalf("light card background = %+v, want white", got)
		}
	})
}
