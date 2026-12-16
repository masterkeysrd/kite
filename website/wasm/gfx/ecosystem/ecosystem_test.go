package ecosystem_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/ecosystem"
)

var expectedEcosystemDemos = []string{
	"doc-flight",
	"doc-form",
}

func TestEcosystemDemosMountAndRenderSVG(t *testing.T) {
	got := demo.List()
	for _, want := range expectedEcosystemDemos {
		if !slices.Contains(got, want) {
			t.Fatalf("missing registered demo %q in %v", want, got)
		}
	}

	for _, name := range expectedEcosystemDemos {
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

func hasText(env *gfxtest.Environment, text string) bool {
	var visit func(dom.Node) bool
	visit = func(n dom.Node) bool {
		if n.Kind() == dom.KindText && n.TextContent() == text {
			return true
		}
		if el, ok := n.(dom.Element); ok && el.TextContent() == text {
			return true
		}
		for c := range n.ChildNodes() {
			if visit(c) {
				return true
			}
		}
		return false
	}
	return visit(env.Window.Document())
}

func findButton(t *testing.T, env *gfxtest.Environment, label string) dom.Element {
	t.Helper()
	var visit func(dom.Node) dom.Element
	visit = func(n dom.Node) dom.Element {
		if el, ok := n.(dom.Element); ok && el.TagName() == "button" && el.TextContent() == label {
			return el
		}
		for c := range n.ChildNodes() {
			if found := visit(c); found != nil {
				return found
			}
		}
		return nil
	}
	el := visit(env.Window.Document())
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

func TestEcosystemDemosInteractions(t *testing.T) {
	t.Run("doc-flight", func(t *testing.T) {
		spec, _ := demo.Lookup("doc-flight")
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
		})
		demo.Mount(spec, env.Window)
		env.Flush()

		if !hasText(env, "Inbox") {
			t.Fatal("expected Inbox screen initially")
		}
		clickEl(t, env, findButton(t, env, "Read message"))
		if !hasText(env, "Message: Build passed") {
			t.Fatal("expected Message: Build passed screen after Read message")
		}
		clickEl(t, env, findButton(t, env, "← Back"))
		if !hasText(env, "Inbox") {
			t.Fatal("expected Inbox screen after ← Back")
		}
	})

	t.Run("doc-form", func(t *testing.T) {
		spec, _ := demo.Lookup("doc-form")
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
		})
		demo.Mount(spec, env.Window)
		env.Flush()

		input := findByTag(t, env, "text-input").(*element.TextInputElement)
		if got := input.Value(); got != "Review notes" {
			t.Fatalf("initial title = %v, want Review notes", got)
		}

		// Focus the input, clear its value, and submit to trigger validation error.
		clickEl(t, env, input)
		env.Play("<Ctrl+a>", "<Backspace>")
		if got := input.Value(); got != "" {
			t.Fatalf("title after clearing = %q, want empty", got)
		}
		clickEl(t, env, findButton(t, env, "Save"))
		if !hasText(env, "Enter a title") {
			t.Fatal("expected validation error Enter a title")
		}

		// Discard resets back to initial value and clears the error.
		clickEl(t, env, findButton(t, env, "Discard edits"))
		if hasText(env, "Enter a title") {
			t.Fatal("expected form error cleared after Discard edits")
		}
		if got := input.Value(); got != "Review notes" {
			t.Fatalf("title after Discard = %v, want Review notes", got)
		}
	})
}
