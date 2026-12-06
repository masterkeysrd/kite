package main

import (
	"testing"

	"github.com/masterkeysrd/kite/term/termtest"
)

func mountStyling(t *testing.T, w, h int) *termtest.Harness {
	t.Helper()
	return termtest.Render(t, AppWithBar(), termtest.WithSize(w, h))
}

func TestStylingShowcase_AllTabs(t *testing.T) {
	h := mountStyling(t, 100, 42)

	// 1. Opacity tab
	h.ExpectScreen().
		ToContainText("Kite Term Styling").
		ToContainText("STYLING").
		ToContainText("[F12] devtools").
		ToContainText("[Ctrl+D] x-ray").
		ToContainText("[Ctrl+Shift+C] pick").
		ToContainText("RGBA Opacity & Color Blending").
		ToContainText("RED BAND")

	h.KeyPress("o")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Semi-Transparent Dialog").
		ToContainText("Current Alpha Opacity: 128 / 255")

	h.KeyPress("+")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Current Alpha Opacity: 148 / 255")

	// 2. Overlays tab (and automatic opacity overlay cleanup on tab switch)
	h.KeyPress("2")
	h.Flush()
	h.ExpectScreen().
		ToNotContainText("Semi-Transparent Dialog").
		ToContainText("Top-Layer & Anchored Overlays").
		ToContainText("Placement: Bottom | Flip: true").
		ToContainText("ANCHOR").
		ToContainText("I am an Overlay")

	h.ClickByID("overlay-top")
	h.Flush()
	h.ExpectScreen().ToContainText("Placement: Top | Flip: true")

	h.ClickByID("overlay-flip")
	h.Flush()
	h.ExpectScreen().ToContainText("Placement: Top | Flip: false")

	h.ClickByID("overlay-centered-btn")
	h.Flush()
	h.ExpectScreen().ToContainText("I am an Overlay!")

	h.KeyPress("o")
	h.Flush()
	h.ExpectScreen().ToNotContainText("I am an Overlay!")

	// 3. Borders & Scroll tab
	h.KeyPress("3")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Border Styles & Junction Merging").
		ToContainText("Single").
		ToContainText("Rounded").
		ToContainText("Double").
		ToContainText("Thick").
		ToContainText("Top-Left Cell").
		ToContainText("Log entry #01").
		ToContainText("ScrollY: 0")

	h.ClickByID("scroll-down-btn")
	h.Flush()
	h.ExpectScreen().
		ToContainText("ScrollY: 3").
		ToContainText("Log entry #07")

	h.ClickByID("scroll-top-btn")
	h.Flush()
	h.ExpectScreen().
		ToContainText("ScrollY: 0").
		ToContainText("Log entry #01")

	// 4. Pseudo-States tab
	h.KeyPress("4")
	h.Flush()
	h.ExpectScreen().
		ToContainText(":hover, :focus & :active").
		ToContainText(":focus-within Container").
		ToContainText("Disabled Action")

	h.ClickByID("pseudo-action-btn")
	h.Flush()
	h.ExpectScreen().ToContainText("Presses: 1")

	h.ClickByID("pseudo-toggle-disabled")
	h.Flush()
	h.ExpectScreen().ToContainText("Enabled Action")

	h.ClickByID("pseudo-checkbox")
	h.Flush()
	h.ExpectScreen().ToContainText("Notifications enabled (:checked)")
}
