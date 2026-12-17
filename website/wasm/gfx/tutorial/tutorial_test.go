package tutorial

import (
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

var expectedDemos = []string{
	"learn-ui",
	"learn-interactive",
	"learn-form",
	"learn-state",
	"learn-async",
	"learn-navigation",
}

func TestTutorialDemosRenderWithRecorder(t *testing.T) {
	for _, name := range expectedDemos {
		t.Run(name, func(t *testing.T) {
			spec, ok := demo.Lookup(name)
			if !ok {
				t.Fatalf("demo %q is not registered", name)
			}
			if spec.Width < 420 || spec.Width > 460 || spec.Height < 240 || spec.Height > 340 {
				t.Fatalf("demo %q size %.0fx%.0f outside expected 420-460 x 240-340 range",
					name, spec.Width, spec.Height)
			}

			rec := new(gfxtest.Recorder)
			eng := offscreen.New(offscreen.Config{
				Width:  spec.Width,
				Height: spec.Height,
				Frames: rec,
			})
			defer eng.Close()

			demo.Mount(spec, eng)
			eng.Flush()
			if err := eng.Err(); err != nil {
				t.Fatalf("engine error: %v", err)
			}

			scene := rec.LastScene()
			if scene.CommandCount == 0 || len(scene.Rects) == 0 || len(scene.Glyphs) == 0 {
				t.Fatalf("expected non-empty scene for %q, got commands=%d quads=%d glyphs=%d",
					name, scene.CommandCount, len(scene.Rects), len(scene.Glyphs))
			}
			if svg := rec.DumpSVG(); !strings.Contains(svg, "<svg") || len(svg) < 100 {
				t.Fatalf("expected non-empty SVG output for %q", name)
			}
		})
	}
}

func TestLearnUIStep(t *testing.T) {
	spec, env := mountTutorialDemo(t, "learn-ui")
	domtest.Expect(t, visibleElement(t, env, spec, "ui-summary")).
		ToHaveExactTextContent("2 open · 1 done")

	for _, tc := range []struct {
		rowID, titleID, title string
	}{
		{"ui-task-1", "task-title-1", "Learn Kite"},
		{"ui-task-2", "task-title-2", "Ship the guide"},
		{"ui-task-3", "task-title-3", "Review notes"},
	} {
		visibleElement(t, env, spec, tc.rowID)
		domtest.Expect(t, visibleElement(t, env, spec, tc.titleID)).ToHaveExactTextContent(tc.title)
	}
	domtest.Expect(t, visibleElement(t, env, spec, "task-urgent-2")).
		ToHaveExactTextContent("Urgent")
	domtest.Expect(t, visibleElement(t, env, spec, "task-done-3")).ToHaveExactTextContent("Done")
}

func TestLearnInteractiveStep(t *testing.T) {
	spec, env := mountTutorialDemo(t, "learn-interactive")
	domtest.Expect(t, visibleElement(t, env, spec, "interactive-summary")).
		ToHaveExactTextContent("2 open · 1 done")

	env.User().Click(visibleElement(t, env, spec, "task-row-1"))
	domtest.Expect(t, visibleElement(t, env, spec, "interactive-summary")).
		ToHaveExactTextContent("1 open · 2 done")
	domtest.Expect(t, visibleElement(t, env, spec, "task-done-1")).ToHaveExactTextContent("Done")

	env.User().Click(visibleElement(t, env, spec, "filter-done"))
	if env.GetNodeByID("task-row-2") != nil {
		t.Fatal("expected urgent open task-row-2 to be filtered out under Done")
	}
	visibleElement(t, env, spec, "task-row-1")
	visibleElement(t, env, spec, "task-row-3")

	env.User().Click(visibleElement(t, env, spec, "filter-open"))
	visibleElement(t, env, spec, "task-row-2")
	if env.GetNodeByID("task-row-1") != nil || env.GetNodeByID("task-row-3") != nil {
		t.Fatal("expected completed tasks to be filtered out under Open")
	}

	env.User().Click(visibleElement(t, env, spec, "filter-all"))
	visibleElement(t, env, spec, "task-row-1")
	visibleElement(t, env, spec, "task-row-2")
	visibleElement(t, env, spec, "task-row-3")
}

func TestLearnFormStep(t *testing.T) {
	spec, env := mountTutorialDemo(t, "learn-form")
	domtest.Expect(t, visibleElement(t, env, spec, "form-summary")).
		ToHaveExactTextContent("2 open · 1 done")

	// Empty submit shows validation message.
	env.User().Click(visibleElement(t, env, spec, "task-add-btn"))
	domtest.Expect(t, visibleElement(t, env, spec, "task-form-error")).
		ToHaveExactTextContent("Enter a task title first.")

	// Type a valid task, mark Urgent, and submit.
	env.User().Click(visibleElement(t, env, spec, "task-title-input"))
	env.Play("Publish")
	env.User().Click(visibleElement(t, env, spec, "task-urgent-checkbox"))
	env.User().Click(visibleElement(t, env, spec, "task-add-btn"))

	if env.GetNodeByID("task-form-error") != nil {
		t.Fatal("expected validation error to clear after valid submit")
	}
	domtest.Expect(t, visibleElement(t, env, spec, "form-summary")).
		ToHaveExactTextContent("3 open · 1 done")
	visibleElement(t, env, spec, "task-row-4")
	domtest.Expect(t, visibleElement(t, env, spec, "task-title-4")).
		ToHaveExactTextContent("Publish")
	domtest.Expect(t, visibleElement(t, env, spec, "task-urgent-4")).
		ToHaveExactTextContent("Urgent")

	// Draft input and urgent checkbox should be reset.
	domtest.Expect(t, env.GetNodeByID("task-title-input")).ToHaveValue("")
	domtest.Expect(t, env.GetNodeByID("task-urgent-checkbox")).
		ToBeChecked(false, "expected Urgent checkbox to reset after submit")
}

func TestLearnStateStep(t *testing.T) {
	spec, env := mountTutorialDemo(t, "learn-state")
	domtest.Expect(t, visibleElement(t, env, spec, "state-summary")).
		ToHaveExactTextContent("2 open · 1 done")

	env.User().Click(visibleElement(t, env, spec, "task-row-1"))
	domtest.Expect(t, visibleElement(t, env, spec, "state-summary")).
		ToHaveExactTextContent("1 open · 2 done")
	domtest.Expect(t, visibleElement(t, env, spec, "task-done-1")).
		ToHaveExactTextContent("Done")
}

func TestLearnAsyncStep(t *testing.T) {
	spec, env := mountTutorialDemo(t, "learn-async")
	domtest.Expect(t, visibleElement(t, env, spec, "async-status")).
		ToHaveExactTextContent("Syncing...")
	domtest.Expect(t, visibleElement(t, env, spec, "async-loading")).
		ToHaveExactTextContent("Loading tasks...")

	waitForElementText(t, env, "async-status", "Sync #1", 2*time.Second)
	visibleElement(t, env, spec, "task-row-1")
	visibleElement(t, env, spec, "task-row-2")
	visibleElement(t, env, spec, "task-row-3")

	env.User().Click(visibleElement(t, env, spec, "async-refresh-btn"))
	domtest.Expect(t, visibleElement(t, env, spec, "async-status")).
		ToHaveExactTextContent("Syncing...")

	waitForElementText(t, env, "async-status", "Sync #2", 2*time.Second)
}

func TestLearnNavigationStep(t *testing.T) {
	spec, env := mountTutorialDemo(t, "learn-navigation")
	domtest.Expect(t, visibleElement(t, env, spec, "nav-list-summary")).
		ToHaveExactTextContent("List · 2 open")
	domtest.Expect(t, visibleElement(t, env, spec, "nav-list-subtitle")).
		ToHaveExactTextContent("Select a task to inspect (1 done):")

	env.User().Click(visibleElement(t, env, spec, "task-row-1"))
	domtest.Expect(t, visibleElement(t, env, spec, "nav-detail-badge")).
		ToHaveExactTextContent("Detail Screen")
	domtest.Expect(t, visibleElement(t, env, spec, "detail-title")).
		ToHaveExactTextContent("Learn Kite")
	domtest.Expect(t, visibleElement(t, env, spec, "detail-meta")).
		ToHaveExactTextContent("Normal · Open")

	scene := env.LastScene()
	if scene.CommandCount == 0 || len(scene.Glyphs) == 0 {
		t.Fatalf("expected non-empty DetailScreen scene, got commands=%d glyphs=%d", scene.CommandCount, len(scene.Glyphs))
	}

	env.User().Click(visibleElement(t, env, spec, "detail-toggle-btn"))
	domtest.Expect(t, visibleElement(t, env, spec, "detail-meta")).
		ToHaveExactTextContent("Normal · Done")

	env.User().Click(visibleElement(t, env, spec, "detail-back-btn"))
	domtest.Expect(t, visibleElement(t, env, spec, "nav-list-summary")).
		ToHaveExactTextContent("List · 1 open")
	domtest.Expect(t, visibleElement(t, env, spec, "task-done-1")).ToHaveExactTextContent("Done")
}

func mountTutorialDemo(t *testing.T, name string) (demo.Spec, *gfxtest.Environment) {
	t.Helper()
	spec, ok := demo.Lookup(name)
	if !ok {
		t.Fatalf("demo %q not registered", name)
	}
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: spec.Width, Height: spec.Height},
	})
	uitest.Mount(t, env, spec.Node())
	return spec, env
}

func visibleElement(t *testing.T, env *gfxtest.Environment, spec demo.Spec, id string) dom.Element {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r, ok := el.GetBoundingClientRect()
	viewport := geom.Rect{Size: geom.Size{Width: spec.Width, Height: spec.Height}}
	if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 || r.Intersect(viewport) != r {
		t.Fatalf("element %q (%+v) is outside %.0fx%.0f viewport", id, r, spec.Width, spec.Height)
	}
	return el
}

func waitForElementText(t *testing.T, env *gfxtest.Environment, id, want string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		env.Flush()
		if el := env.GetNodeByID(id); el != nil && strings.Contains(el.TextContent(), want) {
			return
		}
		if time.Now().After(deadline) {
			got := ""
			if el := env.GetNodeByID(id); el != nil {
				got = el.TextContent()
			}
			t.Fatalf("timed out waiting for #%s to contain %q (got %q)", id, want, got)
		}
		time.Sleep(25 * time.Millisecond)
	}
}
