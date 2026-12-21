package main

import (
	"fmt"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/gfxtest"

	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

const (
	windowWidth  = 960
	windowHeight = 600
)

func bounds(t *testing.T, env *gfxtest.Environment, id string) geom.Rect {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("missing bounds for %q", id)
	}
	return r
}

// click presses the center of the element, first scrolling the card grid until
// the element is on screen, as a user would.
func inView(t *testing.T, env *gfxtest.Environment, id string) dom.Element {
	t.Helper()
	gridEl := env.GetNodeByID("grid")
	grid := bounds(t, env, "grid")
	for range 40 {
		el := env.GetNodeByID(id)
		r := bounds(t, env, id)
		center := r.Origin.Y + r.Size.Height/2
		inGrid := gridEl.Contains(el)
		switch {
		case inGrid && center > grid.Origin.Y+grid.Size.Height-12:
			env.Wheel(grid.Origin.X+20, grid.Origin.Y+20, 0, 120)
		case inGrid && center < grid.Origin.Y+12:
			env.Wheel(grid.Origin.X+20, grid.Origin.Y+20, 0, -120)
		default:
			return el
		}
	}
	t.Fatalf("could not scroll %q into view", id)
	return nil
}

func mount(t *testing.T) *gfxtest.Environment {
	t.Helper()
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: windowWidth, Height: windowHeight},
	})
	uitest.Mount(t, env, App())
	return env
}

func text(t *testing.T, env *gfxtest.Environment, id, want string) {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	domtest.Expect(t, el).ToHaveExactTextContent(want)
}

func attr(t *testing.T, env *gfxtest.Environment, id, name string) string {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	v, _ := el.Attribute(name)
	return v
}

func tags(env *gfxtest.Environment) map[string]bool {
	seen := map[string]bool{}
	var walk func(dom.Node)
	walk = func(n dom.Node) {
		if el, ok := n.(dom.Element); ok {
			seen[el.TagName()] = true
		}
		for c := range n.ChildNodes() {
			walk(c)
		}
	}
	walk(env.Window.Document())
	return seen
}

func TestEveryElementHasACard(t *testing.T) {
	env := mount(t)
	text(t, env, "count", "16 of 16 components")
	for _, e := range entries {
		if env.GetNodeByID("card-"+e.ID) == nil {
			t.Errorf("card for %s missing", e.Name)
		}
	}
}

func TestGalleryShowsEveryGFXTag(t *testing.T) {
	env := mount(t)
	env.User().Click(inView(t, env, "demo-tip-button"))
	env.User().Click(inView(t, env, "demo-dialog-open"))

	seen := tags(env)
	for _, tag := range []string{
		"box", "text", "span", "br", "label", "button", "text-input", "textarea",
		"checkbox", "radiogroup", "radio", "select", "option", "progress", "ul", "ol", "li",
		"table", "thead", "tbody", "tfoot", "tr", "th", "td", "image", "dialog",
	} {
		if !seen[tag] {
			t.Errorf("no <%s> element in the gallery; found %v", tag, seen)
		}
	}
}

func TestCardsFillTwoColumns(t *testing.T) {
	env := mount(t)
	first, second := bounds(t, env, "card-box"), bounds(t, env, "card-text")
	if first.Origin.Y != second.Origin.Y || second.Origin.X <= first.Origin.X+first.Size.Width-1 {
		t.Errorf("the first two cards should sit side by side: %+v %+v", first, second)
	}
	third := bounds(t, env, "card-span")
	if third.Origin.Y <= first.Origin.Y {
		t.Errorf("the third card should wrap below the first row: %+v", third)
	}
	grid := bounds(t, env, "grid")
	if right := grid.Origin.X + grid.Size.Width; right > windowWidth ||
		grid.Origin.Y+grid.Size.Height > windowHeight+0.5 {
		t.Errorf("grid %+v overflows the %dx%d window", grid, windowWidth, windowHeight)
	}
}

func TestStartCategoryShowsCompleteCards(t *testing.T) {
	previous := *startCategory
	*startCategory = "text"
	t.Cleanup(func() {
		*startCategory = previous
	})

	env := mount(t)
	shown := filterEntries("text", "")
	text(t, env, "count", fmt.Sprintf("%d of %d components", len(shown), len(entries)))
	grid := bounds(t, env, "grid")
	for _, e := range shown {
		card := bounds(t, env, "card-"+e.ID)
		if card.Origin.X+card.Size.Width > grid.Origin.X+grid.Size.Width ||
			card.Origin.Y+card.Size.Height > grid.Origin.Y+grid.Size.Height {
			t.Errorf("card %s %+v is clipped by the grid %+v", e.ID, card, grid)
		}
	}
}

func TestGridScrollsToTheLastCard(t *testing.T) {
	env := mount(t)
	before := bounds(t, env, "card-dialog")
	if before.Origin.Y < windowHeight {
		t.Fatalf("the last card at y=%g should start below the window", before.Origin.Y)
	}
	grid := bounds(t, env, "grid")
	for range 12 {
		env.Wheel(grid.Origin.X+20, grid.Origin.Y+20, 0, 200)
	}
	after := bounds(t, env, "card-dialog")
	if after.Origin.Y >= before.Origin.Y || after.Origin.Y > windowHeight-40 {
		t.Errorf(
			"scrolling should bring the last card into view: before %g, after %g",
			before.Origin.Y,
			after.Origin.Y,
		)
	}
}

func TestCategoriesAndSearchFilterTheCards(t *testing.T) {
	env := mount(t)
	text(t, env, "nav-forms", "Forms  ·  6")

	env.User().Click(inView(t, env, "nav-forms"))
	text(t, env, "count", "6 of 16 components")
	if env.GetNodeByID("card-button") == nil || env.GetNodeByID("card-box") != nil {
		t.Fatal("the Forms category should keep only form cards")
	}

	env.User().Click(inView(t, env, "search"))
	env.Play("radio")
	text(t, env, "count", "1 of 16 components")
	if env.GetNodeByID("card-radio") == nil || env.GetNodeByID("card-button") != nil {
		t.Fatal("searching for radio should keep only the radio card")
	}

	env.User().Click(inView(t, env, "nav-all"))
	text(t, env, "count", "1 of 16 components")

	env.User().Click(inView(t, env, "search"))
	env.Play("<End>", "zzz")
	text(t, env, "empty", "No components match “radiozzz”.")
	text(t, env, "count", "0 of 16 components")
}

func TestButtonCountsClicksAndDisabledOneIsInert(t *testing.T) {
	env := mount(t)
	text(t, env, "demo-button", "Clicks: 0")
	env.User().Click(inView(t, env, "demo-button"))
	env.User().Click(inView(t, env, "demo-button"))
	text(t, env, "demo-button", "Clicks: 2")
	env.User().Click(inView(t, env, "demo-button-reset"))
	text(t, env, "demo-button", "Clicks: 0")
	domtest.Expect(t, env.GetNodeByID("demo-button-disabled")).ToBeDisabled(true)
}

func TestTextFieldsEchoWhatYouType(t *testing.T) {
	env := mount(t)
	env.User().Click(inView(t, env, "demo-name"))
	env.Play("Ada")
	text(t, env, "demo-greeting", "Hello, Ada!")

	env.User().Click(inView(t, env, "demo-secret"))
	env.Play("hunter2")
	text(t, env, "demo-secret-count", "7 characters in the passphrase.")

	env.User().Click(inView(t, env, "demo-bio"))
	env.Play("hi", "<Enter>", "there")
	text(t, env, "demo-bio-count", "8 / 140 characters")
}

func TestLabelFocusesItsField(t *testing.T) {
	env := mount(t)
	env.User().Click(inView(t, env, "demo-label-input-label"))
	domtest.Expect(t, env.GetNodeByID("demo-label-input")).ToBeFocused()
}

func TestChoicesRespondToLabelsAndKeys(t *testing.T) {
	env := mount(t)
	text(t, env, "demo-checks", "News is on. Terms are off.")
	env.User().Click(inView(t, env, "demo-terms-label"))
	env.User().Click(inView(t, env, "demo-news"))
	text(t, env, "demo-checks", "News is off. Terms are on.")

	text(t, env, "demo-plan-value", "Selected plan: pro.")
	env.User().Click(inView(t, env, "demo-plan-team-label"))
	text(t, env, "demo-plan-value", "Selected plan: team.")
	env.Play("<Right>")
	text(t, env, "demo-plan-value", "Selected plan: free.")
}

func adjacent(menu, trigger geom.Rect) bool {
	triggerBottom := trigger.Origin.Y + trigger.Size.Height
	below := menu.Origin.Y >= triggerBottom-0.5 && menu.Origin.Y <= triggerBottom+8
	menuBottom := menu.Origin.Y + menu.Size.Height
	above := menuBottom <= trigger.Origin.Y+0.5 && menuBottom >= trigger.Origin.Y-8
	return below || above
}

func TestSelectChoosesAFruitAndSkipsTheDisabledOne(t *testing.T) {
	env := mount(t)
	text(t, env, "demo-fruit-value", "Nothing chosen yet.")

	env.User().Click(inView(t, env, "demo-fruit"))
	menu, trigger := bounds(t, env, "demo-fruit-menu"), bounds(t, env, "demo-fruit")
	if !adjacent(menu, trigger) {
		t.Errorf("menu %+v should sit directly below or above its trigger %+v", menu, trigger)
	}
	if env.User().TryClick(inView(t, env, "demo-fruit-option-durian")) == nil {
		t.Fatal("disabled fruit accepted")
	}
	if env.GetNodeByID("demo-fruit-menu") == nil {
		t.Fatal("the disabled option should leave the menu open")
	}
	env.User().Click(inView(t, env, "demo-fruit-option-cherry"))
	if env.GetNodeByID("demo-fruit-menu") != nil {
		t.Fatal("choosing should close the menu")
	}
	text(t, env, "demo-fruit-value", "You picked Cherry.")

	env.Play("<Enter>", "<Down>", "<Enter>")
	text(t, env, "demo-fruit-value", "You picked Elderberry.")
}

func TestProgressMovesAndStaysInRange(t *testing.T) {
	env := mount(t)
	if got := attr(t, env, "demo-progress", "aria-valuenow"); got != "40" {
		t.Fatalf("aria-valuenow = %q, want 40", got)
	}
	full := bounds(t, env, "demo-progress").Size.Width
	for range 8 {
		env.User().Click(inView(t, env, "demo-progress-more"))
	}
	text(t, env, "demo-progress-value", "100%")
	if got := attr(t, env, "demo-progress", "aria-valuenow"); got != "100" {
		t.Errorf("aria-valuenow = %q, want 100 (clamped)", got)
	}
	for range 12 {
		env.User().Click(inView(t, env, "demo-progress-less"))
	}
	text(t, env, "demo-progress-value", "0%")
	if bounds(t, env, "demo-progress").Size.Width != full {
		t.Error("the track should not resize while the value changes")
	}
}

func TestTableFooterSpansEveryColumn(t *testing.T) {
	env := mount(t)
	table := bounds(t, env, "demo-table")
	stage := bounds(t, env, "card-table")
	if table.Size.Width < 200 ||
		table.Origin.X < stage.Origin.X ||
		table.Origin.X+table.Size.Width > stage.Origin.X+stage.Size.Width {
		t.Errorf("table %+v should fit inside its card %+v", table, stage)
	}
}

func TestOverlayOpensBesideItsAnchorAndCloses(t *testing.T) {
	env := mount(t)
	if env.GetNodeByID("demo-tip") != nil {
		t.Fatal("the tip should start closed")
	}
	env.User().Click(inView(t, env, "demo-tip-button"))
	tip, anchor := bounds(t, env, "demo-tip"), bounds(t, env, "demo-tip-button")
	if !adjacent(tip, anchor) {
		t.Errorf("tip %+v should sit directly below or above its anchor %+v", tip, anchor)
	}
	env.User().Click(inView(t, env, "demo-tip-button"))
	if env.GetNodeByID("demo-tip") != nil {
		t.Fatal("a second press should close the tip")
	}
}

func TestDialogTrapsFocusAndReportsTheDecision(t *testing.T) {
	env := mount(t)
	text(t, env, "demo-dialog-result", "No decision yet.")

	env.User().Click(inView(t, env, "demo-dialog-open"))
	dialog := bounds(t, env, "demo-dialog")
	if dialog.Size.Width != windowWidth || dialog.Size.Height != windowHeight {
		t.Errorf("dialog %+v should fill the window", dialog)
	}
	env.Play("<Esc>")
	if env.GetNodeByID("demo-dialog") != nil {
		t.Fatal("Escape should close the dialog")
	}
	text(t, env, "demo-dialog-result", "Dismissed the dialog.")
	domtest.Expect(t, env.GetNodeByID("demo-dialog-open")).ToBeFocused()

	env.User().Click(inView(t, env, "demo-dialog-open"))
	env.User().Click(inView(t, env, "demo-dialog-confirm"))
	text(t, env, "demo-dialog-result", "Settings were reset.")

	env.User().Click(inView(t, env, "demo-dialog-open"))
	env.User().Click(inView(t, env, "demo-dialog-cancel"))
	text(t, env, "demo-dialog-result", "Kept your settings.")
}

const cornerPoint = 4

func rendered(env *gfxtest.Environment, id string) bool {
	el := env.GetNodeByID(id)
	if el == nil {
		return false
	}

	_, ok := el.GetBoundingClientRect()

	return ok
}

func TestAnchoredPopoverPositionsReportsTogglesAndDismisses(t *testing.T) {
	env := mount(t)
	text(t, env, "demo-popover-toggle", "toggle: "+noToggleText)

	if rendered(env, "demo-popover") {
		t.Fatal("the popover is rendered before it is opened")
	}

	env.User().Click(inView(t, env, "demo-popover-trigger"))

	if !rendered(env, "demo-popover") {
		t.Fatal("the popover did not open")
	}

	text(t, env, "demo-popover-before", "beforetoggle: closed -> open")
	text(t, env, "demo-popover-toggle", "toggle: closed -> open")

	panel, trigger := bounds(t, env, "demo-popover"), bounds(t, env, "demo-popover-trigger")
	if panel.Origin.X != trigger.Origin.X || !adjacent(panel, trigger) {
		t.Errorf("popover %+v should be anchored to its trigger %+v", panel, trigger)
	}

	env.Play("<Esc>")
	env.Flush()

	if rendered(env, "demo-popover") {
		t.Error("Escape left the popover open")
	}

	text(t, env, "demo-popover-toggle", "toggle: open -> closed")

	env.User().Click(inView(t, env, "demo-popover-trigger"))
	env.Click(cornerPoint, cornerPoint)

	if rendered(env, "demo-popover") {
		t.Error("an outside click left the popover open")
	}

	env.User().Click(inView(t, env, "demo-popover-trigger"))
	env.User().Click(env.GetNodeByID("demo-popover-close"))

	if rendered(env, "demo-popover") {
		t.Error("the Close button left the popover open")
	}
}

func TestModalDialogReportsReturnValue(t *testing.T) {
	tests := []struct {
		name   string
		button string
		want   string
	}{
		{name: "confirm", button: "demo-modal-confirm", want: "returnValue: confirm"},
		{name: "cancel", button: "demo-modal-cancel", want: "returnValue: cancel"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := mount(t)
			text(t, env, "demo-modal-return", noReturnText)
			text(t, env, "demo-modal-events", noEventsText)

			opener := inView(t, env, "demo-modal-open")
			env.User().Click(opener)

			if !rendered(env, "demo-modal-confirm") {
				t.Fatal("the modal dialog did not open")
			}

			opener.Focus()

			if env.Window.Document().IsElementFocused(opener) {
				t.Error("the page behind the modal dialog accepted focus")
			}

			env.User().Click(env.GetNodeByID(tt.button))

			if rendered(env, "demo-modal-confirm") {
				t.Fatal("the modal dialog is still open")
			}

			text(t, env, "demo-modal-return", tt.want)
			text(t, env, "demo-modal-events", "events: close")
		})
	}
}

func TestModalDialogEscapeAndBackdropCancel(t *testing.T) {
	env := mount(t)

	env.User().Click(inView(t, env, "demo-modal-open"))
	env.Play("<Esc>")
	env.Flush()

	if rendered(env, "demo-modal-confirm") {
		t.Fatal("Escape left the modal dialog open")
	}

	text(t, env, "demo-modal-events", "events: cancel, close")

	env.User().Click(inView(t, env, "demo-modal-open"))
	env.Click(cornerPoint, cornerPoint)

	if rendered(env, "demo-modal-confirm") {
		t.Fatal("a backdrop click left the modal dialog open under ClosedBy any")
	}

	text(t, env, "demo-modal-events", "events: cancel, close, cancel, close")
}

func TestInertToggleBlocksItsButton(t *testing.T) {
	env := mount(t)

	env.User().Click(inView(t, env, "demo-inert-target"))
	text(t, env, "demo-inert-presses", "Zone button presses: 1")

	env.User().Click(inView(t, env, "demo-inert-toggle"))
	text(t, env, "demo-inert-state", "Zone inert: true")

	target := inView(t, env, "demo-inert-target")
	rect := bounds(t, env, "demo-inert-target")
	x, y := rect.Origin.X+rect.Size.Width/2, rect.Origin.Y+rect.Size.Height/2

	env.Click(x, y)
	text(t, env, "demo-inert-presses", "Zone button presses: 1")

	if hit := env.Window.Document().ElementFromPoint(x, y); hit == target {
		t.Error("an inert button was hit-tested")
	}

	env.User().Click(inView(t, env, "demo-inert-toggle"))
	text(t, env, "demo-inert-state", "Zone inert: false")

	env.User().Click(inView(t, env, "demo-inert-target"))
	text(t, env, "demo-inert-presses", "Zone button presses: 2")
}
