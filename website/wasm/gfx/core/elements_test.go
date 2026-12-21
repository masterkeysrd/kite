package core_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"

	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/website/wasm/gfx/core"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

type elementDemoPair struct {
	name       string
	reactive   func() kitex.Node
	imperative func() dom.Element
}

var elementDemoPairs = []elementDemoPair{
	{
		name:       "doc-elements-form",
		reactive:   func() kitex.Node { return core.NotebookForm() },
		imperative: func() dom.Element { return core.NewNotebookForm() },
	},
	{
		name:       "doc-elements-button",
		reactive:   func() kitex.Node { return core.ButtonDemo() },
		imperative: func() dom.Element { return core.NewButtonDemo() },
	},
	{
		name:       "doc-elements-input",
		reactive:   func() kitex.Node { return core.TextInputDemo() },
		imperative: func() dom.Element { return core.NewTextInputDemo() },
	},
	{
		name:       "doc-elements-textarea",
		reactive:   func() kitex.Node { return core.TextAreaDemo() },
		imperative: func() dom.Element { return core.NewTextAreaDemo() },
	},
	{
		name:       "doc-elements-checkbox",
		reactive:   func() kitex.Node { return core.CheckboxDemo() },
		imperative: func() dom.Element { return core.NewCheckboxDemo() },
	},
	{
		name:       "doc-elements-radio",
		reactive:   func() kitex.Node { return core.RadioDemo() },
		imperative: func() dom.Element { return core.NewRadioDemo() },
	},
	{
		name:       "doc-elements-select",
		reactive:   func() kitex.Node { return core.SelectDemo() },
		imperative: func() dom.Element { return core.NewSelectDemo() },
	},
	{
		name:       "doc-elements-label",
		reactive:   func() kitex.Node { return core.LabelDemo() },
		imperative: func() dom.Element { return core.NewLabelDemo() },
	},
	{
		name:       "doc-elements-progress",
		reactive:   func() kitex.Node { return core.ProgressDemo() },
		imperative: func() dom.Element { return core.NewProgressDemo() },
	},
	{
		name:       "doc-elements-image",
		reactive:   func() kitex.Node { return core.ImageDemo() },
		imperative: func() dom.Element { return core.NewImageDemo() },
	},
	{
		name:       "doc-elements-lists",
		reactive:   func() kitex.Node { return core.ListsDemo() },
		imperative: func() dom.Element { return core.NewListsDemo() },
	},
	{
		name:       "doc-elements-table",
		reactive:   func() kitex.Node { return core.TableDemo() },
		imperative: func() dom.Element { return core.NewTableDemo() },
	},
	{
		name:       "doc-elements-overlay",
		reactive:   func() kitex.Node { return core.OverlayDemo() },
		imperative: func() dom.Element { return core.NewOverlayDemo() },
	},
	{
		name:       "doc-elements-dialog",
		reactive:   func() kitex.Node { return core.DialogDemo() },
		imperative: func() dom.Element { return core.NewDialogDemo() },
	},
}

func assertRendersScene(t *testing.T, width, height float32, mount func(*gfxtest.Window)) {
	t.Helper()
	recorder := new(gfxtest.Recorder)
	eng := gfxtest.NewWindow(t, gfxtest.WindowConfig{
		Width:       width,
		Height:      height,
		ScaleFactor: 2,
		Frames:      recorder,
	})
	defer eng.Close()

	mount(eng)
	eng.Flush()
	if err := eng.Err(); err != nil {
		t.Fatalf("engine error: %v", err)
	}

	scene := recorder.LastScene()
	if scene.CommandCount == 0 || len(scene.Rects) == 0 || len(scene.Glyphs) == 0 {
		t.Fatalf("incomplete scene: commands=%d quads=%d glyphs=%d",
			scene.CommandCount, len(scene.Rects), len(scene.Glyphs))
	}

	svg := recorder.DumpSVG()
	if !strings.HasPrefix(svg, "<svg") || !strings.Contains(svg, "</svg>") {
		t.Fatalf("invalid SVG output")
	}
}

func TestElementDemosMountAndRenderBothVariants(t *testing.T) {
	registered := demo.List()

	for _, pair := range elementDemoPairs {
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
			assertRendersScene(t, spec.Width, spec.Height, func(eng *gfxtest.Window) {
				demo.Mount(spec, eng)
			})
		})

		t.Run(pair.name+"/reactive", func(t *testing.T) {
			assertRendersScene(t, spec.Width, spec.Height, func(eng *gfxtest.Window) {
				ui.CreateRoot(eng.Document().Body()).Render(
					ui.Box.Style(demo.Default.Container, pair.reactive()),
				)
			})
		})

		t.Run(pair.name+"/imperative", func(t *testing.T) {
			assertRendersScene(t, spec.Width, spec.Height, func(eng *gfxtest.Window) {
				eng.Body().AppendChild(element.Box(demo.Default.Container, pair.imperative()))
			})
		})
	}
}

func mountBoth(
	t *testing.T,
	name string,
	pair elementDemoPair,
	check func(t *testing.T, env *gfxtest.Environment),
) {
	t.Helper()
	spec, _ := demo.Lookup(pair.name)

	t.Run(name+"/reactive", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Width: spec.Width, Height: spec.Height},
		})
		ui.CreateRoot(env.Window.Document().Body()).Render(
			ui.Box.Style(demo.Default.Container, pair.reactive()),
		)
		env.Flush()
		check(t, env)
	})

	t.Run(name+"/imperative", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Width: spec.Width, Height: spec.Height},
		})
		env.Window.Body().AppendChild(element.Box(demo.Default.Container, pair.imperative()))
		env.Flush()
		check(t, env)
	})
}

func findPair(name string) elementDemoPair {
	for _, p := range elementDemoPairs {
		if p.name == name {
			return p
		}
	}
	panic("unknown demo pair: " + name)
}

func TestElementDemosInteractions(t *testing.T) {
	mountBoth(t, "button", findPair("doc-elements-button"), func(t *testing.T, env *gfxtest.Environment) {
		status := findByText(t, env, "Pressed 0 times")
		press := findButton(t, env, "Press me")
		toggle := findButton(t, env, "Disable")

		env.User().Click(press)
		domtest.Expect(t, status).ToHaveExactTextContent("Pressed 1 times")

		env.User().Click(toggle)
		domtest.Expect(t, toggle).ToHaveExactTextContent("Enable")
		if env.User().TryClick(press) == nil {
			t.Fatal("disabled press accepted")
		}
		domtest.Expect(t, status).ToHaveExactTextContent("Pressed 1 times")

		env.User().Click(toggle)
		env.User().Click(press)
		domtest.Expect(t, status).ToHaveExactTextContent("Pressed 2 times")
	})

	mountBoth(t, "checkbox", findPair("doc-elements-checkbox"), func(t *testing.T, env *gfxtest.Environment) {
		status := findByText(t, env, "Release notes: off")
		box := findByTag(t, env, "checkbox")

		env.User().Click(box)
		domtest.Expect(t, status).ToHaveExactTextContent("Release notes: on")

		env.User().Click(box)
		domtest.Expect(t, status).ToHaveExactTextContent("Release notes: off")
	})

	mountBoth(t, "radio", findPair("doc-elements-radio"), func(t *testing.T, env *gfxtest.Environment) {
		status := findByText(t, env, "Selected plan: free")
		pro := findElement(env, func(el dom.Element) bool {
			return el.TagName() == "label" && strings.Contains(el.TextContent(), "Pro")
		})
		if pro == nil {
			t.Fatal("missing Pro radio label")
		}
		env.User().Click(pro)
		domtest.Expect(t, status).ToHaveExactTextContent("Selected plan: pro")
	})

	mountBoth(t, "progress", findPair("doc-elements-progress"), func(t *testing.T, env *gfxtest.Environment) {
		status := findByText(t, env, "40 / 100")
		step := findButton(t, env, "+20%")
		mode := findButton(t, env, "Indeterminate")

		env.User().Click(step)
		domtest.Expect(t, status).ToHaveExactTextContent("60 / 100")

		env.User().Click(mode)
		domtest.Expect(t, status).ToHaveExactTextContent("Working…")
		domtest.Expect(t, mode).ToHaveExactTextContent("Determinate")

		env.User().Click(mode)
		domtest.Expect(t, status).ToHaveExactTextContent("60 / 100")
	})

	mountBoth(t, "image", findPair("doc-elements-image"), func(t *testing.T, env *gfxtest.Environment) {
		status := findByText(t, env, "Teal 72×72 RGBA")
		swap := findButton(t, env, "Swap palette")

		env.User().Click(swap)
		domtest.Expect(t, status).ToHaveExactTextContent("Amber 72×72 RGBA")

		env.User().Click(swap)
		domtest.Expect(t, status).ToHaveExactTextContent("Teal 72×72 RGBA")
	})

	mountBoth(t, "overlay", findPair("doc-elements-overlay"), func(t *testing.T, env *gfxtest.Environment) {
		info := findButton(t, env, "Info")

		env.User().Click(info)
		findByText(t, env, "Anchored below the button.")

		env.User().Click(info)
		if el := findElement(env, func(el dom.Element) bool {
			_, rendered := el.GetBoundingClientRect()

			return rendered && el.TextContent() == "Anchored below the button."
		}); el != nil {
			t.Fatal("expected popover to close on second click")
		}
	})

	mountBoth(t, "dialog", findPair("doc-elements-dialog"), func(t *testing.T, env *gfxtest.Environment) {
		status := findByText(t, env, "Draft active")
		open := findButton(t, env, "Discard…")

		env.User().Click(open)
		env.User().Click(findButton(t, env, "Keep"))
		domtest.Expect(t, status).ToHaveExactTextContent("Kept draft")

		env.User().Click(open)
		env.User().Click(findButton(t, env, "Discard"))
		domtest.Expect(t, status).ToHaveExactTextContent("Changes discarded")
	})

	mountBoth(t, "form", findPair("doc-elements-form"), func(t *testing.T, env *gfxtest.Environment) {
		input := findByTag(t, env, "text-input")
		save := findButton(t, env, "Save")
		status := findByText(t, env, "Saved: ")

		env.User().Click(input)
		env.Play("Notes")
		env.User().Click(save)
		domtest.Expect(t, status).ToHaveExactTextContent("Saved: Notes")
	})

	mountBoth(t, "input", findPair("doc-elements-input"), func(t *testing.T, env *gfxtest.Environment) {
		input := findByTag(t, env, "text-input")
		mask := findButton(t, env, "Mask")
		status := findByText(t, env, "Value: (empty)")

		env.User().Click(input)
		env.Play("Ada")
		domtest.Expect(t, status).ToHaveExactTextContent("Value: Ada")

		env.User().Click(mask)
		domtest.Expect(t, mask).ToHaveExactTextContent("Show")
	})

	mountBoth(t, "textarea", findPair("doc-elements-textarea"), func(t *testing.T, env *gfxtest.Environment) {
		area := findByTag(t, env, "textarea")
		status := findByText(t, env, "Lines: 2")

		env.User().Click(area)
		env.Play("<Enter>", "Third")
		domtest.Expect(t, status).ToHaveExactTextContent("Lines: 3")
	})

	mountBoth(t, "select", findPair("doc-elements-select"), func(t *testing.T, env *gfxtest.Environment) {
		trigger := env.GetNodeByID("fruit")
		status := findByText(t, env, "Value: none")

		env.User().Click(trigger)
		opt := env.GetNodeByID("fruit-option-pear")
		env.User().Click(opt)
		domtest.Expect(t, status).ToHaveExactTextContent("Value: pear")
	})

	mountBoth(t, "label", findPair("doc-elements-label"), func(t *testing.T, env *gfxtest.Environment) {
		caption := findByText(t, env, "Email (click to focus)")
		email := env.GetNodeByID("email-field")
		status := findByText(t, env, "Subscribed: no")

		env.User().Click(caption)
		domtest.Expect(t, email).ToBeFocused()

		subLabel := findElement(env, func(el dom.Element) bool {
			return el.TagName() == "label" && strings.Contains(el.TextContent(), "Subscribe")
		})
		if subLabel == nil {
			t.Fatal("missing Subscribe label")
		}
		env.User().Click(subLabel)
		domtest.Expect(t, status).ToHaveExactTextContent("Subscribed: yes")
	})
}
