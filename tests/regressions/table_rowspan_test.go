// Regression tests for TableAlgorithm / TableSectionAlgorithm — covers RowSpan border collapse and height stretching.
package regressions

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTable_HealthyFilterKeepsSectionBordersAligned(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 42, Height: 12})
	defer env.Close()

	cellStyle := style.S().
		Border(style.SingleBorder()).
		Padding(0, 1)

	makeRow := func(service, status, latency string) *element.TableRowElement {
		return element.TR(
			element.TD(service).Style(cellStyle),
			element.TD(status).Style(cellStyle),
			element.TD(latency).Style(cellStyle),
		)
	}

	gateway := makeRow("Gateway", "● Healthy", "12 ms")
	worker := makeRow("Worker", "▲ Degraded", "88 ms")
	cache := makeRow("Cache", "● Healthy", "4 ms")

	head := element.THead(makeRow("SERVICE", "STATUS", "LATENCY"))
	body := element.TBody(gateway, worker, cache)
	table := element.Table(head, body).Style(style.S().Width(style.Pct(100)).BorderCollapse(style.BorderCollapse))

	env.Mount(table)
	env.RenderFrame()

	if !strings.Contains(env.DumpText(), "Degraded") {
		t.Fatal("missing degraded service before filtering")
	}

	// Filter to Healthy rows only, shrinking column 1's intrinsic width.
	for child := body.FirstChild(); child != nil; child = body.FirstChild() {
		body.RemoveChild(child)
	}
	body.AppendChild(gateway)
	body.AppendChild(cache)
	env.RenderFrame()

	screen := env.DumpText()
	lines := termtest.ExpectScreen(t, env).Lines()
	if strings.Contains(screen, "Worker") {
		t.Fatalf("unexpected Worker row after filtering:\n%s", screen)
	}
	if !strings.Contains(lines[3], "Gateway") || !strings.Contains(lines[5], "Cache") {
		t.Fatalf("unexpected filtered rows:\n%s", screen)
	}

	wantLines := []string{
		"│ SERVICE    │ STATUS       │ LATENCY    │",
		"├────────────┼──────────────┼────────────┤",
		"│ Gateway    │ ● Healthy    │ 12 ms      │",
	}
	for i, want := range wantLines {
		if got := lines[i+1]; got != want {
			t.Errorf("line %d:\n got %q\nwant %q", i+1, got, want)
		}
	}
}

func TestTable_Regression_RowSpanBorderCollapseAndStretch(t *testing.T) {
	t.Run("QueueReleaseBuildPublish", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 30, Height: 10})
		defer env.Close()

		cell := func(label string) *element.TableCellElement {
			return element.TD(label).Style(style.S().Border(style.SingleBorder()))
		}

		runs := element.Table(element.TBody(
			element.TR(cell("Queue").SetColSpan(2)),
			element.TR(cell("Release").SetRowSpan(2), cell("Build")),
			element.TR(cell("Publish")),
		)).Style(style.S().BorderCollapse(style.BorderCollapse))

		env.Mount(runs)
		env.RenderFrame()

		// Col 0: "Release" (7) + 2 borders = 9
		// Col 1: "Publish" (7) + 2 borders = 9
		// Total collapsed width: 9 + 9 - 1 = 17
		want := []string{
			"┌───────────────┐",
			"│Queue          │",
			"├───────┬───────┤",
			"│Release│Build  │",
			"│       ├───────┤",
			"│       │Publish│",
			"└───────┴───────┘",
		}

		lines := termtest.ExpectScreen(t, env).Lines()
		for i, w := range want {
			if i >= len(lines) {
				t.Fatalf("missing line %d: want %q", i, w)
			}
			gotRunes := []rune(lines[i])
			wantRunes := []rune(w)
			if len(gotRunes) < len(wantRunes) {
				t.Fatalf("line %d too short: got %q, want %q", i, lines[i], w)
			}
			if string(gotRunes[:len(wantRunes)]) != w {
				t.Errorf("line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
			}
			// Ensure no trailing border characters leaked past the table right edge.
			for j := len(wantRunes); j < len(gotRunes); j++ {
				if gotRunes[j] != ' ' {
					t.Errorf("line %d unexpected trailing rune %q at col %d: %q", i, gotRunes[j], j, lines[i])
					break
				}
			}
		}
	})

	t.Run("TallRowSpanCellNoOverflow", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 30, Height: 10})
		defer env.Close()

		cell := func(label string) *element.TableCellElement {
			return element.TD(label).Style(style.S().Border(style.SingleBorder()))
		}

		runs := element.Table(
			element.TR(cell("L1\nL2\nL3\nL4").SetRowSpan(2), cell("Build")),
			element.TR(cell("Publish")),
		).Style(style.S().BorderCollapse(style.BorderCollapse))

		env.Mount(runs)
		env.RenderFrame()

		want := []string{
			"┌──┬───────┐",
			"│L1│Build  │",
			"│L2├───────┤",
			"│L3│Publish│",
			"│L4│       │",
			"└──┴───────┘",
		}

		lines := termtest.ExpectScreen(t, env).Lines()
		for i, w := range want {
			gotRunes := []rune(lines[i])
			wantRunes := []rune(w)
			if string(gotRunes[:len(wantRunes)]) != w {
				t.Errorf("line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
			}
			for j := len(wantRunes); j < len(gotRunes); j++ {
				if gotRunes[j] != ' ' {
					t.Errorf("line %d unexpected trailing rune %q at col %d: %q", i, gotRunes[j], j, lines[i])
					break
				}
			}
		}
	})

	t.Run("OuterTableBorderWithRowSpanAndColSpan", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 30, Height: 10})
		defer env.Close()

		cell := func(label string) *element.TableCellElement {
			return element.TD(label).Style(style.S().Border(style.SingleBorder()))
		}

		runs := element.Table(element.TBody(
			element.TR(cell("Queue").SetColSpan(2)),
			element.TR(cell("Release").SetRowSpan(2), cell("Build")),
			element.TR(cell("Publish")),
		)).Style(style.S().Border(style.SingleBorder()).BorderCollapse(style.BorderCollapse))

		env.Mount(runs)
		env.RenderFrame()

		want := []string{
			"┌───────────────┐",
			"│Queue          │",
			"├───────┬───────┤",
			"│Release│Build  │",
			"│       ├───────┤",
			"│       │Publish│",
			"└───────┴───────┘",
		}

		lines := termtest.ExpectScreen(t, env).Lines()
		for i, w := range want {
			gotRunes := []rune(lines[i])
			wantRunes := []rune(w)
			if string(gotRunes[:len(wantRunes)]) != w {
				t.Errorf("line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
			}
			for j := len(wantRunes); j < len(gotRunes); j++ {
				if gotRunes[j] != ' ' {
					t.Errorf("line %d unexpected trailing rune %q at col %d: %q", i, gotRunes[j], j, lines[i])
					break
				}
			}
		}
	})

	t.Run("ThreeColMiddleRowSpan", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 30, Height: 10})
		defer env.Close()

		cell := func(label string) *element.TableCellElement {
			return element.TD(label).Style(style.S().Border(style.SingleBorder()))
		}

		runs := element.Table(
			element.TR(cell("A"), cell("B").SetRowSpan(2), cell("C")),
			element.TR(cell("D"), cell("E")),
		).Style(style.S().BorderCollapse(style.BorderCollapse))

		env.Mount(runs)
		env.RenderFrame()

		want := []string{
			"┌─┬─┬─┐",
			"│A│B│C│",
			"├─┤ ├─┤",
			"│D│ │E│",
			"└─┴─┴─┘",
		}

		lines := termtest.ExpectScreen(t, env).Lines()
		for i, w := range want {
			gotRunes := []rune(lines[i])
			wantRunes := []rune(w)
			if string(gotRunes[:len(wantRunes)]) != w {
				t.Errorf("line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
			}
		}
	})

	t.Run("RowSpanExceedsRemainingRowsClampsCleanly", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 30, Height: 10})
		defer env.Close()

		cell := func(label string) *element.TableCellElement {
			return element.TD(label).Style(style.S().Border(style.SingleBorder()))
		}

		tbl := element.Table(element.TBody(
			element.TR(cell("A"), cell("B")),
			element.TR(cell("C").SetRowSpan(5), cell("D")),
		)).Style(style.S().BorderCollapse(style.BorderCollapse))

		env.Mount(tbl)
		env.RenderFrame()

		want := []string{
			"┌─┬─┐",
			"│A│B│",
			"├─┼─┤",
			"│C│D│",
			"└─┴─┘",
		}

		lines := termtest.ExpectScreen(t, env).Lines()
		for i, w := range want {
			gotRunes := []rune(lines[i])
			wantRunes := []rune(w)
			if string(gotRunes[:len(wantRunes)]) != w {
				t.Errorf("line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
			}
		}
		for i := len(want); i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) != "" {
				t.Errorf("unexpected extra content on line %d: %q", i, lines[i])
			}
		}
	})

	t.Run("MultiSectionIsolation_CachedTHeadWithDirtyTBody", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 30, Height: 10})
		defer env.Close()

		cell := func(label string) *element.TableCellElement {
			return element.TD(label).Style(style.S().Border(style.SingleBorder()))
		}

		bodyText := element.Text("B1")
		bodyCell := element.TD(bodyText).Style(style.S().Border(style.SingleBorder()))
		tbl := element.Table(
			element.THead(
				element.TR(cell("H1").SetRowSpan(4), cell("H2")),
			),
			element.TBody(
				element.TR(bodyCell, cell("B2")),
			),
		).Style(style.S().BorderCollapse(style.BorderCollapse))

		env.Mount(tbl)
		env.RenderFrame()

		want1 := []string{
			"┌──┬──┐",
			"│H1│H2│",
			"├──┼──┤",
			"│B1│B2│",
			"└──┴──┘",
		}
		lines := termtest.ExpectScreen(t, env).Lines()
		for i, w := range want1 {
			gotRunes := []rune(lines[i])
			wantRunes := []rune(w)
			if string(gotRunes[:len(wantRunes)]) != w {
				t.Errorf("frame 1 line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
			}
		}

		// Mutate only TBody so THead stays cached while TBody re-layouts.
		bodyText.SetData("X1")
		env.RenderFrame()

		want2 := []string{
			"┌──┬──┐",
			"│H1│H2│",
			"├──┼──┤",
			"│X1│B2│",
			"└──┴──┘",
		}
		lines = termtest.ExpectScreen(t, env).Lines()
		for i, w := range want2 {
			gotRunes := []rune(lines[i])
			wantRunes := []rune(w)
			if string(gotRunes[:len(wantRunes)]) != w {
				t.Errorf("frame 2 line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
			}
		}
	})

	t.Run("SpanOnlyRowVisibleAndNotCulled", func(t *testing.T) {
		t.Run("FollowedByEmptyRow", func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 20, Height: 8})
			defer env.Close()

			cell := func(label string) *element.TableCellElement {
				return element.TD(label).Style(style.S().Border(style.SingleBorder()))
			}

			tbl := element.Table(
				element.TR(cell("A").SetRowSpan(2), cell("B").SetRowSpan(2)),
				element.TR(),
			).Style(style.S().BorderCollapse(style.BorderCollapse))

			env.Mount(tbl)
			env.RenderFrame()

			want := []string{
				"┌─┬─┐",
				"│A│B│",
				"└─┴─┘",
			}
			lines := termtest.ExpectScreen(t, env).Lines()
			for i, w := range want {
				gotRunes := []rune(lines[i])
				wantRunes := []rune(w)
				if string(gotRunes[:len(wantRunes)]) != w {
					t.Errorf("line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
				}
			}
		})

		t.Run("FollowedByRowWithCellC", func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 20, Height: 8})
			defer env.Close()

			cell := func(label string) *element.TableCellElement {
				return element.TD(label).Style(style.S().Border(style.SingleBorder()))
			}

			tbl := element.Table(
				element.TR(cell("A").SetRowSpan(2), cell("B").SetRowSpan(2)),
				element.TR(cell("C")),
			).Style(style.S().BorderCollapse(style.BorderCollapse))

			env.Mount(tbl)
			env.RenderFrame()

			want := []string{
				"┌─┬─┬─┐",
				"│A│B│C│",
				"└─┴─┴─┘",
			}
			lines := termtest.ExpectScreen(t, env).Lines()
			for i, w := range want {
				gotRunes := []rune(lines[i])
				wantRunes := []rune(w)
				if string(gotRunes[:len(wantRunes)]) != w {
					t.Errorf("line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
				}
			}
		})

		t.Run("ScrolledAndHitTestedLowerSpannedRow", func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 20, Height: 8})
			defer env.Close()

			cell := func(label string) *element.TableCellElement {
				return element.TD(label).Style(style.S().Border(style.SingleBorder()))
			}

			clicked := false
			spanned := cell("L1\nL2\nL3\nL4").SetRowSpan(2).OnClick(func(e *event.MouseEvent) {
				clicked = true
			})

			tbl := element.Table(
				element.TR(spanned, cell("Build")),
				element.TR(cell("Publish")),
			).Style(style.S().BorderCollapse(style.BorderCollapse))

			scroller := element.Box(tbl).Style(style.S().
				Width(style.Cells(16)).
				Height(style.Cells(3)).
				OverflowY(style.OverflowScroll))

			env.Mount(scroller)
			env.RenderFrame()

			// Scroll down so row 0's top (L1/Build) is above the viewport and L4/Publish are visible.
			scroller.ScrollTo(0, 3)
			env.RenderFrame()

			lines := termtest.ExpectScreen(t, env).Lines()
			// At scrollY=3, table lines 3..5 ("│L3│Publish│", "│L4│       │", "└──┴───────┘") are visible.
			wantScrolled := []string{
				"│L3│Publish│",
				"│L4│       │",
				"└──┴───────┘",
			}
			for i, w := range wantScrolled {
				gotRunes := []rune(lines[i])
				wantRunes := []rune(w)
				if string(gotRunes[:len(wantRunes)]) != w {
					t.Errorf("scrolled line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
				}
			}

			// Click on the visible lower row of the RowSpan=2 cell (L4 at (1, 1)).
			env.Click(1, 1)
			env.Flush()
			if !clicked {
				t.Errorf("expected click on scrolled lower row of RowSpan=2 cell to hit spanned TD")
			}
		})
	})

	t.Run("MixedBorderRows", func(t *testing.T) {
		t.Run("BorderlessTHeadAboveBorderedTBody", func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 30, Height: 8})
			defer env.Close()

			bordered := func(label string) *element.TableCellElement {
				return element.TD(label).Style(style.S().Border(style.SingleBorder()))
			}

			tbl := element.Table(
				element.THead(
					element.TR(element.TD("Account"), element.TD("Role")),
				),
				element.TBody(
					element.TR(bordered("Alice"), bordered("Admin")),
				),
			).Style(style.S().BorderCollapse(style.BorderCollapse))

			env.Mount(tbl)
			env.RenderFrame()

			lines := termtest.ExpectScreen(t, env).Lines()
			if strings.Contains(lines[0], "AccounRole") {
				t.Fatalf("THead Account was overwritten by Role: %q", lines[0])
			}
			if !strings.HasPrefix(lines[0], "AccountRole") {
				t.Errorf("expected line 0 to start with %q, got %q", "AccountRole", lines[0])
			}
			wantBody := []string{
				"┌─────┬─────┐",
				"│Alice│Admin│",
				"└─────┴─────┘",
			}
			for i, w := range wantBody {
				gotRunes := []rune(lines[i+1])
				wantRunes := []rune(w)
				if string(gotRunes[:len(wantRunes)]) != w {
					t.Errorf("line %d mismatch:\n got: %q\nwant: %q", i+1, string(gotRunes[:len(wantRunes)]), w)
				}
			}
		})

		t.Run("BorderedRowSpanNextToBorderlessCell", func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 20, Height: 8})
			defer env.Close()

			bordered := func(label string) *element.TableCellElement {
				return element.TD(label).Style(style.S().Border(style.SingleBorder()))
			}

			tbl := element.Table(
				element.TR(bordered("Left").SetRowSpan(2), element.TD("R0")),
				element.TR(bordered("R1")),
			).Style(style.S().BorderCollapse(style.BorderCollapse))

			env.Mount(tbl)
			env.RenderFrame()

			want := []string{
				"┌────┐R0",
				"│Left├──┐",
				"│    │R1│",
				"└────┴──┘",
			}
			lines := termtest.ExpectScreen(t, env).Lines()
			for i, w := range want {
				gotRunes := []rune(lines[i])
				wantRunes := []rune(w)
				if string(gotRunes[:len(wantRunes)]) != w {
					t.Errorf("line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
				}
			}
		})

		t.Run("BorderlessRowSpanPreservesNextRowLeftBorder", func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
			defer env.Close()

			bordered := func(label string) *element.TableCellElement {
				return element.TD(label).Style(style.S().Border(style.SingleBorder()))
			}

			tbl := element.Table(
				element.TR(element.TD("LS").SetRowSpan(2), element.TD("R0")),
				element.TR(bordered("R1")),
				element.TR(bordered("C0"), bordered("C1")),
			).Style(style.S().BorderCollapse(style.BorderCollapse))

			env.Mount(tbl)
			env.RenderFrame()

			want := []string{
				"LS  R0",
				"   ┌──┐",
				"   │R1│",
				"┌──┼──┤",
				"│C0│C1│",
				"└──┴──┘",
			}
			lines := termtest.ExpectScreen(t, env).Lines()
			for i, w := range want {
				gotRunes := []rune(lines[i])
				wantRunes := []rune(w)
				if string(gotRunes[:len(wantRunes)]) != w {
					t.Errorf("line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
				}
			}
		})
	})

	t.Run("StaggeredRowSpanZeroHeightSpanOnlyRow", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
		defer env.Close()

		cell := func(label string) *element.TableCellElement {
			return element.TD(label).Style(style.S().Border(style.SingleBorder()))
		}

		tbl := element.Table(
			element.TR(cell("A").SetRowSpan(2), cell("B1\nB2")),
			element.TR(cell("C").SetRowSpan(2)),
			element.TR(cell("D")),
		).Style(style.S().BorderCollapse(style.BorderCollapse))

		env.Mount(tbl)
		env.RenderFrame()

		want := []string{
			"┌─┬──┐",
			"│A│B1│",
			"│ │B2│",
			"├─┼──┤",
			"│D│C │",
			"└─┴──┘",
		}
		lines := termtest.ExpectScreen(t, env).Lines()
		for i, w := range want {
			gotRunes := []rune(lines[i])
			wantRunes := []rune(w)
			if string(gotRunes[:len(wantRunes)]) != w {
				t.Errorf("line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
			}
		}
		for i := len(want); i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) != "" {
				t.Errorf("unexpected extra content on line %d: %q", i, lines[i])
			}
		}
	})

	t.Run("EmptyBorderedTRs", func(t *testing.T) {
		t.Run("TrailingEmptyBorderedTR", func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 20, Height: 8})
			defer env.Close()

			cell := func(label string) *element.TableCellElement {
				return element.TD(label).Style(style.S().Border(style.SingleBorder()))
			}

			tbl := element.Table(
				element.TR(cell("A"), cell("B")),
				element.TR().Style(style.S().Border(style.SingleBorder())),
			).Style(style.S().BorderCollapse(style.BorderCollapse))

			env.Mount(tbl)
			env.RenderFrame()

			want := []string{
				"┌─┬─┐",
				"│A│B│",
				"└─┴─┘",
			}
			lines := termtest.ExpectScreen(t, env).Lines()
			for i, w := range want {
				gotRunes := []rune(lines[i])
				wantRunes := []rune(w)
				if string(gotRunes[:len(wantRunes)]) != w {
					t.Errorf("line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
				}
			}
			for i := len(want); i < len(lines); i++ {
				if strings.TrimSpace(lines[i]) != "" {
					t.Errorf("unexpected extra content on line %d: %q", i, lines[i])
				}
			}
		})

		t.Run("LeadingEmptyBorderedTRInsideBorderedTable", func(t *testing.T) {
			t.Run("BorderlessRowBelow", func(t *testing.T) {
				env := termtest.New(t, termtest.Config{Width: 20, Height: 8})
				defer env.Close()

				tbl := element.Table(
					element.TR().Style(style.S().Border(style.SingleBorder())),
					element.TR(element.TD("A")),
				).Style(style.S().Border(style.SingleBorder()).BorderCollapse(style.BorderCollapse))

				env.Mount(tbl)
				env.RenderFrame()

				want := []string{
					"┌─┐",
					"│A│",
					"└─┘",
				}
				lines := termtest.ExpectScreen(t, env).Lines()
				for i, w := range want {
					gotRunes := []rune(lines[i])
					wantRunes := []rune(w)
					if string(gotRunes[:len(wantRunes)]) != w {
						t.Errorf("line %d mismatch:\n got: %q\nwant: %q", i, string(gotRunes[:len(wantRunes)]), w)
					}
				}
				for i := len(want); i < len(lines); i++ {
					if strings.TrimSpace(lines[i]) != "" {
						t.Errorf("unexpected extra content on line %d: %q", i, lines[i])
					}
				}
			})

			t.Run("BorderedRowBelow", func(t *testing.T) {
				env := termtest.New(t, termtest.Config{Width: 20, Height: 8})
				defer env.Close()

				tbl := element.Table(
					element.TR().Style(style.S().Border(style.SingleBorder())),
					element.TR(element.TD("A").Style(style.S().Border(style.SingleBorder()))),
				).Style(style.S().Border(style.SingleBorder()).BorderCollapse(style.BorderCollapse))

				env.Mount(tbl)
				env.RenderFrame()

				lines := termtest.ExpectScreen(t, env).Lines()
				if strings.Contains(lines[0], "A") {
					t.Fatalf("row 1 overwrote table top border: %q", lines[0])
				}
				if got := strings.TrimRight(lines[2], " "); got != "│A│" {
					t.Errorf("line 2 mismatch: got %q, want %q", got, "│A│")
				}
				if got := strings.TrimRight(lines[3], " "); got != "└─┘" {
					t.Errorf("line 3 mismatch: got %q, want %q", got, "└─┘")
				}
			})
		})
	})
}
