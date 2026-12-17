// Regression tests for TableAlgorithm / GFX & Term Painters — covers port-agnostic BorderCollapse and SuppressedBorders.
package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/offscreen"

	"github.com/masterkeysrd/kite/core/dom"
	gfxel "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	gfxstyle "github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTerminalDividerJunctions(t *testing.T) {
	collapse := style.S().BorderCollapse(style.BorderCollapse)
	separate := style.S().BorderCollapse(style.BorderSeparate)
	for _, tc := range []struct {
		name           string
		frame, divider style.Style
		middle         string
	}{
		{"default", style.S(), style.S(), "│───│"},
		{"inherited", collapse, style.S(), "├───┤"},
		{"divider opts out", collapse, separate, "│───│"},
		{"divider only", style.S(), collapse, "│───│"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 5, Height: 5})
			defer env.Close()

			frame := tc.frame.Border(style.SingleBorder()).Height(style.Cells(5))
			line := style.SingleBorder().Left(false).Right(false).Bottom(false)
			divider := tc.divider.Border(line).Height(style.Cells(1)).Margin(1, 0)
			env.Mount(element.Box(element.Box().Style(divider)).Style(frame))
			env.RenderFrame()

			want := "┌───┐\n│   │\n" + tc.middle + "\n│   │\n└───┘\n"
			if got := env.DumpText(); got != want {
				t.Errorf("screen:\n%swant:\n%s", got, want)
			}
		})
	}
}

func gfxBounds(t *testing.T, _ *gfxtest.Environment, el dom.Element) (x, y, w, h float32) {
	t.Helper()
	b, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("no bounds for <%s>", el.TagName())
	}
	return b.Origin.X, b.Origin.Y, b.Size.Width, b.Size.Height
}

func countQuadsCoveringPoint(quads []backend.Rect, px, py float32) (bgHits, borderHits int) {
	for _, q := range quads {
		b := q.Bounds
		if px < b.Origin.X || px >= b.Origin.X+b.Size.Width || py < b.Origin.Y || py >= b.Origin.Y+b.Size.Height {
			continue
		}
		if q.Background.A > 0 {
			bgHits++
		}
		bw := q.BorderWidths
		inBorder := px < b.Origin.X+bw.Left ||
			px >= b.Origin.X+b.Size.Width-bw.Right ||
			py < b.Origin.Y+bw.Top ||
			py >= b.Origin.Y+b.Size.Height-bw.Bottom
		if inBorder && q.BorderColor.A > 0 {
			borderHits++
		}
	}
	return bgHits, borderHits
}

func TestTable_BorderSeparateVsCollapse_BothPorts(t *testing.T) {
	t.Run("GFX", func(t *testing.T) {
		build := func(tableStyle gfxstyle.Style) (*gfxtest.Environment, *gfxel.TableCellElement, *gfxel.TableCellElement, *gfxel.TableCellElement) {
			env := gfxtest.New(t, gfxtest.Config{
				Offscreen: offscreen.Config{Width: 300, Height: 200},
			})
			cs := gfxstyle.S().
				Width(gfxstyle.Px(60)).
				Height(gfxstyle.Px(30)).
				Border(gfxstyle.BorderAll(1, gfxstyle.RGB(30, 40, 50))).
				Background(gfxstyle.White)
			c00 := gfxel.TD(cs, "A")
			c01 := gfxel.TD(cs, "B")
			c10 := gfxel.TD(cs, "C")
			c11 := gfxel.TD(cs, "D")
			tbl := gfxel.Table(
				gfxel.TR(c00, c01),
				gfxel.TR(c10, c11),
			).Style(tableStyle)
			env.Window.Body().AppendChild(tbl)
			env.Flush()
			return env, c00, c01, c10
		}

		// Default is BorderSeparate: 1+1 = 2px between adjacent cells (gap=0 between border-boxes).
		sepEnv, s00, s01, s10 := build(gfxstyle.S())
		x0, y0, w0, h0 := gfxBounds(t, sepEnv, s00)
		x1, _, _, _ := gfxBounds(t, sepEnv, s01)
		_, y2, _, _ := gfxBounds(t, sepEnv, s10)
		if x1 != x0+w0 {
			t.Errorf("separate horizontal cell boundary: c01.X=%g, want c00.X+W=%g", x1, x0+w0)
		}
		if y2 != y0+h0 {
			t.Errorf("separate vertical cell boundary: c10.Y=%g, want c00.Y+H=%g", y2, y0+h0)
		}

		// BorderCollapse: 1px shared seam (c01 overlaps c00 by 1px, c10 overlaps c00 by 1px).
		colEnv, c00, c01, c10 := build(gfxstyle.S().BorderCollapse(gfxstyle.BorderCollapse))
		cx0, cy0, cw0, ch0 := gfxBounds(t, colEnv, c00)
		cx1, _, _, _ := gfxBounds(t, colEnv, c01)
		_, cy2, _, _ := gfxBounds(t, colEnv, c10)
		if cx1 != cx0+cw0-1 {
			t.Errorf("collapsed horizontal cell boundary: c01.X=%g, want %g", cx1, cx0+cw0-1)
		}
		if cy2 != cy0+ch0-1 {
			t.Errorf("collapsed vertical cell boundary: c10.Y=%g, want %g", cy2, cy0+ch0-1)
		}

		// Verify seam pixel (cx0+cw0-0.5, cy0+10) is painted with border ONCE and NO background from c01.
		quads := colEnv.LastScene().DocumentRects()
		bgHits, borderHits := countQuadsCoveringPoint(quads, cx0+cw0-0.5, cy0+10)
		if borderHits != 1 {
			t.Errorf("collapsed vertical seam border hits = %d, want 1", borderHits)
		}
		if bgHits != 1 {
			t.Errorf("collapsed vertical seam bg hits = %d, want 1 (only c00, not c01)", bgHits)
		}
	})

	t.Run("Term", func(t *testing.T) {
		build := func(tableStyle style.Style) []string {
			env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
			defer env.Close()
			cs := style.S().Border(style.SingleBorder())
			tbl := element.Table(
				element.TR(element.TD("A").Style(cs), element.TD("B").Style(cs)),
				element.TR(element.TD("C").Style(cs), element.TD("D").Style(cs)),
			).Style(tableStyle)
			env.Mount(tbl)
			env.RenderFrame()
			return termtest.ExpectScreen(t, env).Lines()
		}

		sepLines := build(style.S())
		// Separate: each cell draws its own 3x3 box -> 6 cols wide, 6 rows tall.
		wantSep := []string{
			"┌─┐┌─┐",
			"│A││B│",
			"└─┘└─┘",
			"┌─┐┌─┐",
			"│C││D│",
			"└─┘└─┘",
		}
		for i, w := range wantSep {
			if got := string([]rune(sepLines[i])[:len([]rune(w))]); got != w {
				t.Errorf("separate line %d = %q, want %q", i, got, w)
			}
		}

		colLines := build(style.S().BorderCollapse(style.BorderCollapse))
		wantCol := []string{
			"┌─┬─┐",
			"│A│B│",
			"├─┼─┤",
			"│C│D│",
			"└─┴─┘",
		}
		for i, w := range wantCol {
			if got := string([]rune(colLines[i])[:len([]rune(w))]); got != w {
				t.Errorf("collapsed line %d = %q, want %q", i, got, w)
			}
		}
	})
}

func TestTable_BorderCollapse_Inheritance(t *testing.T) {
	t.Run("GFX", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: 200, Height: 120},
		})
		cs := gfxstyle.S().Width(gfxstyle.Px(40)).Height(gfxstyle.Px(20)).Border(gfxstyle.BorderAll(1, gfxstyle.Black))
		c0 := gfxel.TD(cs, "A")
		c1 := gfxel.TD(cs, "B")
		tbl := gfxel.Table(gfxel.TR(c0, c1))
		// Set BorderCollapse on ancestor container, not on Table directly.
		container := gfxel.Box(gfxstyle.S().BorderCollapse(gfxstyle.BorderCollapse), tbl)
		env.Window.Body().AppendChild(container)
		env.Flush()

		x0, _, w0, _ := gfxBounds(t, env, c0)
		x1, _, _, _ := gfxBounds(t, env, c1)
		if x1 != x0+w0-1 {
			t.Errorf("inherited BorderCollapse failed: c1.X=%g, want %g", x1, x0+w0-1)
		}
	})

	t.Run("Term", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 20, Height: 6})
		defer env.Close()
		cs := style.S().Border(style.SingleBorder())
		tbl := element.Table(element.TR(element.TD("A").Style(cs), element.TD("B").Style(cs)))
		container := element.Box(tbl).Style(style.S().BorderCollapse(style.BorderCollapse))
		env.Mount(container)
		env.RenderFrame()
		termtest.Expect(t, tbl).ToHaveCellContentInFrame(env, "┬")
	})
}

func TestTable_GFX_TranslucentAndMixedWidthCollapse(t *testing.T) {
	t.Run("TranslucentRGBA_SinglePaint", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: 240, Height: 140},
		})
		translucent := gfxstyle.RGBA(0, 0, 0, 128)
		cs := gfxstyle.S().
			Width(gfxstyle.Px(50)).
			Height(gfxstyle.Px(30)).
			Border(gfxstyle.BorderAll(1, translucent))
		c00 := gfxel.TD(cs, "1")
		c01 := gfxel.TD(cs, "2")
		c10 := gfxel.TD(cs, "3")
		c11 := gfxel.TD(cs, "4")
		tbl := gfxel.Table(
			gfxel.TR(c00, c01),
			gfxel.TR(c10, c11),
		).Style(gfxstyle.S().
			Border(gfxstyle.BorderAll(1, translucent)).
			BorderCollapse(gfxstyle.BorderCollapse))

		env.Window.Body().AppendChild(tbl)
		env.Flush()

		x0, y0, w0, h0 := gfxBounds(t, env, c00)
		quads := env.LastScene().DocumentRects()

		// Vertical inner seam (x = x0 + w0 - 0.5, y = y0 + 10)
		if _, borderHits := countQuadsCoveringPoint(quads, x0+w0-0.5, y0+10); borderHits != 1 {
			t.Errorf("translucent vertical seam borderHits = %d, want 1", borderHits)
		}
		// Horizontal inner seam (x = x0 + 10, y = y0 + h0 - 0.5)
		if _, borderHits := countQuadsCoveringPoint(quads, x0+10, y0+h0-0.5); borderHits != 1 {
			t.Errorf("translucent horizontal seam borderHits = %d, want 1", borderHits)
		}
		// Outer left edge (x = x0 + 0.5, y = y0 + 10): cell beats table outer border -> 1 hit.
		if _, borderHits := countQuadsCoveringPoint(quads, x0+0.5, y0+10); borderHits != 1 {
			t.Errorf("translucent outer left edge borderHits = %d, want 1", borderHits)
		}
	})

	t.Run("MixedWidth_2pxHeaderVs1pxBody_And_ColorTieBreak", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: 240, Height: 160},
		})
		headerColor := gfxstyle.RGB(200, 30, 30)
		bodyColor := gfxstyle.RGB(100, 110, 120)

		hdrStyle := gfxstyle.S().
			Width(gfxstyle.Px(80)).
			Height(gfxstyle.Px(30)).
			Background(gfxstyle.Hex("#eef2f6")).
			Border(gfxstyle.Border{
				Widths: gfxstyle.EdgesTRBL(1, 1, 2, 1),
				Color:  headerColor,
			})
		bodyStyle := gfxstyle.S().
			Width(gfxstyle.Px(80)).
			Height(gfxstyle.Px(30)).
			Background(gfxstyle.White).
			Border(gfxstyle.BorderAll(1, bodyColor))

		h0 := gfxel.TH(hdrStyle, "H0")
		b0 := gfxel.TD(bodyStyle, "B0")
		b1 := gfxel.TD(bodyStyle.Border(gfxstyle.BorderAll(1, gfxstyle.RGB(20, 140, 20))), "B1")
		tbl := gfxel.Table(
			gfxel.THead(gfxel.TR(h0)),
			gfxel.TBody(gfxel.TR(b0), gfxel.TR(b1)),
		).Style(gfxstyle.S().BorderCollapse(gfxstyle.BorderCollapse))

		env.Window.Body().AppendChild(tbl)
		env.Flush()

		hx, hy, _, hh := gfxBounds(t, env, h0)
		_, by0, _, bh0 := gfxBounds(t, env, b0)
		_, by1, _, _ := gfxBounds(t, env, b1)

		// H0 bottom (2px) vs B0 top (1px): overlap = min(2,1) = 1 -> B0 starts at hy + hh - 1.
		if by0 != hy+hh-1 {
			t.Errorf("B0.Y = %g, want %g", by0, hy+hh-1)
		}
		// B0 bottom (1px) vs B1 top (1px): overlap = 1 -> B1 starts at by0 + bh0 - 1.
		if by1 != by0+bh0-1 {
			t.Errorf("B1.Y = %g, want %g", by1, by0+bh0-1)
		}

		quads := env.LastScene().DocumentRects()
		// At y = hy + hh - 0.5 (inside H0's winning 2px red bottom border):
		// B0's quad was inset by 1px on top (starts at hy + hh), so ONLY H0 paints border here, and B0's background does NOT cover it!
		var borderColors []backend.Color
		bgHits := 0
		px, py := hx+20, hy+hh-0.5
		for _, q := range quads {
			b := q.Bounds
			if px >= b.Origin.X && px < b.Origin.X+b.Size.Width && py >= b.Origin.Y && py < b.Origin.Y+b.Size.Height {
				if q.Background.A > 0 {
					bgHits++
				}
				if py >= b.Origin.Y+b.Size.Height-q.BorderWidths.Bottom && q.BorderColor.A > 0 {
					borderColors = append(borderColors, q.BorderColor)
				}
			}
		}
		if bgHits != 1 {
			t.Errorf("2px header bottom seam bgHits = %d, want 1 (body bg must not overwrite winning 2px border)", bgHits)
		}
		if len(borderColors) != 1 || borderColors[0] != backend.RGBA8(headerColor.R, headerColor.G, headerColor.B, headerColor.A) {
			t.Errorf("2px header bottom seam borderColors = %+v, want 1 red header border", borderColors)
		}

		// Tie-break between B0 (gray) and B1 (green): top cell B0 wins!
		var tieColors []backend.Color
		py2 := by0 + bh0 - 0.5
		for _, q := range quads {
			b := q.Bounds
			if px >= b.Origin.X && px < b.Origin.X+b.Size.Width && py2 >= b.Origin.Y && py2 < b.Origin.Y+b.Size.Height {
				inTop := py2 < b.Origin.Y+q.BorderWidths.Top
				inBot := py2 >= b.Origin.Y+b.Size.Height-q.BorderWidths.Bottom
				if (inTop || inBot) && q.BorderColor.A > 0 {
					tieColors = append(tieColors, q.BorderColor)
				}
			}
		}
		if len(tieColors) != 1 || tieColors[0] != backend.RGBA8(bodyColor.R, bodyColor.G, bodyColor.B, bodyColor.A) {
			t.Errorf("tie-break seam borderColors = %+v, want 1 top-cell gray border", tieColors)
		}
	})

	t.Run("ColSpanAndRowSpan", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: 260, Height: 180},
		})
		cs := gfxstyle.S().
			Width(gfxstyle.Px(60)).
			Height(gfxstyle.Px(24)).
			Border(gfxstyle.BorderAll(1, gfxstyle.Hex("#334155"))).
			Background(gfxstyle.White)
		q := gfxel.TD(cs, "Queue").SetColSpan(2)
		rel := gfxel.TD(cs, "Release").SetRowSpan(2)
		bld := gfxel.TD(cs, "Build")
		pub := gfxel.TD(cs, "Publish")
		tbl := gfxel.Table(gfxel.TBody(
			gfxel.TR(q),
			gfxel.TR(rel, bld),
			gfxel.TR(pub),
		)).Style(gfxstyle.S().BorderCollapse(gfxstyle.BorderCollapse))

		env.Window.Body().AppendChild(tbl)
		env.Flush()

		qx, _, qw, _ := gfxBounds(t, env, q)
		rx, ry, rw, rh := gfxBounds(t, env, rel)
		bx, _, bw, _ := gfxBounds(t, env, bld)
		px, py, pw, ph := gfxBounds(t, env, pub)

		if qw != rw+bw-1 {
			t.Errorf("ColSpan=2 width = %g, want %g (%g + %g - 1)", qw, rw+bw-1, rw, bw)
		}
		if qx != rx || bx != rx+rw-1 || px != bx || pw != bw {
			t.Errorf("columns misaligned: q=%g/%g rel=%g/%g bld=%g/%g pub=%g/%g", qx, qw, rx, rw, bx, bw, px, pw)
		}
		if ry+rh != py+ph {
			t.Errorf("RowSpan=2 bottom (%g) != Publish bottom (%g)", ry+rh, py+ph)
		}
	})
}

func TestTable_Term_DoublePrecedenceAndJunctions(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer env.Close()

	single := style.S().Border(style.SingleBorder())
	dbl := style.S().Border(style.DoubleBorder())

	tbl := element.Table(
		element.TR(element.TD("A").Style(dbl), element.TD("B").Style(single)),
		element.TR(element.TD("C").Style(single), element.TD("D").Style(single)),
	).Style(style.S().BorderCollapse(style.BorderCollapse))

	env.Mount(tbl)
	env.RenderFrame()

	lines := termtest.ExpectScreen(t, env).Lines()
	// Cell A (DoubleBorder) beats Cell B (SingleBorder) on shared right seam and Cell C on shared bottom seam.
	// Note: resolveBorders connects matching BorderStyle neighbors; Cell A keeps its double box cleanly while single neighbors connect.
	want0 := "╔═╗─┐"
	want1 := "║A║B│"
	want2 := "╚═╝─┤"
	want3 := "│C│D│"
	want4 := "└─┴─┘"
	for i, w := range []string{want0, want1, want2, want3, want4} {
		got := string([]rune(lines[i])[:len([]rune(w))])
		if got != w {
			t.Errorf("line %d = %q, want %q\nfull:\n%s", i, got, w, env.DumpText())
		}
	}
}
