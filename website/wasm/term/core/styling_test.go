package core_test

import (
	"image/color"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/website/wasm/term/core"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
)

type stylingDemoCase struct {
	name       string
	reactive   func() kitex.Node
	imperative func() dom.Element
	wantTexts  []string
}

var stylingDemoCases = []stylingDemoCase{
	{
		name:       "doc-styling",
		reactive:   func() kitex.Node { return core.SaveButton() },
		imperative: core.SaveButtonElement,
		wantTexts:  []string{"Save"},
	},
	{
		name:       "doc-styling-when",
		reactive:   func() kitex.Node { return core.ConditionalStyles() },
		imperative: core.ConditionalStylesElement,
		wantTexts:  []string{"Build passing", "Toggle failure"},
	},
	{
		name:       "doc-styling-borders",
		reactive:   func() kitex.Node { return core.BorderPresets() },
		imperative: core.BorderPresetsElement,
		wantTexts:  []string{"Single", "Rounded", "Double", "Empty"},
	},
	{
		name:       "doc-styling-scheme",
		reactive:   func() kitex.Node { return core.ColorSchemePanel() },
		imperative: core.ColorSchemePanelElement,
		wantTexts:  []string{"Panel", "Dark", "Light"},
	},
}

func findScreenText(t *testing.T, env *termtest.Environment, target string) (int, int) {
	t.Helper()
	lines := termtest.ExpectScreen(t, env).Lines()
	for y, line := range lines {
		before, _, found := strings.Cut(line, target)
		if !found {
			continue
		}
		x := len([]rune(before)) + len([]rune(target))/2
		return x, y
	}
	t.Fatalf("text %q not found on screen:\n%s", target, strings.Join(lines, "\n"))
	return 0, 0
}

func expectTextBackground(t *testing.T, env *termtest.Environment, target string, want color.Color) {
	t.Helper()
	x, y := findScreenText(t, env, target)
	termtest.ExpectScreen(t, env).Region(x, y, 1, 1).ToHaveBackground(want)
}

func TestStylingDemosMountAndRender(t *testing.T) {
	for _, tc := range stylingDemoCases {
		spec, ok := demo.Lookup(tc.name)
		if !ok {
			t.Fatalf("demo %q not registered", tc.name)
		}

		t.Run(tc.name+"/reactive", func(t *testing.T) {
			env := mountVariant(t, spec, tc.reactive, nil)
			screen := termtest.ExpectScreen(t, env)
			for _, want := range tc.wantTexts {
				screen.ToContainText(want)
			}
		})

		t.Run(tc.name+"/imperative", func(t *testing.T) {
			env := mountVariant(t, spec, nil, tc.imperative)
			screen := termtest.ExpectScreen(t, env)
			for _, want := range tc.wantTexts {
				screen.ToContainText(want)
			}
		})
	}
}

func TestStylingDemoInteractions(t *testing.T) {
	variants := func(tc stylingDemoCase) []struct {
		label      string
		reactive   func() kitex.Node
		imperative func() dom.Element
	} {
		return []struct {
			label      string
			reactive   func() kitex.Node
			imperative func() dom.Element
		}{
			{label: "reactive", reactive: tc.reactive},
			{label: "imperative", imperative: tc.imperative},
		}
	}

	lookup := func(t *testing.T, name string) (stylingDemoCase, demo.Spec) {
		t.Helper()
		spec, ok := demo.Lookup(name)
		if !ok {
			t.Fatalf("demo %q not registered", name)
		}
		for _, tc := range stylingDemoCases {
			if tc.name == name {
				return tc, spec
			}
		}
		t.Fatalf("demo case %q not found", name)
		return stylingDemoCase{}, spec
	}

	t.Run("save-button-states", func(t *testing.T) {
		tc, spec := lookup(t, "doc-styling")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				x, y := findScreenText(t, env, "Save")

				expectTextBackground(t, env, "Save", style.Hex("#163a59"))

				env.Click(0, 0)
				env.Flush()
				expectTextBackground(t, env, "Save", style.Hex("#182235"))

				env.MouseMove(x, y)
				env.Flush()
				expectTextBackground(t, env, "Save", style.Hex("#163a59"))

				env.MouseDown(x, y, event.ButtonLeft)
				env.Flush()
				expectTextBackground(t, env, "Save", style.Hex("#1e496e"))

				env.MouseUp(x, y, event.ButtonLeft)
				env.Flush()
				expectTextBackground(t, env, "Save", style.Hex("#163a59"))
			})
		}
	})

	t.Run("conditional-when", func(t *testing.T) {
		tc, spec := lookup(t, "doc-styling-when")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				termtest.ExpectScreen(t, env).ToContainText("Build passing")
				expectTextBackground(t, env, "Build passing", style.Hex("#12352c"))

				env.User().Click(env.Screen().GetByText("Toggle failure"))
				termtest.ExpectScreen(t, env).ToContainText("Build failed")
				expectTextBackground(t, env, "Build failed", style.Hex("#362b14"))

				env.User().Click(env.Screen().GetByText("Toggle failure"))
				termtest.ExpectScreen(t, env).ToContainText("Build passing")
				expectTextBackground(t, env, "Build passing", style.Hex("#12352c"))
			})
		}
	})

	t.Run("border-presets", func(t *testing.T) {
		tc, spec := lookup(t, "doc-styling-borders")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				screen := termtest.ExpectScreen(t, env)
				screen.
					ToContainText("┌").
					ToContainText("╭").
					ToContainText("╔")
				for _, card := range []string{"Single", "Rounded", "Double", "Empty"} {
					expectTextBackground(t, env, card, style.Hex("#111a2e"))
				}
			})
		}
	})

	t.Run("color-scheme", func(t *testing.T) {
		tc, spec := lookup(t, "doc-styling-scheme")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				termtest.ExpectScreen(t, env).ToContainText("Panel")
				expectTextBackground(t, env, "Panel", style.Hex("#111a2e"))

				env.User().Click(env.Screen().GetByText("Light"))
				termtest.ExpectScreen(t, env).ToContainText("Light panel")
				expectTextBackground(t, env, "Light panel", style.Hex("#fafafa"))

				env.User().Click(env.Screen().GetByText("Dark"))
				termtest.ExpectScreen(t, env).ToContainText("Dark panel")
				expectTextBackground(t, env, "Dark panel", style.Hex("#111a2e"))
			})
		}
	})
}
