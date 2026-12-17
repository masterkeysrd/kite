package gfx_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

func fruitSelect() (*element.SelectElement, *[]string) {
	var changes []string
	sel := element.Select(
		element.Option("apple", "Apple"),
		element.Option("pear", "Pear"),
		element.Option("plum", "Plum").Disabled(true),
		element.Option("fig", "Fig"),
	).WithID("pick").OnChange(func(v string) { changes = append(changes, v) })
	return sel, &changes
}

func mountSelect(t *testing.T, sel *element.SelectElement) *gfxtest.Environment {
	t.Helper()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 400},
	})
	env.Window.Body().AppendChild(element.Box(sel).Style(style.S().Padding(20)))
	env.Flush()
	return env
}

func menuOpen(env *gfxtest.Environment) bool { return env.GetNodeByID("pick-menu") != nil }

func optionItem(t *testing.T, env *gfxtest.Environment, value string) dom.Element {
	t.Helper()
	el := env.GetNodeByID("pick-option-" + value)
	if el == nil {
		t.Fatalf("no menu item for %q", value)
	}
	return el
}

func TestSelectShowsTheSelectedLabelOrThePlaceholder(t *testing.T) {
	sel, _ := fruitSelect()
	mountSelect(t, sel)
	if got := sel.Label(); got != "Select…" {
		t.Errorf("label = %q, want the placeholder", got)
	}
	sel.SetPlaceholder("Pick a fruit")
	if got := sel.Label(); got != "Pick a fruit" {
		t.Errorf("label = %q, want the custom placeholder", got)
	}
	sel.SetValue("pear")
	if got := sel.Label(); got != "Pear" {
		t.Errorf("label = %q, want Pear", got)
	}
	sel.SetValue("unknown")
	if got := sel.Label(); got != "Pick a fruit" {
		t.Errorf("label = %q, want the placeholder for a value with no option", got)
	}
}

func TestSelectClickOpensMenuBelowAndChoosing(t *testing.T) {
	sel, changes := fruitSelect()
	env := mountSelect(t, sel)

	env.User().Click(sel)
	if !menuOpen(env) || !sel.IsOpen() {
		t.Fatal("clicking the select should open the menu")
	}
	trigger, menu := rectOf(t, sel), rectOf(t, env.GetNodeByID("pick-menu"))
	if menu.Origin.Y < trigger.Origin.Y+trigger.Size.Height-0.5 {
		t.Errorf("menu %+v should open below the trigger %+v", menu, trigger)
	}
	if menu.Size.Width < trigger.Size.Width-0.5 {
		t.Errorf("menu width %g should be at least the trigger's %g", menu.Size.Width, trigger.Size.Width)
	}
	for _, label := range []string{"Apple", "Pear", "Plum", "Fig"} {
		found := false
		for _, v := range []string{"apple", "pear", "plum", "fig"} {
			if el := env.GetNodeByID("pick-option-" + v); el != nil {
				if got, _ := testTextOf(el); got == label {
					found = true
				}
			}
		}
		if !found {
			t.Errorf("menu is missing %q", label)
		}
	}

	env.User().Click(optionItem(t, env, "pear"))
	if menuOpen(env) || sel.IsOpen() {
		t.Fatal("choosing an option should close the menu")
	}
	if sel.Selected() != "pear" || sel.Label() != "Pear" {
		t.Errorf("selected %q / label %q, want pear / Pear", sel.Selected(), sel.Label())
	}
	if !slices.Equal(*changes, []string{"pear"}) {
		t.Errorf("OnChange calls = %v, want [pear]", *changes)
	}
	domtest.Expect(t, sel).ToBeFocused()
}

func testTextOf(el dom.Element) (string, bool) {
	var out string
	var walk func(dom.Node)
	walk = func(n dom.Node) {
		if t, ok := n.(dom.TextNode); ok {
			out += t.Data()
		}
		for c := range n.ChildNodes() {
			walk(c)
		}
	}
	walk(el)
	return out, true
}

func TestSelectKeyboardOpensNavigatesSkipsDisabledAndChooses(t *testing.T) {
	sel, changes := fruitSelect()
	env := mountSelect(t, sel)

	env.Play("<Tab>")
	domtest.Expect(t, sel).ToBeFocused()
	env.Play("<Down>")
	if !menuOpen(env) {
		t.Fatal("Down should open the menu")
	}
	if got := focusedID(env); got != "pick-option-apple" {
		t.Fatalf("focus = %q, want the first option when nothing is selected", got)
	}
	env.Play("<Down>")
	env.Play("<Down>")
	if got := focusedID(env); got != "pick-option-fig" {
		t.Errorf("focus = %q, want fig: the disabled plum is skipped", got)
	}
	env.Play("<Down>")
	if got := focusedID(env); got != "pick-option-apple" {
		t.Errorf("focus = %q, want apple: navigation wraps", got)
	}
	env.Play("<End>")
	if got := focusedID(env); got != "pick-option-fig" {
		t.Errorf("focus = %q, want fig after End", got)
	}
	env.Play("<Up>")
	if got := focusedID(env); got != "pick-option-pear" {
		t.Errorf("focus = %q, want pear after Up: plum is skipped", got)
	}
	env.Play("<Home>")
	env.Play("<Enter>")
	if menuOpen(env) || sel.Selected() != "apple" {
		t.Fatalf("Enter should choose apple and close; open=%v selected=%q", menuOpen(env), sel.Selected())
	}
	if !slices.Equal(*changes, []string{"apple"}) {
		t.Errorf("OnChange calls = %v, want [apple]", *changes)
	}
	domtest.Expect(t, sel).ToBeFocused()
}

func TestSelectOpensOnTheSelectedOption(t *testing.T) {
	sel, _ := fruitSelect()
	sel.SetValue("fig")
	env := mountSelect(t, sel)
	env.Play("<Tab>", "<Enter>")
	if got := focusedID(env); got != "pick-option-fig" {
		t.Errorf("focus = %q, want the selected option", got)
	}
}

func TestSelectEscapeAndClickOutsideCloseWithoutChanging(t *testing.T) {
	sel, changes := fruitSelect()
	env := mountSelect(t, sel)

	env.User().Click(sel)
	env.Play("<Down>", "<Esc>")
	if menuOpen(env) {
		t.Fatal("Escape should close the menu")
	}
	domtest.Expect(t, sel).ToBeFocused()

	env.User().Click(sel)
	env.Click(380, 380)
	if menuOpen(env) {
		t.Fatal("a click outside should close the menu")
	}

	env.User().Click(sel)
	env.User().Click(sel)
	if menuOpen(env) {
		t.Fatal("clicking the trigger again should close the menu")
	}
	if len(*changes) != 0 || sel.Selected() != "" {
		t.Errorf("dismissing must not choose: changes=%v selected=%q", *changes, sel.Selected())
	}
}

func TestSelectDisabledOptionAndSelectAreInert(t *testing.T) {
	sel, changes := fruitSelect()
	env := mountSelect(t, sel)

	env.User().Click(sel)
	if env.User().TryClick(optionItem(t, env, "plum")) == nil {
		t.Fatal("disabled option accepted")
	}
	if !menuOpen(env) || len(*changes) != 0 {
		t.Fatalf("a disabled option must not be chosen or close the menu; open=%v changes=%v", menuOpen(env), *changes)
	}
	env.Play("<Esc>")

	sel.SetDisabled(true)
	if env.User().TryClick(sel) == nil {
		t.Fatal("disabled select accepted")
	}
	env.Play("<Tab>", "<Down>")
	if menuOpen(env) {
		t.Fatal("a disabled select must not open")
	}
	domtest.Expect(t, sel).ToBeDisabled(true)
}

func TestSelectProgrammaticChangeDoesNotCallOnChange(t *testing.T) {
	sel, changes := fruitSelect()
	mountSelect(t, sel)
	sel.SetValue("fig")
	if len(*changes) != 0 || sel.Selected() != "fig" {
		t.Errorf("changes=%v selected=%q, want none and fig", *changes, sel.Selected())
	}
}

func TestSelectRingIsKeyboardOnly(t *testing.T) {
	sel, _ := fruitSelect()
	env := mountSelect(t, sel)

	env.User().Click(sel)
	env.Play("<Esc>")
	env.Flush()
	if got := rings(env, backend.Color{}); got != 0 {
		t.Fatalf("rings after a click = %d, want 0", got)
	}
	sel.Blur()
	env.Play("<Tab>")
	env.Flush()
	if got := rings(env, backend.Color{}); got != 1 {
		t.Fatalf("rings after Tab = %d, want 1", got)
	}
}

func TestSelectIsRemovedCleanlyWhileOpen(t *testing.T) {
	sel, _ := fruitSelect()
	host := element.Box(sel)
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 400},
	})
	env.Window.Body().AppendChild(host)
	env.Flush()
	env.User().Click(sel)
	host.RemoveChild(sel)
	env.Flush()
	if menuOpen(env) {
		t.Fatal("removing the select should remove its menu")
	}
}

func TestDeclarativeSelectIsControlled(t *testing.T) {
	var value = "pear"
	var render func()
	app := kitex.FC("app", func(kitex.NoProps) kitex.Node {
		get, set := kitex.UseState(value)
		render = func() { set("fig") }
		return ui.Select(ui.SelectProps{
			ID: "pick", Value: get(), Placeholder: "Pick a fruit",
			OnChange: func(v string) { value = v; set(v) },
		},
			ui.SelectOption(ui.SelectOptionProps{Value: "apple", Label: "Apple"}),
			ui.SelectOption(ui.SelectOptionProps{Value: "pear", Label: "Pear"}),
			ui.SelectOption(ui.SelectOptionProps{Value: "fig", Label: "Fig"}),
		)
	})
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 300},
	})
	uitest.Mount(t, env, app())
	sel := env.GetNodeByID("pick").(*element.SelectElement)
	if sel.Label() != "Pear" {
		t.Fatalf("label = %q, want Pear from the Value prop", sel.Label())
	}

	env.User().Click(sel)
	env.User().Click(optionItem(t, env, "apple"))
	if value != "apple" || sel.Label() != "Apple" {
		t.Errorf("after choosing: value=%q label=%q, want apple / Apple", value, sel.Label())
	}

	render()
	env.Flush()
	if sel.Selected() != "fig" || sel.Label() != "Fig" {
		t.Errorf("after the prop changed: selected=%q label=%q, want fig / Fig", sel.Selected(), sel.Label())
	}
}
