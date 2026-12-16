package kitex_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/kitex"
)

var expectedKitexDemos = []string{
	"doc-kitex-card",
	"doc-kitex-context",
	"doc-kitex-error-boundary",
	"doc-kitex-ref",
	"doc-kitex-state",
}

func TestKitexDemosMountAndRenderSVG(t *testing.T) {
	got := demo.List()
	for _, want := range expectedKitexDemos {
		if !slices.Contains(got, want) {
			t.Fatalf("missing registered demo %q in %v", want, got)
		}
	}

	for _, name := range expectedKitexDemos {
		t.Run(name, func(t *testing.T) {
			spec, ok := demo.Lookup(name)
			if !ok {
				t.Fatalf("demo %q not found", name)
			}
			if spec.Width < 200 || spec.Width > 460 || spec.Height < 60 || spec.Height > 340 {
				t.Fatalf("demo %q size (%v, %v) outside expected bounds", name, spec.Width, spec.Height)
			}

			recorder := new(gfxtest.Recorder)
			eng := offscreen.New(offscreen.Config{
				Width:       spec.Width,
				Height:      spec.Height,
				ScaleFactor: 2,
				Frames:      recorder,
			})
			defer eng.Close()

			demo.Mount(spec, eng)
			eng.Flush()
			if err := eng.Err(); err != nil {
				t.Fatalf("engine error for %q: %v", name, err)
			}

			scene := recorder.LastScene()
			if scene.CommandCount == 0 || len(scene.Rects) == 0 || len(scene.Glyphs) == 0 {
				t.Fatalf("demo %q rendered incomplete scene: commands=%d quads=%d glyphs=%d",
					name, scene.CommandCount, len(scene.Rects), len(scene.Glyphs))
			}

			svg := recorder.DumpSVG()
			if !strings.HasPrefix(svg, "<svg") || !strings.Contains(svg, "</svg>") {
				t.Fatalf("demo %q produced invalid SVG", name)
			}
		})
	}
}

func findElement(env *gfxtest.Environment, match func(dom.Element) bool) dom.Element {
	var visit func(dom.Node) dom.Element
	visit = func(n dom.Node) dom.Element {
		for c := range n.ChildNodes() {
			if found := visit(c); found != nil {
				return found
			}
		}
		if el, ok := n.(dom.Element); ok && match(el) {
			return el
		}
		return nil
	}
	return visit(env.Window.Document())
}

func findByText(t *testing.T, env *gfxtest.Environment, text string) dom.Element {
	t.Helper()
	el := findElement(env, func(el dom.Element) bool {
		return el.TextContent() == text
	})
	if el == nil {
		t.Fatalf("missing element with text %q", text)
	}
	return el
}

func findButton(t *testing.T, env *gfxtest.Environment, label string) dom.Element {
	t.Helper()
	el := findElement(env, func(el dom.Element) bool {
		return el.TagName() == "button" && el.TextContent() == label
	})
	if el == nil {
		t.Fatalf("missing button %q", label)
	}
	return el
}

func findByTag(t *testing.T, env *gfxtest.Environment, tag string) dom.Element {
	t.Helper()
	el := findElement(env, func(el dom.Element) bool {
		return el.TagName() == tag
	})
	if el == nil {
		t.Fatalf("missing tag %q", tag)
	}
	return el
}

func clickEl(t *testing.T, env *gfxtest.Environment, el dom.Element) {
	t.Helper()
	r, ok := el.GetBoundingClientRect()
	if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 {
		t.Fatalf("element %v has invalid bounds: %+v ok=%v", el.TagName(), r, ok)
	}
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
}

func TestKitexDemosInteractions(t *testing.T) {
	t.Run("doc-kitex-card", func(t *testing.T) {
		spec, _ := demo.Lookup("doc-kitex-card")
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
		})
		demo.Mount(spec, env.Window)
		env.Flush()

		heading := findByText(t, env, "Tasks")
		shipBefore := findByText(t, env, "Ship")

		clickEl(t, env, findButton(t, env, "Reorder"))
		firstItem := heading.NextSibling()
		if firstItem == nil || firstItem.TextContent() != "Ship" {
			t.Fatalf("expected Ship moved to front, got %v", firstItem)
		}
		if firstItem != shipBefore {
			t.Fatalf("expected keyed Ship node preserved across reorder")
		}
	})

	t.Run("doc-kitex-ref", func(t *testing.T) {
		spec, _ := demo.Lookup("doc-kitex-ref")
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
		})
		demo.Mount(spec, env.Window)
		env.Flush()

		input := findByTag(t, env, "text-input")
		clickEl(t, env, findButton(t, env, "Focus input"))
		focused := env.Window.Document().CurrentFocus()
		if focused != input {
			t.Fatalf("expected input focused, got %v", focused)
		}
	})

	t.Run("doc-kitex-error-boundary", func(t *testing.T) {
		spec, _ := demo.Lookup("doc-kitex-error-boundary")
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
		})
		demo.Mount(spec, env.Window)
		env.Flush()

		assertInBounds := func(el dom.Element) {
			t.Helper()
			r, ok := el.GetBoundingClientRect()
			if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 {
				t.Fatalf("element %q has invalid bounds: %+v ok=%v", el.TextContent(), r, ok)
			}
			if r.Origin.X+r.Size.Width > spec.Width || r.Origin.Y+r.Size.Height > spec.Height {
				t.Fatalf("element %q clipped outside (%v, %v): %+v", el.TextContent(), spec.Width, spec.Height, r)
			}
		}

		findByText(t, env, "Preview: Doc A")
		assertInBounds(findByText(t, env, "Errors caught: 0"))

		clickEl(t, env, findButton(t, env, "Crash preview"))
		assertInBounds(findByText(t, env, "Crashed: cannot render Doc A"))
		assertInBounds(findByText(t, env, "Errors caught: 1"))

		clickEl(t, env, findButton(t, env, "Retry preview"))
		findByText(t, env, "Preview: Doc A")

		clickEl(t, env, findButton(t, env, "Crash preview"))
		assertInBounds(findByText(t, env, "Errors caught: 2"))

		clickEl(t, env, findButton(t, env, "Doc B"))
		findByText(t, env, "Preview: Doc B")
		findButton(t, env, "Crash preview")
	})

	t.Run("doc-kitex-state", func(t *testing.T) {
		spec, _ := demo.Lookup("doc-kitex-state")
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
		})
		demo.Mount(spec, env.Window)
		env.Flush()

		card := findButton(t, env, "Increment").ParentElement().ParentElement()
		if got := card.FirstChild().TextContent(); got != "Count: 0" {
			t.Fatalf("initial count = %q, want Count: 0", got)
		}
		clickEl(t, env, findButton(t, env, "Increment"))
		if got := card.FirstChild().TextContent(); got != "Count: 1" {
			t.Fatalf("count after Increment = %q, want Count: 1", got)
		}
		clickEl(t, env, findButton(t, env, "Reset"))
		if got := card.FirstChild().TextContent(); got != "Count: 0" {
			t.Fatalf("count after Reset = %q, want Count: 0", got)
		}
	})

	t.Run("doc-kitex-context", func(t *testing.T) {
		spec, _ := demo.Lookup("doc-kitex-context")
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
		})
		demo.Mount(spec, env.Window)
		env.Flush()

		toggle := findButton(t, env, "Change theme")
		view := toggle.ParentElement()
		if got := view.FirstChild().TextContent(); got != "Theme: Light" {
			t.Fatalf("initial theme = %q, want Theme: Light", got)
		}
		clickEl(t, env, toggle)
		if got := view.FirstChild().TextContent(); got != "Theme: Dark" {
			t.Fatalf("toggled theme = %q, want Theme: Dark", got)
		}
	})
}
