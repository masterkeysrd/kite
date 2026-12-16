package core_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/core"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

var expectedCoreDemos = []string{
	"doc-animation",
	"doc-animation-color",
	"doc-animation-grid",
	"doc-events",
	"doc-events-focus",
	"doc-events-key",
	"doc-layout-flex",
	"doc-layout-grid",
	"doc-layout-list",
	"doc-layout-scroll",
	"doc-layout-table",
}

func TestCoreDemosMountAndRenderSVG(t *testing.T) {
	got := demo.List()
	for _, want := range expectedCoreDemos {
		if !slices.Contains(got, want) {
			t.Fatalf("missing registered demo %q in %v", want, got)
		}
	}

	for _, name := range expectedCoreDemos {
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

func boundsOf(t *testing.T, el dom.Element) geom.Rect {
	t.Helper()
	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("element %v not laid out", el.TagName())
	}
	return r
}

func TestCoreDemosInteractions(t *testing.T) {
	t.Run("doc-events-key", func(t *testing.T) {
		spec, _ := demo.Lookup("doc-events-key")
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
		})
		demo.Mount(spec, env.Window)
		env.Flush()

		status := findByText(t, env, "Press Enter or Esc")
		domtest.Expect(t, status).ToHaveTextContent("Press Enter or Esc")
		env.Play("<Enter>")
		domtest.Expect(t, status).ToHaveTextContent("Matched Enter")
		env.Play("<Esc>")
		domtest.Expect(t, status).ToHaveTextContent("Matched Esc")
		clickEl(t, env, findButton(t, env, "Clear"))
		domtest.Expect(t, status).ToHaveTextContent("Cleared")
	})

	t.Run("doc-events-focus", func(t *testing.T) {
		spec, _ := demo.Lookup("doc-events-focus")
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
		})
		demo.Mount(spec, env.Window)
		env.Flush()

		status := findByText(t, env, "Drawer closed")
		domtest.Expect(t, status).ToHaveTextContent("Drawer closed")
		clickEl(t, env, findButton(t, env, "Open drawer"))
		domtest.Expect(t, status).ToHaveTextContent("Drawer open")
		clickEl(t, env, findButton(t, env, "Confirm"))
		domtest.Expect(t, status).ToHaveTextContent("Confirmed")
		clickEl(t, env, findButton(t, env, "Cancel"))
		domtest.Expect(t, status).ToHaveTextContent("Drawer closed")
	})

	t.Run("doc-events", func(t *testing.T) {
		spec, _ := demo.Lookup("doc-events")
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
		})
		demo.Mount(spec, env.Window)
		env.Flush()

		trace := findByText(t, env, "Click Trace click to watch each phase.")
		clickEl(t, env, findButton(t, env, "Trace click"))
		domtest.Expect(t, trace).ToHaveTextContent("1. Capture")
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			env.Flush()
			if strings.Contains(trace.TextContent(), "3. Bubble") {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		domtest.Expect(t, trace).ToHaveTextContent("1. Capture → 2. Target → 3. Bubble")
	})

	t.Run("doc-layout-flex", func(t *testing.T) {
		spec, _ := demo.Lookup("doc-layout-flex")
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
		})
		demo.Mount(spec, env.Window)
		env.Flush()

		status := findByText(t, env, "All changes saved")
		publish := findButton(t, env, "Publish")

		rStatus := boundsOf(t, status)
		rPublish := boundsOf(t, publish)
		if rPublish.Origin.X <= rStatus.Origin.X {
			t.Fatalf("expected row layout initially: status=%+v publish=%+v", rStatus, rPublish)
		}

		clickEl(t, env, findButton(t, env, "Switch axis"))
		rStatus = boundsOf(t, status)
		rPublish = boundsOf(t, publish)
		if rPublish.Origin.Y <= rStatus.Origin.Y {
			t.Fatalf("expected column layout after toggle: status=%+v publish=%+v", rStatus, rPublish)
		}

		clickEl(t, env, publish)
		domtest.Expect(t, status).ToHaveTextContent("Published")
	})

	t.Run("doc-layout-list", func(t *testing.T) {
		spec, _ := demo.Lookup("doc-layout-list")
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
		})
		demo.Mount(spec, env.Window)
		env.Flush()

		findByTag(t, env, "ul")
		nextBtn := findButton(t, env, "Next marker")
		clickEl(t, env, nextBtn)
		findByTag(t, env, "ul")
		clickEl(t, env, nextBtn)
		findByTag(t, env, "ol")
		clickEl(t, env, nextBtn)
		findByTag(t, env, "ul")
	})

	t.Run("doc-layout-scroll", func(t *testing.T) {
		spec, _ := demo.Lookup("doc-layout-scroll")
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
		})
		demo.Mount(spec, env.Window)
		env.Flush()

		pane := findByText(t, env, "Queued").ParentElement()
		clickEl(t, env, findButton(t, env, "Next line"))
		_, y := pane.Scroll()
		if y <= 0 {
			t.Fatalf("expected positive scroll Y after Next line, got %v", y)
		}
		clickEl(t, env, findButton(t, env, "Back to top"))
		_, y = pane.Scroll()
		if y != 0 {
			t.Fatalf("expected scroll Y = 0 after Back to top, got %v", y)
		}
	})
}
