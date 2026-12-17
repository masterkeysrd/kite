package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

const (
	windowWidth  = 120
	windowHeight = 40
)

func mount(t *testing.T) *uitest.Harness {
	t.Helper()
	return uitest.Render(t, App(), termtest.Config{Width: windowWidth, Height: windowHeight})
}

func node(t *testing.T, h *uitest.Harness, id string) dom.Element {
	t.Helper()
	el := h.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q\n%s", id, h.DumpText())
	}
	return el
}

func text(t *testing.T, h *uitest.Harness, id, want string) {
	t.Helper()
	if got := node(t, h, id).TextContent(); got != want {
		t.Errorf("%s text = %q, want %q", id, got, want)
	}
}

// click presses the element, first scrolling the card grid until the element
// is fully inside it, as a user would.
func inView(t *testing.T, h *uitest.Harness, id string) dom.Element {
	t.Helper()
	grid := node(t, h, "grid")
	el := node(t, h, id)
	if grid.Contains(el) {
		for range 80 {
			g, _ := grid.GetBoundingClientRect()
			r, _ := el.GetBoundingClientRect()
			switch {
			case r.Origin.Y+r.Size.Height > g.Origin.Y+g.Size.Height:
				grid.ScrollBy(0, 3)
			case r.Origin.Y < g.Origin.Y:
				grid.ScrollBy(0, -3)
			default:
				return el

			}
			h.Flush()
		}
		t.Fatalf("could not scroll %q into view\n%s", id, h.DumpText())
	}
	return el
}

func tags(h *uitest.Harness) map[string]bool {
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
	walk(h.Document())
	return seen
}

func TestCanvasSparkline(t *testing.T) {
	h := mount(t)
	h.User().Click(inView(t, h, "nav-display"))
	dump := h.DumpText()
	for _, want := range []string{"Canvas · Sparkline", "Full charts: examples/term/canvas"} {
		if !strings.Contains(dump, want) {
			t.Errorf("missing %q\n%s", want, dump)
		}
	}

	r, ok := node(t, h, "demo-canvas").GetBoundingClientRect()
	if !ok || r.Size.Width != 38 || r.Size.Height != 2 {
		t.Fatalf("expected a 38×2 sparkline, got %+v", r)
	}
	surface := h.Env.Backend.LastFrame().Surface
	for x := int(r.Origin.X); x < int(r.Origin.X+r.Size.Width); x++ {
		found := false
		for y := int(r.Origin.Y); y < int(r.Origin.Y+r.Size.Height); y++ {
			if strings.ContainsFunc(surface.CellAt(x, y).Content, func(c rune) bool {
				return c >= '⠁' && c <= '⣿'
			}) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("no Braille dots in sparkline column %d\n%s", x, dump)
		}
	}
}

func TestEveryElementHasACard(t *testing.T) {
	h := mount(t)
	text(t, h, "count", "14 of 14 components")
	for _, e := range entries {
		if h.GetNodeByID("card-"+e.ID) == nil {
			t.Errorf("card for %s missing", e.Name)
		}
	}
}

func TestGalleryShowsEveryTerminalTag(t *testing.T) {
	h := mount(t)
	h.User().Click(inView(t, h, "demo-tip-button"))
	h.User().Click(inView(t, h, "demo-dialog-open"))

	seen := tags(h)
	for _, tag := range []string{
		"box", "span", "br", "label", "button", "input", "textarea", "checkbox",
		"radiogroup", "radio", "select", "option", "ul", "ol", "li", "canvas",
		"table", "thead", "tbody", "tfoot", "tr", "th", "td", "overlay", "dialog",
	} {
		if !seen[tag] {
			t.Errorf("no <%s> element in the gallery; found %v", tag, seen)
		}
	}
}

func TestCardsSitSideBySideAndGridScrolls(t *testing.T) {
	h := mount(t)
	first, _ := node(t, h, "card-box").GetBoundingClientRect()
	second, _ := node(t, h, "card-span").GetBoundingClientRect()
	if first.Origin.Y != second.Origin.Y || second.Origin.X <= first.Origin.X {
		t.Errorf("the first two cards should sit side by side: %+v %+v", first, second)
	}
	grid := node(t, h, "grid")
	last := node(t, h, "card-dialog")
	before, _ := last.GetBoundingClientRect()
	g, _ := grid.GetBoundingClientRect()
	if before.Origin.Y < g.Origin.Y+g.Size.Height {
		t.Fatalf("the last card at y=%g should start below the grid's bottom %g", before.Origin.Y, g.Origin.Y+g.Size.Height)
	}
	for range 40 {
		grid.ScrollBy(0, 3)
		h.Flush()
	}
	after, _ := last.GetBoundingClientRect()
	if after.Origin.Y >= before.Origin.Y {
		t.Errorf("scrolling should bring the last card up: before %g, after %g", before.Origin.Y, after.Origin.Y)
	}
}

func TestStartCategoryShowsCompleteCards(t *testing.T) {
	previous := *startCategory
	*startCategory = "text"
	t.Cleanup(func() {
		*startCategory = previous
	})

	h := mount(t)
	shown := filterEntries("text", "")
	text(t, h, "count", fmt.Sprintf("%d of %d components", len(shown), len(entries)))
	grid, _ := node(t, h, "grid").GetBoundingClientRect()
	for _, e := range shown {
		card, _ := node(t, h, "card-"+e.ID).GetBoundingClientRect()
		if card.Origin.X+card.Size.Width > grid.Origin.X+grid.Size.Width ||
			card.Origin.Y+card.Size.Height > grid.Origin.Y+grid.Size.Height {
			t.Errorf("card %s %+v is clipped by the grid %+v", e.ID, card, grid)
		}
	}
}

func TestCategoriesAndSearchFilterTheCards(t *testing.T) {
	h := mount(t)
	text(t, h, "nav-forms-count", "6")

	h.User().Click(inView(t, h, "nav-forms"))
	text(t, h, "count", "6 of 14 components")
	if h.GetNodeByID("card-button") == nil || h.GetNodeByID("card-box") != nil {
		t.Fatal("the Forms category should keep only form cards")
	}

	h.User().Click(inView(t, h, "search"))
	h.Type("radio")
	text(t, h, "count", "1 of 14 components")
	if h.GetNodeByID("card-radio") == nil || h.GetNodeByID("card-button") != nil {
		t.Fatal("searching for radio should keep only the radio card")
	}

	h.User().Click(inView(t, h, "nav-all"))
	text(t, h, "count", "1 of 14 components")

	h.User().Click(inView(t, h, "search"))
	h.Play("<End>", "zzz")
	text(t, h, "empty", "No components match “radiozzz”.")
	text(t, h, "count", "0 of 14 components")
}

func TestButtonCountsClicksAndDisabledOneIsInert(t *testing.T) {
	h := mount(t)
	text(t, h, "demo-button", "Clicks: 0")
	h.User().Click(inView(t, h, "demo-button"))
	h.User().Click(inView(t, h, "demo-button"))
	text(t, h, "demo-button", "Clicks: 2")
	h.User().Click(inView(t, h, "demo-button-reset"))
	text(t, h, "demo-button", "Clicks: 0")
	h.Expect(node(t, h, "demo-button-disabled")).ToBeDisabled(true)
}

func TestTextFieldsEchoWhatYouType(t *testing.T) {
	h := mount(t)
	h.User().Click(inView(t, h, "demo-name"))
	h.Type("Ada")
	text(t, h, "demo-greeting", "Hello, Ada!")

	h.User().Click(inView(t, h, "demo-secret"))
	h.Type("hunter2")
	text(t, h, "demo-secret-count", "7 characters in the passphrase.")

	h.User().Click(inView(t, h, "demo-bio"))
	h.Play("hi", "<Enter>", "there")
	text(t, h, "demo-bio-count", "8 / 140 characters")
}

func TestLabelFocusesItsField(t *testing.T) {
	h := mount(t)
	h.User().Click(inView(t, h, "demo-label-input-label"))
	if got := h.Env.CurrentFocus(); got == nil || got.(dom.Element).ID() != "demo-label-input" {
		t.Fatalf("focus = %v, want the labelled input", got)
	}
}

func TestChoicesRespondToLabelsAndKeys(t *testing.T) {
	h := mount(t)
	text(t, h, "demo-checks", "News is on. Terms are off.")
	h.User().Click(inView(t, h, "demo-terms-label"))
	h.User().Click(inView(t, h, "demo-news"))
	text(t, h, "demo-checks", "News is off. Terms are on.")

	text(t, h, "demo-plan-value", "Selected plan: pro.")
	h.User().Click(inView(t, h, "demo-plan-team-label"))
	text(t, h, "demo-plan-value", "Selected plan: team.")
}

func TestSelectChoosesAFruit(t *testing.T) {
	h := mount(t)
	text(t, h, "demo-fruit-value", "Nothing chosen yet.")
	h.User().Click(inView(t, h, "demo-fruit"))
	h.User().Click(h.Screen().GetByText("Cherry"))
	text(t, h, "demo-fruit-value", "You picked Cherry.")
}

func TestOverlayOpensAndCloses(t *testing.T) {
	h := mount(t)
	if h.GetNodeByID("demo-tip") != nil {
		t.Fatal("the tip should start closed")
	}
	h.User().Click(inView(t, h, "demo-tip-button"))
	if h.GetNodeByID("demo-tip") == nil {
		t.Fatal("the tip should open")
	}
	h.User().Click(inView(t, h, "demo-tip-button"))
	if h.GetNodeByID("demo-tip") != nil {
		t.Fatal("a second press should close the tip")
	}
}

func TestDialogReportsTheDecision(t *testing.T) {
	h := mount(t)
	text(t, h, "demo-dialog-result", "No decision yet.")

	h.User().Click(inView(t, h, "demo-dialog-open"))
	if h.GetNodeByID("demo-dialog") == nil {
		t.Fatal("the dialog should open")
	}
	h.Play("<Esc>")
	if h.GetNodeByID("demo-dialog") != nil {
		t.Fatal("Escape should close the dialog")
	}
	text(t, h, "demo-dialog-result", "Dismissed the dialog.")

	h.User().Click(inView(t, h, "demo-dialog-open"))
	h.User().Click(inView(t, h, "demo-dialog-confirm"))
	text(t, h, "demo-dialog-result", "Settings were reset.")

	h.User().Click(inView(t, h, "demo-dialog-open"))
	h.User().Click(inView(t, h, "demo-dialog-cancel"))
	text(t, h, "demo-dialog-result", "Kept your settings.")
}

func TestTableShowsItsRows(t *testing.T) {
	h := mount(t)
	h.User().Click(inView(t, h, "nav-display"))
	for _, want := range []string{"Package", "Terminal", "Desktop and web", "3 packages"} {
		if h.QueryByText(want) == nil {
			t.Errorf("table is missing %q\n%s", want, h.DumpText())
		}
	}
}
