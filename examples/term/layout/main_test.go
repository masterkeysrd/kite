package main

import (
	"testing"

	"github.com/masterkeysrd/kite/term/termtest"
)

func mountLayout(t *testing.T, w, h int) *termtest.Harness {
	t.Helper()
	return termtest.Render(t, AppWithBar(), termtest.WithSize(w, h))
}

func TestLayoutShowcase_TabsAndDevToolsBar(t *testing.T) {
	h := mountLayout(t, 100, 42)

	h.ExpectScreen().
		ToContainText("Layout Algorithms & Responsive Showcase").
		ToContainText("KITE / LAYOUT").
		ToContainText("1: Flex").
		ToContainText("5: Responsive").
		ToContainText("[F12] devtools").
		ToContainText("[Ctrl+D] x-ray").
		ToContainText("[Ctrl+Shift+C] pick").
		ToContainText("1. Inline Flex").
		ToContainText("6. Flex Wrap")

	// Switch to Grid tab and exercise view presets.
	h.KeyPress("2")
	h.Flush()
	h.ExpectScreen().
		ToContainText("1. Basic 2x2 Grid").
		ToContainText("View 1/6")

	h.KeyPress("n")
	h.Flush()
	h.ExpectScreen().
		ToContainText("2. Spanning Grid").
		ToContainText("View 2/6")

	h.ClickByID("grid-preset-5")
	h.Flush()
	h.ExpectScreen().
		ToContainText("6. Holy Grail Layout").
		ToContainText("HEADER").
		ToContainText("FOOTER")

	// Switch to Table tab.
	h.KeyPress("3")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Well-formed Table").
		ToContainText("Total Users: 1 (Spanning)").
		ToContainText("Grouped Table (thead, tbody, tfoot)")

	// Switch to List tab.
	h.KeyPress("4")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Kite List Components Demonstration").
		ToContainText("Initialize engine").
		ToContainText("Another parent item")

	// Switch to Responsive tab.
	h.KeyPress("5")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Responsive Styling & Hook Demo").
		ToContainText("WIDE SCREEN DETECTED (100 cells wide)")
}
