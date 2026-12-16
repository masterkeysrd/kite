// Regression tests for TableAlgorithm / TableFragmentBuilder — covers GitHub Issue #23 (shrinkable TD columns with TextOverflowEllipsis).
package regressions

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTable_Regression_ShrinkableTDEllipsis(t *testing.T) {
	t.Run("WhiteSpaceNoWrap_OverflowHidden_Ellipsis", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 28, Height: 6})
		defer env.Close()

		table := element.Table(
			element.TR(
				element.TD("ID").Style(style.S().Width(style.Cells(4))),
				element.TD("A very long description that overflows narrow terminals").Style(
					style.S().
						WhiteSpace(style.WhiteSpaceNoWrap).
						Overflow(style.OverflowHidden).
						TextOverflow(style.TextOverflowEllipsis),
				),
			),
		).Style(style.S().Width(style.Pct(100)))

		env.Mount(table)
		env.RenderFrame()

		// Narrow viewport (28 cells): ID=4, Description=24 -> 23 chars + "…".
		termtest.ExpectScreen(t, env).
			ToContainText("ID").
			ToContainText("A very long description…")

		// Resize wider: full text renders with no ellipsis.
		env.Resize(80, 6)
		env.RenderFrame()

		termtest.ExpectScreen(t, env).
			ToContainText("A very long description that overflows narrow terminals").
			ToNotContainText("…")
	})

	t.Run("WhiteSpacePre_OverflowHidden_Ellipsis", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 24, Height: 6})
		defer env.Close()

		table := element.Table(
			element.TR(
				element.TD("OK").Style(style.S().Width(style.Cells(4))),
				element.TD("Preformatted   long description text").Style(
					style.S().
						WhiteSpace(style.WhiteSpacePre).
						Overflow(style.OverflowHidden).
						TextOverflow(style.TextOverflowEllipsis),
				),
			),
		).Style(style.S().Width(style.Pct(100)))

		env.Mount(table)
		env.RenderFrame()

		// ID=4, Description=20 -> 19 chars + "…".
		termtest.ExpectScreen(t, env).
			ToContainText("OK").
			ToContainText("Preformatted   long…")
	})

	t.Run("AutoWidthTable_ShrinksToViewport", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 24, Height: 6})
		defer env.Close()

		table := element.Table(
			element.TR(
				element.TD("ID").Style(style.S().Width(style.Cells(4))),
				element.TD("Flexible description that exceeds 20 cells").Style(
					style.S().
						WhiteSpace(style.WhiteSpaceNoWrap).
						Overflow(style.OverflowHidden).
						TextOverflow(style.TextOverflowEllipsis),
				),
			),
		)

		env.Mount(table)
		env.RenderFrame()

		termtest.ExpectScreen(t, env).
			ToContainText("ID").
			ToContainText("Flexible descriptio…")
	})

	t.Run("MinWidthZero_BorderedTable", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 24, Height: 6})
		defer env.Close()

		cellBorder := style.SingleBorder()
		table := element.Table(
			element.TR(
				element.TD("ID").Style(style.S().Border(cellBorder).Padding(0, 1)),
				element.TD("Description that must truncate cleanly").Style(
					style.S().
						Border(cellBorder).
						Padding(0, 1).
						MinWidth(style.Cells(0)).
						WhiteSpace(style.WhiteSpaceNoWrap).
						TextOverflow(style.TextOverflowEllipsis),
				),
			),
		).Style(style.S().Width(style.Pct(100)).Border(cellBorder).BorderCollapse(style.BorderCollapse))

		env.Mount(table)
		env.RenderFrame()

		lines := termtest.ExpectScreen(t, env).Lines()
		if len(lines) < 3 {
			t.Fatalf("expected at least 3 rendered lines, got %d", len(lines))
		}
		// Content row is line 1: │ID│<truncated>│
		contentLine := lines[1]
		if !strings.Contains(contentLine, "…") {
			t.Errorf("expected content row to contain ellipsis, got %q", contentLine)
		}
		if !strings.HasSuffix(contentLine, "│") {
			t.Errorf("expected right border to remain intact, got %q", contentLine)
		}
		if len([]rune(contentLine)) != 24 {
			t.Errorf("expected rendered row width 24, got %d (%q)", len([]rune(contentLine)), contentLine)
		}
	})
}
