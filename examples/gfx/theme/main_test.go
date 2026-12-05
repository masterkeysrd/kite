package main

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
)

func click(t *testing.T, env *gfxtest.Environment, id string) {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("missing bounds for %q", id)
	}
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
}

func mount(t *testing.T, scheme gfx.ColorScheme) *gfxtest.Environment {
	t.Helper()
	env := gfxtest.New(t, 520, 470, gfx.WithColorScheme(scheme))
	env.Render(App())
	return env
}

func pageBrightness(env *gfxtest.Environment) float32 {
	bg := env.LastScene().Quads[0].Background
	return (bg.R + bg.G + bg.B) / 3
}

func TestFollowsTheSystemByDefault(t *testing.T) {
	for _, tc := range []struct {
		scheme gfx.ColorScheme
		active string
		dark   bool
	}{
		{gfx.ColorSchemeDark, "dark", true},
		{gfx.ColorSchemeLight, "light", false},
		{gfx.ColorSchemeUnknown, "light", false},
	} {
		t.Run(tc.scheme.String(), func(t *testing.T) {
			env := mount(t, tc.scheme)
			gfxtest.Expect(t, env.GetNodeByID("active")).ToHaveTextContent("Active theme: " + tc.active)
			if got := pageBrightness(env) < 0.5; got != tc.dark {
				t.Errorf("page is dark = %v, want %v", got, tc.dark)
			}
		})
	}
}

func TestSystemChangeRestylesWhileFollowing(t *testing.T) {
	env := mount(t, gfx.ColorSchemeLight)
	gfxtest.Expect(t, env.GetNodeByID("status")).ToHaveTextContent("Following your system, which is light.")

	env.Engine.SetColorScheme(gfx.ColorSchemeDark)
	env.Flush()
	gfxtest.Expect(t, env.GetNodeByID("active")).ToHaveTextContent("Active theme: dark")
	gfxtest.Expect(t, env.GetNodeByID("status")).ToHaveTextContent("Following your system, which is dark.")
	if pageBrightness(env) >= 0.5 {
		t.Error("page did not turn dark")
	}
}

func TestManualChoiceOverridesTheSystem(t *testing.T) {
	env := mount(t, gfx.ColorSchemeDark)
	click(t, env, "choice-light")
	gfxtest.Expect(t, env.GetNodeByID("active")).ToHaveTextContent("Active theme: light")
	gfxtest.Expect(t, env.GetNodeByID("status")).ToHaveTextContent("Fixed to light. Your system is dark.")
	if pageBrightness(env) < 0.5 {
		t.Error("forcing Light left a dark page")
	}

	env.Engine.SetColorScheme(gfx.ColorSchemeLight)
	env.Flush()
	click(t, env, "choice-dark")
	env.Engine.SetColorScheme(gfx.ColorSchemeLight)
	env.Flush()
	gfxtest.Expect(t, env.GetNodeByID("active")).ToHaveTextContent("Active theme: dark")
	if pageBrightness(env) >= 0.5 {
		t.Error("a system change overrode the user's Dark choice")
	}

	click(t, env, "choice-system")
	gfxtest.Expect(t, env.GetNodeByID("active")).ToHaveTextContent("Active theme: light")
}

func TestChoicesAreKeyboardOperable(t *testing.T) {
	env := mount(t, gfx.ColorSchemeLight)
	env.GetNodeByID("choice-system").Focus()
	env.Play("<Tab>", "<Tab>", "<Enter>")
	gfxtest.Expect(t, env.GetNodeByID("active")).ToHaveTextContent("Active theme: dark")
}

func TestResolve(t *testing.T) {
	for _, tc := range []struct {
		c      choice
		system gfx.ColorScheme
		want   string
	}{
		{followSystem, gfx.ColorSchemeDark, "dark"},
		{followSystem, gfx.ColorSchemeLight, "light"},
		{followSystem, gfx.ColorSchemeUnknown, "light"},
		{forceDark, gfx.ColorSchemeLight, "dark"},
		{forceLight, gfx.ColorSchemeDark, "light"},
	} {
		if got := resolve(tc.c, tc.system).Name; got != tc.want {
			t.Errorf("resolve(%q, %v) = %s, want %s", tc.c, tc.system, got, tc.want)
		}
	}
}
