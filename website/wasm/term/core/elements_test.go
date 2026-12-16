package core_test

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
	"github.com/masterkeysrd/kite/website/wasm/term/core"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
)

type elementDemoCase struct {
	name       string
	reactive   func() kitex.Node
	imperative func() dom.Element
	wantTexts  []string
}

var elementDemoCases = []elementDemoCase{
	{
		name:       "doc-elements-login",
		reactive:   func() kitex.Node { return core.LoginForm() },
		imperative: core.LoginFormElement,
		wantTexts:  []string{"Password", "Enter password", "Sign in", "Enter a password"},
	},
	{
		name:       "doc-elements-button",
		reactive:   func() kitex.Node { return core.ButtonDemo() },
		imperative: core.ButtonDemoElement,
		wantTexts:  []string{"Deploy", "Disable", "Pressed 0 times"},
	},
	{
		name:       "doc-elements-input",
		reactive:   func() kitex.Node { return core.InputDemo() },
		imperative: core.InputDemoElement,
		wantTexts:  []string{"Branch name", "0 chars"},
	},
	{
		name:       "doc-elements-textarea",
		reactive:   func() kitex.Node { return core.TextAreaDemo() },
		imperative: core.TextAreaDemoElement,
		wantTexts:  []string{"Fix build", "Add tests", "Lines: 2"},
	},
	{
		name:       "doc-elements-checkbox",
		reactive:   func() kitex.Node { return core.CheckboxDemo() },
		imperative: core.CheckboxDemoElement,
		wantTexts:  []string{"[ ]", "Email alerts", "Notifications: Off"},
	},
	{
		name:       "doc-elements-radio",
		reactive:   func() kitex.Node { return core.RadioDemo() },
		imperative: core.RadioDemoElement,
		wantTexts:  []string{"(•)", "Daily", "Weekly", "Never", "Digest: daily"},
	},
	{
		name:       "doc-elements-select",
		reactive:   func() kitex.Node { return core.SelectDemo() },
		imperative: core.SelectDemoElement,
		wantTexts:  []string{"Europe", "Selected value: eu"},
	},
	{
		name:       "doc-elements-label",
		reactive:   func() kitex.Node { return core.LabelDemo() },
		imperative: core.LabelDemoElement,
		wantTexts:  []string{"Send release notes", "Your name", "Type here"},
	},
	{
		name:       "doc-elements-form",
		reactive:   func() kitex.Node { return core.FormDemo() },
		imperative: core.FormDemoElement,
		wantTexts:  []string{"Username", "Admin", "Submit", "Fill", "Reset", "Edit fields or Fill"},
	},
	{
		name:       "doc-elements-lists",
		reactive:   func() kitex.Node { return core.ListsDemo() },
		imperative: core.ListsDemoElement,
		wantTexts:  []string{"Requirements", "Go toolchain", "Git", "Release steps", "1.", "Build the binary", "2.", "Run the tests"},
	},
	{
		name:       "doc-elements-table",
		reactive:   func() kitex.Node { return core.TableDemo() },
		imperative: core.TableDemoElement,
		wantTexts:  []string{"Platform", "Job", "Linux", "Build", "Test", "2 jobs"},
	},
	{
		name:       "doc-elements-overlay",
		reactive:   func() kitex.Node { return core.OverlayDemo() },
		imperative: core.OverlayDemoElement,
		wantTexts:  []string{"Help"},
	},
	{
		name:       "doc-elements-dialog",
		reactive:   func() kitex.Node { return core.DialogDemo() },
		imperative: core.DialogDemoElement,
		wantTexts:  []string{"About"},
	},
}

func mountVariant(t *testing.T, spec demo.Spec, reactive func() kitex.Node, imperative func() dom.Element) *termtest.Environment {
	t.Helper()
	env := termtest.New(t, termtest.Config{Width: spec.Cols, Height: spec.Rows})
	if reactive != nil {
		root := ui.CreateRoot(env.Document().Body())
		root.Render(reactive())
	} else {
		env.Mount(imperative())
	}
	env.Flush()
	return env
}

func clickScreenText(t *testing.T, env *termtest.Environment, target string) {
	t.Helper()
	lines := termtest.ExpectScreen(t, env).Lines()
	for y, line := range lines {
		before, _, found := strings.Cut(line, target)
		if !found {
			continue
		}
		x := len([]rune(before)) + len([]rune(target))/2
		env.Click(x, y)
		env.Flush()
		return
	}
	t.Fatalf("text %q not found on screen:\n%s", target, strings.Join(lines, "\n"))
}

func TestElementDemosMountAndRender(t *testing.T) {
	for _, tc := range elementDemoCases {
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

func TestElementDemoInteractions(t *testing.T) {
	variants := func(tc elementDemoCase) []struct {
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

	lookup := func(t *testing.T, name string) (elementDemoCase, demo.Spec) {
		t.Helper()
		spec, ok := demo.Lookup(name)
		if !ok {
			t.Fatalf("demo %q not registered", name)
		}
		for _, tc := range elementDemoCases {
			if tc.name == name {
				return tc, spec
			}
		}
		t.Fatalf("demo case %q not found", name)
		return elementDemoCase{}, spec
	}

	t.Run("login", func(t *testing.T) {
		tc, spec := lookup(t, "doc-elements-login")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				clickScreenText(t, env, "Enter password")
				env.Type("secret")
				env.Flush()
				termtest.ExpectScreen(t, env).
					ToContainText("••••••").
					ToContainText("Ready to sign in")
				clickScreenText(t, env, "Sign in")
				termtest.ExpectScreen(t, env).ToContainText("Signed in")
			})
		}
	})

	t.Run("input", func(t *testing.T) {
		tc, spec := lookup(t, "doc-elements-input")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				clickScreenText(t, env, "Branch name")
				env.Type("main")
				env.Flush()
				termtest.ExpectScreen(t, env).ToContainText("main (4 chars)")
			})
		}
	})

	t.Run("textarea", func(t *testing.T) {
		tc, spec := lookup(t, "doc-elements-textarea")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				clickScreenText(t, env, "Add tests")
				env.SendKey(key.Key{Code: key.KeyEnter})
				env.Type("Ship")
				env.Flush()
				termtest.ExpectScreen(t, env).
					ToContainText("Ship").
					ToContainText("Lines: 3")
			})
		}
	})

	t.Run("label", func(t *testing.T) {
		tc, spec := lookup(t, "doc-elements-label")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				clickScreenText(t, env, "Send release notes")
				termtest.ExpectScreen(t, env).ToContainText("[X]")
				clickScreenText(t, env, "Your name")
				env.Type("Ada")
				env.Flush()
				termtest.ExpectScreen(t, env).ToContainText("Ada")
			})
		}
	})

	t.Run("button", func(t *testing.T) {
		tc, spec := lookup(t, "doc-elements-button")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				clickScreenText(t, env, "Deploy")
				termtest.ExpectScreen(t, env).ToContainText("Pressed 1 times")
				clickScreenText(t, env, "Disable")
				termtest.ExpectScreen(t, env).ToContainText("Enable")
				clickScreenText(t, env, "Deploy")
				termtest.ExpectScreen(t, env).ToContainText("Pressed 1 times")
			})
		}
	})

	t.Run("checkbox", func(t *testing.T) {
		tc, spec := lookup(t, "doc-elements-checkbox")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				clickScreenText(t, env, "Email alerts")
				termtest.ExpectScreen(t, env).
					ToContainText("[X]").
					ToContainText("Notifications: On")
			})
		}
	})

	t.Run("radio", func(t *testing.T) {
		tc, spec := lookup(t, "doc-elements-radio")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				clickScreenText(t, env, "Weekly")
				termtest.ExpectScreen(t, env).ToContainText("Digest: weekly")
			})
		}
	})

	t.Run("select", func(t *testing.T) {
		tc, spec := lookup(t, "doc-elements-select")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				clickScreenText(t, env, "Europe")
				termtest.ExpectScreen(t, env).
					ToContainText("Europe").
					ToContainText("North America").
					ToContainText("Asia Pacific")
				clickScreenText(t, env, "Asia Pacific")
				termtest.ExpectScreen(t, env).ToContainText("Selected value: ap")
			})
		}
	})

	t.Run("form", func(t *testing.T) {
		tc, spec := lookup(t, "doc-elements-form")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				clickScreenText(t, env, "Fill")
				termtest.ExpectScreen(t, env).
					ToContainText(`user="ada" admin=true`)
				clickScreenText(t, env, "Reset")
				termtest.ExpectScreen(t, env).
					ToContainText(`user="" admin=false`)
			})
		}
	})

	t.Run("overlay", func(t *testing.T) {
		tc, spec := lookup(t, "doc-elements-overlay")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				clickScreenText(t, env, "Help")
				termtest.ExpectScreen(t, env).
					ToContainText("Press Tab to move between fields")
				clickScreenText(t, env, "Help")
				termtest.ExpectScreen(t, env).
					ToNotContainText("Press Tab to move between fields")
			})
		}
	})

	t.Run("dialog", func(t *testing.T) {
		tc, spec := lookup(t, "doc-elements-dialog")
		for _, v := range variants(tc) {
			t.Run(v.label, func(t *testing.T) {
				env := mountVariant(t, spec, v.reactive, v.imperative)
				clickScreenText(t, env, "About")
				termtest.ExpectScreen(t, env).
					ToContainText("Release monitor").
					ToContainText("Close")
				clickScreenText(t, env, "Close")
				termtest.ExpectScreen(t, env).
					ToNotContainText("Release monitor")
			})
		}
	})
}
